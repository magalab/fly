package desktop

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	mygoupdater "github.com/egoist/mygo/plugins/updater"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/magalab/fly/internal/app"
	"github.com/magalab/fly/internal/config"
	"github.com/magalab/fly/internal/engine/adapter"
	"github.com/magalab/fly/internal/i18n"
	"github.com/magalab/fly/internal/updater"
	"github.com/magalab/fly/resources/icons"
)

const (
	tabDashboard = "dashboard"
	tabProxies   = "proxies"
	tabProfiles  = "profiles"
	tabLogs      = "logs"
	tabSettings  = "settings"
)

// ProxyRow represents a single proxy node in the virtualized list.
type ProxyRow struct {
	Name    string
	Type    string
	DelayMs int
	Active  bool
}

// App owns the Fly macOS-native desktop UI and system tray.
type App struct {
	svc         *app.Service
	win         *mygo.Window
	flyout      *mygo.Window
	tray        *mygo.Tray
	logo        *ui.Bitmap
	silentStart bool
	searchInput *ui.TextInputElement

	activeTab      *ui.Signal[string]
	lang           *ui.Signal[string]
	themeMode      *ui.Signal[string]
	accent         *ui.Signal[string]
	proxyMode      *ui.Signal[string]
	isDark         *ui.Signal[bool]
	engineState    *ui.Signal[string]
	engineRunning  *ui.Signal[bool]
	engineMeta     *ui.Signal[string]
	sysProxyOn     *ui.Signal[bool]
	toastText      *ui.Signal[string]
	toastMu        sync.Mutex
	toastTimer     *time.Timer
	activeProfName *ui.Signal[string]
	activeProfID   *ui.Signal[string]
	profileCount   *ui.Signal[int]

	// Proxies tab
	groups       *ui.Signal[[]adapter.ProxyGroup]
	selectedGrp  *ui.Signal[string]
	searchQuery  *ui.Signal[string]
	sortByDelay  *ui.Signal[bool]
	hideFailed   *ui.Signal[bool]
	proxyRows    *ui.Signal[[]ProxyRow]
	selectedNode *ui.Signal[string]

	// Profiles & Multi-Subscription + Collapsible Override
	profiles     *ui.Signal[[]config.Profile]
	subNameIn    *ui.Signal[string]
	subURLIn     *ui.Signal[string]
	renameID     *ui.Signal[string]
	renameIn     *ui.Signal[string]
	overrideOpen *ui.Signal[bool]
	ovModeIn     *ui.Signal[string]
	ovAllowLan   *ui.Signal[bool]
	ovPrependIn  *ui.Signal[string]
	ovAppendIn   *ui.Signal[string]

	// Logs tab
	logText *ui.Signal[string]

	// Settings & WebDAV tab
	mixedPort     *ui.Signal[int]
	portIn        *ui.Signal[string]
	testURLIn     *ui.Signal[string]
	autoStartIn   *ui.Signal[bool]
	autoConnectIn *ui.Signal[bool]
	autoUpdateIn  *ui.Signal[bool]
	hideDockIn    *ui.Signal[bool]
	showSpeedIn   *ui.Signal[bool]
	allowLANIn    *ui.Signal[bool]
	autoSubHrsIn  *ui.Signal[string]

	// Flyout tabs & active connections
	flyoutTab      *ui.Signal[string]
	conns          *ui.Signal[[]adapter.Connection]
	autoSyncMinIn  *ui.Signal[string]
	webdavURLIn    *ui.Signal[string]
	webdavUserIn   *ui.Signal[string]
	webdavPassIn   *ui.Signal[string]
	syncConflict   *ui.Signal[bool]
	syncStatusText *ui.Signal[string]
	webdavExpanded *ui.Signal[bool]

	// Traffic, TUN Helper & Auto-Update status
	speedText     *ui.Signal[string]
	totalText     *ui.Signal[string]
	stopTraffic   func()
	helperStatus *ui.Signal[string]
	tunActive    *ui.Signal[bool]
	updateAvail  *ui.Signal[string]
}

// NewApp constructs the refined macOS-native desktop UI bound to app.Service.
func NewApp(svc *app.Service) *App {
	settings := svc.Store.Settings()
	logoBmp, _ := ui.DecodeBitmapScaled(icons.AppLogoFullBleedPNG, 72)

	a := &App{
		svc:            svc,
		logo:           logoBmp,
		activeTab:      ui.NewSignal(tabDashboard),
		lang:           ui.NewSignal(settings.Language),
		themeMode:      ui.NewSignal(settings.Theme),
		accent:         ui.NewSignal(settings.Accent),
		proxyMode:      ui.NewSignal(settings.ProxyMode),
		isDark:         ui.NewSignal(false),
		engineState:    ui.NewSignal("stopped"),
		engineRunning:  ui.NewSignal(false),
		engineMeta:     ui.NewSignal("内核待命中 · 点击右侧按钮一键连接"),
		sysProxyOn:     ui.NewSignal(false),
		toastText:      ui.NewSignal(svc.RecoveryNotice()),
		activeProfName: ui.NewSignal("未选择"),
		activeProfID:   ui.NewSignal(""),
		profileCount:   ui.NewSignal(0),
		groups:         ui.NewSignalFunc([]adapter.ProxyGroup(nil), nil),
		selectedGrp:    ui.NewSignal(""),
		searchQuery:    ui.NewSignal(""),
		sortByDelay:    ui.NewSignal(false),
		hideFailed:     ui.NewSignal(false),
		proxyRows:      ui.NewSignalFunc([]ProxyRow(nil), nil),
		selectedNode:   ui.NewSignal(""),
		profiles:       ui.NewSignalFunc([]config.Profile(nil), nil),
		subNameIn:      ui.NewSignal(""),
		subURLIn:       ui.NewSignal(""),
		renameID:       ui.NewSignal(""),
		renameIn:       ui.NewSignal(""),
		overrideOpen:   ui.NewSignal(false),
		ovModeIn:       ui.NewSignal(""),
		ovAllowLan:     ui.NewSignal(false),
		ovPrependIn:    ui.NewSignal(""),
		ovAppendIn:     ui.NewSignal(""),
		logText:        ui.NewSignal("等待启动 Mihomo 内核..."),
		mixedPort:      ui.NewSignal(settings.MixedPort),
		portIn:         ui.NewSignal(strconv.Itoa(settings.MixedPort)),
		testURLIn:      ui.NewSignal(settings.TestURL),
		autoStartIn:    ui.NewSignal(settings.AutoStart),
		autoConnectIn:  ui.NewSignal(settings.AutoConnect),
		autoUpdateIn:   ui.NewSignal(settings.AutoCheckUpdates),
		hideDockIn:     ui.NewSignal(settings.HideDockIcon),
		showSpeedIn:    ui.NewSignal(settings.ShowMenuBarSpeed),
		allowLANIn:     ui.NewSignal(settings.AllowLAN),
		autoSubHrsIn:   ui.NewSignal(strconv.Itoa(settings.AutoUpdateSubHours)),
		flyoutTab:      ui.NewSignal("nodes"),
		conns:          ui.NewSignalFunc([]adapter.Connection(nil), nil),
		autoSyncMinIn:  ui.NewSignal(strconv.Itoa(settings.AutoSyncWebDAVMins)),
		webdavURLIn:    ui.NewSignal(settings.WebDAVURL),
		webdavUserIn:   ui.NewSignal(settings.WebDAVUsername),
		webdavPassIn:   ui.NewSignal(svc.LoadWebDAVPassword()),
		syncConflict:   ui.NewSignal(false),
		syncStatusText: ui.NewSignal(""),
		webdavExpanded: ui.NewSignal(false),
		speedText:      ui.NewSignal("↑ 0 B/s  ↓ 0 B/s"),
		totalText:      ui.NewSignal("↑ 0 B  ↓ 0 B"),
		helperStatus:   ui.NewSignal("未检测到特权 Helper"),
		tunActive:      ui.NewSignal(false),
		updateAvail:    ui.NewSignal(""),
	}

	a.syncProfilesFromStore()
	a.refreshHelperStatus()
	svc.StartScheduler(func(msg string) {
		mygo.RunOnMain(func() {
			a.showToast(msg)
			a.syncProfilesFromStore()
		})
	})

	svc.Runtime.Subscribe(func(st adapter.EngineStatus) {
		mygo.RunOnMain(func() {
			a.applyEngineStatus(st)
		})
	})

	return a
}

// SetSilentStart configures whether the main window starts hidden in the menu bar / tray.
func (a *App) SetSilentStart(silent bool) {
	a.silentStart = silent
}

// Run starts the MyGo application loop.
func (a *App) Run() error {
	mygo.App.SetName("Fly")
	mygo.Use(mygoupdater.New(mygoupdater.Options{
		DisableAutomaticChecks: !a.svc.Store.Settings().AutoCheckUpdates,
	}))
	mygo.App.WhenReady(a.ready)
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		a.stopTrafficWatcher()
		a.svc.Shutdown()
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
	return mygo.App.Run()
}

// AppendLog safely updates the log view on the main thread.
func (a *App) AppendLog(line string) {
	mygo.RunOnMain(func() {
		logs := a.svc.Runtime.Engine().Logs()
		if len(logs) > 80 {
			logs = logs[len(logs)-80:]
		}
		if len(logs) == 0 {
			a.logText.Set(line)
			return
		}
		a.logText.Set(strings.Join(logs, "\n"))
	})
}

// showToast displays a lightweight non-intrusive status banner that auto-dismisses.
func (a *App) showToast(msg string) {
	a.toastText.Set(msg)
	a.toastMu.Lock()
	if a.toastTimer != nil {
		a.toastTimer.Stop()
	}
	a.toastTimer = time.AfterFunc(4500*time.Millisecond, func() {
		mygo.RunOnMain(func() {
			if a.toastText.Peek() == msg {
				a.toastText.Set("")
			}
		})
	})
	a.toastMu.Unlock()
}

func (a *App) ready() {
	// Confirm clean startup so MyGo's signed updater does not roll back this version.
	mygo.Updater.ConfirmStart()
	go updater.CleanLeftovers()
	mygoupdater.OnChange(func() {
		a.updateAvail.Set(mygoupdater.AvailableVersion())
	})
	mygoupdater.OnInstalled(func() {
		a.stopTrafficWatcher()
		a.svc.Shutdown()
	})
	mygo.App.OnOpenURL(a.handleOpenURL)
	if runtime.GOOS != "darwin" {
		_ = mygo.App.RegisterURLScheme("clash")
		_ = mygo.App.RegisterURLScheme("fly")
	}

	a.applyTheme(a.themeMode.Peek())
	a.isDark.Set(mygo.Theme.IsDark())
	mygo.Theme.OnUpdated(func() {
		a.isDark.Set(mygo.Theme.IsDark())
	})

	hideDock := a.svc.Store.Settings().HideDockIcon
	if runtime.GOOS == "darwin" {
		if hideDock {
			mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
		} else {
			_ = mygo.App.Dock.SetIcon(icons.AppIconPNG)
		}
	}

	trayPNG := icons.TrayColorPNG
	if runtime.GOOS == "darwin" {
		trayPNG = icons.TrayTemplatePNG
	}
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{
		Icon:           trayPNG,
		IconIsTemplate: runtime.GOOS == "darwin",
		ToolTip:        "Fly — 跨平台原生代理",
	})
	if err == nil {
		a.setupTray()
	}

	winOpts := mygo.WindowOptions{
		Title:          "Fly",
		Width:          1020,
		Height:         680,
		MinWidth:       860,
		MinHeight:      560,
		Hidden:         a.silentStart || hideDock,
		TitleBarStyle:  mygo.TitleBarHiddenInset,
		TitleBarHeight: 42,
		Content:        ui.View(a.view),
	}
	if runtime.GOOS == "darwin" {
		winOpts.Transparent = true
		winOpts.Vibrancy = mygo.VibrancySidebar
	}

	a.win = mygo.NewWindow(winOpts)
	_ = a.win.SetIcon(icons.AppIconPNG)
	a.win.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting && a.tray != nil {
			e.PreventDefault()
			a.win.Hide()
		}
	})

	a.initFlyout()
	a.updateTrayTooltip()

	if a.svc.Store.Settings().AutoConnect {
		a.toggleEngine()
	}
}

func (a *App) setupTray() {
	buildMenu := func() *mygo.Menu {
		l := a.lang.Peek()
		running := a.engineRunning.Peek()
		sysOn := a.sysProxyOn.Peek()
		curMode := a.proxyMode.Peek()

		toggleEngineLabel := i18n.T(l, "tray.start_core")
		if running {
			toggleEngineLabel = i18n.T(l, "tray.stop_core")
		}
		return mygo.NewMenu([]*mygo.MenuItem{
			{Label: i18n.T(l, "tray.show_main"), Click: func(*mygo.MenuItem, *mygo.Window) { a.showWindow() }},
			mygo.Separator(),
			{Label: toggleEngineLabel, Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleEngine() }},
			{
				Label:    i18n.T(l, "flyout.sysproxy"),
				Type:     mygo.MenuItemCheckbox,
				Checked:  sysOn,
				Disabled: !running && !sysOn,
				Click:    func(*mygo.MenuItem, *mygo.Window) { a.toggleSystemProxy() },
			},
			{
				Label: i18n.T(l, "mode.label"),
				Submenu: []*mygo.MenuItem{
					{
						Label:   i18n.T(l, "mode.rule"),
						Type:    mygo.MenuItemRadio,
						Checked: curMode == "rule",
						Click:   func(*mygo.MenuItem, *mygo.Window) { a.setProxyMode("rule") },
					},
					{
						Label:   i18n.T(l, "mode.global"),
						Type:    mygo.MenuItemRadio,
						Checked: curMode == "global",
						Click:   func(*mygo.MenuItem, *mygo.Window) { a.setProxyMode("global") },
					},
					{
						Label:   i18n.T(l, "mode.direct"),
						Type:    mygo.MenuItemRadio,
						Checked: curMode == "direct",
						Click:   func(*mygo.MenuItem, *mygo.Window) { a.setProxyMode("direct") },
					},
				},
			},
			mygo.Separator(),
			{Label: i18n.T(l, "action.copy_shell"), Click: func(*mygo.MenuItem, *mygo.Window) { a.copyShellProxyCmd() }},
			{Label: i18n.T(l, "profiles.update_all"), Click: func(*mygo.MenuItem, *mygo.Window) { a.refreshAllSubscriptions() }},
			{
				Label:    i18n.T(l, "action.close_conns"),
				Disabled: !running,
				Click:    func(*mygo.MenuItem, *mygo.Window) { a.closeAllConnections() },
			},
			mygo.Separator(),
			{
				Label: i18n.T(l, "settings.title") + "…",
				Click: func(*mygo.MenuItem, *mygo.Window) {
					a.activeTab.Set(tabSettings)
					a.showWindow()
				},
			},
			{Role: mygo.RoleQuit},
		})
	}

	if runtime.GOOS == "linux" {
		a.tray.SetMenu(buildMenu())
		a.tray.OnClick(a.toggleFlyout)
	} else {
		// Left-click opens the compact Quick Flyout panel; right-click opens the native menu.
		a.tray.OnClick(a.toggleFlyout)
		a.tray.OnRightClick(func() {
			if a.flyout != nil {
				a.flyout.Hide()
			}
			menu := buildMenu()
			a.tray.SetMenu(menu)
			defer a.tray.SetMenu(nil)
			a.tray.PopUpMenu()
		})
	}
}

func (a *App) showWindow() {
	if a.win != nil {
		a.win.Show()
	}
}

func (a *App) toggleWindow() {
	if a.win == nil {
		return
	}
	if a.win.IsVisible() {
		a.win.Hide()
	} else {
		a.win.Show()
	}
}

// --- Refined macOS Sequoia Design System ---
var (
	colorAccentTint   = s.RGBA(14, 165, 233, 0.13)
	colorAccentBorder = s.RGBA(14, 165, 233, 0.42)
	colorSuccessTint  = s.RGBA(34, 197, 94, 0.14)
	colorClear        = s.RGBA(0, 0, 0, 0)

	shellStyle = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill))

	// Translucent macOS vibrancy sidebar on darwin; solid subtle surface elsewhere.
	sidebarStyle = s.Of(
		s.Width(216), s.Height(s.Fill),
		s.PaddingTop(44), s.PaddingX(14), s.PaddingBottom(16),
		s.Gap(6),
		s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border),
	)

	contentPaneStyle = s.Of(
		s.Grow(1), s.Height(s.Fill),
		s.PaddingTop(26), s.PaddingX(28), s.PaddingBottom(20),
		s.Gap(16),
	)

	heroCardStyle = s.Of(
		s.Width(s.Fill), s.Padding(20), s.Radius(14), s.Gap(16),
	)

	cardStyle = s.Of(
		s.Width(s.Fill), s.Padding(18), s.Radius(13), s.Gap(12),
	)

	halfCardStyle = s.Of(
		s.Grow(1), s.Padding(18), s.Radius(13), s.Gap(10),
	)

	metricBoxStyle = s.Of(
		s.Grow(1), s.PaddingX(14), s.PaddingY(12), s.Radius(10), s.Gap(4),
	)

	navItemBase = s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill),
		s.PaddingX(11), s.PaddingY(8), s.Radius(8),
		s.Align(s.Center), s.Gap(9),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)

	profileCardBase = s.Of(
		s.Width(s.Fill), s.PaddingX(16), s.PaddingY(13), s.Radius(12),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12),
		s.BorderWidth(1),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)

	nodeRowStyle = s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill),
		s.PaddingX(14), s.PaddingY(10), s.Radius(8),
		s.Gap(10), s.Align(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)

	pillMuted = s.Of(
		s.PaddingX(8), s.PaddingY(3), s.Radius(6),
		s.FontSize(11), s.Background(s.Palette.Background),
		s.TextColor(s.Palette.TextMuted),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)

	pillAccentSoft = s.Of(
		s.PaddingX(8), s.PaddingY(3), s.Radius(6),
		s.FontSize(11), s.FontWeight(s.Semibold),
		s.Background(colorAccentTint), s.TextColor(s.Palette.Accent),
	)

	dangerBtnStyle = s.Of(s.TextColor(s.Palette.Danger), s.Cursor(s.CursorPointer))
	rowHStyle      = s.Of(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center))
	titleStyle     = s.Of(s.FontSize(22), s.FontWeight(s.Bold))
	secTitle       = s.Of(s.FontSize(14), s.FontWeight(s.Semibold))
	mutedStyle     = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	captionTiny    = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	iconNavStyle   = s.Of(s.Width(16), s.Height(16))
	toastBarStyle  = s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill),
		s.PaddingX(14), s.PaddingY(9), s.Radius(10),
		s.BorderWidth(1),
		s.Align(s.Center), s.Gap(8),
	)
)

func (a *App) view() {
	// Cross-platform native shortcuts (Cmd on macOS, Ctrl on Windows/Linux).
	ui.Shortcut(ui.Cmd, ui.KeyQ, mygo.App.Quit)
	ui.Shortcut(ui.Cmd, ui.KeyW, func() {
		if a.win != nil && a.tray != nil {
			a.win.Hide()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() { a.activeTab.Set(tabSettings) })
	ui.Shortcut(ui.Cmd, ui.Key1, func() { a.activeTab.Set(tabDashboard) })
	ui.Shortcut(ui.Cmd, ui.Key2, func() {
		a.activeTab.Set(tabProxies)
		if a.engineRunning.Peek() {
			a.refreshProxies()
		}
	})
	ui.Shortcut(ui.Cmd, ui.Key3, func() { a.activeTab.Set(tabProfiles) })
	ui.Shortcut(ui.Cmd, ui.Key4, func() { a.activeTab.Set(tabLogs) })
	ui.Shortcut(ui.Cmd, ui.Key5, func() { a.activeTab.Set(tabSettings) })
	ui.Shortcut(ui.Cmd, ui.KeyK, func() {
		a.activeTab.Set(tabProxies)
		if a.engineRunning.Peek() {
			a.refreshProxies()
		}
		if a.searchInput != nil {
			a.searchInput.Focus()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyR, func() {
		if a.engineRunning.Peek() {
			a.refreshProxies()
		}
		a.refreshHelperStatus()
	})

	ui.Row().Style(shellStyle).Children(func() {
		// Sidebar (frosted vibrancy on macOS)
		sbStyle := sidebarStyle
		if runtime.GOOS != "darwin" {
			sbStyle = s.Of(sidebarStyle, s.Background(s.Palette.Surface))
		}
		ui.Column().Style(sbStyle).Children(func() {
			// Brand Header (also acts as drag handle for hiddenInset titlebar)
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.PaddingX(4), s.PaddingBottom(10))).DragWindow().Children(func() {
				if a.logo != nil {
					ui.Image(a.logo).Style(s.Of(s.Width(34), s.Height(34), s.Radius(8)))
				}
				ui.Column().Style(s.Gap(1)).Children(func() {
					ui.Text("Fly").Style(s.Of(s.FontSize(17), s.FontWeight(s.Bold)))
					ui.Text(a.tr("brand.subtitle")).Style(captionTiny)
				})
			})

			a.navItem("nav.dashboard", tabDashboard, svgDashboard, nil)
			a.navItem("nav.proxies", tabProxies, svgProxies, nil)
			a.navItem("nav.profiles", tabProfiles, svgProfiles, func() string {
				return fmt.Sprintf("%d", a.profileCount.Get())
			})
			a.navItem("nav.logs", tabLogs, svgLogs, nil)
			a.navItem("nav.settings", tabSettings, svgSettings, nil)

			ui.Spacer()

			// Compact bottom status card (borderless tonal fill)
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(12), s.Radius(10), s.Gap(7),
				s.Background(a.tonalFill),
			)).Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7))).Children(func() {
					ui.Text("●").Style(s.Of(s.FontSize(9), s.TextColor(func() s.Color {
						if a.engineRunning.Get() {
							return s.Palette.Success
						}
						return s.Palette.TextMuted
					})))
					ui.Text(func() string {
						if a.engineRunning.Get() {
							return i18n.T(a.lang.Get(), "status.core_running")
						}
						return i18n.T(a.lang.Get(), "status.core_stopped")
					}).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold)))
				})
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7))).Children(func() {
					ui.Text("●").Style(s.Of(s.FontSize(9), s.TextColor(func() s.Color {
						if a.sysProxyOn.Get() {
							return a.accentFG()
						}
						return s.Palette.TextMuted
					})))
					ui.Text(func() string {
						if a.sysProxyOn.Get() {
							return i18n.T(a.lang.Get(), "status.sysproxy_on")
						}
						return i18n.T(a.lang.Get(), "status.sysproxy_off")
					}).Style(mutedStyle)
				})
			})
		})

		// Right Main Content Area (soft gallery canvas so white/dark cards float cleanly)
		ui.Column().Style(s.Of(contentPaneStyle, s.Background(a.canvasBg))).Children(func() {
			// Lightweight auto-dismissing feedback toast (only visible when non-empty)
			ui.Show(func() bool { return a.toastText.Get() != "" }, func() {
				ui.Row().Style(s.Of(
					toastBarStyle,
					s.Background(a.accentTint),
					s.BorderColor(a.accentBorder),
				)).Children(func() {
					ui.Text("●").Style(s.Of(s.FontSize(9), s.TextColor(a.accentFG)))
					ui.Text(a.toastText).Style(s.Of(s.Grow(1), s.FontSize(12), s.TextColor(s.Palette.Text)))
					ui.Text("✕").Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer), s.PaddingX(4))).OnClick(func() {
						a.toastText.Set("")
					})
				})
			})

			ui.Show(func() bool { return a.activeTab.Get() == tabDashboard }, a.dashboardView)
			ui.Show(func() bool { return a.activeTab.Get() == tabProxies }, a.proxiesView)
			ui.Show(func() bool { return a.activeTab.Get() == tabProfiles }, a.profilesView)
			ui.Show(func() bool { return a.activeTab.Get() == tabLogs }, a.logsView)
			ui.Show(func() bool { return a.activeTab.Get() == tabSettings }, a.settingsView)
		})
	})
}

func (a *App) navItem(labelKey, tab string, svg *ui.SVG, badgeFn func() string) {
	isActive := func() bool { return a.activeTab.Get() == tab }
	ui.Row().Style(s.Of(
		navItemBase,
		s.Background(func() s.Color {
			if isActive() {
				return a.accentTint()
			}
			return colorClear
		}),
		s.TextColor(func() s.Color {
			if isActive() {
				return a.accentFG()
			}
			return s.Palette.Text
		}),
	)).OnClick(func() {
		a.activeTab.Set(tab)
		if tab == tabProxies && a.engineRunning.Peek() {
			a.refreshProxies()
		}
	}).Children(func() {
		ui.Icon(svg).Style(iconNavStyle)
		ui.Text(a.tr(labelKey)).Style(s.Of(s.Grow(1), s.FontSize(13), s.FontWeight(s.Semibold)))
		if badgeFn != nil {
			ui.Text(badgeFn).Style(s.Of(
				s.PaddingX(7), s.PaddingY(2), s.Radius(10), s.FontSize(11), s.FontWeight(s.Semibold),
				s.Background(func() s.Color {
					if isActive() {
						return a.accentFG()
					}
					return s.Palette.Surface
				}),
				s.TextColor(func() s.Color {
					if isActive() {
						return s.Palette.AccentText
					}
					return s.Palette.TextMuted
				}),
			))
		}
	})
}
