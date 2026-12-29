package mobile

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/magalab/fly/internal/i18n"
	"github.com/magalab/fly/internal/sync/webdav"
	"github.com/magalab/fly/internal/updater"
)

func (a *App) subscriptionModal() {
	ui.Column().Style(s.Of(
		s.Position(s.Absolute), s.Insets(0),
		s.Background(mScrim),
		s.Align(s.Center), s.Justify(s.Center), s.Padding(20),
	)).Children(func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(18), s.Radius(24), s.Gap(12),
			a.m3Card(),
		)).Children(func() {
			ui.Row().Style(mRowH).Children(func() {
				ui.Text(func() string {
					if a.modalEditID.Get() != "" {
						if a.lang.Get() == i18n.LangZH {
							return "编辑订阅"
						}
						return "Edit Subscription"
					}
					if a.lang.Get() == i18n.LangZH {
						return "添加订阅"
					}
					return "Add Subscription"
				}).Style(s.Of(s.FontSize(16), s.FontWeight(s.Bold)))
				ui.Spacer()
				a.m3IconBtn(svgClose, nil, false, func() { a.showSubModal.Set(false) })
			})

			// Soft Material 3 tonal input for Name
			a.m3ModalInput(a.subNameIn, "Name / 名称", false)

			ui.Show(func() bool { return !a.modalIsLocal.Get() }, func() {
				ui.Row().Style(mRowH).Children(func() {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Grow(1),
						s.PaddingX(12), s.PaddingY(4), s.Radius(14),
						s.Align(s.Center), s.Background(a.surfaceContainerHigh),
					)).Children(func() {
						ui.TextInput(a.subURLIn).Placeholder("https://...").Style(s.Of(
							s.Grow(1), s.Background(mClear), s.BorderWidth(0),
						))
					})
					if a.scanQR != nil {
						a.m3ActionTonalBtn(svgQRCode, func() bool { return a.busyQR.Get() }, a.scanSubscriptionQR)
					}
				})
			})

			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.PaddingTop(4), s.Gap(8))).Children(func() {
				ui.Spacer()
				a.m3TonalIconBtn(svgClose, func() { a.showSubModal.Set(false) })
				a.m3ActionPrimaryBtn(svgCheck, func() bool { return a.busyAdd.Get() }, a.submitSubModal)
			})
		})
	})
}

// --- Modal Dialog 2: WebDAV Sync ---

func (a *App) webdavModal() {
	ui.Column().Style(s.Of(
		s.Position(s.Absolute), s.Insets(0),
		s.Background(mScrim),
		s.Align(s.Center), s.Justify(s.Center), s.Padding(20),
	)).Children(func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(18), s.Radius(24), s.Gap(12),
			a.m3Card(),
		)).Children(func() {
			ui.Row().Style(mRowH).Children(func() {
				ui.Icon(svgCloud).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(a.accentPrimary)))
				ui.Text("WebDAV").Style(s.Of(s.FontSize(16), s.FontWeight(s.Bold)))
				ui.Spacer()
				a.m3IconBtn(svgClose, nil, false, func() { a.showWebDAVModal.Set(false) })
			})

			a.m3ModalInput(a.webdavURLIn, "https://dav.example.com/dav", false)
			a.m3ModalInput(a.webdavUserIn, "Username", false)
			a.m3ModalInput(a.webdavPassIn, "Password", true)

			ui.Row().Style(mRowH).Children(func() {
				ui.Text(a.syncStatusText).Style(s.Of(s.Grow(1), s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
				a.m3TonalIconBtn(svgCheck, a.saveWebDAV)
				a.m3PrimaryIconBtn(svgCloud, func() { a.doSync(webdav.StrategyAuto) })
			})

			ui.Show(a.syncConflict, func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.PaddingTop(2), s.Gap(8))).Children(func() {
					ui.Row().Style(s.Of(
						s.Grow(1), s.PaddingY(9), s.Radius(14),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(a.accentPrimary), s.TextColor(a.onPrimary),
					)).OnClick(func() { a.doSync(webdav.StrategyKeepLocal) }).Children(func() {
						ui.Text(a.tr("settings.keep_local")).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold)))
					})
					ui.Row().Style(s.Of(
						s.Grow(1), s.PaddingY(9), s.Radius(14),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(a.surfaceContainerHigh), s.TextColor(s.Palette.Text),
					)).OnClick(func() { a.doSync(webdav.StrategyKeepRemote) }).Children(func() {
						ui.Text(a.tr("settings.keep_remote")).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold)))
					})
				})
			})
		})
	})
}

// --- Modal Dialog 3: About Fly ---

func (a *App) aboutModal() {
	ui.Column().Style(s.Of(
		s.Position(s.Absolute), s.Insets(0),
		s.Background(mScrim),
		s.Align(s.Center), s.Justify(s.Center), s.Padding(24),
	)).Children(func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(20), s.Radius(24), s.Gap(12),
			s.Align(s.Center),
			a.m3Card(),
		)).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center))).Children(func() {
				ui.Spacer()
				a.m3IconBtn(svgClose, nil, false, func() { a.showAboutModal.Set(false) })
			})
			if a.logo != nil {
				ui.Image(a.logo).Style(s.Of(s.Width(56), s.Height(56), s.Radius(14)))
			}
			ui.Text("Fly").Style(s.Of(s.FontSize(20), s.FontWeight(s.Bold)))
			ui.Text(func() string {
				if v := a.statusText.Get(); v != "" {
					return "v" + updater.CurrentVersion + " · Mihomo " + v
				}
				return "v" + updater.CurrentVersion + " · Mihomo Meta Core"
			}).Style(mMuted)
			ui.Text(func() string {
				if a.lang.Get() == i18n.LangZH {
					return "原生跨平台代理客户端 · 开源免费"
				}
				return "Native cross-platform proxy client · Open source"
			}).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))

			// Per-App Split Tunneling (Android only)
			if a.listApps != nil {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
					s.PaddingX(16), s.PaddingY(8), s.Radius(14),
					s.Background(a.surfaceContainerHigh),
					s.TextColor(s.Palette.Text),
				)).OnClick(func() {
					a.showAboutModal.Set(false)
					a.openBypassAppsModal()
				}).Children(func() {
					ui.Text(func() string {
						n := len(a.bypassApps.Get())
						if a.lang.Get() == i18n.LangZH {
							if n > 0 {
								return fmt.Sprintf("分应用绕过代理 (%d)", n)
							}
							return "分应用绕过代理"
						}
						if n > 0 {
							return fmt.Sprintf("Split Tunneling (%d)", n)
						}
						return "Split Tunneling"
					}).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold)))
				})
			}

			// Check / Install update action
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
				s.PaddingX(16), s.PaddingY(8), s.Radius(14),
				s.Background(a.accentContainer),
				s.TextColor(a.accentOnContainer),
			)).OnClick(a.handleMobileUpdateClick).Children(func() {
				ui.Text(func() string {
					if a.busyUpdate.Get() {
						if a.lang.Get() == i18n.LangZH {
							return "处理中…"
						}
						return "Working…"
					}
					if a.pendingRel != nil {
						if a.lang.Get() == i18n.LangZH {
							return "安装 v" + a.pendingRel.Version
						}
						return "Install v" + a.pendingRel.Version
					}
					if a.lang.Get() == i18n.LangZH {
						return "检查更新"
					}
					return "Check for Updates"
				}).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold)))
			})

			ui.Show(func() bool { return a.updateStatus.Get() != "" }, func() {
				ui.Text(a.updateStatus).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.PaddingBottom(4)))
			})
		})
	})
}

func (a *App) bypassAppsModal() {
	ui.Column().Style(s.Of(
		s.Position(s.Absolute), s.Insets(0),
		s.Background(mScrim),
		s.Align(s.Center), s.Justify(s.Center), s.Padding(16),
	)).Children(func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Height(560), s.Padding(16), s.Radius(24), s.Gap(10),
			a.m3Card(),
		)).Children(func() {
			ui.Row().Style(mRowH).Children(func() {
				ui.Text(func() string {
					n := len(a.bypassApps.Get())
					if a.lang.Get() == i18n.LangZH {
						return fmt.Sprintf("分应用绕过代理 (%d)", n)
					}
					return fmt.Sprintf("Bypass Proxy (%d)", n)
				}).Style(s.Of(s.FontSize(16), s.FontWeight(s.Bold)))
				ui.Spacer()
				a.m3IconBtn(svgClose, nil, false, func() { a.showAppsModal.Set(false) })
			})

			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill),
				s.PaddingX(12), s.PaddingY(4), s.Radius(14),
				s.Align(s.Center), s.Gap(8),
				s.Background(a.surfaceContainerHigh),
			)).Children(func() {
				ui.Icon(svgSearch).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted)))
				ui.TextInput(a.appSearchIn).Placeholder("Search app…").Style(s.Of(
					s.Grow(1), s.Background(mClear), s.BorderWidth(0),
				))
			})

			ui.Show(a.busyApps, func() {
				ui.Text(func() string {
					if a.lang.Get() == i18n.LangZH {
						return "正在读取已安装应用…"
					}
					return "Loading installed apps…"
				}).Style(mMuted)
			})

			ui.ScrollView().ScrollbarStyle(mHiddenScrollbar).Style(s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill))).Children(func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
					ui.For(a.filteredInstalledApps, func(item InstalledApp) string { return item.Package }, func(item InstalledApp) {
						pkg := item.Package
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
							s.PaddingX(12), s.PaddingY(9), s.Radius(14), s.Gap(10),
							s.Background(func() s.Color {
								if a.isAppBypassed(pkg) {
									return a.accentContainer()
								}
								return a.surfaceContainerHigh()
							}),
						)).OnClick(func() { a.toggleBypassApp(pkg) }).Children(func() {
							ui.Column().Style(s.Of(s.Grow(1), s.Width(0), s.Gap(2))).Children(func() {
								ui.Text(item.Label).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold)))
								ui.Text(item.Package).Style(s.Of(s.FontSize(10), s.TextColor(s.Palette.TextMuted)))
							})
							ui.Text(func() string {
								if a.isAppBypassed(pkg) {
									if a.lang.Get() == i18n.LangZH {
										return "直连"
									}
									return "Bypass"
								}
								if a.lang.Get() == i18n.LangZH {
									return "代理"
								}
								return "Proxy"
							}).Style(s.Of(
								s.FontSize(11), s.FontWeight(s.Semibold),
								s.TextColor(func() s.Color {
									if a.isAppBypassed(pkg) {
										return a.accentOnContainer()
									}
									return s.Palette.TextMuted
								}),
							))
						})
					})
				})
			})

			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8))).Children(func() {
				ui.Row().Style(s.Of(
					s.Grow(1), s.Align(s.Center), s.Justify(s.Center),
					s.PaddingY(10), s.Radius(14),
					s.Background(a.accentPrimary), s.TextColor(s.Palette.AccentText),
				)).OnClick(a.saveBypassApps).Children(func() {
					ui.Text(func() string {
						if a.lang.Get() == i18n.LangZH {
							return "保存"
						}
						return "Save"
					}).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold)))
				})
			})
		})
	})
}

// --- Node Card Primitives ---

func (a *App) nodeCardRow(r proxyPair) {
	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8))).Children(func() {
		a.nodeCard(r.Left)
		if r.Right != nil {
			a.nodeCard(*r.Right)
		} else {
			ui.Box().Style(s.Grow(1))
		}
	})
}

func (a *App) nodeCard(p ProxyItem) {
	isAuto := isAutoSelectNode(p)
	ui.Column().Style(s.Of(
		s.Grow(1), s.Width(0), s.Padding(12), s.Radius(16), s.Gap(8),
		s.BorderWidth(1),
		s.Background(func() s.Color {
			if p.Active {
				return a.accentContainer()
			}
			return a.surfaceContainer()
		}),
		s.BorderColor(func() s.Color {
			if p.Active {
				return a.accentPrimary()
			}
			return a.outlineVariant()
		}),
	)).OnClick(func() { a.selectNode(p.Name) }).Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(5))).Children(func() {
			if isAuto {
				ui.Icon(svgSparkles).Style(s.Of(
					s.Width(13), s.Height(13),
					s.TextColor(func() s.Color {
						if p.Active {
							return a.accentOnContainer()
						}
						return a.accentPrimary()
					}),
				))
			}
			ui.Text(p.Name).Style(s.Of(
				s.Grow(1), s.FontSize(13), s.FontWeight(s.Semibold),
				s.TextColor(func() s.Color {
					if p.Active {
						return a.accentOnContainer()
					}
					return s.Palette.Text
				}),
			))
			if p.Active {
				ui.Icon(svgCheck).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(a.accentOnContainer)))
			}
		})

		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center))).Children(func() {
			proto := strings.TrimSpace(p.Type)
			if proto == "" {
				proto = "Proxy"
			}
			ui.Text(proto).Style(s.Of(
				s.FontSize(10), s.FontWeight(s.Semibold),
				s.TextColor(func() s.Color {
					if p.Active {
						return a.accentOnContainer()
					}
					return s.Palette.TextMuted
				}),
			))
			ui.Spacer()
			ui.Text(formatDelay(p.DelayMs)).Style(delayStyle(p.DelayMs))
		})
	})
}

// --- Material 3 Button Primitives ---

func (a *App) m3ModalInput(sig *ui.Signal[string], placeholder string, isPassword bool) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill),
		s.PaddingX(12), s.PaddingY(4), s.Radius(14),
		s.Align(s.Center), s.Background(a.surfaceContainerHigh),
	)).Children(func() {
		inp := ui.TextInput(sig).Placeholder(placeholder)
		if isPassword {
			inp = inp.Password(true)
		}
		inp.Style(s.Of(s.Grow(1), s.Background(mClear), s.BorderWidth(0)))
	})
}

func (a *App) tr(key string) func() string {
	return func() string { return i18n.T(a.lang.Get(), key) }
}

func (a *App) m3TopIconBtn(svg *ui.SVG, onClick func()) {
	ui.Row().Style(s.Of(
		s.Width(34), s.Height(34), s.Radius(12),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(a.surfaceContainerHigh),
		s.TextColor(a.accentPrimary),
	)).OnClick(onClick).Children(func() {
		ui.Icon(svg).Style(s.Of(s.Width(16), s.Height(16)))
	})
}

func (a *App) m3IconBtn(svg *ui.SVG, active func() bool, danger bool, onClick func()) {
	ui.Row().Style(s.Of(
		s.Width(34), s.Height(34), s.Radius(12),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(func() s.Color {
			if active != nil && active() {
				return a.accentContainer()
			}
			return mClear
		}),
		s.TextColor(func() s.Color {
			if danger {
				return s.Palette.Danger
			}
			if active != nil && active() {
				return a.accentOnContainer()
			}
			return s.Palette.TextMuted
		}),
	)).OnClick(onClick).Children(func() {
		ui.Icon(svg).Style(s.Of(s.Width(17), s.Height(17)))
	})
}

func (a *App) m3NodeActionBtn(svg *ui.SVG, active func() bool, onClick func()) {
	ui.Row().Style(s.Of(
		s.Width(28), s.Height(28), s.Radius(9),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(func() s.Color {
			if active != nil && active() {
				return a.accentContainer()
			}
			return mClear
		}),
		s.TextColor(func() s.Color {
			if active != nil && active() {
				return a.accentOnContainer()
			}
			return s.Palette.TextMuted
		}),
	)).OnClick(onClick).Children(func() {
		ui.Icon(svg).Style(s.Of(s.Width(15), s.Height(15)))
	})
}

func (a *App) m3CompactIconBtn(svg *ui.SVG, danger bool, onClick func()) {
	ui.Row().Style(s.Of(
		s.Width(26), s.Height(26), s.Radius(8),
		s.Align(s.Center), s.Justify(s.Center),
		s.TextColor(func() s.Color {
			if danger {
				return s.Palette.Danger
			}
			return s.Palette.TextMuted
		}),
	)).OnClick(onClick).Children(func() {
		ui.Icon(svg).Style(s.Of(s.Width(14), s.Height(14)))
	})
}

func (a *App) m3TonalIconBtn(svg *ui.SVG, onClick func()) {
	ui.Row().Style(s.Of(
		s.Width(36), s.Height(36), s.Radius(12),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(a.surfaceContainerHigh),
		s.TextColor(a.accentPrimary),
	)).OnClick(onClick).Children(func() {
		ui.Icon(svg).Style(s.Of(s.Width(17), s.Height(17)))
	})
}

func (a *App) m3ActionTonalBtn(svg *ui.SVG, busy func() bool, onClick func()) {
	ui.Row().Style(s.Of(
		s.Width(36), s.Height(36), s.Radius(12),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(func() s.Color {
			if busy != nil && busy() {
				return a.accentContainer()
			}
			return a.surfaceContainerHigh()
		}),
		s.TextColor(func() s.Color {
			if busy != nil && busy() {
				return a.accentOnContainer()
			}
			return a.accentPrimary()
		}),
	)).OnClick(onClick).Children(func() {
		ui.Icon(svg).Style(s.Of(s.Width(17), s.Height(17)))
	})
}

func (a *App) m3ActionPrimaryBtn(svg *ui.SVG, busy func() bool, onClick func()) {
	ui.Row().Style(s.Of(
		s.Width(36), s.Height(36), s.Radius(12),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(func() s.Color {
			if busy != nil && busy() {
				return a.accentContainer()
			}
			return a.accentPrimary()
		}),
		s.TextColor(func() s.Color {
			if busy != nil && busy() {
				return a.accentOnContainer()
			}
			return a.onPrimary()
		}),
	)).OnClick(onClick).Children(func() {
		ui.Icon(svg).Style(s.Of(s.Width(17), s.Height(17)))
	})
}

func (a *App) m3PrimaryIconBtn(svg *ui.SVG, onClick func()) {
	ui.Row().Style(s.Of(
		s.Width(36), s.Height(36), s.Radius(12),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(a.accentPrimary), s.TextColor(a.onPrimary),
	)).OnClick(onClick).Children(func() {
		ui.Icon(svg).Style(s.Of(s.Width(17), s.Height(17)))
	})
}

// --- Ordering & Grouping Helpers ---
