package webdav

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/magalab/fly/internal/config"
	"github.com/magalab/fly/internal/profile"
)

// ErrConflict is returned when both local and remote changed since the last sync.
var ErrConflict = errors.New("sync conflict: both local and remote have diverged")

// Strategy controls how conflicts are resolved.
type Strategy string

const (
	StrategyAuto       Strategy = "auto"
	StrategyKeepLocal  Strategy = "keep_local"
	StrategyKeepRemote Strategy = "keep_remote"
)

// Action describes what a Sync operation performed.
type Action string

const (
	ActionNoop       Action = "noop"
	ActionUploaded   Action = "uploaded"
	ActionDownloaded Action = "downloaded"
	ActionConflict   Action = "conflict"
)

// Config holds WebDAV connection parameters (password should be loaded from OS keyring).
type Config struct {
	BaseURL           string
	Username          string
	Password          string
	DeviceID          string
	AllowInsecureHTTP bool // Only for local testing; production enforces HTTPS.
}

// SyncedProfile is the portable representation of a Profile stored on WebDAV.
type SyncedProfile struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Type         config.ProfileType `json:"type"`
	Source       string            `json:"source"`
	UserOverride config.Override   `json:"user_override"`
	LastUpdated  time.Time         `json:"last_updated"`
	Metadata     map[string]string `json:"metadata,omitempty"`
}

// Snapshot is the full portable state synchronized across devices.
type Snapshot struct {
	Settings profile.AppSettings `json:"settings"`
	ActiveID string              `json:"active_id"`
	Profiles []SyncedProfile     `json:"profiles"`
}

// Manifest is stored at Fly/manifest.json on the WebDAV server.
type Manifest struct {
	Version     int64     `json:"version"`
	UpdatedAt   time.Time `json:"updated_at"`
	DeviceID    string    `json:"device_id"`
	ContentHash string    `json:"content_hash"`
	ProfileIDs  []string  `json:"profile_ids"`
}

// LocalSyncMeta records the last successfully synchronized version and content hash locally.
type LocalSyncMeta struct {
	LastSyncedVersion int64     `json:"last_synced_version"`
	LastSyncedHash    string    `json:"last_synced_hash"`
	LastSyncedAt      time.Time `json:"last_synced_at"`
}

// SyncResult reports the outcome of a Sync call.
type SyncResult struct {
	Action        Action
	Version       int64
	RemoteUpdated time.Time
	RemoteDevice  string
	NewMeta       LocalSyncMeta
	Downloaded    *Snapshot
	Message       string
}

// Client implements a minimal, pure-Go HTTPS WebDAV sync client.
type Client struct {
	cfg        Config
	baseURL    *url.URL
	httpClient *http.Client
}

// NewClient validates Config (enforcing HTTPS unless AllowInsecureHTTP is set) and creates a Client.
func NewClient(cfg Config) (*Client, error) {
	raw := strings.TrimSpace(cfg.BaseURL)
	if raw == "" {
		return nil, errors.New("WebDAV URL 不能为空")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil, errors.New("WebDAV URL 格式无效")
	}
	if u.Scheme != "https" && !(cfg.AllowInsecureHTTP && u.Scheme == "http") {
		return nil, errors.New("为保障配置安全，WebDAV 必须使用 https:// 地址")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if cfg.DeviceID == "" {
		cfg.DeviceID = "fly-device"
	}
	return &Client{
		cfg:     cfg,
		baseURL: u,
		httpClient: &http.Client{
			Timeout: 25 * time.Second,
		},
	}, nil
}

// TestConnection verifies credentials and ensures the Fly/ root directory exists.
func (c *Client) TestConnection(ctx context.Context) error {
	return c.ensureDirs(ctx)
}

// Sync performs a versioned three-way sync between local snapshot and remote WebDAV state.
// When StrategyAuto is used and both sides diverged, it returns ActionConflict + ErrConflict
// without overwriting either side.
func (c *Client) Sync(ctx context.Context, local Snapshot, meta LocalSyncMeta, strategy Strategy) (SyncResult, error) {
	if strategy == "" {
		strategy = StrategyAuto
	}
	if err := c.ensureDirs(ctx); err != nil {
		return SyncResult{}, err
	}

	localHash, err := hashSnapshot(local)
	if err != nil {
		return SyncResult{}, err
	}

	remoteManifest, found, err := c.getManifest(ctx)
	if err != nil {
		return SyncResult{}, err
	}

	// First upload to an empty remote.
	if !found {
		return c.upload(ctx, local, localHash, 1, nil)
	}

	if remoteManifest.ContentHash == localHash {
		newMeta := LocalSyncMeta{
			LastSyncedVersion: remoteManifest.Version,
			LastSyncedHash:    localHash,
			LastSyncedAt:      time.Now(),
		}
		return SyncResult{
			Action:        ActionNoop,
			Version:       remoteManifest.Version,
			RemoteUpdated: remoteManifest.UpdatedAt,
			RemoteDevice:  remoteManifest.DeviceID,
			NewMeta:       newMeta,
			Message:       fmt.Sprintf("已是最新（版本 v%d）", remoteManifest.Version),
		}, nil
	}

	localChanged := meta.LastSyncedHash == "" || meta.LastSyncedHash != localHash
	remoteChanged := meta.LastSyncedVersion == 0 || remoteManifest.Version != meta.LastSyncedVersion

	switch strategy {
	case StrategyKeepLocal:
		return c.upload(ctx, local, localHash, remoteManifest.Version+1, &remoteManifest)
	case StrategyKeepRemote:
		return c.download(ctx, remoteManifest)
	case StrategyAuto:
		if localChanged && remoteChanged && meta.LastSyncedVersion > 0 {
			return SyncResult{
				Action:        ActionConflict,
				Version:       remoteManifest.Version,
				RemoteUpdated: remoteManifest.UpdatedAt,
				RemoteDevice:  remoteManifest.DeviceID,
				Message:       fmt.Sprintf("检测到同步冲突：本地与远程 (v%d, %s) 均有修改，请选择保留本地或采用远程", remoteManifest.Version, remoteManifest.DeviceID),
			}, ErrConflict
		}
		if remoteChanged && !localChanged {
			return c.download(ctx, remoteManifest)
		}
		// Only local changed, or first-time push with no local sync baseline when local differs
		// and remote exists -> if never synced before, surface conflict so we never silently clobber remote!
		if meta.LastSyncedVersion == 0 {
			return SyncResult{
				Action:        ActionConflict,
				Version:       remoteManifest.Version,
				RemoteUpdated: remoteManifest.UpdatedAt,
				RemoteDevice:  remoteManifest.DeviceID,
				Message:       fmt.Sprintf("远程已存在配置 (v%d)，当前设备尚未同步过，请选择保留本地或采用远程", remoteManifest.Version),
			}, ErrConflict
		}
		return c.upload(ctx, local, localHash, remoteManifest.Version+1, &remoteManifest)
	default:
		return SyncResult{}, fmt.Errorf("unknown sync strategy: %s", strategy)
	}
}

func (c *Client) upload(ctx context.Context, snap Snapshot, localHash string, nextVersion int64, prevManifest *Manifest) (SyncResult, error) {
	// Backup previous remote manifest before overwriting.
	if prevManifest != nil {
		if prevBytes, err := json.MarshalIndent(prevManifest, "", "  "); err == nil {
			backupPath := fmt.Sprintf("Fly/backups/manifest-v%d-%d.json", prevManifest.Version, time.Now().Unix())
			_ = c.put(ctx, backupPath, prevBytes)
		}
	}

	settingsBytes, err := json.MarshalIndent(snap.Settings, "", "  ")
	if err != nil {
		return SyncResult{}, err
	}
	if err := c.putAtomic(ctx, "Fly/settings/app.json", settingsBytes); err != nil {
		return SyncResult{}, fmt.Errorf("upload settings: %w", err)
	}

	ids := make([]string, 0, len(snap.Profiles))
	for _, p := range snap.Profiles {
		ids = append(ids, p.ID)
		pBytes, err := json.MarshalIndent(p, "", "  ")
		if err != nil {
			return SyncResult{}, err
		}
		if err := c.putAtomic(ctx, "Fly/profiles/"+p.ID+".json", pBytes); err != nil {
			return SyncResult{}, fmt.Errorf("upload profile %s: %w", p.ID, err)
		}
	}

	manifest := Manifest{
		Version:     nextVersion,
		UpdatedAt:   time.Now().UTC(),
		DeviceID:    c.cfg.DeviceID,
		ContentHash: localHash,
		ProfileIDs:  ids,
	}
	mBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return SyncResult{}, err
	}
	if err := c.putAtomic(ctx, "Fly/manifest.json", mBytes); err != nil {
		return SyncResult{}, fmt.Errorf("upload manifest: %w", err)
	}

	newMeta := LocalSyncMeta{
		LastSyncedVersion: nextVersion,
		LastSyncedHash:    localHash,
		LastSyncedAt:      time.Now(),
	}
	return SyncResult{
		Action:        ActionUploaded,
		Version:       nextVersion,
		RemoteUpdated: manifest.UpdatedAt,
		RemoteDevice:  manifest.DeviceID,
		NewMeta:       newMeta,
		Message:       fmt.Sprintf("已上传配置至 WebDAV（版本 v%d）", nextVersion),
	}, nil
}

func (c *Client) download(ctx context.Context, manifest Manifest) (SyncResult, error) {
	var snap Snapshot

	settingsBytes, status, err := c.get(ctx, "Fly/settings/app.json")
	if err != nil {
		return SyncResult{}, err
	}
	if status == http.StatusOK {
		if err := json.Unmarshal(settingsBytes, &snap.Settings); err != nil {
			return SyncResult{}, fmt.Errorf("parse remote settings: %w", err)
		}
	} else {
		snap.Settings = profile.DefaultSettings()
	}

	for _, id := range manifest.ProfileIDs {
		pBytes, st, err := c.get(ctx, "Fly/profiles/"+id+".json")
		if err != nil {
			return SyncResult{}, err
		}
		if st != http.StatusOK {
			continue
		}
		var sp SyncedProfile
		if err := json.Unmarshal(pBytes, &sp); err != nil {
			return SyncResult{}, fmt.Errorf("parse remote profile %s: %w", id, err)
		}
		snap.Profiles = append(snap.Profiles, sp)
	}

	newMeta := LocalSyncMeta{
		LastSyncedVersion: manifest.Version,
		LastSyncedHash:    manifest.ContentHash,
		LastSyncedAt:      time.Now(),
	}
	return SyncResult{
		Action:        ActionDownloaded,
		Version:       manifest.Version,
		RemoteUpdated: manifest.UpdatedAt,
		RemoteDevice:  manifest.DeviceID,
		NewMeta:       newMeta,
		Downloaded:    &snap,
		Message:       fmt.Sprintf("已从 WebDAV 拉取远程配置（版本 v%d）", manifest.Version),
	}, nil
}

func (c *Client) ensureDirs(ctx context.Context) error {
	for _, dir := range []string{"Fly", "Fly/profiles", "Fly/settings", "Fly/overrides", "Fly/backups"} {
		if err := c.mkcol(ctx, dir); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) getManifest(ctx context.Context) (Manifest, bool, error) {
	data, status, err := c.get(ctx, "Fly/manifest.json")
	if err != nil {
		return Manifest{}, false, err
	}
	if status == http.StatusNotFound {
		return Manifest{}, false, nil
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, false, fmt.Errorf("parse remote manifest: %w", err)
	}
	return m, true, nil
}

func (c *Client) resolveURL(rel string) string {
	u := *c.baseURL
	u.Path = path.Join(c.baseURL.Path, rel)
	return u.String()
}

func (c *Client) newRequest(ctx context.Context, method, rel string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.resolveURL(rel), body)
	if err != nil {
		return nil, err
	}
	if c.cfg.Username != "" || c.cfg.Password != "" {
		req.SetBasicAuth(c.cfg.Username, c.cfg.Password)
	}
	return req, nil
}

func (c *Client) mkcol(ctx context.Context, rel string) error {
	req, err := c.newRequest(ctx, "MKCOL", rel, nil)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("MKCOL %s: %w", rel, err)
	}
	defer resp.Body.Close()
	// 201 Created, 405 Method Not Allowed (already exists), 301/200 are acceptable.
	if resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusMethodNotAllowed || resp.StatusCode == http.StatusOK {
		return nil
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("WebDAV 认证失败 (HTTP %d)，请检查用户名和密码", resp.StatusCode)
	}
	return fmt.Errorf("MKCOL %s failed: HTTP %d", rel, resp.StatusCode)
}

func (c *Client) get(ctx context.Context, rel string) ([]byte, int, error) {
	req, err := c.newRequest(ctx, http.MethodGet, rel, nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("GET %s: %w", rel, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, http.StatusNotFound, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, resp.StatusCode, fmt.Errorf("GET %s failed: HTTP %d", rel, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
	return data, resp.StatusCode, err
}

func (c *Client) put(ctx context.Context, rel string, data []byte) error {
	req, err := c.newRequest(ctx, http.MethodPut, rel, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("PUT %s: %w", rel, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("PUT %s failed: HTTP %d", rel, resp.StatusCode)
	}
	return nil
}

// putAtomic writes to a temporary path then MOVEs into place when supported,
// falling back to direct PUT if the server does not support WebDAV MOVE.
func (c *Client) putAtomic(ctx context.Context, rel string, data []byte) error {
	tmpRel := rel + ".tmp"
	if err := c.put(ctx, tmpRel, data); err != nil {
		return c.put(ctx, rel, data)
	}
	req, err := c.newRequest(ctx, "MOVE", tmpRel, nil)
	if err != nil {
		return c.put(ctx, rel, data)
	}
	req.Header.Set("Destination", c.resolveURL(rel))
	req.Header.Set("Overwrite", "T")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return c.put(ctx, rel, data)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return c.put(ctx, rel, data)
}

func hashSnapshot(snap Snapshot) (string, error) {
	// Normalize profile order so hash is deterministic across devices.
	norm := snap
	norm.Profiles = append([]SyncedProfile(nil), snap.Profiles...)
	sort.Slice(norm.Profiles, func(i, j int) bool { return norm.Profiles[i].ID < norm.Profiles[j].ID })
	// Ignore ActiveID when hashing portable cross-device config content.
	norm.ActiveID = ""
	b, err := json.Marshal(norm)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}
