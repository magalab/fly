package desktop

import (
	"fmt"
	"runtime"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/magalab/fly/internal/config"
	"github.com/magalab/fly/internal/engine/adapter"
	"github.com/magalab/fly/internal/i18n"
)

var (
	flyoutShellStyle = s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Padding(16), s.Gap(12),
		s.Radius(14),
	)
	flyoutCardStyle = s.Of(
		s.Width(s.Fill), s.Padding(10), s.Radius(11), s.Gap(6),
	)
	flyoutPillBtn = s.Of(
		s.Grow(1), s.PaddingX(10), s.PaddingY(9), s.Radius(10),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(6),
		s.Cursor(s.CursorPointer),
	)
	flyoutNodeRow = s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill),
		s.PaddingX(10), s.PaddingY(7), s.Radius(7),
		s.Align(s.Center), s.Gap(8),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
)

func (a *App) initFlyout() {
	opts := mygo.WindowOptions{
		Title:             "Fly Quick Panel",
		Width:             360,
		Height:            430,
		Hidden:            true,
		Frameless:         true,
		DisableResize:     true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		AlwaysOnTop:       true,
		SkipTaskbar:       true,
		Content:           ui.View(a.flyoutView),
	}
	if runtime.GOOS == "darwin" {
		opts.Transparent = true
		opts.Vibrancy = mygo.VibrancySidebar
	}

	a.flyout = mygo.NewWindow(opts)
	a.flyout.OnBlur(func() {
		a.flyout.Hide()
	})
	a.flyout.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting {
			e.PreventDefault()
			a.flyout.Hide()
		}
	})
}

func (a *App) toggleFlyout() {
	if a.flyout == nil {
		a.toggleWindow()
		return
	}
	if a.flyout.IsVisible() {
		a.flyout.Hide()
	} else {
		a.showFlyout()
	}
}

// showFlyout positions the quick panel directly below the macOS menu bar icon,
// or above the Windows bottom taskbar icon (with safe fallback for overflow/Linux).
func (a *App) showFlyout() {
	if a.flyout == nil {
		return
	}
	if a.engineRunning.Peek() {
		a.refreshProxies()
		if a.flyoutTab.Peek() == "conns" {
			a.refreshConnections()
		}
	}

	if a.tray == nil {
		a.flyout.Center()
		a.flyout.Show()
		return
	}

	anchor := a.tray.Bounds()
	if anchor.Width == 0 || anchor.Height == 0 {
		// Linux panels or Windows hidden overflow tray drawer report zero bounds.
		a.flyout.Center()
	} else {
		area := mygo.Screen.DisplayNearestPoint(mygo.Point{
			X: anchor.X + anchor.Width/2,
			Y: anchor.Y + anchor.Height/2,
		}).WorkArea
		b := a.flyout.Bounds()
		x := anchor.X + (anchor.Width-b.Width)/2
		y := anchor.Y + anchor.Height + 6
		// If below-icon overflows the bottom work area (e.g. Windows bottom taskbar), place above icon.
		if y+b.Height > area.Y+area.Height {
			y = anchor.Y - b.Height - 6
		}
		// Keep fully within the active display's work area with a clean 8px margin.
		minX := area.X + 8
		maxX := area.X + max(8, area.Width-b.Width-8)
		minY := area.Y + 8
		maxY := area.Y + max(8, area.Height-b.Height-8)
		x = max(minX, min(x, maxX))
		y = max(minY, min(y, maxY))
		a.flyout.SetPosition(x, y)
	}
	a.flyout.Show()
}

func (a *App) flyoutView() {
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.flyout != nil {
			a.flyout.Hide()
		}
	})

	rootStyle := flyoutShellStyle
	if runtime.GOOS != "darwin" {
		rootStyle = s.Of(flyoutShellStyle, s.Background(s.Palette.Background))
	}

	ui.Column().Style(rootStyle).Children(func() {
		// Top Header: Brand + Quick Action Icons (zero mouse travel from macOS menu bar) + Power
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
			if a.logo != nil {
				ui.Image(a.logo).Style(s.Of(s.Width(26), s.Height(26), s.Radius(6)))
			}
			ui.Column().Style(s.Of(s.Grow(1), s.Gap(1), s.PaddingLeft(4))).Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
					ui.Text("Fly").Style(s.Of(s.FontSize(15), s.FontWeight(s.Bold)))
					ui.Text("●").Style(s.Of(s.FontSize(9), s.TextColor(func() s.Color {
						if a.engineRunning.Get() {
							return s.Palette.Success
						}
						return s.Palette.TextMuted
					})))
				})
				ui.Text(a.activeProfName).Style(captionTiny)
			})
			a.iconBtn(svgTerminal, "action.copy_shell", false, a.copyShellProxyCmd)
			a.iconBtn(svgUnplug, "action.close_conns", false, a.closeAllConnections)
			a.iconBtn(svgExternal, "flyout.open_main", false, func() {
				if a.flyout != nil {
					a.flyout.Hide()
				}
				a.showWindow()
			})
			ui.Row().Style(s.Of(
				s.Width(30), s.Height(30), s.Radius(8),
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
				ui.Icon(svgPower).Style(s.Of(s.Width(14), s.Height(14)))
			})
		})

		// Compact Live Speed Strip (soft tonal fill, zero border clutter)
		ui.Row().Style(s.Of(flyoutCardStyle, s.Background(a.tonalFill), s.Direction(s.Horizontal), s.Align(s.Center), s.PaddingX(12), s.PaddingY(8))).Children(func() {
			ui.Text(a.tr("dash.metric_speed")).Style(captionTiny)
			ui.Spacer()
			ui.Text(a.speedText).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold)))
		})

		// Routing Mode 3-Way Segmented Control (macOS track + crisp elevated thumb)
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(3), s.Radius(9), s.Gap(2),
			s.Background(a.segmentTrack),
		)).Children(func() {
			for _, item := range []struct {
				mode string
				key  string
			}{
				{"rule", "mode.rule"},
				{"global", "mode.global"},
				{"direct", "mode.direct"},
			} {
				m := item.mode
				k := item.key
				selected := func() bool { return a.proxyMode.Get() == m }
				ui.Row().Style(s.Of(
					s.Grow(1), s.PaddingY(5), s.Radius(6),
					s.Align(s.Center), s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Background(func() s.Color {
						if selected() {
							return a.segmentThumb()
						}
						return colorClear
					}),
				)).OnClick(func() { a.setProxyMode(m) }).Children(func() {
					ui.Text(a.tr(k)).Style(s.Of(
						s.FontSize(12), s.FontWeight(s.Semibold),
						s.TextColor(func() s.Color {
							if selected() {
								return s.Palette.Text
							}
							return s.Palette.TextMuted
						}),
					))
				})
			}
		})

		// Quick Mode Toggles (System Proxy & TUN — clean tonal pills)
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8))).Children(func() {
			// System Proxy Quick Pill
			ui.Row().Style(s.Of(
				flyoutPillBtn,
				s.Background(func() s.Color {
					if a.sysProxyOn.Get() {
						return a.accentTint()
					}
					return a.tonalFill()
				}),
			)).OnClick(a.toggleSystemProxy).Children(func() {
				ui.Text("●").Style(s.Of(s.FontSize(8), s.TextColor(func() s.Color {
					if a.sysProxyOn.Get() {
						return a.accentFG()
					}
					return s.Palette.TextMuted
				})))
				ui.Text(a.tr("flyout.sysproxy")).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(func() s.Color {
					if a.sysProxyOn.Get() {
						return a.accentFG()
					}
					return s.Palette.Text
				})))
			})

			// TUN Quick Pill
			ui.Row().Style(s.Of(
				flyoutPillBtn,
				s.Background(func() s.Color {
					if a.tunActive.Get() {
						return colorSuccessTint
					}
					return a.tonalFill()
				}),
			)).OnClick(a.toggleTUNMode).Children(func() {
				ui.Text("●").Style(s.Of(s.FontSize(8), s.TextColor(func() s.Color {
					if a.tunActive.Get() {
						return s.Palette.Success
					}
					return s.Palette.TextMuted
				})))
				ui.Text(a.tr("flyout.tun")).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(func() s.Color {
					if a.tunActive.Get() {
						return s.Palette.Success
					}
					return s.Palette.Text
				})))
			})
		})

		// ClashBar-style 3-Tab Switchable Content Card (Nodes | Profiles | Connections)
		ui.Column().Style(s.Of(flyoutCardStyle, s.Background(a.tonalFill), s.Grow(1), s.Height(0), s.Padding(8))).Children(func() {
			// Compact Tab Header + Contextual Action Icon
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.PaddingX(2))).Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Padding(2), s.Radius(8), s.Gap(2), s.Background(a.segmentTrack))).Children(func() {
					a.flyoutTabItem("nodes", a.tr("flyout.tab_nodes"))
					a.flyoutTabItem("profiles", a.tr("flyout.tab_profiles"))
					a.flyoutTabItem("conns", func() string {
						n := len(a.conns.Get())
						base := i18n.T(a.lang.Get(), "flyout.tab_conns")
						if n > 0 {
							return fmt.Sprintf("%s %d", base, n)
						}
						return base
					})
				})
				ui.Spacer()
				ui.Show(func() bool { return a.flyoutTab.Get() == "nodes" }, func() {
					a.iconBtn(svgZap, "proxies.test_short", false, a.testAllDelays)
				})
				ui.Show(func() bool { return a.flyoutTab.Get() == "profiles" }, func() {
					a.iconBtn(svgRefresh, "profiles.update_all", false, a.refreshAllSubscriptions)
				})
				ui.Show(func() bool { return a.flyoutTab.Get() == "conns" }, func() {
					a.iconBtn(svgRefresh, "proxies.refresh", false, a.refreshConnections)
				})
			})

			// Tab 1: Quick Nodes
			ui.Show(func() bool { return a.flyoutTab.Get() == "nodes" }, func() {
				ui.Show(
					a.engineRunning,
					func() {
						ui.List(a.proxyRows, func(item ProxyRow) string { return item.Name }, func(item ProxyRow, _ ui.ListRow) {
							ui.Row().Style(flyoutNodeRow).OnClick(func() {
								a.selectNode(item.Name)
							}).Children(func() {
								if item.Active {
									ui.Text("●").Style(s.Of(s.FontSize(9), s.TextColor(a.accentFG)))
								} else {
									ui.Text("○").Style(s.Of(s.FontSize(9), s.TextColor(s.Palette.TextMuted)))
								}
								ui.Text(item.Name).Style(s.Of(s.Grow(1), s.FontSize(12)))
								ui.Text(formatDelay(item.DelayMs)).Style(delayBadgeStyle(item.DelayMs))
							})
						}).Style(s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill)))
					},
					func() {
						ui.Column().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
							ui.Text(a.tr("proxies.connect_tip")).Style(mutedStyle)
						})
					},
				)
			})

			// Tab 2: Quick Profiles Switcher
			ui.Show(func() bool { return a.flyoutTab.Get() == "profiles" }, func() {
				ui.List(a.profiles, func(p config.Profile) string { return p.ID }, func(p config.Profile, _ ui.ListRow) {
					isActive := func() bool { return a.activeProfID.Get() == p.ID }
					ui.Row().Style(flyoutNodeRow).OnClick(func() {
						if !isActive() {
							a.activateProfile(p.ID)
						}
					}).Children(func() {
						ui.Text("●").Style(s.Of(s.FontSize(9), s.TextColor(func() s.Color {
							if isActive() {
								return a.accentFG()
							}
							return s.Palette.TextMuted
						})))
						ui.Column().Style(s.Of(s.Grow(1), s.Gap(1))).Children(func() {
							ui.Text(p.Name).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold)))
							if traffic := compactTraffic(p.Metadata["traffic_summary"]); traffic != "" {
								ui.Text(traffic).Style(captionTiny)
							}
						})
						if p.Type == config.ProfileRemote {
							a.iconBtn(svgRefresh, "profiles.update", false, func() { a.refreshSubscription(p.ID) })
						}
					})
				}).Style(s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill)))
			})

			// Tab 3: Live Active Connections
			ui.Show(func() bool { return a.flyoutTab.Get() == "conns" }, func() {
				ui.Show(
					func() bool { return len(a.conns.Get()) > 0 },
					func() {
						ui.List(a.conns, func(c adapter.Connection) string { return c.ID }, func(c adapter.Connection, _ ui.ListRow) {
							ui.Row().Style(flyoutNodeRow).Children(func() {
								ui.Column().Style(s.Of(s.Grow(1), s.Gap(1))).Children(func() {
									ui.Text(c.Host).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold)))
									ui.Text(fmt.Sprintf("%s · %s · ↓%s", c.Rule, c.Chain, formatSize(c.Download))).Style(captionTiny)
								})
								a.iconBtn(svgX, "conns.close_one", true, func() { a.closeConnection(c.ID) })
							})
						}).Style(s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill)))
					},
					func() {
						ui.Column().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
							ui.Text(a.tr("conns.empty")).Style(mutedStyle)
						})
					},
				)
			})
		})
	})
}

func (a *App) flyoutTabItem(tab string, label func() string) {
	selected := func() bool { return a.flyoutTab.Get() == tab }
	ui.Text(label).Style(s.Of(
		s.PaddingX(10), s.PaddingY(4), s.Radius(6),
		s.FontSize(11), s.FontWeight(s.Semibold),
		s.Cursor(s.CursorPointer),
		s.Background(func() s.Color {
			if selected() {
				return a.segmentThumb()
			}
			return colorClear
		}),
		s.TextColor(func() s.Color {
			if selected() {
				return s.Palette.Text
			}
			return s.Palette.TextMuted
		}),
	)).OnClick(func() {
		a.flyoutTab.Set(tab)
		if tab == "conns" {
			a.refreshConnections()
		} else if tab == "nodes" && a.engineRunning.Peek() {
			a.refreshProxies()
		}
	})
}
