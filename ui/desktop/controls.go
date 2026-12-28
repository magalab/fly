package desktop

import (
	"context"
	"fmt"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/magalab/fly/internal/i18n"
)

func (a *App) tr(key string) func() string {
	return func() string {
		return i18n.T(a.lang.Get(), key)
	}
}

// iconBtn renders a clean, borderless macOS ghost icon button with localized hover tooltip.
func (a *App) iconBtn(svg *ui.SVG, tipKey string, danger bool, onClick func()) {
	fg := s.Palette.TextMuted
	if danger {
		fg = s.Palette.Danger
	}
	ui.Row().Style(s.Of(
		s.Width(28), s.Height(28), s.Radius(7),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(colorClear),
		s.TextColor(fg),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)).Tooltip(a.tr(tipKey)).OnClick(onClick).Children(func() {
		ui.Icon(svg).Style(s.Of(s.Width(15), s.Height(15)))
	})
}

// segIconItem renders an icon-only item inside a macOS segmented control track with tooltip.
func (a *App) segIconItem(svg *ui.SVG, tipKey string, selected func() bool, onClick func()) {
	ui.Row().Style(s.Of(
		s.PaddingX(12), s.PaddingY(5), s.Radius(6),
		s.Align(s.Center), s.Justify(s.Center),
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
	)).Tooltip(a.tr(tipKey)).OnClick(onClick).Children(func() {
		ui.Icon(svg).Style(s.Of(s.Width(15), s.Height(15)))
	})
}

// segItem renders one item inside a native-looking macOS segmented control track.
func (a *App) segItem(label any, selected func() bool, onClick func()) {
	var textEl ui.Element
	switch v := label.(type) {
	case string:
		textEl = ui.Text(v)
	case func() string:
		textEl = ui.Text(v)
	default:
		textEl = ui.Text(fmt.Sprint(v))
	}
	textEl.Style(s.Of(
		s.PaddingX(12), s.PaddingY(5), s.Radius(6),
		s.FontSize(12), s.FontWeight(s.Semibold),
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
	)).OnClick(onClick)
}

// toggleIconBtn renders a 30x30 toggleable icon button highlighted in accent color when active.
func (a *App) toggleIconBtn(svg *ui.SVG, tipKey string, state *ui.Signal[bool]) {
	ui.Row().Style(s.Of(
		s.Width(30), s.Height(30), s.Radius(8),
		s.Align(s.Center), s.Justify(s.Center),
		s.BorderWidth(1), s.Cursor(s.CursorPointer),
		s.Background(func() s.Color {
			if state.Get() {
				return a.accentTint()
			}
			return s.Palette.Background
		}),
		s.BorderColor(func() s.Color {
			if state.Get() {
				return a.accentBorder()
			}
			return s.Palette.Border
		}),
		s.TextColor(func() s.Color {
			if state.Get() {
				return a.accentFG()
			}
			return s.Palette.TextMuted
		}),
	)).Tooltip(a.tr(tipKey)).OnClick(func() {
		state.Set(!state.Peek())
	}).Children(func() {
		ui.Icon(svg).Style(s.Of(s.Width(14), s.Height(14)))
	})
}

// copyShellProxyCmd copies an OS-native terminal proxy export command to the clipboard.
func (a *App) copyShellProxyCmd() {
	port := a.svc.Store.Settings().MixedPort
	var cmd string
	if runtime.GOOS == "windows" {
		cmd = fmt.Sprintf(`$env:HTTPS_PROXY="http://127.0.0.1:%d"; $env:HTTP_PROXY="http://127.0.0.1:%d"; $env:ALL_PROXY="socks5://127.0.0.1:%d"`, port, port, port)
	} else {
		cmd = fmt.Sprintf("export https_proxy=http://127.0.0.1:%d http_proxy=http://127.0.0.1:%d all_proxy=socks5://127.0.0.1:%d", port, port, port)
	}
	mygo.Clipboard.WriteText(cmd)
	a.showToast(i18n.T(a.lang.Peek(), "action.copy_shell") + " ✓")
}

func (a *App) closeAllConnections() {
	if !a.engineRunning.Peek() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		err := a.svc.Runtime.Engine().CloseAllConnections(ctx)
		mygo.RunOnMain(func() {
			if err != nil {
				a.showToast("断开连接失败: " + err.Error())
				return
			}
			a.conns.Set(nil)
			a.showToast(i18n.T(a.lang.Peek(), "action.close_conns") + " ✓")
		})
	}()
}

func (a *App) refreshConnections() {
	if !a.engineRunning.Peek() {
		a.conns.Set(nil)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		list, err := a.svc.Runtime.Engine().GetConnections(ctx)
		if err != nil {
			return
		}
		mygo.RunOnMain(func() {
			a.conns.Set(list)
		})
	}()
}

func (a *App) closeConnection(id string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		if err := a.svc.Runtime.Engine().CloseConnection(ctx, id); err == nil {
			a.refreshConnections()
		}
	}()
}

func (a *App) updateTrayTooltip() {
	if a.tray == nil {
		return
	}
	l := a.lang.Peek()
	if !a.engineRunning.Peek() {
		a.tray.SetToolTip("Fly · " + i18n.T(l, "status.core_stopped"))
		return
	}
	modeLabel := i18n.T(l, "mode."+a.proxyMode.Peek())
	node := a.selectedNode.Peek()
	if node != "" {
		a.tray.SetToolTip(fmt.Sprintf("Fly · %s (%s · %s)", i18n.T(l, "status.core_running"), modeLabel, node))
	} else {
		a.tray.SetToolTip(fmt.Sprintf("Fly · %s (%s)", i18n.T(l, "status.core_running"), modeLabel))
	}
}

// primaryIconBtn renders a 30x30 accent-filled icon-only button with localized hover tooltip.
func (a *App) primaryIconBtn(svg *ui.SVG, tipKey string, onClick func()) {
	ui.Row().Style(s.Of(
		s.Width(30), s.Height(30), s.Radius(8),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(a.accentFG),
		s.TextColor(s.Palette.AccentText),
		s.Cursor(s.CursorPointer),
	)).Tooltip(a.tr(tipKey)).OnClick(onClick).Children(func() {
		ui.Icon(svg).Style(s.Of(s.Width(15), s.Height(15)))
	})
}

// actionBtn renders a sleek icon + short label button (used only for conflict choices where clarity is critical).
func (a *App) actionBtn(svg *ui.SVG, labelKey string, primary bool, onClick func()) {
	base := s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(6),
		s.PaddingX(12), s.PaddingY(6), s.Radius(8),
		s.BorderWidth(1), s.Cursor(s.CursorPointer),
	)
	if primary {
		base = s.Of(
			base,
			s.Background(a.accentFG),
			s.BorderColor(a.accentFG),
			s.TextColor(s.Palette.AccentText),
		)
	} else {
		base = s.Of(
			base,
			s.Background(s.Palette.Surface),
			s.BorderColor(s.Palette.Border),
			s.TextColor(s.Palette.Text),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		)
	}
	ui.Row().Style(base).OnClick(onClick).Children(func() {
		ui.Icon(svg).Style(s.Of(s.Width(14), s.Height(14)))
		ui.Text(a.tr(labelKey)).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold)))
	})
}

func (a *App) choicePill(label any, selected func() bool, onClick func()) {
	var textEl ui.Element
	switch v := label.(type) {
	case string:
		textEl = ui.Text(v)
	case func() string:
		textEl = ui.Text(v)
	default:
		textEl = ui.Text(fmt.Sprint(v))
	}
	textEl.Style(s.Of(
		s.PaddingX(12), s.PaddingY(6), s.Radius(8), s.FontSize(12), s.FontWeight(s.Semibold),
		s.BorderWidth(1), s.Cursor(s.CursorPointer),
		s.BorderColor(func() s.Color {
			if selected() {
				return a.accentBorder()
			}
			return s.Palette.Border
		}),
		s.Background(func() s.Color {
			if selected() {
				return a.accentTint()
			}
			return s.Palette.Background
		}),
		s.TextColor(func() s.Color {
			if selected() {
				return a.accentFG()
			}
			return s.Palette.Text
		}),
	)).OnClick(onClick)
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

func (a *App) setAccent(id string) {
	a.accent.Set(id)
	st := a.svc.Store.Settings()
	st.Accent = id
	_ = a.svc.Store.UpdateSettings(st)
}

func (a *App) setProxyMode(mode string) {
	a.proxyMode.Set(mode)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		err := a.svc.SetProxyMode(ctx, mode)
		mygo.RunOnMain(func() {
			if err != nil {
				a.showToast("模式切换失败: " + err.Error())
				return
			}
			a.updateTrayTooltip()
			if a.engineRunning.Peek() {
				a.refreshProxies()
			}
		})
	}()
}

// modeSwitcher renders a sleek macOS segmented control for Rule / Global / Direct.
func (a *App) modeSwitcher() {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Padding(3), s.Radius(9), s.Gap(2),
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
			a.segItem(a.tr(k), func() bool { return a.proxyMode.Get() == m }, func() { a.setProxyMode(m) })
		}
	})
}

func (a *App) setLanguage(lang string) {
	a.lang.Set(lang)
	st := a.svc.Store.Settings()
	st.Language = lang
	_ = a.svc.Store.UpdateSettings(st)
}

// --- Actions ---
