package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/magalab/fly/internal/autostart"
	"github.com/magalab/fly/internal/config"
	"github.com/magalab/fly/internal/engine/adapter"
	"github.com/magalab/fly/internal/i18n"
	"github.com/magalab/fly/internal/subscription"
	"github.com/magalab/fly/internal/sync/webdav"
	"github.com/magalab/fly/internal/updater"
	"github.com/magalab/fly/resources/icons"
)

func appVersion() string {
	if v := strings.TrimSpace(mygo.App.Version()); v != "" {
		return strings.TrimPrefix(v, "v")
	}
	return updater.CurrentVersion
}

func (a *App) applyEngineStatus(st adapter.EngineStatus) {
	a.engineState.Set(string(st.State))
	running := st.State == adapter.StateRunning
	a.engineRunning.Set(running)
	if a.svc.SysProxy != nil {
		a.sysProxyOn.Set(a.svc.SysProxy.Enabled())
	}

	meta := fmt.Sprintf("状态: %s", st.State)
	if st.Version != "" {
		meta += " · " + st.Version
	}
	if st.PID > 0 {
		meta += fmt.Sprintf(" · PID %d", st.PID)
	}
	if st.LastError != "" {
		meta += " · 错误: " + st.LastError
	}
	a.engineMeta.Set(meta)

	if running {
		a.startTrafficWatcher()
	} else {
		a.stopTrafficWatcher()
		a.speedText.Set("↑ 0 B/s  ↓ 0 B/s")
		a.totalText.Set("↑ 0 B  ↓ 0 B")
		if a.tray != nil {
			a.tray.SetTitle("")
		}
	}
	a.updateTrayTooltip()
}

func (a *App) startTrafficWatcher() {
	if a.stopTraffic != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.stopTraffic = cancel
	go func() {
		var totalUp, totalDown int64
		_ = a.svc.Runtime.Engine().StreamTraffic(ctx, func(sample adapter.TrafficSample) {
			totalUp += sample.Up
			totalDown += sample.Down
			speed := fmt.Sprintf("↑ %s/s  ↓ %s/s", formatSize(sample.Up), formatSize(sample.Down))
			total := fmt.Sprintf("↑ %s  ↓ %s", formatSize(totalUp), formatSize(totalDown))
			compact := ""
			if a.showSpeedIn.Peek() {
				compact = fmt.Sprintf(" ↑%s ↓%s", formatCompactRate(sample.Up), formatCompactRate(sample.Down))
			}
			mygo.RunOnMain(func() {
				a.speedText.Set(speed)
				a.totalText.Set(total)
				if a.tray != nil {
					a.tray.SetTitle(compact)
				}
			})
		})
	}()
}

func (a *App) stopTrafficWatcher() {
	if a.stopTraffic != nil {
		a.stopTraffic()
		a.stopTraffic = nil
	}
}

func (a *App) syncProfilesFromStore() {
	list := a.svc.Store.List()
	a.profiles.Set(list)
	a.profileCount.Set(len(list))
	if active, ok := a.svc.Store.Active(); ok {
		a.activeProfID.Set(active.ID)
		a.activeProfName.Set(active.Name)
		a.ovModeIn.Set(active.UserOverride.Mode)
		allowLan := active.UserOverride.AllowLan != nil && *active.UserOverride.AllowLan
		a.ovAllowLan.Set(allowLan)
		a.ovPrependIn.Set(strings.Join(active.UserOverride.PrependRules, "; "))
		a.ovAppendIn.Set(strings.Join(active.UserOverride.AppendRules, "; "))
	} else {
		a.activeProfID.Set("")
		a.activeProfName.Set("未选择")
	}
}

func (a *App) toggleEngine() {
	if a.engineRunning.Peek() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			err := a.svc.Stop(ctx)
			mygo.RunOnMain(func() {
				a.sysProxyOn.Set(a.svc.SysProxy != nil && a.svc.SysProxy.Enabled())
				if err != nil {
					a.showToast("停止失败: " + err.Error())
				}
			})
		}()
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		err := a.svc.Start(ctx)
		mygo.RunOnMain(func() {
			if err != nil {
				a.showToast("启动失败: " + err.Error())
				return
			}
			a.refreshProxies()
		})
	}()
}

func (a *App) toggleSystemProxy() {
	next := !a.sysProxyOn.Peek()
	go func() {
		err := a.svc.SetSystemProxy(next)
		mygo.RunOnMain(func() {
			a.sysProxyOn.Set(a.svc.SysProxy != nil && a.svc.SysProxy.Enabled())
			if err != nil {
				a.showToast("系统代理切换失败: " + err.Error())
			}
		})
	}()
}

func (a *App) refreshProxies() {
	if !a.engineRunning.Peek() {
		a.showToast("请先连接代理内核后再查看节点")
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		groups, err := a.svc.Runtime.Engine().GetGroups(ctx)
		if err != nil {
			mygo.RunOnMain(func() { a.showToast("获取代理组失败: " + err.Error()) })
			return
		}
		proxies, err := a.svc.Runtime.Engine().GetProxies(ctx)
		if err != nil {
			mygo.RunOnMain(func() { a.showToast("获取节点列表失败: " + err.Error()) })
			return
		}
		proxyMap := make(map[string]adapter.Proxy, len(proxies))
		for _, p := range proxies {
			proxyMap[p.Name] = p
		}

		mygo.RunOnMain(func() {
			a.groups.Set(groups)
			grpName := a.selectedGrp.Peek()
			var current *adapter.ProxyGroup
			for i := range groups {
				if groups[i].Name == grpName {
					current = &groups[i]
					break
				}
			}
			if current == nil && len(groups) > 0 {
				current = &groups[0]
				a.selectedGrp.Set(current.Name)
			}

			var rows []ProxyRow
			if current != nil {
				for _, name := range current.All {
					p := proxyMap[name]
					typ := p.Type
					if typ == "" {
						typ = "Policy"
					}
					delay := -1
					if p.Name != "" {
						delay = p.DelayMs
					}
					rows = append(rows, ProxyRow{
						Name:    name,
						Type:    typ,
						DelayMs: delay,
						Active:  name == current.Now,
					})
				}
			} else {
				for _, p := range proxies {
					rows = append(rows, ProxyRow{
						Name:    p.Name,
						Type:    p.Type,
						DelayMs: p.DelayMs,
					})
				}
			}
			a.proxyRows.Set(rows)
		})
	}()
}

func (a *App) selectNode(nodeName string) {
	grp := a.selectedGrp.Peek()
	if grp == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		err := a.svc.Runtime.Engine().SelectProxy(ctx, grp, nodeName)
		mygo.RunOnMain(func() {
			if err != nil {
				a.showToast("切换节点失败: " + err.Error())
				return
			}
			a.selectedNode.Set(nodeName)
			a.updateTrayTooltip()
			a.refreshProxies()
		})
	}()
}

func (a *App) testAllDelays() {
	rows := a.proxyRows.Peek()
	if len(rows) == 0 {
		return
	}
	names := make([]string, 0, len(rows))
	for _, r := range rows {
		names = append(names, r.Name)
	}
	a.showToast(fmt.Sprintf("正在并发测速 %d 个节点...", len(names)))
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		delays := a.svc.TestGroupDelays(ctx, names)
		mygo.RunOnMain(func() {
			cur := a.proxyRows.Peek()
			updated := make([]ProxyRow, len(cur))
			for i, r := range cur {
				if d, ok := delays[r.Name]; ok {
					r.DelayMs = d
				}
				updated[i] = r
			}
			a.proxyRows.Set(updated)
			a.showToast(fmt.Sprintf("已完成 %d 个节点延迟测速", len(delays)))
		})
	}()
}

func (a *App) importLocalYAML() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win,
			Title:  "导入 Clash YAML 配置文件",
			Filters: []mygo.FileFilter{
				{Name: "Clash YAML", Extensions: []string{"yaml", "yml"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		p, err := a.svc.ImportLocalProfile(ctx, "", paths[0])
		mygo.RunOnMain(func() {
			if err != nil {
				a.showToast("导入失败: " + err.Error())
				return
			}
			a.syncProfilesFromStore()
			a.showToast("已导入本地配置: " + p.Name)
		})
	}()
}

func (a *App) addSubscription() {
	name := strings.TrimSpace(a.subNameIn.Peek())
	rawURL := strings.TrimSpace(a.subURLIn.Peek())
	if rawURL == "" {
		a.showToast("请输入有效的订阅地址")
		return
	}
	if name == "" {
		name = fmt.Sprintf("订阅 %d", a.profileCount.Peek()+1)
	}
	a.showToast("正在拉取并校验订阅...")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		p, err := a.svc.AddSubscription(ctx, name, rawURL)
		mygo.RunOnMain(func() {
			if err != nil {
				a.showToast("添加订阅失败: " + err.Error())
				return
			}
			a.subNameIn.Set("")
			a.subURLIn.Set("")
			a.syncProfilesFromStore()
			a.showToast("已添加订阅: " + p.Name)
		})
	}()
}

func (a *App) activateProfile(id string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := a.svc.SelectProfile(ctx, id)
		mygo.RunOnMain(func() {
			if err != nil {
				a.showToast("切换配置失败（已保留原运行配置）: " + err.Error())
				return
			}
			a.syncProfilesFromStore()
			if a.engineRunning.Peek() {
				a.refreshProxies()
			}
		})
	}()
}

func (a *App) refreshSubscription(id string) {
	a.showToast("正在更新订阅...")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		p, err := a.svc.RefreshSubscription(ctx, id)
		mygo.RunOnMain(func() {
			a.syncProfilesFromStore()
			if err != nil {
				a.showToast("更新订阅失败: " + err.Error())
				return
			}
			a.showToast("订阅已更新: " + p.Name)
			if a.engineRunning.Peek() {
				a.refreshProxies()
			}
		})
	}()
}

func (a *App) refreshAllSubscriptions() {
	a.showToast("正在批量更新全部远程订阅...")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		okCount, failed := a.svc.RefreshAllSubscriptions(ctx)
		mygo.RunOnMain(func() {
			a.syncProfilesFromStore()
			if okCount == 0 && len(failed) == 0 {
				a.showToast("当前没有可更新的远程 URL 订阅")
				return
			}
			if len(failed) > 0 {
				a.showToast(fmt.Sprintf("已更新 %d 个订阅，失败 %d 个（%s）", okCount, len(failed), strings.Join(failed, ", ")))
			} else {
				a.showToast(fmt.Sprintf("全部 %d 个远程订阅已更新完成", okCount))
			}
			if a.engineRunning.Peek() {
				a.refreshProxies()
			}
		})
	}()
}

func (a *App) confirmRename() {
	id := a.renameID.Peek()
	newName := strings.TrimSpace(a.renameIn.Peek())
	if id == "" || newName == "" {
		a.showToast("请输入有效的配置名称")
		return
	}
	if _, err := a.svc.RenameProfile(id, newName); err != nil {
		a.showToast("重命名失败: " + err.Error())
		return
	}
	a.renameID.Set("")
	a.syncProfilesFromStore()
	a.showToast("已重命名为: " + newName)
}

func (a *App) deleteProfile(id string) {
	if err := a.svc.DeleteProfile(id); err != nil {
		a.showToast("删除失败: " + err.Error())
		return
	}
	if a.renameID.Peek() == id {
		a.renameID.Set("")
	}
	a.syncProfilesFromStore()
	a.showToast("已删除配置")
}

func (a *App) saveSettings() {
	port, err := strconv.Atoi(strings.TrimSpace(a.portIn.Peek()))
	if err != nil {
		a.showToast("端口号必须是有效数字 (1024–65535)")
		return
	}
	subHrs, _ := strconv.Atoi(strings.TrimSpace(a.autoSubHrsIn.Peek()))
	syncMins, _ := strconv.Atoi(strings.TrimSpace(a.autoSyncMinIn.Peek()))
	if subHrs < 0 {
		subHrs = 0
	}
	if syncMins < 0 {
		syncMins = 0
	}
	st := a.svc.Store.Settings()
	oldPort := st.MixedPort
	oldAllowLAN := st.AllowLAN
	st.MixedPort = port
	st.AllowLAN = a.allowLANIn.Peek()
	st.TestURL = strings.TrimSpace(a.testURLIn.Peek())
	st.AutoStart = a.autoStartIn.Peek()
	st.AutoConnect = a.autoConnectIn.Peek()
	st.AutoCheckUpdates = a.autoUpdateIn.Peek()
	st.HideDockIcon = a.hideDockIn.Peek()
	st.ShowMenuBarSpeed = a.showSpeedIn.Peek()
	st.AutoUpdateSubHours = subHrs
	st.AutoSyncWebDAVMins = syncMins
	if err := a.svc.Store.UpdateSettings(st); err != nil {
		a.showToast("保存设置失败: " + err.Error())
		return
	}
	if !st.ShowMenuBarSpeed && a.tray != nil {
		a.tray.SetTitle("")
	}
	if runtime.GOOS == "darwin" {
		if st.HideDockIcon {
			mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
		} else {
			mygo.App.SetActivationPolicy(mygo.ActivationPolicyRegular)
			_ = mygo.App.Dock.SetIcon(icons.AppIconPNG)
		}
	}
	a.mixedPort.Set(port)
	if err := mygo.App.SetOpenAtLogin(st.AutoStart); err != nil {
		if exe, exeErr := os.Executable(); exeErr == nil {
			_ = autostart.SetEnabled(st.AutoStart, exe)
		}
	}
	if oldPort != port {
		a.showToast(fmt.Sprintf("正在将代理端口切换至 127.0.0.1:%d...", port))
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			err := a.svc.ApplyPortChange(ctx, oldPort, port)
			mygo.RunOnMain(func() {
				if err != nil {
					a.showToast("端口切换失败: " + err.Error())
					return
				}
				a.showToast(fmt.Sprintf("端口已切换至 127.0.0.1:%d 并立即生效", port))
			})
		}()
		return
	}
	if oldAllowLAN != st.AllowLAN && a.engineRunning.Peek() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			_ = a.svc.Stop(ctx)
			err := a.svc.Start(ctx)
			mygo.RunOnMain(func() {
				if err != nil {
					a.showToast("应用局域网共享设置失败: " + err.Error())
					return
				}
				a.refreshProxies()
				if st.AllowLAN {
					a.showToast("已开启局域网共享并重载内核")
				} else {
					a.showToast("已关闭局域网共享并重载内核")
				}
			})
		}()
		return
	}
	a.showToast("设置已保存 ✓")
}

func (a *App) saveActiveOverride() {
	id := a.activeProfID.Peek()
	if id == "" {
		a.showToast("当前没有激活的配置")
		return
	}
	allowLan := a.ovAllowLan.Peek()
	ov := config.Override{
		Mode:         strings.TrimSpace(a.ovModeIn.Peek()),
		AllowLan:     &allowLan,
		PrependRules: splitRules(a.ovPrependIn.Peek()),
		AppendRules:  splitRules(a.ovAppendIn.Peek()),
	}
	a.showToast("正在校验 Override 并热重载...")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		_, err := a.svc.UpdateProfileOverride(ctx, id, ov)
		mygo.RunOnMain(func() {
			if err != nil {
				a.showToast("Override 校验失败（已回滚）: " + err.Error())
				return
			}
			a.syncProfilesFromStore()
			a.showToast("结构化 Override 已保存并生效")
		})
	}()
}

func (a *App) saveWebDAVConfig() {
	err := a.svc.SaveWebDAVConfig(a.webdavURLIn.Peek(), a.webdavUserIn.Peek(), a.webdavPassIn.Peek())
	if err != nil {
		a.syncStatusText.Set("保存失败: " + err.Error())
		a.showToast("保存 WebDAV 配置失败: " + err.Error())
		return
	}
	a.syncStatusText.Set("凭据已存系统钥匙串")
	a.showToast("WebDAV 凭据已安全存入系统钥匙串")
}

func (a *App) testWebDAV() {
	a.syncStatusText.Set("正在测试 HTTPS 连接...")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := a.svc.TestWebDAV(ctx)
		mygo.RunOnMain(func() {
			if err != nil {
				a.syncStatusText.Set("连接失败: " + err.Error())
				return
			}
			a.syncStatusText.Set("WebDAV 连接成功")
		})
	}()
}

func (a *App) syncWebDAV(strategy webdav.Strategy) {
	a.syncStatusText.Set("正在同步...")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res, err := a.svc.SyncWebDAV(ctx, strategy)
		mygo.RunOnMain(func() {
			if errors.Is(err, webdav.ErrConflict) {
				a.syncConflict.Set(true)
				a.syncStatusText.Set(res.Message)
				a.showToast("WebDAV 存在冲突，请在设置页选择保留本地或采用远程")
				return
			}
			if err != nil {
				a.syncStatusText.Set("同步失败: " + err.Error())
				a.showToast("WebDAV 同步失败: " + err.Error())
				return
			}
			a.syncConflict.Set(false)
			a.syncStatusText.Set(res.Message)
			a.showToast(res.Message)
			a.syncProfilesFromStore()
		})
	}()
}

func (a *App) refreshHelperStatus() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		h, err := a.svc.HelperHealth(ctx)
		mygo.RunOnMain(func() {
			if err != nil {
				a.tunActive.Set(false)
				a.helperStatus.Set("特权 Helper 未运行（可选安装）")
				return
			}
			a.tunActive.Set(h.Running)
			if h.Running {
				a.helperStatus.Set(fmt.Sprintf("特权 Helper 运行中 · PID %d", h.PID))
			} else {
				a.helperStatus.Set("特权 Helper 已就绪 · TUN 未开启")
			}
		})
	}()
}

func (a *App) handleDesktopUpdateClick() {
	if a.busyUpdate.Peek() {
		return
	}
	if a.pendingUpdate != nil {
		a.installDesktopUpdate(a.pendingUpdate)
		return
	}
	a.checkDesktopUpdate(false)
}

func (a *App) checkDesktopUpdate(silent bool) {
	if a.busyUpdate.Peek() {
		return
	}
	a.busyUpdate.Set(true)
	if !silent {
		if a.lang.Peek() == i18n.LangZH {
			a.updateStatus.Set("正在检查更新…")
		} else {
			a.updateStatus.Set("Checking…")
		}
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		// Prefer MyGo's Ed25519-signed updater when running a packaged release build.
		if mygo.Updater.Enabled() {
			up, err := mygo.Updater.Check(ctx)
			mygo.RunOnMain(func() {
				a.busyUpdate.Set(false)
				if err != nil {
					if !silent {
						a.updateStatus.Set(err.Error())
					}
					return
				}
				if up == nil {
					if !silent {
						if a.lang.Peek() == i18n.LangZH {
							a.updateStatus.Set("已是最新版本")
						} else {
							a.updateStatus.Set("Up to date")
						}
					}
					return
				}
				a.pendingUpdate = up
				if a.lang.Peek() == i18n.LangZH {
					a.updateStatus.Set("发现新版本 v" + up.Version)
				} else {
					a.updateStatus.Set("Available: v" + up.Version)
				}
			})
			return
		}

		// Dev / unbundled fallback: query GitHub Releases directly.
		rel, err := updater.CheckGitHubLatest(ctx, nil, "", updater.DefaultGitHubRepo, appVersion(), "")
		mygo.RunOnMain(func() {
			a.busyUpdate.Set(false)
			if err != nil {
				if !silent {
					a.updateStatus.Set(err.Error())
				}
				return
			}
			if rel == nil {
				if !silent {
					if a.lang.Peek() == i18n.LangZH {
						a.updateStatus.Set("已是最新版本")
					} else {
						a.updateStatus.Set("Up to date")
					}
				}
				return
			}
			if a.lang.Peek() == i18n.LangZH {
				a.updateStatus.Set("GitHub 新版本 v" + rel.Version)
			} else {
				a.updateStatus.Set("GitHub release v" + rel.Version)
			}
		})
	}()
}

func (a *App) installDesktopUpdate(up *mygo.Update) {
	a.busyUpdate.Set(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		err := up.Install(ctx, func(done, total int64) {
			if total > 0 {
				pct := int(done * 100 / total)
				mygo.RunOnMain(func() {
					a.updateStatus.Set(fmt.Sprintf("%d%%", pct))
				})
			}
		})
		mygo.RunOnMain(func() {
			a.busyUpdate.Set(false)
			if err != nil {
				a.updateStatus.Set(err.Error())
				return
			}
			a.pendingUpdate = nil
			if a.lang.Peek() == i18n.LangZH {
				a.updateStatus.Set("更新完成，正在重启…")
			} else {
				a.updateStatus.Set("Updated — relaunching…")
			}
			a.stopTrafficWatcher()
			a.svc.Shutdown()
			mygo.App.Relaunch()
		})
	}()
}

func (a *App) toggleTUNMode() {
	next := !a.tunActive.Peek()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		err := a.svc.SetTUNMode(ctx, next)
		mygo.RunOnMain(func() {
			if err != nil {
				a.showToast("TUN 切换失败: " + err.Error())
				a.refreshHelperStatus()
				return
			}
			a.tunActive.Set(next)
			a.refreshHelperStatus()
		})
	}()
}

func delayBadgeStyle(ms int) s.Attr {
	base := s.Of(s.Width(64), s.FontSize(12), s.FontWeight(s.Semibold))
	switch {
	case ms < 0:
		return s.Of(base, s.TextColor(s.Palette.TextMuted))
	case ms < 150:
		return s.Of(base, s.TextColor(s.Palette.Success))
	case ms < 350:
		return s.Of(base, s.TextColor(s.Palette.Warning))
	default:
		return s.Of(base, s.TextColor(s.Palette.Danger))
	}
}

func splitRules(raw string) []string {
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		for _, part := range strings.Split(line, ";") {
			part = strings.TrimSpace(part)
			if part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

func formatDelay(ms int) string {
	if ms < 0 {
		return "—"
	}
	return fmt.Sprintf("%d ms", ms)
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

func formatSize(b int64) string {
	const (
		kb = 1024.0
		mb = kb * 1024.0
		gb = mb * 1024.0
	)
	v := float64(b)
	switch {
	case v >= gb:
		return fmt.Sprintf("%.2f GB", v/gb)
	case v >= mb:
		return fmt.Sprintf("%.1f MB", v/mb)
	case v >= kb:
		return fmt.Sprintf("%.1f KB", v/kb)
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func formatCompactRate(b int64) string {
	const (
		kb = 1024.0
		mb = kb * 1024.0
		gb = mb * 1024.0
	)
	v := float64(b)
	switch {
	case v >= gb:
		return fmt.Sprintf("%.1fG", v/gb)
	case v >= mb:
		return fmt.Sprintf("%.1fM", v/mb)
	case v >= kb:
		return fmt.Sprintf("%.0fK", v/kb)
	default:
		return fmt.Sprintf("%dB", b)
	}
}

func (a *App) handleOpenURL(rawURL string) {
	subURL, name, ok := subscription.ParseInstallURL(rawURL)
	if !ok {
		return
	}
	a.showWindow()
	a.activeTab.Set("profiles")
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
			a.syncProfilesFromStore()
			if a.lang.Peek() == i18n.LangZH {
				a.showToast("已导入订阅: " + p.Name)
			} else {
				a.showToast("Imported subscription: " + p.Name)
			}
		})
	}()
}
