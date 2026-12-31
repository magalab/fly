package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/magalab/fly/internal/config"
	"github.com/magalab/fly/internal/engine/adapter"
	"github.com/magalab/fly/internal/helper"
	"github.com/magalab/fly/internal/keyring"
	"github.com/magalab/fly/internal/network"
	"github.com/magalab/fly/internal/profile"
	flyrt "github.com/magalab/fly/internal/runtime"
	"github.com/magalab/fly/internal/subscription"
	"github.com/magalab/fly/internal/sync/webdav"
)

const webdavKeyringService = "tech.lury.fly.webdav"

// Service orchestrates profiles, subscriptions, kernel lifecycle, system proxy,
// WebDAV sync, background scheduling, and privileged TUN helper.
type Service struct {
	Store     *profile.Store
	Fetcher   *subscription.Fetcher
	Runtime   *flyrt.Manager
	SysProxy  *network.SysProxyManager
	Keyring   keyring.Store
	Helper    *helper.Client
	WorkDir   string
	MihomoBin string

	mu            sync.RWMutex
	recoveredNote string
	stopSched     func()
}

// NewService creates the core application service and immediately runs
// crash-safe system proxy recovery if a previous run exited abnormally.
func NewService(store *profile.Store, fetcher *subscription.Fetcher, rt *flyrt.Manager, sysProxy *network.SysProxyManager, workDir, mihomoBin string) *Service {
	svc := &Service{
		Store:     store,
		Fetcher:   fetcher,
		Runtime:   rt,
		SysProxy:  sysProxy,
		Keyring:   keyring.Default(),
		Helper:    helper.NewDefaultClient(),
		WorkDir:   workDir,
		MihomoBin: mihomoBin,
	}

	if sysProxy != nil {
		if recovered, err := sysProxy.RecoverIfDirty(); err != nil {
			svc.recoveredNote = "异常恢复系统代理失败: " + err.Error()
		} else if recovered {
			svc.recoveredNote = "检测到上次异常退出，已自动还原系统代理，防止断网"
		}
	}
	return svc
}

// RecoveryNotice returns a non-empty message if startup recovered a dirty system proxy.
func (s *Service) RecoveryNotice() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.recoveredNote
}

// HandleUnexpectedKernelExit immediately restores the system proxy if the kernel crashes
// so the user never loses internet connectivity.
func (s *Service) HandleUnexpectedKernelExit(_ error) {
	if s.SysProxy != nil && s.SysProxy.Enabled() {
		_ = s.SysProxy.Disable()
	}
}

// ResolveMihomoBinary locates the Mihomo binary from configured path, executable directory
// (Windows/Linux portable archives), macOS app bundle Resources, env MIHOMO_BIN, ./bin, or PATH.
func (s *Service) ResolveMihomoBinary() string {
	binName := "mihomo"
	if runtime.GOOS == "windows" {
		binName = "mihomo.exe"
	}
	if s.MihomoBin != "" && fileExists(s.MihomoBin) {
		return s.MihomoBin
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		for _, candidate := range []string{
			filepath.Join(exeDir, binName),
			filepath.Join(exeDir, "bin", binName),
			filepath.Join(exeDir, "..", "Resources", binName),
			filepath.Join(exeDir, "..", "Resources", "bin", binName),
		} {
			if fileExists(candidate) {
				return candidate
			}
		}
	}
	if envBin := os.Getenv("MIHOMO_BIN"); envBin != "" && fileExists(envBin) {
		return envBin
	}
	if local := filepath.Join("bin", binName); fileExists(local) {
		return local
	}
	if p, err := exec.LookPath(binName); err == nil {
		return p
	}
	return ""
}

// Start launches Mihomo using the currently active profile (merged with UserOverride) and settings.
func (s *Service) Start(ctx context.Context) error {
	bin := s.ResolveMihomoBinary()
	if bin == "" {
		return errors.New("未找到 Mihomo 内核二进制，请先运行 ./scripts/build/download-mihomo.sh")
	}
	active, ok := s.Store.Active()
	if !ok {
		return errors.New("当前没有可用配置，请先导入 YAML 或添加订阅")
	}
	cfgPath, err := s.writeMergedConfig(active.ID)
	if err != nil {
		return err
	}
	settings := s.Store.Settings()

	if err := s.Runtime.Start(ctx, adapter.EngineConfig{
		BinaryPath: bin,
		WorkDir:    s.WorkDir,
		ConfigPath: cfgPath,
		MixedPort:  settings.MixedPort,
	}); err != nil {
		return err
	}
	if settings.ProxyMode != "" {
		_ = s.Runtime.Engine().SetMode(ctx, settings.ProxyMode)
	}
	return nil
}

// SetProxyMode persists the routing mode ("rule", "global", or "direct") and
// hot-switches Mihomo immediately if the kernel is running.
func (s *Service) SetProxyMode(ctx context.Context, mode string) error {
	switch mode {
	case "rule", "global", "direct":
	default:
		return fmt.Errorf("unsupported proxy mode: %q", mode)
	}
	st := s.Store.Settings()
	st.ProxyMode = mode
	if err := s.Store.UpdateSettings(st); err != nil {
		return err
	}
	if s.Runtime.Status().State == adapter.StateRunning {
		return s.Runtime.Engine().SetMode(ctx, mode)
	}
	return nil
}

// ApplyPortChange persists a new mixed port and, if the engine or system proxy
// is currently active, seamlessly rebinds them to the new port immediately.
func (s *Service) ApplyPortChange(ctx context.Context, oldPort, newPort int) error {
	if oldPort == newPort {
		return nil
	}
	wasRunning := s.Runtime.Status().State == adapter.StateRunning
	wasSysProxy := s.SysProxy != nil && s.SysProxy.Enabled()

	if wasRunning {
		if err := s.Runtime.Stop(ctx); err != nil {
			return fmt.Errorf("停止内核以切换端口失败: %w", err)
		}
		if err := s.Start(ctx); err != nil {
			return fmt.Errorf("在新端口 %d 启动内核失败: %w", newPort, err)
		}
	}
	if wasSysProxy {
		if err := s.SysProxy.Enable("127.0.0.1", newPort); err != nil {
			return fmt.Errorf("更新系统代理至新端口 %d 失败: %w", newPort, err)
		}
	}
	return nil
}

// Stop disables the system proxy (if active) and stops Mihomo cleanly.
func (s *Service) Stop(ctx context.Context) error {
	var firstErr error
	if s.SysProxy != nil && s.SysProxy.Enabled() {
		if err := s.SysProxy.Disable(); err != nil {
			firstErr = err
		}
	}
	if err := s.Runtime.Stop(ctx); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}

// SetSystemProxy enables or disables the OS system proxy pointing to Fly's mixed port.
func (s *Service) SetSystemProxy(enable bool) error {
	if s.SysProxy == nil {
		return network.ErrUnsupported
	}
	if !enable {
		return s.SysProxy.Disable()
	}
	if s.Runtime.Status().State != adapter.StateRunning {
		return errors.New("请先启动代理内核，再开启系统代理")
	}
	port := s.Store.Settings().MixedPort
	return s.SysProxy.Enable("127.0.0.1", port)
}

// ImportLocalProfile imports a local YAML file, validates it with mihomo -t (when available),
// and persists it into the profile store.
func (s *Service) ImportLocalProfile(ctx context.Context, name, filePath string) (config.Profile, error) {
	filePath = strings.TrimSpace(filePath)
	if filePath == "" {
		return config.Profile{}, errors.New("请选择有效的 YAML 文件路径")
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return config.Profile{}, fmt.Errorf("读取文件失败: %w", err)
	}
	if strings.TrimSpace(name) == "" {
		base := filepath.Base(filePath)
		name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if err := s.validateYAML(ctx, raw); err != nil {
		return config.Profile{}, err
	}
	return s.Store.Add(name, config.ProfileLocal, filePath, raw, nil)
}

// AddSubscription fetches a remote Clash URL subscription, validates it, and persists it.
func (s *Service) AddSubscription(ctx context.Context, name, subURL string) (config.Profile, error) {
	res, err := s.Fetcher.Fetch(ctx, subURL)
	if err != nil {
		return config.Profile{}, err
	}
	if err := s.validateYAML(ctx, res.RawYAML); err != nil {
		return config.Profile{}, err
	}
	return s.Store.Add(name, config.ProfileRemote, subURL, res.RawYAML, res.Metadata)
}

// RefreshSubscription re-downloads a remote subscription, validates it, updates storage,
// and hot-reloads Mihomo if it is currently active and running.
func (s *Service) RefreshSubscription(ctx context.Context, id string) (config.Profile, error) {
	p, ok := s.Store.Get(id)
	if !ok {
		return config.Profile{}, fmt.Errorf("未找到配置 %s", id)
	}
	if p.Type != config.ProfileRemote || p.Source == "" {
		return config.Profile{}, errors.New("仅远程 URL 订阅支持更新")
	}

	res, err := s.Fetcher.Fetch(ctx, p.Source)
	if err != nil {
		return config.Profile{}, err
	}
	if err := s.validateYAML(ctx, res.RawYAML); err != nil {
		return config.Profile{}, err
	}

	updated, err := s.Store.UpdateRaw(id, res.RawYAML, res.Metadata)
	if err != nil {
		return config.Profile{}, err
	}

	if s.Store.ActiveID() == id && s.Runtime.Status().State == adapter.StateRunning {
		cfgPath, err := s.writeMergedConfig(id)
		if err != nil {
			return updated, err
		}
		if err := s.Runtime.Reload(ctx, cfgPath); err != nil {
			return updated, fmt.Errorf("订阅已更新，但热重载失败: %w", err)
		}
	}
	return updated, nil
}

// RefreshAllSubscriptions refreshes every remote URL subscription concurrently (bounded)
// and returns how many succeeded along with any failed profile names.
func (s *Service) RefreshAllSubscriptions(ctx context.Context) (int, []string) {
	var remotes []config.Profile
	for _, p := range s.Store.List() {
		if p.Type == config.ProfileRemote && p.Source != "" {
			remotes = append(remotes, p)
		}
	}
	if len(remotes) == 0 {
		return 0, nil
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	succeeded := 0
	var failed []string

	for _, p := range remotes {
		wg.Add(1)
		go func(prof config.Profile) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			reqCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
			defer cancel()
			_, err := s.RefreshSubscription(reqCtx, prof.ID)
			mu.Lock()
			if err != nil {
				failed = append(failed, prof.Name)
			} else {
				succeeded++
			}
			mu.Unlock()
		}(p)
	}
	wg.Wait()
	return succeeded, failed
}

// RenameProfile renames a stored profile.
func (s *Service) RenameProfile(id, newName string) (config.Profile, error) {
	return s.Store.Rename(id, newName)
}

// UpdateProfileInfo updates a profile's name and optional subscription URL.
// If the subscription URL changed on a remote profile, it immediately re-fetches it.
func (s *Service) UpdateProfileInfo(ctx context.Context, id, newName, newURL string) (config.Profile, error) {
	prof, urlChanged, err := s.Store.UpdateInfo(id, newName, newURL)
	if err != nil {
		return config.Profile{}, err
	}
	if urlChanged {
		return s.RefreshSubscription(ctx, id)
	}
	return prof, nil
}

// UpdateProfileOverride validates the merged YAML (using mihomo -t when available),
// persists the structured Override, and hot-reloads Mihomo if the profile is active.
func (s *Service) UpdateProfileOverride(ctx context.Context, id string, ov config.Override) (config.Profile, error) {
	if _, ok := s.Store.Get(id); !ok {
		return config.Profile{}, fmt.Errorf("未找到配置 %s", id)
	}
	raw, err := os.ReadFile(s.Store.RawConfigPath(id))
	if err != nil {
		return config.Profile{}, err
	}
	merged, err := config.Merge(raw, ov)
	if err != nil {
		return config.Profile{}, err
	}
	if err := s.validateYAML(ctx, merged); err != nil {
		return config.Profile{}, err
	}

	updated, err := s.Store.UpdateOverride(id, ov)
	if err != nil {
		return config.Profile{}, err
	}
	if s.Store.ActiveID() == id && s.Runtime.Status().State == adapter.StateRunning {
		cfgPath, err := s.writeMergedConfig(id)
		if err != nil {
			return updated, err
		}
		if err := s.Runtime.Reload(ctx, cfgPath); err != nil {
			return updated, fmt.Errorf("Override 已保存，但热重载失败: %w", err)
		}
	}
	return updated, nil
}

// SelectProfile activates a profile and hot-reloads Mihomo if currently running.
func (s *Service) SelectProfile(ctx context.Context, id string) error {
	if _, ok := s.Store.Get(id); !ok {
		return fmt.Errorf("未找到配置 %s", id)
	}
	if s.Runtime.Status().State == adapter.StateRunning {
		cfgPath, err := s.writeMergedConfig(id)
		if err != nil {
			return err
		}
		if err := s.Runtime.Reload(ctx, cfgPath); err != nil {
			return err
		}
	}
	return s.Store.SetActive(id)
}

// DeleteProfile deletes a profile; refuses to delete the active profile while the engine is running.
func (s *Service) DeleteProfile(id string) error {
	if s.Store.ActiveID() == id && s.Runtime.Status().State == adapter.StateRunning {
		return errors.New("当前配置正在运行，请先切换配置或停止内核后再删除")
	}
	return s.Store.Delete(id)
}

// TestGroupDelays tests latency concurrently (bounded worker pool) for all nodes in a list.
func (s *Service) TestGroupDelays(ctx context.Context, proxyNames []string) map[string]int {
	results := make(map[string]int, len(proxyNames))
	if len(proxyNames) == 0 {
		return results
	}
	testURL := s.Store.Settings().TestURL

	const maxWorkers = 8
	sem := make(chan struct{}, maxWorkers)
	var mu sync.Mutex
	var wg sync.WaitGroup

	for _, name := range proxyNames {
		if name == "DIRECT" || name == "REJECT" {
			continue
		}
		wg.Add(1)
		go func(proxyName string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			d, err := s.Runtime.Engine().TestDelay(ctx, proxyName, testURL, 4*time.Second)
			mu.Lock()
			if err != nil {
				results[proxyName] = -1
			} else {
				results[proxyName] = int(d.Milliseconds())
			}
			mu.Unlock()
		}(name)
	}

	wg.Wait()
	return results
}

// Shutdown cleanly stops background schedulers, disables system proxy, stops TUN helper, and stops Mihomo.
func (s *Service) Shutdown() {
	s.StopScheduler()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	if s.Helper != nil {
		_ = s.Helper.StopTUN(ctx)
	}
	_ = s.Stop(ctx)
}

// SaveWebDAVConfig persists non-secret WebDAV settings in Store and stores the password in OS keyring.
func (s *Service) SaveWebDAVConfig(baseURL, username, password string) error {
	baseURL = strings.TrimSpace(baseURL)
	username = strings.TrimSpace(username)
	if baseURL != "" {
		// Validate HTTPS enforcement upfront.
		if _, err := webdav.NewClient(webdav.Config{BaseURL: baseURL, Username: username, Password: password}); err != nil {
			return err
		}
	}

	st := s.Store.Settings()
	st.WebDAVURL = baseURL
	st.WebDAVUsername = username
	if err := s.Store.UpdateSettings(st); err != nil {
		return err
	}
	if s.Keyring != nil && username != "" && password != "" {
		if err := s.Keyring.Set(webdavKeyringService, username, password); err != nil {
			return fmt.Errorf("保存密码到系统钥匙串失败: %w", err)
		}
	}
	return nil
}

// LoadWebDAVPassword loads the WebDAV password from the OS keyring.
func (s *Service) LoadWebDAVPassword() string {
	if s.Keyring == nil {
		return ""
	}
	user := s.Store.Settings().WebDAVUsername
	if user == "" {
		return ""
	}
	pw, err := s.Keyring.Get(webdavKeyringService, user)
	if err != nil {
		return ""
	}
	return pw
}

func (s *Service) newWebDAVClient() (*webdav.Client, error) {
	st := s.Store.Settings()
	hostname, _ := os.Hostname()
	return webdav.NewClient(webdav.Config{
		BaseURL:  st.WebDAVURL,
		Username: st.WebDAVUsername,
		Password: s.LoadWebDAVPassword(),
		DeviceID: hostname,
	})
}

// TestWebDAV verifies the configured HTTPS WebDAV endpoint and credentials.
func (s *Service) TestWebDAV(ctx context.Context) error {
	client, err := s.newWebDAVClient()
	if err != nil {
		return err
	}
	return client.TestConnection(ctx)
}

// SyncWebDAV synchronizes portable profiles and settings with WebDAV using versioned conflict protection.
func (s *Service) SyncWebDAV(ctx context.Context, strategy webdav.Strategy) (webdav.SyncResult, error) {
	client, err := s.newWebDAVClient()
	if err != nil {
		return webdav.SyncResult{}, err
	}

	st := s.Store.Settings()
	localProfiles := s.Store.List()
	synced := make([]webdav.SyncedProfile, 0, len(localProfiles))
	for _, p := range localProfiles {
		synced = append(synced, webdav.SyncedProfile{
			ID:           p.ID,
			Name:         p.Name,
			Type:         p.Type,
			Source:       p.Source,
			UserOverride: p.UserOverride,
			LastUpdated:  p.LastUpdated,
			Metadata:     p.Metadata,
		})
	}

	portableSettings := st
	portableSettings.WebDAVURL = ""
	portableSettings.WebDAVUsername = ""
	portableSettings.LastSyncedVersion = 0
	portableSettings.LastSyncedHash = ""

	snap := webdav.Snapshot{
		Settings: portableSettings,
		ActiveID: s.Store.ActiveID(),
		Profiles: synced,
	}
	meta := webdav.LocalSyncMeta{
		LastSyncedVersion: st.LastSyncedVersion,
		LastSyncedHash:    st.LastSyncedHash,
	}

	res, err := client.Sync(ctx, snap, meta, strategy)
	if err != nil {
		return res, err
	}

	// Apply downloaded snapshot if remote was pulled.
	if res.Action == webdav.ActionDownloaded && res.Downloaded != nil {
		if res.Downloaded.Settings.MixedPort >= 1024 {
			st.MixedPort = res.Downloaded.Settings.MixedPort
		}
		if res.Downloaded.Settings.TestURL != "" {
			st.TestURL = res.Downloaded.Settings.TestURL
		}
		st.AllowLAN = res.Downloaded.Settings.AllowLAN

		// Import ALL remote URL subscriptions that don't yet exist locally.
		// Fetch concurrently with independent per-subscription timeouts so one slow/blocked
		// upstream never starves others; if an upstream is unreachable (e.g. new device
		// before proxy is connected), still persist the subscription entry so nothing is lost.
		existingBySource := make(map[string]bool)
		for _, lp := range s.Store.List() {
			if lp.Source != "" {
				existingBySource[lp.Source] = true
			}
		}

		var pending []webdav.SyncedProfile
		for _, rp := range res.Downloaded.Profiles {
			if rp.Type == config.ProfileRemote && rp.Source != "" && !existingBySource[rp.Source] {
				existingBySource[rp.Source] = true
				pending = append(pending, rp)
			}
		}

		type fetchOutcome struct {
			rp  webdav.SyncedProfile
			sub subscription.Result
			err error
		}
		outcomes := make([]fetchOutcome, len(pending))
		var wg sync.WaitGroup
		for i, rp := range pending {
			wg.Add(1)
			go func(idx int, item webdav.SyncedProfile) {
				defer wg.Done()
				fctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				defer cancel()
				fetched, fErr := s.Fetcher.Fetch(fctx, item.Source)
				outcomes[idx] = fetchOutcome{rp: item, sub: fetched, err: fErr}
			}(i, rp)
		}
		wg.Wait()

		const placeholderYAML = "mixed-port: 7890\nmode: rule\nproxies: []\nproxy-groups: []\nrules:\n  - MATCH,DIRECT\n"
		deferredCount := 0
		for _, oc := range outcomes {
			var (
				added config.Profile
				aErr  error
			)
			if oc.err == nil && len(oc.sub.RawYAML) > 0 {
				added, aErr = s.Store.Add(oc.rp.Name, config.ProfileRemote, oc.rp.Source, oc.sub.RawYAML, oc.sub.Metadata)
			} else {
				deferredCount++
				meta := make(map[string]string, len(oc.rp.Metadata)+1)
				for k, v := range oc.rp.Metadata {
					meta[k] = v
				}
				meta["sync_pending_refresh"] = "true"
				added, aErr = s.Store.Add(oc.rp.Name, config.ProfileRemote, oc.rp.Source, []byte(placeholderYAML), meta)
			}
			if aErr == nil && hasOverride(oc.rp.UserOverride) {
				_, _ = s.Store.UpdateOverride(added.ID, oc.rp.UserOverride)
			}
		}
		if deferredCount > 0 {
			res.Message = fmt.Sprintf("已同步 %d 个订阅（%d 个因网络暂不可达，连接代理后点刷新即可拉取）", len(pending), deferredCount)
		}
	}

	st.LastSyncedVersion = res.NewMeta.LastSyncedVersion
	st.LastSyncedHash = res.NewMeta.LastSyncedHash
	_ = s.Store.UpdateSettings(st)
	return res, nil
}

// RefreshPendingSubscriptions retries fetching any remote subscriptions that were
// saved as offline placeholders during WebDAV sync (marked sync_pending_refresh=true).
// Returns the number of subscriptions successfully refreshed.
func (s *Service) RefreshPendingSubscriptions(ctx context.Context) int {
	var pending []config.Profile
	for _, p := range s.Store.List() {
		if p.Type == config.ProfileRemote && p.Source != "" && p.Metadata["sync_pending_refresh"] == "true" {
			pending = append(pending, p)
		}
	}
	if len(pending) == 0 {
		return 0
	}
	var (
		mu      sync.Mutex
		updated int
		wg      sync.WaitGroup
	)
	for _, p := range pending {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			rctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			if _, err := s.RefreshSubscription(rctx, id); err == nil {
				mu.Lock()
				updated++
				mu.Unlock()
			}
		}(p.ID)
	}
	wg.Wait()
	return updated
}

// FlushFakeIP clears the running Mihomo engine's Fake-IP DNS cache.
func (s *Service) FlushFakeIP(ctx context.Context) error {
	type fakeIPFlusher interface {
		FlushFakeIP(context.Context) error
	}
	eng, ok := s.Runtime.Engine().(fakeIPFlusher)
	if !ok {
		return errors.New("当前内核不支持清空 Fake-IP 缓存")
	}
	return eng.FlushFakeIP(ctx)
}

// UpdateGeo triggers the running Mihomo engine to update GeoIP/GeoSite databases.
func (s *Service) UpdateGeo(ctx context.Context) error {
	type geoUpdater interface {
		UpdateGeo(context.Context) error
	}
	eng, ok := s.Runtime.Engine().(geoUpdater)
	if !ok {
		return errors.New("当前内核不支持更新 Geo 数据库")
	}
	return eng.UpdateGeo(ctx)
}

// HelperHealth checks whether the privileged TUN helper service is installed and running.
func (s *Service) HelperHealth(ctx context.Context) (helper.HealthResponse, error) {
	if s.Helper == nil {
		return helper.HealthResponse{}, errors.New("helper client not configured")
	}
	return s.Helper.Health(ctx)
}

// SetTUNMode enables or disables privileged TUN mode via fly-helper without elevating the UI.
func (s *Service) SetTUNMode(ctx context.Context, enable bool) error {
	if s.Helper == nil {
		return errors.New("helper client not configured")
	}
	if !enable {
		return s.Helper.StopTUN(ctx)
	}

	bin := s.ResolveMihomoBinary()
	if bin == "" {
		return errors.New("未找到 Mihomo 二进制")
	}
	active, ok := s.Store.Active()
	if !ok {
		return errors.New("当前没有可用配置")
	}

	// Stop unprivileged Mihomo first to avoid port conflicts.
	if s.Runtime.Status().State == adapter.StateRunning {
		_ = s.Stop(ctx)
	}

	cfgPath, err := s.writeMergedConfig(active.ID)
	if err != nil {
		return err
	}

	_, err = s.Helper.StartTUN(ctx, helper.StartTUNRequest{
		BinaryPath: bin,
		WorkDir:    s.WorkDir,
		ConfigPath: cfgPath,
		MixedPort:  s.Store.Settings().MixedPort,
	})
	return err
}

func (s *Service) writeMergedConfig(id string) (string, error) {
	merged, err := s.Store.RenderMergedYAML(id)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(s.WorkDir, 0o700); err != nil {
		return "", err
	}
	outPath := filepath.Join(s.WorkDir, "active-merged.yaml")
	if err := os.WriteFile(outPath, merged, 0o600); err != nil {
		return "", fmt.Errorf("write merged profile YAML: %w", err)
	}
	return outPath, nil
}

func (s *Service) validateYAML(ctx context.Context, raw []byte) error {
	bin := s.ResolveMihomoBinary()
	if bin == "" {
		// Fall back to YAML syntax check if Mihomo binary is not installed yet.
		_, err := config.Merge(raw, config.Override{})
		return err
	}
	if err := os.MkdirAll(s.WorkDir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.WorkDir, "validate-*.yaml")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	_ = tmp.Close()
	return config.ValidateWithMihomo(ctx, bin, s.WorkDir, tmpPath)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func hasOverride(ov config.Override) bool {
	return ov.MixedPort != nil ||
		ov.AllowLan != nil ||
		ov.Mode != "" ||
		ov.LogLevel != "" ||
		ov.ExternalController != nil ||
		ov.ExternalControllerUnix != nil ||
		ov.Secret != nil ||
		len(ov.DNS) > 0 ||
		len(ov.TUN) > 0 ||
		len(ov.PrependRules) > 0 ||
		len(ov.AppendRules) > 0
}
