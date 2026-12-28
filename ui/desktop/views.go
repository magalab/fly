package desktop

import (
	"fmt"
	"sort"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/magalab/fly/internal/config"
	"github.com/magalab/fly/internal/engine/adapter"
	"github.com/magalab/fly/internal/i18n"
	"github.com/magalab/fly/internal/sync/webdav"
)

func (a *App) dashboardView() {
	ui.ScrollView().Style(s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.PaddingTop(4), s.Gap(16))).Children(func() {
			// Draggable Page Header
			ui.Row().Style(rowHStyle).DragWindow().Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text(a.tr("dash.title")).Style(titleStyle)
					ui.Text(a.tr("dash.subtitle")).Style(mutedStyle)
				})
				ui.Spacer()
				ui.Text(func() string {
					if a.engineRunning.Get() {
						return i18n.T(a.lang.Get(), "status.connected_pill")
					}
					return i18n.T(a.lang.Get(), "status.standby_pill")
				}).Style(s.Of(
					s.PaddingX(10), s.PaddingY(4), s.Radius(20), s.FontSize(12), s.FontWeight(s.Semibold),
					s.Background(func() s.Color {
						if a.engineRunning.Get() {
							return colorSuccessTint
						}
						return s.Palette.Surface
					}),
					s.TextColor(func() s.Color {
						if a.engineRunning.Get() {
							return s.Palette.Success
						}
						return s.Palette.TextMuted
					}),
					s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				))
			})

			// Hero Connection Card
			ui.Column().Style(s.Of(heroCardStyle, a.cardSurface())).Children(func() {
				ui.Row().Style(rowHStyle).Children(func() {
					ui.Column().Style(s.Of(s.Grow(1), s.Gap(4))).Children(func() {
						ui.Text(func() string {
							if a.engineRunning.Get() {
								return i18n.T(a.lang.Get(), "status.engine_running")
							}
							return i18n.T(a.lang.Get(), "status.engine_stopped")
						}).Style(s.Of(s.FontSize(18), s.FontWeight(s.Bold)))
						ui.Text(a.engineMeta).Style(mutedStyle)
					})
					ui.Row().Style(s.Of(
						s.Width(36), s.Height(36), s.Radius(10),
						s.Align(s.Center), s.Justify(s.Center),
						s.Cursor(s.CursorPointer),
						s.Background(func() s.Color {
							if a.engineRunning.Get() {
								return s.Palette.Danger
							}
							return a.accentFG()
						}),
						s.TextColor(s.Palette.AccentText),
					)).Tooltip(func() string {
						if a.engineRunning.Get() {
							return i18n.T(a.lang.Get(), "status.disconnect")
						}
						return i18n.T(a.lang.Get(), "status.connect")
					}).OnClick(a.toggleEngine).Children(func() {
						ui.Icon(svgPower).Style(s.Of(s.Width(17), s.Height(17)))
					})
				})

				// Routing Mode Segmented Bar (Rule / Global / Direct)
				ui.Row().Style(rowHStyle).Children(func() {
					ui.Text(a.tr("mode.label")).Style(mutedStyle)
					a.modeSwitcher()
				})

				// 3-Column Metrics Strip (soft tonal fills, zero clutter borders)
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(12))).Children(func() {
					ui.Column().Style(s.Of(metricBoxStyle, s.Background(a.tonalFill))).Children(func() {
						ui.Text(a.tr("dash.metric_speed")).Style(captionTiny)
						ui.Text(a.speedText).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold)))
					})
					ui.Column().Style(s.Of(metricBoxStyle, s.Background(a.tonalFill))).Children(func() {
						ui.Text(a.tr("dash.metric_total")).Style(captionTiny)
						ui.Text(a.totalText).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold)))
					})
					ui.Column().Style(s.Of(metricBoxStyle, s.Background(a.tonalFill))).Children(func() {
						ui.Text(a.tr("dash.metric_profile")).Style(captionTiny)
						ui.Text(a.activeProfName).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold)))
					})
				})
			})

			// 2-Column Mode Toggle Grid
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(14))).Children(func() {
				// System Proxy Card
				ui.Column().Style(s.Of(halfCardStyle, a.cardSurface())).Children(func() {
					ui.Row().Style(rowHStyle).Children(func() {
						ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
							ui.Text(a.tr("dash.sysproxy_title")).Style(secTitle)
							ui.Text(func() string {
								return fmt.Sprintf("127.0.0.1:%d", a.mixedPort.Get())
							}).Style(captionTiny)
						})
						a.iconBtn(svgTerminal, "action.copy_shell", false, a.copyShellProxyCmd)
						ui.Button(func() string {
							if a.sysProxyOn.Get() {
								return i18n.T(a.lang.Get(), "status.disable")
							}
							return i18n.T(a.lang.Get(), "status.enable")
						}).Disabled(func() bool { return !a.engineRunning.Get() && !a.sysProxyOn.Get() }).OnClick(a.toggleSystemProxy)
					})
					ui.Text(func() string {
						if a.sysProxyOn.Get() {
							return i18n.T(a.lang.Get(), "dash.sysproxy_on_desc")
						}
						return i18n.T(a.lang.Get(), "dash.sysproxy_off_desc")
					}).Style(mutedStyle)
				})

				// TUN Mode Card
				ui.Column().Style(s.Of(halfCardStyle, a.cardSurface())).Children(func() {
					ui.Row().Style(rowHStyle).Children(func() {
						ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
							ui.Text(a.tr("dash.tun_title")).Style(secTitle)
							ui.Text(a.tr("dash.tun_sub")).Style(captionTiny)
						})
						ui.Button(func() string {
							if a.tunActive.Get() {
								return i18n.T(a.lang.Get(), "status.disable")
							}
							return i18n.T(a.lang.Get(), "status.enable")
						}).OnClick(a.toggleTUNMode)
					})
					ui.Row().Style(rowHStyle).Children(func() {
						ui.Text(a.helperStatus).Style(s.Of(s.Grow(1), s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
						a.iconBtn(svgRefresh, "dash.detect", false, a.refreshHelperStatus)
					})
				})
			})

			// Quick Navigation Row
			ui.Row().Style(rowHStyle).Children(func() {
				ui.Button(a.tr("dash.goto_proxies")).OnClick(func() {
					a.activeTab.Set(tabProxies)
					if a.engineRunning.Peek() {
						a.refreshProxies()
					}
				})
				ui.Button(a.tr("dash.goto_profiles")).OnClick(func() { a.activeTab.Set(tabProfiles) })
			})
		})
	})
}

func (a *App) proxiesView() {
	filtered := func() []ProxyRow {
		q := strings.ToLower(strings.TrimSpace(a.searchQuery.Get()))
		hideBad := a.hideFailed.Get()
		sortDelay := a.sortByDelay.Get()
		all := a.proxyRows.Get()

		out := make([]ProxyRow, 0, len(all))
		for _, item := range all {
			if hideBad && item.DelayMs <= 0 && item.Type != "Policy" && item.Name != "DIRECT" && item.Name != "REJECT" {
				continue
			}
			if q != "" && !strings.Contains(strings.ToLower(item.Name), q) && !strings.Contains(strings.ToLower(item.Type), q) {
				continue
			}
			out = append(out, item)
		}
		if sortDelay {
			sort.SliceStable(out, func(i, j int) bool {
				di, dj := out[i].DelayMs, out[j].DelayMs
				if di <= 0 {
					di = 999999
				}
				if dj <= 0 {
					dj = 999999
				}
				return di < dj
			})
		}
		return out
	}

	ui.Column().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.Gap(12))).Children(func() {
		ui.Row().Style(rowHStyle).DragWindow().Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text(a.tr("proxies.title")).Style(titleStyle)
				ui.Text(a.tr("proxies.subtitle")).Style(mutedStyle)
			})
			ui.Spacer()
			a.modeSwitcher()
			a.iconBtn(svgUnplug, "action.close_conns", false, a.closeAllConnections)
			a.iconBtn(svgRefresh, "proxies.refresh", false, a.refreshProxies)
			a.primaryIconBtn(svgZap, "proxies.test_all", a.testAllDelays)
		})

		// Group Pill Bar
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))).Children(func() {
			ui.For(a.groups, func(g adapter.ProxyGroup) string { return g.Name }, func(g adapter.ProxyGroup) {
				label := fmt.Sprintf("%s · %s", g.Name, g.Now)
				ui.Text(label).Style(s.Of(
					s.PaddingX(12), s.PaddingY(6), s.Radius(8), s.FontSize(12), s.FontWeight(s.Semibold),
					s.BorderWidth(1), s.Cursor(s.CursorPointer),
					s.BorderColor(func() s.Color {
						if a.selectedGrp.Get() == g.Name {
							return a.accentBorder()
						}
						return s.Palette.Border
					}),
					s.Background(func() s.Color {
						if a.selectedGrp.Get() == g.Name {
							return a.accentTint()
						}
						return s.Palette.Surface
					}),
					s.TextColor(func() s.Color {
						if a.selectedGrp.Get() == g.Name {
							return a.accentFG()
						}
						return s.Palette.Text
					}),
				)).OnClick(func() {
					a.selectedGrp.Set(g.Name)
					a.refreshProxies()
				})
			})
		})

		ui.Row().Style(rowHStyle).Children(func() {
			a.searchInput = ui.TextInput(a.searchQuery).Placeholder("Search / 搜索节点…")
			a.searchInput.Style(s.Grow(1))
			a.toggleIconBtn(svgSort, "action.sort_delay", a.sortByDelay)
			a.toggleIconBtn(svgFilter, "action.hide_failed", a.hideFailed)
			ui.Text(func() string {
				return fmt.Sprintf("%d", len(filtered()))
			}).Style(pillMuted)
		})

		ui.Column().Style(s.Of(
			s.Grow(1), s.Height(0), s.Width(s.Fill),
			s.Padding(6), s.Radius(13),
			a.cardSurface(),
		)).Children(func() {
			ui.List(filtered, func(item ProxyRow) string { return item.Name }, func(item ProxyRow, _ ui.ListRow) {
				ui.Row().Style(nodeRowStyle).OnClick(func() {
					a.selectNode(item.Name)
				}).Children(func() {
					if item.Active {
						ui.Text("●").Style(s.Of(s.FontSize(10), s.TextColor(a.accentFG)))
					} else {
						ui.Text("○").Style(s.Of(s.FontSize(10), s.TextColor(s.Palette.TextMuted)))
					}
					ui.Text(item.Name).Style(s.Of(s.Grow(1), s.FontSize(13), s.FontWeight(s.Semibold)))
					ui.Text(item.Type).Style(pillMuted)
					ui.Text(formatDelay(item.DelayMs)).Style(delayBadgeStyle(item.DelayMs))
					if item.Active {
						ui.Text(a.tr("proxies.current")).Style(s.Of(
							s.PaddingX(8), s.PaddingY(3), s.Radius(6),
							s.FontSize(11), s.FontWeight(s.Semibold),
							s.Background(a.accentTint), s.TextColor(a.accentFG),
						))
					}
				})
			}).Select(a.selectedNode).Style(s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill)))
		})
	})
}

func (a *App) profilesView() {
	ui.ScrollView().Style(s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.PaddingTop(4), s.Gap(14))).Children(func() {
			// Header
			ui.Row().Style(rowHStyle).DragWindow().Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Row().Style(rowHStyle).Children(func() {
						ui.Text(a.tr("profiles.title")).Style(titleStyle)
						ui.Text(func() string { return fmt.Sprintf("%d", a.profileCount.Get()) }).Style(pillMuted)
					})
					ui.Text(a.tr("profiles.subtitle")).Style(mutedStyle)
				})
				ui.Spacer()
				a.iconBtn(svgRefresh, "profiles.update_all", false, a.refreshAllSubscriptions)
				a.iconBtn(svgUpload, "profiles.import_yaml", false, a.importLocalYAML)
			})

			// Compact Add Subscription Card
			ui.Column().Style(s.Of(cardStyle, a.cardSurface())).Children(func() {
				ui.Row().Style(rowHStyle).Children(func() {
					ui.TextInput(a.subNameIn).Placeholder("名称 / Name").Style(s.Width(170))
					ui.TextInput(a.subURLIn).Placeholder("https://...").Style(s.Grow(1))
					a.primaryIconBtn(svgPlus, "profiles.add", a.addSubscription)
				})
			})

			// Inline Rename Bar
			ui.Show(func() bool { return a.renameID.Get() != "" }, func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill),
					s.PaddingX(14), s.PaddingY(10), s.Radius(10), s.Gap(8), s.Align(s.Center),
					s.Background(a.accentTint), s.BorderWidth(1), s.BorderColor(a.accentBorder),
				)).Children(func() {
					ui.Text(a.tr("profiles.rename")).Style(secTitle)
					ui.TextInput(a.renameIn).Placeholder("New name").Style(s.Grow(1))
					a.iconBtn(svgCheck, "profiles.confirm", false, a.confirmRename)
					a.iconBtn(svgX, "profiles.cancel", false, func() { a.renameID.Set("") })
				})
			})

			// Natural-height Multi-Subscription Card Stack (no giant empty whitespace!)
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
				ui.For(a.profiles, func(p config.Profile) string { return p.ID }, func(p config.Profile) {
					isActive := func() bool { return a.activeProfID.Get() == p.ID }
					ui.Row().Style(s.Of(
						profileCardBase,
						s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.04)}),
						s.Background(func() s.Color {
							if isActive() {
								return a.accentTint()
							}
							return a.cardBg()
						}),
						s.BorderColor(func() s.Color {
							if isActive() {
								return a.accentBorder()
							}
							return a.hairline()
						}),
					)).Children(func() {
						ui.Column().Style(s.Of(s.Grow(1), s.Gap(4))).Children(func() {
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
								ui.Text(p.Name).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold)))
								if p.Type == config.ProfileRemote {
									ui.Text(a.tr("profiles.remote")).Style(pillMuted)
								} else {
									ui.Text(a.tr("profiles.local")).Style(pillMuted)
								}
								ui.Show(isActive, func() {
									ui.Text(a.tr("profiles.active")).Style(s.Of(
										s.PaddingX(8), s.PaddingY(3), s.Radius(6),
										s.FontSize(11), s.FontWeight(s.Semibold),
										s.Background(a.accentTint), s.TextColor(a.accentFG),
									))
								})
							})

							meta := fmt.Sprintf("更新于 %s", p.LastUpdated.Format("2006-01-02 15:04"))
							if traffic := p.Metadata["traffic_summary"]; traffic != "" {
								meta += "  ·  " + traffic
							}
							if exp := p.Metadata["expire_at"]; exp != "" {
								meta += "  ·  到期 " + exp
							}
							ui.Text(meta).Style(mutedStyle)
						})

						ui.Show(func() bool { return !isActive() }, func() {
							a.iconBtn(svgCheck, "profiles.use", false, func() { a.activateProfile(p.ID) })
						})
						if p.Type == config.ProfileRemote {
							a.iconBtn(svgRefresh, "profiles.update", false, func() { a.refreshSubscription(p.ID) })
						}
						a.iconBtn(svgEdit, "profiles.rename", false, func() {
							a.renameID.Set(p.ID)
							a.renameIn.Set(p.Name)
						})
						a.iconBtn(svgTrash, "profiles.delete", true, func() { a.deleteProfile(p.ID) })
					})
				})
			})

			// Collapsible Override Panel (clean by default, expands on click)
			ui.Column().Style(s.Of(cardStyle, a.cardSurface())).Children(func() {
				ui.Row().Style(s.Of(rowHStyle, s.Cursor(s.CursorPointer))).OnClick(func() {
					a.overrideOpen.Set(!a.overrideOpen.Peek())
				}).Children(func() {
					ui.Show(
						a.overrideOpen,
						func() { ui.Icon(svgChevronD).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))) },
						func() { ui.Icon(svgChevronR).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))) },
					)
					ui.Text("高级覆写 (Override)").Style(secTitle)
					ui.Text("不修改原始订阅 YAML，支持自定义模式与规则追加").Style(mutedStyle)
					ui.Spacer()
					ui.Text(func() string {
						if a.overrideOpen.Get() {
							return "收起"
						}
						return "展开"
					}).Style(captionTiny)
				})

				ui.Show(a.overrideOpen, func() {
					ui.Divider()
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
						ui.Row().Style(rowHStyle).Children(func() {
							ui.Text("代理模式").Style(s.Width(68))
							ui.TextInput(a.ovModeIn).Placeholder("rule / global / direct").Style(s.Width(200))
							ui.Checkbox(a.ovAllowLan, "允许局域网 (allow-lan)")
							ui.Spacer()
							a.primaryIconBtn(svgCheck, "profiles.save_override", a.saveActiveOverride)
						})
						ui.Row().Style(rowHStyle).Children(func() {
							ui.Text("前置规则").Style(s.Width(68))
							ui.TextInput(a.ovPrependIn).Placeholder("DOMAIN-SUFFIX,openai.com,PROXY").Style(s.Grow(1))
						})
						ui.Row().Style(rowHStyle).Children(func() {
							ui.Text("后置规则").Style(s.Width(68))
							ui.TextInput(a.ovAppendIn).Placeholder("GEOIP,CN,DIRECT").Style(s.Grow(1))
						})
					})
				})
			})
		})
	})
}

func (a *App) logsView() {
	ui.Column().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.Gap(12))).Children(func() {
		ui.Row().Style(rowHStyle).DragWindow().Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text(a.tr("logs.title")).Style(titleStyle)
				ui.Text(a.tr("logs.subtitle")).Style(mutedStyle)
			})
			ui.Spacer()
			a.iconBtn(svgUnplug, "action.close_conns", false, a.closeAllConnections)
			a.iconBtn(svgCopy, "logs.copy", false, func() {
				mygo.Clipboard.WriteText(a.logText.Peek())
				a.showToast("已复制运行日志到剪贴板")
			})
		})

		ui.ScrollView().Style(s.Of(
			s.Grow(1), s.Height(0), s.Width(s.Fill),
			s.Padding(16), s.Radius(13),
			a.cardSurface(),
		)).Children(func() {
			ui.Text(a.logText).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted)))
		})
	})
}

func (a *App) settingsView() {
	ui.ScrollView().Style(s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.PaddingTop(4), s.Gap(14))).Children(func() {
			ui.Column().Style(s.Gap(2)).DragWindow().Children(func() {
				ui.Text(a.tr("settings.title")).Style(titleStyle)
				ui.Text(a.tr("settings.subtitle")).Style(mutedStyle)
			})

			// Appearance & Language Card (True macOS Segmented Controls + Circular Accent Swatches)
			ui.Column().Style(s.Of(cardStyle, a.cardSurface())).Children(func() {
				ui.Text(a.tr("settings.appearance")).Style(secTitle)
				ui.Row().Style(rowHStyle).Children(func() {
					ui.Text(a.tr("settings.theme")).Style(s.Width(84))
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Padding(3), s.Radius(9), s.Gap(2), s.Background(a.segmentTrack))).Children(func() {
						a.segIconItem(svgMonitor, "settings.theme_system", func() bool { return a.themeMode.Get() == "system" }, func() { a.setThemeMode("system") })
						a.segIconItem(svgSun, "settings.theme_light", func() bool { return a.themeMode.Get() == "light" }, func() { a.setThemeMode("light") })
						a.segIconItem(svgMoon, "settings.theme_dark", func() bool { return a.themeMode.Get() == "dark" }, func() { a.setThemeMode("dark") })
					})
					ui.Spacer()
					ui.Text(a.tr("settings.language")).Style(s.Width(72))
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(6),
						s.PaddingX(10), s.PaddingY(5), s.Radius(8),
						s.Background(a.segmentTrack), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(s.Palette.SurfaceHover)),
					)).Tooltip(func() string {
						if a.lang.Get() == i18n.LangZH {
							return "Switch to English"
						}
						return "切换为中文"
					}).OnClick(func() {
						if a.lang.Peek() == i18n.LangZH {
							a.setLanguage(i18n.LangEN)
						} else {
							a.setLanguage(i18n.LangZH)
						}
					}).Children(func() {
						ui.Icon(svgLanguage).Style(s.Of(s.Width(15), s.Height(15)))
						ui.Text(func() string {
							if a.lang.Get() == i18n.LangZH {
								return "EN"
							}
							return "中"
						}).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold)))
					})
				})
				ui.Row().Style(rowHStyle).Children(func() {
					ui.Text(a.tr("settings.accent")).Style(s.Width(84))
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10))).Children(func() {
						for _, preset := range accentPresets {
							p := preset
							selected := func() bool { return a.accent.Get() == p.ID }
							ui.Row().Style(s.Of(
								s.Width(24), s.Height(24), s.Radius(12),
								s.Align(s.Center), s.Justify(s.Center),
								s.BorderWidth(2), s.Cursor(s.CursorPointer),
								s.BorderColor(func() s.Color {
									if selected() {
										return p.Swatch
									}
									return colorClear
								}),
							)).Tooltip(a.tr(p.LabelKey)).OnClick(func() { a.setAccent(p.ID) }).Children(func() {
								ui.Box().Style(s.Of(s.Width(16), s.Height(16), s.Radius(8), s.Background(p.Swatch)))
							})
						}
					})
				})
			})

			ui.Column().Style(s.Of(cardStyle, a.cardSurface())).Children(func() {
				ui.Text(a.tr("settings.proxy_sched")).Style(secTitle)
				ui.Row().Style(rowHStyle).Children(func() {
					ui.Text(a.tr("settings.mixed_port")).Style(s.Width(100))
					ui.TextInput(a.portIn).Placeholder("7890").Style(s.Width(100))
					ui.Text(a.tr("settings.test_url")).Style(s.Width(68))
					ui.TextInput(a.testURLIn).Placeholder("https://www.gstatic.com/generate_204").Style(s.Grow(1))
				})
				ui.Row().Style(rowHStyle).Children(func() {
					ui.Checkbox(a.autoStartIn, i18n.T(a.lang.Peek(), "settings.autostart"))
					ui.Checkbox(a.autoConnectIn, i18n.T(a.lang.Peek(), "settings.autoconnect"))
					ui.Checkbox(a.autoUpdateIn, i18n.T(a.lang.Peek(), "settings.auto_update"))
				})
				ui.Row().Style(rowHStyle).Children(func() {
					ui.Checkbox(a.hideDockIn, i18n.T(a.lang.Peek(), "settings.hide_dock"))
					ui.Checkbox(a.showSpeedIn, i18n.T(a.lang.Peek(), "settings.menubar_speed"))
				})
				ui.Row().Style(rowHStyle).Children(func() {
					ui.Text(a.tr("settings.sub_hours")).Style(s.Width(100))
					ui.TextInput(a.autoSubHrsIn).Placeholder("0").Style(s.Width(80))
					ui.Text(a.tr("settings.sync_mins")).Style(s.Width(100))
					ui.TextInput(a.autoSyncMinIn).Placeholder("0").Style(s.Width(80))
					ui.Spacer()
					a.primaryIconBtn(svgCheck, "settings.save", a.saveSettings)
				})
			})

			ui.Column().Style(s.Of(cardStyle, a.cardSurface())).Children(func() {
				ui.Text(a.tr("settings.webdav_title")).Style(secTitle)
				ui.Row().Style(rowHStyle).Children(func() {
					ui.Text(a.tr("settings.webdav_url")).Style(s.Width(84))
					ui.TextInput(a.webdavURLIn).Placeholder("https://dav.example.com/dav").Style(s.Grow(1))
				})
				ui.Row().Style(rowHStyle).Children(func() {
					ui.Text(a.tr("settings.webdav_creds")).Style(s.Width(84))
					ui.TextInput(a.webdavUserIn).Placeholder("Username").Style(s.Width(170))
					ui.TextInput(a.webdavPassIn).Placeholder("Password (OS Keyring)").Style(s.Grow(1))
				})
				ui.Row().Style(rowHStyle).Children(func() {
					a.iconBtn(svgCheck, "settings.save_creds", false, a.saveWebDAVConfig)
					a.iconBtn(svgRefresh, "settings.test_conn", false, a.testWebDAV)
					a.primaryIconBtn(svgCloud, "settings.sync_now", func() { a.syncWebDAV(webdav.StrategyAuto) })
					ui.Text(a.syncStatusText).Style(s.Of(s.Grow(1), s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
				})
				ui.Show(a.syncConflict, func() {
					ui.Row().Style(rowHStyle).Children(func() {
						a.actionBtn(svgUpload, "settings.keep_local", true, func() { a.syncWebDAV(webdav.StrategyKeepLocal) })
						a.actionBtn(svgCloud, "settings.keep_remote", false, func() { a.syncWebDAV(webdav.StrategyKeepRemote) })
					})
				})
			})

			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill),
				s.PaddingX(18), s.PaddingY(12), s.Radius(13), s.Align(s.Center), s.Gap(10),
				a.cardSurface(),
			)).Children(func() {
				if a.logo != nil {
					ui.Image(a.logo).Style(s.Of(s.Width(20), s.Height(20), s.Radius(5)))
				}
				ui.Text("Fly v0.1.0").Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold)))
				ui.Text("·  Mihomo").Style(mutedStyle)
				ui.Spacer()
				ui.Show(func() bool { return a.updateStatus.Get() != "" }, func() {
					ui.Text(a.updateStatus).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
				})
				ui.Button(func() string {
					if a.busyUpdate.Get() {
						if a.lang.Get() == i18n.LangZH {
							return "处理中…"
						}
						return "Working…"
					}
					if a.pendingUpdate != nil {
						if a.lang.Get() == i18n.LangZH {
							return "立即更新 v" + a.pendingUpdate.Version
						}
						return "Install v" + a.pendingUpdate.Version
					}
					if a.lang.Get() == i18n.LangZH {
						return "检查更新"
					}
					return "Check Updates"
				}).OnClick(a.handleDesktopUpdateClick)
				ui.Text("GPL-3.0").Style(captionTiny)
			})
		})
	})
}

// --- i18n & Theme Helpers ---
