package desktop

import s "github.com/egoist/mygo/style"

// AccentPreset defines a curated accent theme with distinct Light and Dark
// color ramps so contrast, legibility, and macOS vibrancy look refined in both modes.
type AccentPreset struct {
	ID       string
	LabelKey string
	// Light mode: slightly deeper, richer hue for crisp WCAG AA+ contrast on light surfaces.
	LightFG     s.Color
	LightTint   s.Color
	LightBorder s.Color
	// Dark mode: brighter, more luminous hue that pops cleanly on dark charcoal surfaces.
	DarkFG     s.Color
	DarkTint   s.Color
	DarkBorder s.Color
	// Swatch dot color shown in the Settings picker.
	Swatch s.Color
}

var accentPresets = []AccentPreset{
	{
		ID:          "sky",
		LabelKey:    "accent.sky",
		LightFG:     s.RGBA(2, 132, 199, 1.0),   // #0284C7
		LightTint:   s.RGBA(14, 165, 233, 0.11), // soft sky wash
		LightBorder: s.RGBA(2, 132, 199, 0.36),
		DarkFG:      s.RGBA(56, 189, 248, 1.0), // #38BDF8
		DarkTint:    s.RGBA(56, 189, 248, 0.18),
		DarkBorder:  s.RGBA(56, 189, 248, 0.48),
		Swatch:      s.RGBA(14, 165, 233, 1.0),
	},
	{
		ID:          "indigo",
		LabelKey:    "accent.indigo",
		LightFG:     s.RGBA(79, 70, 229, 1.0), // #4F46E5
		LightTint:   s.RGBA(99, 102, 241, 0.11),
		LightBorder: s.RGBA(79, 70, 229, 0.36),
		DarkFG:      s.RGBA(129, 140, 248, 1.0), // #818CF8
		DarkTint:    s.RGBA(129, 140, 248, 0.20),
		DarkBorder:  s.RGBA(129, 140, 248, 0.48),
		Swatch:      s.RGBA(99, 102, 241, 1.0),
	},
	{
		ID:          "emerald",
		LabelKey:    "accent.emerald",
		LightFG:     s.RGBA(5, 150, 105, 1.0), // #059669
		LightTint:   s.RGBA(16, 185, 129, 0.11),
		LightBorder: s.RGBA(5, 150, 105, 0.36),
		DarkFG:      s.RGBA(52, 211, 153, 1.0), // #34D399
		DarkTint:    s.RGBA(52, 211, 153, 0.18),
		DarkBorder:  s.RGBA(52, 211, 153, 0.46),
		Swatch:      s.RGBA(16, 185, 129, 1.0),
	},
	{
		ID:          "amber",
		LabelKey:    "accent.amber",
		LightFG:     s.RGBA(217, 119, 6, 1.0), // #D97706
		LightTint:   s.RGBA(245, 158, 11, 0.12),
		LightBorder: s.RGBA(217, 119, 6, 0.38),
		DarkFG:      s.RGBA(251, 191, 36, 1.0), // #FBBF24
		DarkTint:    s.RGBA(251, 191, 36, 0.18),
		DarkBorder:  s.RGBA(251, 191, 36, 0.46),
		Swatch:      s.RGBA(245, 158, 11, 1.0),
	},
	{
		ID:          "rose",
		LabelKey:    "accent.rose",
		LightFG:     s.RGBA(225, 29, 72, 1.0), // #E11D48
		LightTint:   s.RGBA(244, 63, 94, 0.11),
		LightBorder: s.RGBA(225, 29, 72, 0.36),
		DarkFG:      s.RGBA(251, 113, 133, 1.0), // #FB7185
		DarkTint:    s.RGBA(251, 113, 133, 0.19),
		DarkBorder:  s.RGBA(251, 113, 133, 0.48),
		Swatch:      s.RGBA(244, 63, 94, 1.0),
	},
	{
		ID:          "graphite",
		LabelKey:    "accent.graphite",
		LightFG:     s.RGBA(51, 65, 85, 1.0), // #334155
		LightTint:   s.RGBA(71, 85, 105, 0.10),
		LightBorder: s.RGBA(71, 85, 105, 0.35),
		DarkFG:      s.RGBA(203, 213, 225, 1.0), // #CBD5E1
		DarkTint:    s.RGBA(148, 163, 184, 0.18),
		DarkBorder:  s.RGBA(148, 163, 184, 0.44),
		Swatch:      s.RGBA(100, 116, 139, 1.0),
	},
}

func presetByID(id string) AccentPreset {
	for _, p := range accentPresets {
		if p.ID == id {
			return p
		}
	}
	return accentPresets[0]
}

func (a *App) accentFG() s.Color {
	p := presetByID(a.accent.Get())
	if a.isDark.Get() {
		return p.DarkFG
	}
	return p.LightFG
}

func (a *App) accentTint() s.Color {
	p := presetByID(a.accent.Get())
	if a.isDark.Get() {
		return p.DarkTint
	}
	return p.LightTint
}

func (a *App) accentBorder() s.Color {
	p := presetByID(a.accent.Get())
	if a.isDark.Get() {
		return p.DarkBorder
	}
	return p.LightBorder
}

// --- Adaptive Surface Hierarchy (Apple Sequoia / Linear aesthetic) ---

func (a *App) canvasBg() s.Color {
	if a.isDark.Get() {
		return s.RGBA(20, 21, 24, 1.0) // #141518
	}
	return s.RGBA(245, 246, 248, 1.0) // #F5F6F8
}

func (a *App) cardBg() s.Color {
	if a.isDark.Get() {
		return s.RGBA(30, 32, 37, 1.0) // #1E2025
	}
	return s.RGBA(255, 255, 255, 1.0) // #FFFFFF
}

func (a *App) hairline() s.Color {
	if a.isDark.Get() {
		return s.RGBA(255, 255, 255, 0.075)
	}
	return s.RGBA(0, 0, 0, 0.065)
}

func (a *App) tonalFill() s.Color {
	if a.isDark.Get() {
		return s.RGBA(255, 255, 255, 0.05)
	}
	return s.RGBA(0, 0, 0, 0.035)
}

func (a *App) segmentTrack() s.Color {
	if a.isDark.Get() {
		return s.RGBA(255, 255, 255, 0.07)
	}
	return s.RGBA(0, 0, 0, 0.055)
}

func (a *App) segmentThumb() s.Color {
	if a.isDark.Get() {
		return s.RGBA(46, 49, 57, 1.0)
	}
	return s.RGBA(255, 255, 255, 1.0)
}

func (a *App) cardSurface() s.Attr {
	return s.Of(
		s.Background(a.cardBg),
		s.BorderWidth(1), s.BorderColor(a.hairline),
		s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 4, Color: s.RGBA(0, 0, 0, 0.045)}),
	)
}
