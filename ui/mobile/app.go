package mobile

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/magalab/fly/internal/app"
	"github.com/magalab/fly/internal/config"
	"github.com/magalab/fly/internal/engine/adapter"
	"github.com/magalab/fly/internal/i18n"
	"github.com/magalab/fly/internal/updater"
	"github.com/magalab/fly/resources/icons"
)

// Options configures optional platform capabilities (such as native QR scanning, APK install, and per-app bypass).
type Options struct {
	ScanQR        func() (string, error)
	InstallAPK    func(apkPath string) error
	ListApps      func() (string, error)
	SetBypassApps func(packagesCSV string) error
}

// InstalledApp describes a launchable Android app for split-tunneling bypass selection.
type InstalledApp struct {
	Package string `json:"package"`
	Label   string `json:"label"`
}

// ProxyItem represents a single selectable proxy node in the mobile UI.
type ProxyItem struct {
	Name    string
	Type    string
	DelayMs int
	Active  bool
}

// proxyPair holds up to 2 nodes per row for the Material 3 2-column node grid.
type proxyPair struct {
	Key   string
	Left  ProxyItem
	Right *ProxyItem
}

// App is the tab-free, single-screen Material Design 3 mobile application for Fly.
type App struct {
	svc           *app.Service
	scanQR        func() (string, error)
	installAPK    func(string) error
	listApps      func() (string, error)
	setBypassApps func(string) error
	win           *mygo.Window
	logo          *ui.Bitmap

	lang        *ui.Signal[string]
	themeMode   *ui.Signal[string]
	accent      *ui.Signal[string]
	proxyMode   *ui.Signal[string]
	autoConnect *ui.Signal[bool]
	isDark      *ui.Signal[bool]

	connected      *ui.Signal[bool]
	statusText     *ui.Signal[string]
	speedText      *ui.Signal[string]
	totalText      *ui.Signal[string]
	toastText      *ui.Signal[string]
	activeProfName *ui.Signal[string]
	activeProfID   *ui.Signal[string]
	activeNodeName *ui.Signal[string]
	pingText       *ui.Signal[string]
	busyPing       *ui.Signal[bool]

	groups      *ui.Signal[[]adapter.ProxyGroup]
	selectedGrp *ui.Signal[string]
	proxyItems  *ui.Signal[[]ProxyItem]
	proxyCache  map[string]adapter.Proxy
	searchIn    *ui.Signal[string]
	showSearch  *ui.Signal[bool]
	sortByDelay *ui.Signal[bool]

	profiles     *ui.Signal[[]config.Profile]
	subsExpanded *ui.Signal[bool]

	// Add / Edit Subscription Modal state
	showSubModal *ui.Signal[bool]
	modalEditID  *ui.Signal[string] // empty = add mode, non-empty = edit mode
	modalIsLocal *ui.Signal[bool]
	subNameIn    *ui.Signal[string]
	subURLIn     *ui.Signal[string]
	busyAdd      *ui.Signal[bool]
	busyRefresh  *ui.Signal[bool]
	busyQR       *ui.Signal[bool]
	busyTest     *ui.Signal[bool]
	autoTested   bool

	// WebDAV Sync, About & Per-App Bypass Modal state
	showWebDAVModal *ui.Signal[bool]
	showAboutModal  *ui.Signal[bool]
	showAppsModal   *ui.Signal[bool]
	installedApps   *ui.Signal[[]InstalledApp]
	bypassApps      *ui.Signal[[]string]
	appSearchIn     *ui.Signal[string]
	busyApps        *ui.Signal[bool]
	updateStatus    *ui.Signal[string]
	busyUpdate      *ui.Signal[bool]
	pendingRel      *updater.Release
	webdavURLIn     *ui.Signal[string]
	webdavUserIn    *ui.Signal[string]
	webdavPassIn    *ui.Signal[string]
	syncConflict    *ui.Signal[bool]
	syncStatusText  *ui.Signal[string]

	stopTraffic context.CancelFunc
	toastMu     sync.Mutex
	toastTimer  *time.Timer
}

// NewApp constructs the single-screen Material Design 3 mobile application.
func NewApp(svc *app.Service, opts ...Options) *App {
	st := svc.Store.Settings()
	logoBmp, _ := ui.DecodeBitmapScaled(icons.AppLogoFullBleedPNG, 72)

	var opt Options
	if len(opts) > 0 {
		opt = opts[0]
	}

	a := &App{
		svc:             svc,
		scanQR:          opt.ScanQR,
		installAPK:      opt.InstallAPK,
		listApps:        opt.ListApps,
		setBypassApps:   opt.SetBypassApps,
		logo:            logoBmp,
		lang:            ui.NewSignal(st.Language),
		themeMode:       ui.NewSignal(st.Theme),
		accent:          ui.NewSignal("blue"),
		proxyMode:       ui.NewSignal(st.ProxyMode),
		autoConnect:     ui.NewSignal(st.AutoConnect),
		isDark:          ui.NewSignal(false),
		connected:       ui.NewSignal(false),
		statusText:      ui.NewSignal(""),
		speedText:       ui.NewSignal("↑0B/s ↓0B/s"),
		totalText:       ui.NewSignal("↑0B ↓0B"),
		toastText:       ui.NewSignal(""),
		activeProfName:  ui.NewSignal(""),
		activeProfID:    ui.NewSignal(""),
		activeNodeName:  ui.NewSignal(""),
		pingText:        ui.NewSignal(""),
		busyPing:        ui.NewSignal(false),
		groups:          ui.NewSignalFunc([]adapter.ProxyGroup(nil), nil),
		selectedGrp:     ui.NewSignal(""),
		proxyItems:      ui.NewSignalFunc([]ProxyItem(nil), nil),
		proxyCache:      make(map[string]adapter.Proxy),
		searchIn:        ui.NewSignal(""),
		showSearch:      ui.NewSignal(false),
		sortByDelay:     ui.NewSignal(false),
		profiles:        ui.NewSignalFunc([]config.Profile(nil), nil),
		subsExpanded:    ui.NewSignal(false),
		showSubModal:    ui.NewSignal(false),
		modalEditID:     ui.NewSignal(""),
		modalIsLocal:    ui.NewSignal(false),
		subNameIn:       ui.NewSignal(""),
		subURLIn:        ui.NewSignal(""),
		busyAdd:         ui.NewSignal(false),
		busyRefresh:     ui.NewSignal(false),
		busyQR:          ui.NewSignal(false),
		busyTest:        ui.NewSignal(false),
		showWebDAVModal: ui.NewSignal(false),
		showAboutModal:  ui.NewSignal(false),
		showAppsModal:   ui.NewSignal(false),
		installedApps:   ui.NewSignalFunc([]InstalledApp(nil), nil),
		bypassApps:      ui.NewSignalFunc(append([]string(nil), st.BypassApps...), nil),
		appSearchIn:     ui.NewSignal(""),
		busyApps:        ui.NewSignal(false),
		updateStatus:    ui.NewSignal(""),
		busyUpdate:      ui.NewSignal(false),
		webdavURLIn:     ui.NewSignal(st.WebDAVURL),
		webdavUserIn:    ui.NewSignal(st.WebDAVUsername),
		webdavPassIn:    ui.NewSignal(svc.LoadWebDAVPassword()),
		syncConflict:    ui.NewSignal(false),
		syncStatusText:  ui.NewSignal(""),
	}

	a.syncProfiles()
	svc.Runtime.Subscribe(func(est adapter.EngineStatus) {
		mygo.RunOnMain(func() {
			running := est.State == adapter.StateRunning
			a.connected.Set(running)
			if running {
				a.statusText.Set(est.Version)
				a.startTraffic()
				a.refreshProxies()
				go func() {
					if n := a.svc.RefreshPendingSubscriptions(context.Background()); n > 0 {
						mygo.RunOnMain(func() {
							a.syncProfiles()
							a.refreshProxies()
						})
					}
				}()
			} else {
				a.autoTested = false
				a.stopTrafficWatch()
				a.speedText.Set("↑0B/s ↓0B/s")
				a.totalText.Set("↑0B ↓0B")
				a.statusText.Set("")
				a.activeNodeName.Set("")
				a.pingText.Set("")
				a.groups.Set(nil)
				a.proxyItems.Set(nil)
			}
		})
	})

	return a
}

// Run starts the MyGo Mobile event loop.
func (a *App) Run() error {
	mygo.App.SetName("Fly")
	mygo.App.WhenReady(func() {
		a.applyTheme(a.themeMode.Peek())
		a.isDark.Set(mygo.Theme.IsDark())
		mygo.Theme.OnUpdated(func() {
			a.isDark.Set(mygo.Theme.IsDark())
		})

		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:   "Fly",
			Width:   390,
			Height:  844,
			Content: ui.View(a.view),
		})
		mygo.App.OnOpenURL(a.handleOpenURL)

		if a.autoConnect.Peek() {
			go a.runAutoConnect()
		}
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		a.stopTrafficWatch()
		a.svc.Shutdown()
	})
	return mygo.App.Run()
}

var (
	mClear           = s.RGBA(0, 0, 0, 0)
	mScrim           = s.RGBA(0, 0, 0, 0.45)
	mHiddenScrollbar = ui.ScrollbarStyle{
		TrackWidth: 0.01,
		ThumbWidth: 0.01,
		Thumb:      s.RGBA(0, 0, 0, 0.0001),
		Hover:      s.RGBA(0, 0, 0, 0.0001),
		Active:     s.RGBA(0, 0, 0, 0.0001),
	}
	mShell    = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	mCard     = s.Of(s.Width(s.Fill), s.Padding(16), s.Radius(20), s.Gap(12))
	mRowH     = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))
	mSecTitle = s.Of(s.FontSize(14), s.FontWeight(s.Semibold))
	mMuted    = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	mTiny     = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	mTile     = s.Of(s.Grow(1), s.Padding(14), s.Radius(18), s.Gap(5))
)

func (a *App) view() {
	ui.Box().Style(s.Of(mShell, s.Background(a.surfaceBg))).Children(func() {
		// Layer 1: Single-screen main canvas (zero bottom tabs!)
		a.mainScreen()

		// Layer 2: Add / Edit Subscription Modal Dialog
		ui.Show(a.showSubModal, a.subscriptionModal)

		// Layer 3: WebDAV Sync Modal Dialog
		ui.Show(a.showWebDAVModal, a.webdavModal)

		// Layer 4: About Modal Dialog
		ui.Show(a.showAboutModal, a.aboutModal)

		// Layer 5: Per-App Split Tunneling Modal Dialog
		ui.Show(a.showAppsModal, a.bypassAppsModal)
	})
}

func (a *App) mainScreen() {
	pairs := func() []proxyPair {
		return pairProxies(a.orderedProxies(true))
	}

	ui.Column().Style(s.Of(mShell, s.PaddingX(16), s.PaddingTop(10), s.PaddingBottom(8), s.Gap(8))).Children(func() {
		// Top App Bar: Logo (tap for About) + Compact Live Speed/Traffic | Auto + WebDAV + Theme + Language
		ui.Row().Style(s.Of(mRowH, s.Gap(6))).Children(func() {
			if a.logo != nil {
				ui.Image(a.logo).Style(s.Of(s.Width(30), s.Height(30), s.Radius(8))).OnClick(func() {
					a.showAboutModal.Set(true)
				})
			}
			ui.Column().Style(s.Of(s.Grow(1), s.Width(0), s.Gap(1))).Children(func() {
				ui.Text(a.speedText).Style(s.Of(s.FontSize(11), s.FontWeight(s.Semibold), s.SingleLine(true)))
				ui.Text(a.totalText).Style(s.Of(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)))
			})

			// Auto-Connect on launch toggle icon
			ui.Row().Style(s.Of(
				s.Width(34), s.Height(34), s.Radius(12),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(func() s.Color {
					if a.autoConnect.Get() {
						return a.accentContainer()
					}
					return a.surfaceContainerHigh()
				}),
				s.TextColor(func() s.Color {
					if a.autoConnect.Get() {
						return a.accentOnContainer()
					}
					return s.Palette.TextMuted
				}),
			)).OnClick(a.toggleAutoConnect).Children(func() {
				ui.Icon(svgAutoStart).Style(s.Of(s.Width(16), s.Height(16)))
			})

			// WebDAV Sync modal trigger
			a.m3TopIconBtn(svgCloud, func() {
				a.syncStatusText.Set("")
				a.showWebDAVModal.Set(true)
			})

			// Theme cycle button (System -> Light -> Dark)
			ui.Row().Style(s.Of(
				s.Width(34), s.Height(34), s.Radius(12),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(a.surfaceContainerHigh),
				s.TextColor(s.Palette.Text),
			)).OnClick(a.cycleThemeMode).Children(func() {
				ui.Show(func() bool { return a.themeMode.Get() == "system" }, func() {
					ui.Icon(svgMonitor).Style(s.Of(s.Width(16), s.Height(16)))
				})
				ui.Show(func() bool { return a.themeMode.Get() == "light" }, func() {
					ui.Icon(svgSun).Style(s.Of(s.Width(16), s.Height(16)))
				})
				ui.Show(func() bool { return a.themeMode.Get() == "dark" }, func() {
					ui.Icon(svgMoon).Style(s.Of(s.Width(16), s.Height(16)))
				})
			})

			// Language toggle pill (EN / 中)
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
				s.Width(34), s.Height(34), s.Radius(12),
				s.Background(a.surfaceContainerHigh),
			)).OnClick(func() {
				if a.lang.Peek() == i18n.LangZH {
					a.setLanguage(i18n.LangEN)
				} else {
					a.setLanguage(i18n.LangZH)
				}
			}).Children(func() {
				ui.Text(func() string {
					if a.lang.Get() == i18n.LangZH {
						return "EN"
					}
					return "中"
				}).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold)))
			})
		})

		// Lightweight snackbar feedback
		ui.Show(func() bool { return a.toastText.Get() != "" }, func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill),
				s.PaddingX(14), s.PaddingY(8), s.Radius(12),
				s.Background(a.accentContainer),
				s.TextColor(a.accentOnContainer),
				s.Align(s.Center), s.Gap(8),
			)).Children(func() {
				ui.Text(a.toastText).Style(s.Of(s.Grow(1), s.FontSize(12), s.FontWeight(s.Semibold)))
			})
		})

		// Main scrollable content (hidden scrollbar, ~80% height reserved for Nodes when connected)
		ui.ScrollView().ScrollbarStyle(mHiddenScrollbar).Style(s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill))).Children(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.PaddingTop(2), s.PaddingBottom(16), s.Gap(10))).Children(func() {
				// 1. Ultra-Slim Single-Line Hero Control Bar: Status/Ping · Mode | 3-Mode Icons | Power FAB
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill),
					s.PaddingX(14), s.PaddingY(10), s.Radius(18),
					s.Align(s.Center), s.Gap(10),
					a.m3HeroSurface(),
				)).Children(func() {
					// Left: Tappable status & live connectivity ping
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Grow(1), s.Align(s.Center), s.Gap(5),
					)).OnClick(a.pingConnectivity).Children(func() {
						ui.Text(func() string {
							if a.connected.Get() {
								if p := a.pingText.Get(); p != "" {
									return "● " + p
								}
								return i18n.T(a.lang.Get(), "status.connected_pill")
							}
							return i18n.T(a.lang.Get(), "status.standby_pill")
						}).Style(s.Of(
							s.FontSize(14), s.FontWeight(s.Semibold),
							s.TextColor(func() s.Color {
								if !a.connected.Get() {
									return s.Palette.TextMuted
								}
								p := a.pingText.Get()
								if p == "超时" || p == "Timeout" {
									return s.Palette.Danger
								}
								return a.connectedOnContainer()
							}),
						))
					})

					// Horizontal 3-Mode Icon Capsule (Rule | Global | Direct)
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Padding(3), s.Radius(12), s.Gap(2),
						s.Background(a.surfaceContainer),
					)).Children(func() {
						for _, item := range []struct {
							mode string
							icon *ui.SVG
						}{
							{"rule", svgModeRule},
							{"global", svgNodes},
							{"direct", svgModeDirect},
						} {
							m, ic := item.mode, item.icon
							selected := func() bool { return a.proxyMode.Get() == m }
							ui.Row().Style(s.Of(
								s.Width(28), s.Height(28), s.Radius(9),
								s.Align(s.Center), s.Justify(s.Center),
								s.Background(func() s.Color {
									if selected() {
										return a.accentContainer()
									}
									return mClear
								}),
								s.TextColor(func() s.Color {
									if selected() {
										return a.accentOnContainer()
									}
									return s.Palette.TextMuted
								}),
							)).OnClick(func() { a.setProxyMode(m) }).Children(func() {
								ui.Icon(ic).Style(s.Of(s.Width(14), s.Height(14)))
							})
						}
					})

					// Compact Material 3 Squircle FAB Power Button
					ui.Row().Style(s.Of(
						s.Width(42), s.Height(42), s.Radius(14),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(func() s.Color {
							if a.connected.Get() {
								return s.Palette.Danger
							}
							return a.accentPrimary()
						}),
						s.TextColor(func() s.Color {
							if a.connected.Get() {
								return s.RGB(0xFF, 0xFF, 0xFF)
							}
							return a.onPrimary()
						}),
					)).OnClick(a.toggleConnect).Children(func() {
						ui.Icon(svgPower).Style(s.Of(s.Width(20), s.Height(20)))
					})
				})

				// 2. Collapsible Subscriptions Bar (compact, collapsed by default)
				ui.Column().Style(s.Of(s.Width(s.Fill), s.PaddingX(14), s.PaddingY(10), s.Radius(18), s.Gap(10), a.m3Card())).Children(func() {
					ui.Row().Style(mRowH).OnClick(func() {
						a.subsExpanded.Set(!a.subsExpanded.Peek())
					}).Children(func() {
						ui.Text(a.tr("profiles.title")).Style(s.Of(mSecTitle, s.SingleLine(true)))
						ui.Text(func() string {
							n := len(a.profiles.Get())
							if n == 0 {
								return ""
							}
							cur := a.activeProfName.Get()
							arrow := "▸"
							if a.subsExpanded.Get() {
								arrow = "▾"
							}
							if cur != "" {
								return fmt.Sprintf("(%d) · %s %s", n, cur, arrow)
							}
							return fmt.Sprintf("(%d) %s", n, arrow)
						}).Style(s.Of(mTiny, s.Grow(1), s.Width(0), s.SingleLine(true)))
						if a.scanQR != nil {
							a.m3IconBtn(svgQRCode, func() bool { return a.busyQR.Get() }, false, a.scanSubscriptionQR)
						}
						a.m3IconBtn(svgRefresh, func() bool { return a.busyRefresh.Get() }, false, a.refreshAllSubs)
						a.m3ActionPrimaryBtn(svgPlus, func() bool { return a.busyAdd.Get() }, a.openAddSubModal)
					})

					ui.Show(func() bool { return len(a.profiles.Get()) == 0 }, func() {
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill),
							s.Padding(12), s.Radius(14), s.Align(s.Center), s.Gap(8),
							s.Background(a.surfaceContainerHigh),
						)).OnClick(a.openAddSubModal).Children(func() {
							ui.Icon(svgPlus).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(a.accentPrimary)))
							ui.Text(a.tr("status.unselected")).Style(mMuted)
						})
					})

					ui.Show(func() bool { return len(a.profiles.Get()) > 0 && a.subsExpanded.Get() }, func() {
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
							ui.For(a.profiles, func(p config.Profile) string { return p.ID }, func(p config.Profile) {
								prof := p
								isActive := func() bool { return a.activeProfID.Get() == prof.ID }
								ui.Row().Style(s.Of(
									s.Direction(s.Horizontal), s.Width(s.Fill),
									s.PaddingLeft(12), s.PaddingRight(8), s.PaddingY(10), s.Radius(14), s.Align(s.Center), s.Gap(6),
									s.BorderWidth(1),
									s.Background(func() s.Color {
										if isActive() {
											return a.accentContainer()
										}
										return a.surfaceContainerHigh()
									}),
									s.BorderColor(func() s.Color {
										if isActive() {
											return a.accentPrimary()
										}
										return mClear
									}),
								)).OnClick(func() {
									if !isActive() {
										a.activateProfile(prof.ID)
									}
								}).Children(func() {
									ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
										ui.Text(prof.Name).Style(s.Of(
											s.FontSize(13), s.FontWeight(s.Semibold),
											s.TextColor(func() s.Color {
												if isActive() {
													return a.accentOnContainer()
												}
												return s.Palette.Text
											}),
										))
										meta := formatRelativeTime(prof.LastUpdated, a.lang.Get())
										if tr := compactTraffic(prof.Metadata["traffic_summary"]); tr != "" {
											meta += " · " + tr
										}
										if exp := prof.Metadata["expire_at"]; exp != "" {
											meta += " · " + exp
										}
										ui.Text(meta).Style(s.Of(
											s.FontSize(11),
											s.TextColor(func() s.Color {
												if isActive() {
													return a.accentOnContainer()
												}
												return s.Palette.TextMuted
											}),
										))
									})
									ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2))).Children(func() {
										a.m3CompactIconBtn(svgEdit, false, func() { a.openEditSubModal(prof) })
										if prof.Type == config.ProfileRemote {
											a.m3CompactIconBtn(svgRefresh, false, func() { a.refreshSub(prof.ID) })
										}
										a.m3CompactIconBtn(svgTrash, true, func() { a.deleteProfile(prof.ID) })
									})
								})
							})
						})
					})
				})

				// 3. Nodes Section — unfolds smoothly right below once connected!
				ui.Show(a.connected, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.PaddingTop(2), s.Gap(8))).Children(func() {
						// Single compact header row: Title + inline selectable group pills (if >1) + tight 4 action icons
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6))).Children(func() {
							ui.Text(a.tr("proxies.title")).Style(s.Of(s.FontSize(15), s.FontWeight(s.Bold)))

							// Inline group pills only when there are multiple selectable groups in current mode
							ui.Show(func() bool { return len(a.visibleGroups()) > 1 }, func() {
								ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
									ui.For(func() []adapter.ProxyGroup {
										gs := a.visibleGroups()
										if len(gs) > 3 {
											return gs[:3]
										}
										return gs
									}, func(g adapter.ProxyGroup) string { return g.Name }, func(g adapter.ProxyGroup) {
										name := g.Name
										sel := func() bool { return a.selectedGrp.Get() == name }
										ui.Row().Style(s.Of(
											s.PaddingX(8), s.PaddingY(3), s.Radius(10),
											s.Align(s.Center), s.Justify(s.Center),
											s.Background(func() s.Color {
												if sel() {
													return a.accentContainer()
												}
												return a.surfaceContainerHigh()
											}),
										)).OnClick(func() { a.switchGroup(name) }).Children(func() {
											ui.Text(name).Style(s.Of(
												s.FontSize(11), s.FontWeight(s.Semibold),
												s.TextColor(func() s.Color {
													if sel() {
														return a.accentOnContainer()
													}
													return s.Palette.TextMuted
												}),
											))
										})
									})
								})
							})

							ui.Spacer()

							// Tight right-aligned action icons (Search / Sort / Refresh / Latency Test)
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2))).Children(func() {
								a.m3NodeActionBtn(svgSearch, func() bool { return a.showSearch.Get() }, func() {
									next := !a.showSearch.Peek()
									a.showSearch.Set(next)
									if !next {
										a.searchIn.Set("")
									}
								})
								a.m3NodeActionBtn(svgSort, func() bool { return a.sortByDelay.Get() }, func() {
									a.sortByDelay.Set(!a.sortByDelay.Peek())
								})
								a.m3NodeActionBtn(svgRefresh, nil, a.refreshProxies)
								a.m3NodeActionBtn(svgZap, func() bool { return a.busyTest.Get() }, a.testAllDelays)
							})
						})

						// Collapsible Material 3 Pill Search Bar
						ui.Show(a.showSearch, func() {
							ui.Row().Style(s.Of(
								s.Direction(s.Horizontal), s.Width(s.Fill),
								s.PaddingX(12), s.PaddingY(4), s.Radius(18),
								s.Align(s.Center), s.Gap(8),
								a.m3Card(),
							)).Children(func() {
								ui.Icon(svgSearch).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted)))
								ui.TextInput(a.searchIn).Placeholder("Filter…").Style(s.Of(
									s.Grow(1), s.Background(mClear), s.BorderWidth(0),
								))
								a.m3CompactIconBtn(svgClose, false, func() {
									a.searchIn.Set("")
									a.showSearch.Set(false)
								})
							})
						})

						// Empty state guide when connected but no selectable nodes exist yet
						ui.Show(func() bool { return len(pairs()) == 0 }, func() {
							ui.Column().Style(s.Of(
								s.Width(s.Fill), s.Padding(20), s.Radius(18), s.Gap(10),
								s.Align(s.Center), s.Justify(s.Center),
								a.m3Card(),
							)).Children(func() {
								ui.Text(func() string {
									if a.lang.Get() == i18n.LangZH {
										return "当前订阅暂无可用代理节点"
									}
									return "No proxy nodes in current profile"
								}).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold)))
								ui.Row().Style(s.Of(
									s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
									s.PaddingX(14), s.PaddingY(7), s.Radius(12), s.Gap(6),
									s.Background(a.accentContainer), s.TextColor(a.accentOnContainer),
								)).OnClick(func() {
									if id := a.activeProfID.Peek(); id != "" {
										a.refreshSub(id)
									} else {
										a.refreshProxies()
									}
								}).Children(func() {
									ui.Icon(svgRefresh).Style(s.Of(s.Width(13), s.Height(13)))
									ui.Text(func() string {
										if a.lang.Get() == i18n.LangZH {
											return "刷新当前订阅"
										}
										return "Refresh Subscription"
									}).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold)))
								})
							})
						})

						// 2-Column Material 3 Node Cards (with 自动选择 pinned at top)
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
							ui.For(pairs, func(r proxyPair) string { return r.Key }, func(r proxyPair) {
								a.nodeCardRow(r)
							})
						})
					})
				})
			})
		})
	})
}

// --- Modal Dialog 1: Add / Edit Subscription ---
