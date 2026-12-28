package mobile

import s "github.com/egoist/mygo/style"

// accentPreset defines a full Material You (Material 3 Dynamic Color) tonal palette
// so switching themes harmoniously shifts the ENTIRE app: background, nav bar,
// cards, tonal containers, borders, and accents in both Light and Dark mode.
type accentPreset struct {
	ID     string
	Swatch s.Color

	// Light mode Material You tonal surfaces & accents
	LightSurface       s.Color
	LightCard          s.Color
	LightContainerHigh s.Color
	LightHeroBg        s.Color
	LightNavBar        s.Color
	LightOutline       s.Color
	LightPrimary       s.Color
	LightPrimaryCont   s.Color
	LightOnPrimaryCont s.Color

	// Dark mode Material You tonal surfaces & accents
	DarkSurface       s.Color
	DarkCard          s.Color
	DarkContainerHigh s.Color
	DarkHeroBg        s.Color
	DarkNavBar        s.Color
	DarkOutline       s.Color
	DarkPrimary       s.Color
	DarkPrimaryCont   s.Color
	DarkOnPrimaryCont s.Color
}

// 4 curated Material You tonal themes for Android Light & Dark surfaces.
var mobileAccents = []accentPreset{
	{
		ID:                 "blue",
		Swatch:             s.RGB(0x1A, 0x73, 0xE8),
		LightSurface:       s.RGB(0xF3, 0xF7, 0xFD),
		LightCard:          s.RGB(0xFF, 0xFF, 0xFF),
		LightContainerHigh: s.RGB(0xE6, 0xEE, 0xFA),
		LightHeroBg:        s.RGB(0xEA, 0xF2, 0xFE),
		LightNavBar:        s.RGB(0xE9, 0xF0, 0xFB),
		LightOutline:       s.RGB(0xD3, 0xDF, 0xF2),
		LightPrimary:       s.RGB(0x1A, 0x73, 0xE8),
		LightPrimaryCont:   s.RGB(0xD3, 0xE3, 0xFD),
		LightOnPrimaryCont: s.RGB(0x04, 0x1E, 0x49),

		DarkSurface:       s.RGB(0x0E, 0x13, 0x1B),
		DarkCard:          s.RGB(0x16, 0x1D, 0x28),
		DarkContainerHigh: s.RGB(0x20, 0x29, 0x38),
		DarkHeroBg:        s.RGB(0x18, 0x24, 0x36),
		DarkNavBar:        s.RGB(0x13, 0x1A, 0x24),
		DarkOutline:       s.RGB(0x2A, 0x36, 0x4A),
		DarkPrimary:       s.RGB(0x8A, 0xB4, 0xF8),
		DarkPrimaryCont:   s.RGB(0x00, 0x4A, 0x77),
		DarkOnPrimaryCont: s.RGB(0xC2, 0xE7, 0xFF),
	},
	{
		ID:                 "emerald",
		Swatch:             s.RGB(0x1E, 0x8E, 0x3E),
		LightSurface:       s.RGB(0xF1, 0xF8, 0xF4),
		LightCard:          s.RGB(0xFF, 0xFF, 0xFF),
		LightContainerHigh: s.RGB(0xE2, 0xF1, 0xE8),
		LightHeroBg:        s.RGB(0xE5, 0xF5, 0xEC),
		LightNavBar:        s.RGB(0xE6, 0xF3, 0xEB),
		LightOutline:       s.RGB(0xCB, 0xE3, 0xD4),
		LightPrimary:       s.RGB(0x14, 0x7D, 0x42),
		LightPrimaryCont:   s.RGB(0xC4, 0xEA, 0xD2),
		LightOnPrimaryCont: s.RGB(0x07, 0x27, 0x11),

		DarkSurface:       s.RGB(0x0D, 0x15, 0x11),
		DarkCard:          s.RGB(0x15, 0x21, 0x1B),
		DarkContainerHigh: s.RGB(0x1E, 0x2E, 0x25),
		DarkHeroBg:        s.RGB(0x15, 0x29, 0x1F),
		DarkNavBar:        s.RGB(0x11, 0x1C, 0x16),
		DarkOutline:       s.RGB(0x28, 0x3E, 0x32),
		DarkPrimary:       s.RGB(0x81, 0xC9, 0x95),
		DarkPrimaryCont:   s.RGB(0x0F, 0x52, 0x23),
		DarkOnPrimaryCont: s.RGB(0xC4, 0xEE, 0xD0),
	},
	{
		ID:                 "violet",
		Swatch:             s.RGB(0x67, 0x50, 0xA4),
		LightSurface:       s.RGB(0xF7, 0xF3, 0xFC),
		LightCard:          s.RGB(0xFF, 0xFF, 0xFF),
		LightContainerHigh: s.RGB(0xEC, 0xE5, 0xF8),
		LightHeroBg:        s.RGB(0xF0, 0xE8, 0xFC),
		LightNavBar:        s.RGB(0xEF, 0xE8, 0xFA),
		LightOutline:       s.RGB(0xDC, 0xD2, 0xEE),
		LightPrimary:       s.RGB(0x67, 0x50, 0xA4),
		LightPrimaryCont:   s.RGB(0xE8, 0xDC, 0xFF),
		LightOnPrimaryCont: s.RGB(0x21, 0x00, 0x5D),

		DarkSurface:       s.RGB(0x14, 0x10, 0x1C),
		DarkCard:          s.RGB(0x1D, 0x18, 0x28),
		DarkContainerHigh: s.RGB(0x28, 0x22, 0x37),
		DarkHeroBg:        s.RGB(0x25, 0x1D, 0x38),
		DarkNavBar:        s.RGB(0x19, 0x14, 0x23),
		DarkOutline:       s.RGB(0x38, 0x2F, 0x4D),
		DarkPrimary:       s.RGB(0xD0, 0xBC, 0xFF),
		DarkPrimaryCont:   s.RGB(0x4F, 0x37, 0x8B),
		DarkOnPrimaryCont: s.RGB(0xEA, 0xDD, 0xFF),
	},
	{
		ID:                 "slate",
		Swatch:             s.RGB(0x47, 0x55, 0x69),
		LightSurface:       s.RGB(0xF4, 0xF5, 0xF7),
		LightCard:          s.RGB(0xFF, 0xFF, 0xFF),
		LightContainerHigh: s.RGB(0xE8, 0xEB, 0xEF),
		LightHeroBg:        s.RGB(0xEC, 0xEF, 0xF3),
		LightNavBar:        s.RGB(0xEB, 0xEE, 0xF2),
		LightOutline:       s.RGB(0xD7, 0xDC, 0xE3),
		LightPrimary:       s.RGB(0x3B, 0x48, 0x59),
		LightPrimaryCont:   s.RGB(0xDD, 0xE3, 0xEC),
		LightOnPrimaryCont: s.RGB(0x0F, 0x17, 0x2A),

		DarkSurface:       s.RGB(0x12, 0x14, 0x17),
		DarkCard:          s.RGB(0x1B, 0x1E, 0x23),
		DarkContainerHigh: s.RGB(0x25, 0x2A, 0x31),
		DarkHeroBg:        s.RGB(0x20, 0x25, 0x2C),
		DarkNavBar:        s.RGB(0x17, 0x1A, 0x1E),
		DarkOutline:       s.RGB(0x32, 0x38, 0x42),
		DarkPrimary:       s.RGB(0xCB, 0xD5, 0xE1),
		DarkPrimaryCont:   s.RGB(0x33, 0x41, 0x55),
		DarkOnPrimaryCont: s.RGB(0xF1, 0xF5, 0xF9),
	},
}

func resolveMobileAccent(id string) accentPreset {
	for _, p := range mobileAccents {
		if p.ID == id {
			return p
		}
	}
	return mobileAccents[0]
}

// --- Material You Dynamic Surface Tokens ---

func (a *App) surfaceBg() s.Color {
	p := resolveMobileAccent(a.accent.Get())
	if a.isDark.Get() {
		return p.DarkSurface
	}
	return p.LightSurface
}

func (a *App) surfaceContainer() s.Color {
	p := resolveMobileAccent(a.accent.Get())
	if a.isDark.Get() {
		return p.DarkCard
	}
	return p.LightCard
}

func (a *App) surfaceContainerHigh() s.Color {
	p := resolveMobileAccent(a.accent.Get())
	if a.isDark.Get() {
		return p.DarkContainerHigh
	}
	return p.LightContainerHigh
}

func (a *App) heroBg() s.Color {
	p := resolveMobileAccent(a.accent.Get())
	if a.isDark.Get() {
		return p.DarkHeroBg
	}
	return p.LightHeroBg
}

func (a *App) navBarBg() s.Color {
	p := resolveMobileAccent(a.accent.Get())
	if a.isDark.Get() {
		return p.DarkNavBar
	}
	return p.LightNavBar
}

func (a *App) outlineVariant() s.Color {
	p := resolveMobileAccent(a.accent.Get())
	if a.isDark.Get() {
		return p.DarkOutline
	}
	return p.LightOutline
}

func (a *App) accentPrimary() s.Color {
	p := resolveMobileAccent(a.accent.Get())
	if a.isDark.Get() {
		return p.DarkPrimary
	}
	return p.LightPrimary
}

func (a *App) accentContainer() s.Color {
	p := resolveMobileAccent(a.accent.Get())
	if a.isDark.Get() {
		return p.DarkPrimaryCont
	}
	return p.LightPrimaryCont
}

func (a *App) accentOnContainer() s.Color {
	p := resolveMobileAccent(a.accent.Get())
	if a.isDark.Get() {
		return p.DarkOnPrimaryCont
	}
	return p.LightOnPrimaryCont
}

func (a *App) onPrimary() s.Color {
	if a.isDark.Get() {
		return s.RGB(0x0B, 0x12, 0x20)
	}
	return s.RGB(0xFF, 0xFF, 0xFF)
}

func (a *App) connectedContainer() s.Color {
	if a.isDark.Get() {
		return s.RGB(0x0F, 0x3D, 0x27)
	}
	return s.RGB(0xD8, 0xF3, 0xE2)
}

func (a *App) connectedOnContainer() s.Color {
	if a.isDark.Get() {
		return s.RGB(0x86, 0xEF, 0xAC)
	}
	return s.RGB(0x0B, 0x5D, 0x2B)
}

func (a *App) m3Card() s.Attr {
	return s.Of(
		s.Background(a.surfaceContainer),
		s.BorderWidth(1),
		s.BorderColor(a.outlineVariant),
	)
}

func (a *App) m3HeroSurface() s.Attr {
	return s.Of(
		s.Background(a.heroBg),
		s.BorderWidth(1),
		s.BorderColor(a.outlineVariant),
	)
}
