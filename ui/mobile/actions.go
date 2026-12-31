package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/magalab/fly/internal/config"
	"github.com/magalab/fly/internal/engine/adapter"
	"github.com/magalab/fly/internal/i18n"
	"github.com/magalab/fly/internal/subscription"
	"github.com/magalab/fly/internal/sync/webdav"
	"github.com/magalab/fly/internal/updater"
)

func appVersion() string {
	if v := strings.TrimSpace(mygo.App.Version()); v != "" {
		return strings.TrimPrefix(v, "v")
	}
	return updater.CurrentVersion
}

func isAutoSelectNode(p ProxyItem) bool {
	t := strings.ToLower(p.Type)
	if t == "urltest" || t == "fallback" || t == "loadbalance" {
		return true
	}
	n := strings.ToLower(p.Name)
	return strings.Contains(n, "自动") ||
		strings.Contains(n, "auto") ||
		strings.Contains(n, "故障") ||
		strings.Contains(n, "fallback") ||
		strings.Contains(n, "best")
}

func (a *App) orderedProxies(applySearch bool) []ProxyItem {
	q := ""
	if applySearch {
		q = strings.ToLower(strings.TrimSpace(a.searchIn.Get()))
	}
	all := a.proxyItems.Get()
	pinned := make([]ProxyItem, 0, 4)
	rest := make([]ProxyItem, 0, len(all))
	for _, item := range all {
		if q != "" && !strings.Contains(strings.ToLower(item.Name), q) {
			continue
		}
		if isAutoSelectNode(item) {
			pinned = append(pinned, item)
		} else {
			rest = append(rest, item)
		}
	}
	if a.sortByDelay.Get() {
		sort.SliceStable(rest, func(i, j int) bool {
			di, dj := rest[i].DelayMs, rest[j].DelayMs
			if di <= 0 {
				di = 999999
			}
			if dj <= 0 {
				dj = 999999
			}
			return di < dj
		})
	}
	return append(pinned, rest...)
}

func pairProxies(items []ProxyItem) []proxyPair {
	out := make([]proxyPair, 0, (len(items)+1)/2)
	for i := 0; i < len(items); i += 2 {
		r := proxyPair{
			Key:  items[i].Name,
			Left: items[i],
		}
		if i+1 < len(items) {
			right := items[i+1]
			r.Right = &right
			r.Key += "|" + right.Name
		}
		out = append(out, r)
	}
	return out
}

func extractSubscriptionFromQR(raw string) (subURL, name string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "clash://") || strings.HasPrefix(lower, "fly://") {
		if u, err := url.Parse(raw); err == nil {
			q := u.Query()
			if target := strings.TrimSpace(q.Get("url")); target != "" {
				return target, strings.TrimSpace(q.Get("name"))
			}
		}
	}
	return raw, ""
}

// --- Modal & Theme Actions ---

func (a *App) openAddSubModal() {
	a.modalEditID.Set("")
	a.modalIsLocal.Set(false)
	a.subNameIn.Set("")
	a.subURLIn.Set("")
	a.showSubModal.Set(true)
}

func (a *App) openEditSubModal(prof config.Profile) {
	a.modalEditID.Set(prof.ID)
	a.modalIsLocal.Set(prof.Type != config.ProfileRemote)
	a.subNameIn.Set(prof.Name)
	a.subURLIn.Set(prof.Source)
	a.showSubModal.Set(true)
}

func (a *App) submitSubModal() {
	if editID := a.modalEditID.Peek(); editID != "" {
		a.saveProfileEdit(editID)
		return
	}
	a.addSub()
}

func (a *App) cycleThemeMode() {
	switch a.themeMode.Peek() {
	case "system":
		a.setThemeMode("light")
	case "light":
		a.setThemeMode("dark")
	default:
		a.setThemeMode("system")
	}
}

func (a *App) scanSubscriptionQR() {
	if a.scanQR == nil || a.busyQR.Peek() {
		return
	}
	a.busyQR.Set(true)
	go func() {
		raw, err := a.scanQR()
		mygo.RunOnMain(func() { a.busyQR.Set(false) })
		if err != nil {
			mygo.RunOnMain(func() { a.showToast(err.Error()) })
			return
		}
		subURL, name := extractSubscriptionFromQR(raw)
		if subURL == "" {
			return
		}
		mygo.RunOnMain(func() {
			if name != "" {
				a.subNameIn.Set(name)
			}
			a.subURLIn.Set(subURL)
			if !a.showSubModal.Peek() {
				a.modalEditID.Set("")
				a.addSub()
			}
		})
	}()
}

func (a *App) toggleAutoConnect() {
	next := !a.autoConnect.Peek()
	a.autoConnect.Set(next)
	st := a.svc.Store.Settings()
	st.AutoConnect = next
	_ = a.svc.Store.UpdateSettings(st)
}

func (a *App) runAutoConnect() {
	time.Sleep(350 * time.Millisecond)
	if a.connected.Peek() {
		return
	}
	if _, ok := a.svc.Store.Active(); !ok {
		mygo.RunOnMain(func() {
			if a.lang.Peek() == i18n.LangZH {
				a.showToastLong("自动连接跳过：请先添加并选择一个订阅")
			} else {
				a.showToastLong("Auto-connect skipped: add a subscription first")
			}
		})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := a.svc.Start(ctx); err != nil {
		mygo.RunOnMain(func() {
			if a.lang.Peek() == i18n.LangZH {
				a.showToastLong("自动连接失败（请检查网络或 VPN 权限）: " + err.Error())
			} else {
				a.showToastLong("Auto-connect failed (check network/VPN): " + err.Error())
			}
		})
	}
}

func (a *App) showToastLong(msg string) {
	a.toastText.Set(msg)
	a.toastMu.Lock()
	if a.toastTimer != nil {
		a.toastTimer.Stop()
	}
	a.toastTimer = time.AfterFunc(5*time.Second, func() {
		mygo.RunOnMain(func() {
			if a.toastText.Peek() == msg {
				a.toastText.Set("")
			}
		})
	})
	a.toastMu.Unlock()
}

func (a *App) showToast(msg string) {
	a.toastText.Set(msg)
	a.toastMu.Lock()
	if a.toastTimer != nil {
		a.toastTimer.Stop()
	}
	a.toastTimer = time.AfterFunc(3*time.Second, func() {
		mygo.RunOnMain(func() {
			if a.toastText.Peek() == msg {
				a.toastText.Set("")
			}
		})
	})
	a.toastMu.Unlock()
}

func (a *App) applyTheme(mode string) {
	switch mode {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

func (a *App) setThemeMode(mode string) {
	a.themeMode.Set(mode)
	a.applyTheme(mode)
	a.isDark.Set(mygo.Theme.IsDark())
	st := a.svc.Store.Settings()
	st.Theme = mode
	_ = a.svc.Store.UpdateSettings(st)
}

func (a *App) setLanguage(lang string) {
	a.lang.Set(lang)
	st := a.svc.Store.Settings()
	st.Language = lang
	_ = a.svc.Store.UpdateSettings(st)
}

func (a *App) pingConnectivity() {
	if !a.connected.Peek() || a.busyPing.Peek() {
		return
	}
	target := a.activeNodeName.Peek()
	if target == "" {
		target = a.selectedGrp.Peek()
	}
	if target == "" {
		return
	}
	a.busyPing.Set(true)
	a.pingText.Set("...")
	testURL := a.svc.Store.Settings().TestURL
	if testURL == "" {
		testURL = "https://www.gstatic.com/generate_204"
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		d, err := a.svc.Runtime.Engine().TestDelay(ctx, target, testURL, 5*time.Second)
		mygo.RunOnMain(func() {
			a.busyPing.Set(false)
			if !a.connected.Peek() {
				a.pingText.Set("")
				return
			}
			if err != nil || d <= 0 {
				if a.lang.Peek() == i18n.LangZH {
					a.pingText.Set("超时")
				} else {
					a.pingText.Set("Timeout")
				}
				return
			}
			a.pingText.Set(fmt.Sprintf("%dms", d.Milliseconds()))
		})
	}()
}

func (a *App) setProxyMode(mode string) {
	a.proxyMode.Set(mode)
	a.pingText.Set("")
	if a.connected.Peek() {
		a.selectDefaultGroupLocked()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		if err := a.svc.SetProxyMode(ctx, mode); err != nil {
			mygo.RunOnMain(func() { a.showToast(err.Error()) })
		}
	}()
}

// visibleGroups returns only manually selectable (Selector) groups relevant to the current proxy mode:
// - global mode: only GLOBAL
// - rule/direct mode: Selector groups excluding GLOBAL (hiding read-only URLTest/Fallback groups)
func (a *App) visibleGroups() []adapter.ProxyGroup {
	all := a.groups.Get()
	mode := a.proxyMode.Get()
	out := make([]adapter.ProxyGroup, 0, len(all))
	if mode == "global" {
		for _, g := range all {
			if strings.EqualFold(g.Name, "GLOBAL") {
				return []adapter.ProxyGroup{g}
			}
		}
		return out
	}
	for _, g := range all {
		if strings.EqualFold(g.Name, "GLOBAL") {
			continue
		}
		if strings.EqualFold(g.Type, "Selector") {
			out = append(out, g)
		}
	}
	if len(out) == 0 && len(all) > 0 {
		// Fallback if subscription has no Selector groups
		return all[:1]
	}
	return out
}

func (a *App) selectDefaultGroupLocked() {
	vis := a.visibleGroups()
	if len(vis) == 0 {
		return
	}
	curGrp := a.selectedGrp.Peek()
	chosen := vis[0]
	for _, g := range vis {
		if g.Name == curGrp {
			chosen = g
			break
		}
	}
	a.applyGroupLocked(chosen)
}

func (a *App) startTraffic() {
	if a.stopTraffic != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.stopTraffic = cancel
	go func() {
		var up, down int64
		_ = a.svc.Runtime.Engine().StreamTraffic(ctx, func(sample adapter.TrafficSample) {
			up += sample.Up
			down += sample.Down
			sp := fmt.Sprintf("↑%s/s ↓%s/s", formatCompactSize(sample.Up), formatCompactSize(sample.Down))
			tot := fmt.Sprintf("↑%s ↓%s", formatCompactSize(up), formatCompactSize(down))
			mygo.RunOnMain(func() {
				a.speedText.Set(sp)
				a.totalText.Set(tot)
			})
		})
	}()
}

func (a *App) stopTrafficWatch() {
	if a.stopTraffic != nil {
		a.stopTraffic()
		a.stopTraffic = nil
	}
}

func (a *App) syncProfiles() {
	a.profiles.Set(a.svc.Store.List())
	if active, ok := a.svc.Store.Active(); ok {
		a.activeProfID.Set(active.ID)
		a.activeProfName.Set(active.Name)
	} else {
		a.activeProfID.Set("")
		a.activeProfName.Set("")
	}
}

func (a *App) toggleConnect() {
	if a.connected.Peek() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = a.svc.Stop(ctx)
		}()
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := a.svc.Start(ctx); err != nil {
			mygo.RunOnMain(func() { a.showToast(err.Error()) })
		}
	}()
}

func (a *App) refreshProxies() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		groups, err := a.svc.Runtime.Engine().GetGroups(ctx)
		if err != nil {
			return
		}
		proxies, _ := a.svc.Runtime.Engine().GetProxies(ctx)
		pm := make(map[string]adapter.Proxy, len(proxies))
		for _, p := range proxies {
			pm[p.Name] = p
		}
		mygo.RunOnMain(func() {
			a.proxyCache = pm
			a.groups.Set(groups)
			a.selectDefaultGroupLocked()
			if a.connected.Peek() && !a.autoTested && len(a.proxyItems.Peek()) > 0 {
				a.autoTested = true
				a.runDelayTest(true)
			}
		})
	}()
}

func (a *App) switchGroup(name string) {
	for _, g := range a.groups.Peek() {
		if g.Name == name {
			a.applyGroupLocked(g)
			return
		}
	}
}

func (a *App) applyGroupLocked(g adapter.ProxyGroup) {
	a.selectedGrp.Set(g.Name)
	a.activeNodeName.Set(g.Now)
	items := make([]ProxyItem, 0, len(g.All))
	for _, name := range g.All {
		p := a.proxyCache[name]
		delay := -1
		if p.Name != "" {
			delay = p.DelayMs
		}
		items = append(items, ProxyItem{
			Name:    name,
			Type:    p.Type,
			DelayMs: delay,
			Active:  name == g.Now,
		})
	}
	a.proxyItems.Set(items)
}

func (a *App) selectNode(name string) {
	grp := a.selectedGrp.Peek()
	if grp == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		if err := a.svc.Runtime.Engine().SelectProxy(ctx, grp, name); err == nil {
			a.refreshProxies()
		}
	}()
}

func (a *App) testAllDelays() {
	a.runDelayTest(false)
}

func (a *App) runDelayTest(silent bool) {
	if a.busyTest.Peek() {
		return
	}
	items := a.proxyItems.Peek()
	if len(items) == 0 {
		return
	}
	a.busyTest.Set(true)
	if !silent {
		if a.lang.Peek() == i18n.LangZH {
			a.showToast("正在并发测速…")
		} else {
			a.showToast("Testing node latency…")
		}
	}
	names := make([]string, 0, len(items))
	for _, it := range items {
		names = append(names, it.Name)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		delays := a.svc.TestGroupDelays(ctx, names)
		mygo.RunOnMain(func() {
			a.busyTest.Set(false)
			cur := a.proxyItems.Peek()
			next := make([]ProxyItem, len(cur))
			for i, it := range cur {
				if d, ok := delays[it.Name]; ok {
					it.DelayMs = d
					if cached, exists := a.proxyCache[it.Name]; exists {
						cached.DelayMs = d
						a.proxyCache[it.Name] = cached
					}
				}
				next[i] = it
			}
			a.proxyItems.Set(next)
			if !silent {
				if a.lang.Peek() == i18n.LangZH {
					a.showToast("测速完成")
				} else {
					a.showToast("Latency test complete")
				}
			}
		})
	}()
}

func (a *App) addSub() {
	if a.busyAdd.Peek() {
		return
	}
	name := strings.TrimSpace(a.subNameIn.Peek())
	subURL := strings.TrimSpace(a.subURLIn.Peek())
	if subURL == "" {
		if a.lang.Peek() == i18n.LangZH {
			a.showToast("请先输入或扫码填入订阅地址")
		} else {
			a.showToast("Please enter or scan a subscription URL")
		}
		return
	}
	a.busyAdd.Set(true)
	a.showSubModal.Set(false)
	if a.lang.Peek() == i18n.LangZH {
		a.showToast("正在拉取订阅…")
	} else {
		a.showToast("Fetching subscription…")
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		_, err := a.svc.AddSubscription(ctx, name, subURL)
		mygo.RunOnMain(func() {
			a.busyAdd.Set(false)
			if err != nil {
				a.showToast(err.Error())
				return
			}
			a.subNameIn.Set("")
			a.subURLIn.Set("")
			a.syncProfiles()
			if a.lang.Peek() == i18n.LangZH {
				a.showToast("订阅已添加")
			} else {
				a.showToast("Subscription added")
			}
		})
	}()
}

func (a *App) saveProfileEdit(id string) {
	if a.busyAdd.Peek() {
		return
	}
	name := strings.TrimSpace(a.subNameIn.Peek())
	subURL := strings.TrimSpace(a.subURLIn.Peek())
	if name == "" {
		a.showToast("Name cannot be empty")
		return
	}
	a.busyAdd.Set(true)
	a.showSubModal.Set(false)
	if a.lang.Peek() == i18n.LangZH {
		a.showToast("正在保存订阅…")
	} else {
		a.showToast("Saving subscription…")
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		_, err := a.svc.UpdateProfileInfo(ctx, id, name, subURL)
		mygo.RunOnMain(func() {
			a.busyAdd.Set(false)
			if err != nil {
				a.showToast(err.Error())
				return
			}
			a.syncProfiles()
			if a.lang.Peek() == i18n.LangZH {
				a.showToast("订阅已保存")
			} else {
				a.showToast("Subscription saved")
			}
		})
	}()
}

func (a *App) activateProfile(id string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := a.svc.SelectProfile(ctx, id); err == nil {
			mygo.RunOnMain(func() { a.syncProfiles() })
		} else {
			mygo.RunOnMain(func() { a.showToast(err.Error()) })
		}
	}()
}

func (a *App) refreshSub(id string) {
	if a.busyRefresh.Peek() {
		return
	}
	a.busyRefresh.Set(true)
	if a.lang.Peek() == i18n.LangZH {
		a.showToast("正在更新订阅…")
	} else {
		a.showToast("Updating subscription…")
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		_, err := a.svc.RefreshSubscription(ctx, id)
		mygo.RunOnMain(func() {
			a.busyRefresh.Set(false)
			if err != nil {
				a.showToast(err.Error())
				return
			}
			a.syncProfiles()
			if a.lang.Peek() == i18n.LangZH {
				a.showToast("订阅已更新")
			} else {
				a.showToast("Subscription updated")
			}
		})
	}()
}

func (a *App) refreshAllSubs() {
	if a.busyRefresh.Peek() {
		return
	}
	a.busyRefresh.Set(true)
	if a.lang.Peek() == i18n.LangZH {
		a.showToast("正在更新全部订阅…")
	} else {
		a.showToast("Updating all subscriptions…")
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		_, failed := a.svc.RefreshAllSubscriptions(ctx)
		mygo.RunOnMain(func() {
			a.busyRefresh.Set(false)
			a.syncProfiles()
			if len(failed) > 0 {
				a.showToast("更新失败: " + strings.Join(failed, ", "))
			} else if a.lang.Peek() == i18n.LangZH {
				a.showToast("全部订阅已更新")
			} else {
				a.showToast("All subscriptions updated")
			}
		})
	}()
}

func (a *App) deleteProfile(id string) {
	if err := a.svc.DeleteProfile(id); err != nil {
		a.showToast(err.Error())
		return
	}
	a.syncProfiles()
}

func (a *App) saveWebDAV() {
	if err := a.svc.SaveWebDAVConfig(a.webdavURLIn.Peek(), a.webdavUserIn.Peek(), a.webdavPassIn.Peek()); err != nil {
		a.syncStatusText.Set(err.Error())
		return
	}
	a.syncStatusText.Set("✓")
}

func (a *App) handleMobileUpdateClick() {
	if a.busyUpdate.Peek() {
		return
	}
	if a.pendingRel != nil {
		a.installMobileUpdate(a.pendingRel)
		return
	}
	a.busyUpdate.Set(true)
	if a.lang.Peek() == i18n.LangZH {
		a.updateStatus.Set("正在检查 GitHub Releases…")
	} else {
		a.updateStatus.Set("Checking GitHub Releases…")
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		curVer := appVersion()
		rel, err := updater.CheckGitHubLatest(ctx, nil, "", updater.DefaultGitHubRepo, curVer, ".apk")
		mygo.RunOnMain(func() {
			a.busyUpdate.Set(false)
			if err != nil {
				a.updateStatus.Set(err.Error())
				return
			}
			if rel == nil {
				if a.lang.Peek() == i18n.LangZH {
					a.updateStatus.Set("已是最新版本 (v" + curVer + ")")
				} else {
					a.updateStatus.Set("Up to date (v" + curVer + ")")
				}
				return
			}
			a.pendingRel = rel
			if a.lang.Peek() == i18n.LangZH {
				a.updateStatus.Set("发现新版本 v" + rel.Version)
			} else {
				a.updateStatus.Set("Update available: v" + rel.Version)
			}
		})
	}()
}

func (a *App) installMobileUpdate(rel *updater.Release) {
	if rel.DownloadURL == "" || a.installAPK == nil {
		if a.lang.Peek() == i18n.LangZH {
			a.updateStatus.Set("请前往 GitHub Releases 下载 v" + rel.Version)
		} else {
			a.updateStatus.Set("Download v" + rel.Version + " from GitHub Releases")
		}
		return
	}
	a.busyUpdate.Set(true)
	dest := filepath.Join(a.svc.WorkDir, "updates", rel.AssetName)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		err := updater.DownloadToFile(ctx, nil, rel.DownloadURL, dest, func(done, total int64) {
			if total > 0 {
				pct := int(done * 100 / total)
				mygo.RunOnMain(func() {
					a.updateStatus.Set(fmt.Sprintf("%d%%", pct))
				})
			}
		})
		if err != nil {
			mygo.RunOnMain(func() {
				a.busyUpdate.Set(false)
				a.updateStatus.Set(err.Error())
			})
			return
		}
		err = a.installAPK(dest)
		mygo.RunOnMain(func() {
			a.busyUpdate.Set(false)
			if err != nil {
				a.updateStatus.Set(err.Error())
				return
			}
			a.updateStatus.Set("")
			a.showAboutModal.Set(false)
		})
	}()
}

func (a *App) doSync(strategy webdav.Strategy) {
	if a.lang.Peek() == i18n.LangZH {
		a.syncStatusText.Set("正在同步…")
	} else {
		a.syncStatusText.Set("Syncing…")
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res, err := a.svc.SyncWebDAV(ctx, strategy)
		mygo.RunOnMain(func() {
			if errors.Is(err, webdav.ErrConflict) {
				a.syncConflict.Set(true)
				a.syncStatusText.Set(res.Message)
				return
			}
			if err != nil {
				a.syncStatusText.Set(err.Error())
				return
			}
			a.syncConflict.Set(false)
			a.syncStatusText.Set(res.Message)
			a.syncProfiles()
		})
	}()
}

func formatDelay(ms int) string {
	if ms < 0 {
		return "—"
	}
	return fmt.Sprintf("%d ms", ms)
}

func delayStyle(ms int) s.Attr {
	base := s.Of(s.FontSize(11), s.FontWeight(s.Semibold))
	switch {
	case ms < 0:
		return s.Of(base, s.TextColor(s.Palette.TextMuted))
	case ms < 150:
		return s.Of(base, s.TextColor(s.Palette.Success))
	case ms < 400:
		return s.Of(base, s.TextColor(s.Palette.Warning))
	default:
		return s.Of(base, s.TextColor(s.Palette.Danger))
	}
}

func formatRelativeTime(t time.Time, lang string) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	if d < 0 {
		d = 0
	}
	zh := lang == i18n.LangZH
	switch {
	case d < time.Minute:
		if zh {
			return "刚刚"
		}
		return "just now"
	case d < time.Hour:
		m := int(d.Minutes())
		if zh {
			return fmt.Sprintf("%d分钟前", m)
		}
		return fmt.Sprintf("%dm ago", m)
	case d < 24*time.Hour:
		h := int(d.Hours())
		if zh {
			return fmt.Sprintf("%d小时前", h)
		}
		return fmt.Sprintf("%dh ago", h)
	default:
		days := int(d.Hours() / 24)
		if zh {
			return fmt.Sprintf("%d天前", days)
		}
		return fmt.Sprintf("%dd ago", days)
	}
}

func compactTraffic(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.TrimPrefix(s, "已用 ")
	s = strings.TrimPrefix(s, "Used ")
	s = strings.ReplaceAll(s, ".00 GB", "G")
	s = strings.ReplaceAll(s, " GB", "G")
	s = strings.ReplaceAll(s, ".00 MB", "M")
	s = strings.ReplaceAll(s, " MB", "M")
	s = strings.ReplaceAll(s, ".00 TB", "T")
	s = strings.ReplaceAll(s, " TB", "T")
	return s
}

func formatCompactSize(b int64) string {
	const (
		kb = 1024.0
		mb = kb * 1024.0
		gb = mb * 1024.0
	)
	v := float64(b)
	switch {
	case v >= gb:
		if v/gb >= 100 {
			return fmt.Sprintf("%.0fG", v/gb)
		}
		return fmt.Sprintf("%.1fG", v/gb)
	case v >= mb:
		if v/mb >= 100 {
			return fmt.Sprintf("%.0fM", v/mb)
		}
		return fmt.Sprintf("%.1fM", v/mb)
	case v >= kb:
		if v/kb >= 100 {
			return fmt.Sprintf("%.0fK", v/kb)
		}
		return fmt.Sprintf("%.1fK", v/kb)
	default:
		return fmt.Sprintf("%dB", b)
	}
}

func formatSize(b int64) string {
	const (
		kb = 1024
		mb = kb * 1024
		gb = mb * 1024
	)
	switch {
	case b >= gb:
		return fmt.Sprintf("%.1f GB", float64(b)/gb)
	case b >= mb:
		return fmt.Sprintf("%.1f MB", float64(b)/mb)
	case b >= kb:
		return fmt.Sprintf("%.1f KB", float64(b)/kb)
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func (a *App) handleOpenURL(rawURL string) {
	trimmed := strings.TrimSpace(rawURL)
	switch strings.ToLower(trimmed) {
	case "fly://connect":
		if !a.connected.Peek() {
			a.toggleConnect()
		}
		return
	case "fly://disconnect":
		if a.connected.Peek() {
			a.toggleConnect()
		}
		return
	}

	subURL, name, ok := subscription.ParseInstallURL(trimmed)
	if !ok {
		return
	}
	if a.lang.Peek() == i18n.LangZH {
		a.showToast("正在导入订阅: " + name)
	} else {
		a.showToast("Importing subscription: " + name)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		p, err := a.svc.AddSubscription(ctx, name, subURL)
		mygo.RunOnMain(func() {
			if err != nil {
				a.showToast("导入订阅失败: " + err.Error())
				return
			}
			a.syncProfiles()
			if a.lang.Peek() == i18n.LangZH {
				a.showToast("已导入订阅: " + p.Name)
			} else {
				a.showToast("Imported subscription: " + p.Name)
			}
		})
	}()
}

func (a *App) openBypassAppsModal() {
	a.appSearchIn.Set("")
	a.showAppsModal.Set(true)
	if a.listApps == nil || len(a.installedApps.Peek()) > 0 {
		return
	}
	a.busyApps.Set(true)
	go func() {
		raw, err := a.listApps()
		var list []InstalledApp
		if err == nil && raw != "" {
			_ = json.Unmarshal([]byte(raw), &list)
		}
		mygo.RunOnMain(func() {
			a.busyApps.Set(false)
			if err != nil {
				a.showToast("读取应用列表失败: " + err.Error())
				return
			}
			a.installedApps.Set(list)
		})
	}()
}

func (a *App) isAppBypassed(pkg string) bool {
	for _, p := range a.bypassApps.Get() {
		if p == pkg {
			return true
		}
	}
	return false
}

func (a *App) toggleBypassApp(pkg string) {
	cur := a.bypassApps.Peek()
	out := make([]string, 0, len(cur)+1)
	found := false
	for _, p := range cur {
		if p == pkg {
			found = true
			continue
		}
		out = append(out, p)
	}
	if !found {
		out = append(out, pkg)
	}
	a.bypassApps.Set(out)
}

func (a *App) filteredInstalledApps() []InstalledApp {
	all := a.installedApps.Get()
	q := strings.ToLower(strings.TrimSpace(a.appSearchIn.Get()))
	bypassMap := make(map[string]bool)
	for _, p := range a.bypassApps.Get() {
		bypassMap[p] = true
	}
	out := make([]InstalledApp, 0, len(all))
	for _, item := range all {
		if q != "" && !strings.Contains(strings.ToLower(item.Label), q) && !strings.Contains(strings.ToLower(item.Package), q) {
			continue
		}
		out = append(out, item)
	}
	sort.SliceStable(out, func(i, j int) bool {
		bi, bj := bypassMap[out[i].Package], bypassMap[out[j].Package]
		if bi != bj {
			return bi
		}
		return strings.ToLower(out[i].Label) < strings.ToLower(out[j].Label)
	})
	return out
}

func (a *App) saveBypassApps() {
	list := a.bypassApps.Peek()
	st := a.svc.Store.Settings()
	st.BypassApps = append([]string(nil), list...)
	if err := a.svc.Store.UpdateSettings(st); err != nil {
		a.showToast("保存失败: " + err.Error())
		return
	}
	if a.setBypassApps != nil {
		if err := a.setBypassApps(strings.Join(list, ",")); err != nil {
			a.showToast("应用规则失败: " + err.Error())
			return
		}
	}
	a.showAppsModal.Set(false)
	if a.connected.Peek() {
		if a.lang.Peek() == i18n.LangZH {
			a.showToast("已保存，重新连接后生效")
		} else {
			a.showToast("Saved — reconnect to apply")
		}
	} else {
		if a.lang.Peek() == i18n.LangZH {
			a.showToast("分应用绕过规则已保存")
		} else {
			a.showToast("Split tunneling rules saved")
		}
	}
}
