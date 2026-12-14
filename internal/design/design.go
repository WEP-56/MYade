// Package design carries the visual language of MYade: the theme palettes,
// the appearance settings and every colour and shadow they derive.
package design

import (
	s "github.com/egoist/mygo/style"
)

// Fixed geometry of the design: 13px curvature and a 7px gap between panes.
const (
	RadiusPane    = 13
	RadiusCard    = 10
	RadiusControl = 8
	RadiusSm      = 6
	PaneGap       = 7

	// shadowDepth is fixed at its fullest setting.
	shadowDepth = 1.8

	baseFontSize = 14
)

type ThemeID string

const (
	MicaLight    ThemeID = "mica-light"
	WarmPaper    ThemeID = "warm-paper"
	SkyMist      ThemeID = "sky-mist"
	SlateDark    ThemeID = "slate-dark"
	ObsidianDark ThemeID = "obsidian-dark"
	DeepOcean    ThemeID = "deep-ocean"
)

type Material string

const (
	MaterialMica  Material = "mica"
	MaterialSolid Material = "solid"
	MaterialDots  Material = "dots"
)

type FontScale string

const (
	FontCompact FontScale = "compact"
	FontNormal  FontScale = "normal"
	FontRelaxed FontScale = "relaxed"
)

type MonoFont string

const (
	MonoJetBrains MonoFont = "jetbrains"
	MonoCascadia  MonoFont = "cascadia"
	MonoConsolas  MonoFont = "consolas"
)

// Palette is one theme preset, before the accent and the ambient tint mix
// into it.
type Palette struct {
	ID     ThemeID
	Name   string
	Hint   string
	IsDark bool

	Shell, PaneSide, PaneMain, Surface, SurfaceAlt, SurfaceHover s.Color
	Sunken, ActiveRow, UserBubble, CodeBg                        s.Color
	TextPrimary, TextSecondary, TextMuted                        s.Color

	ShadowRGB       [3]uint8
	ShadowBaseAlpha float32
	InnerLightAlpha float32

	DotColor, CanvasDot, Backdrop s.Color
	PreviewSwatches               [3]s.Color
}

func hex(v string) s.Color { return s.Hex(v) }

// Palettes are the six presets, in the order the settings page lists them.
var Palettes = map[ThemeID]Palette{
	MicaLight: {
		ID: MicaLight, Name: "晨雾白", Hint: "清透柔和，像刚擦净的毛玻璃窗",
		Shell: hex("#e4e8f0"), PaneSide: hex("#f1f4f8"), PaneMain: hex("#fafbfd"),
		Surface: hex("#ffffff"), SurfaceAlt: hex("#e9edf4"), SurfaceHover: hex("#e1e6f0"),
		Sunken: hex("#e6ebf2"), ActiveRow: hex("#ffffff"), UserBubble: hex("#edf2fb"),
		CodeBg:      hex("#f0f3f8"),
		TextPrimary: hex("#171b24"), TextSecondary: hex("#545f70"), TextMuted: hex("#8691a2"),
		ShadowRGB: [3]uint8{15, 23, 42}, ShadowBaseAlpha: 1, InnerLightAlpha: 0.85,
		DotColor: s.RGBA(23, 27, 36, 0.085), CanvasDot: s.RGBA(23, 27, 36, 0.11),
		Backdrop:        s.RGBA(15, 23, 42, 0.24),
		PreviewSwatches: [3]s.Color{hex("#e4e8f0"), hex("#f1f4f8"), hex("#ffffff")},
	},
	WarmPaper: {
		ID: WarmPaper, Name: "暖砂纸", Hint: "低蓝光纸感，写到半夜也不刺眼",
		Shell: hex("#e8e3da"), PaneSide: hex("#f4f0ea"), PaneMain: hex("#fcfaf7"),
		Surface: hex("#fffefb"), SurfaceAlt: hex("#ece6dc"), SurfaceHover: hex("#e4ddd2"),
		Sunken: hex("#eae4db"), ActiveRow: hex("#fffefb"), UserBubble: hex("#f2ece2"),
		CodeBg:      hex("#f2ede6"),
		TextPrimary: hex("#231f1a"), TextSecondary: hex("#655c52"), TextMuted: hex("#968d82"),
		ShadowRGB: [3]uint8{58, 43, 26}, ShadowBaseAlpha: 1.05, InnerLightAlpha: 0.88,
		DotColor: s.RGBA(58, 43, 26, 0.09), CanvasDot: s.RGBA(58, 43, 26, 0.12),
		Backdrop:        s.RGBA(35, 28, 20, 0.25),
		PreviewSwatches: [3]s.Color{hex("#e8e3da"), hex("#f4f0ea"), hex("#fffefb")},
	},
	SkyMist: {
		ID: SkyMist, Name: "晴空青", Hint: "微凉的氧气感，适合夏天敲代码",
		Shell: hex("#dfeaee"), PaneSide: hex("#eef4f7"), PaneMain: hex("#f9fcfd"),
		Surface: hex("#ffffff"), SurfaceAlt: hex("#e4eef2"), SurfaceHover: hex("#dbe7ec"),
		Sunken: hex("#e2ecf0"), ActiveRow: hex("#ffffff"), UserBubble: hex("#e7f2f8"),
		CodeBg:      hex("#ebf2f5"),
		TextPrimary: hex("#152028"), TextSecondary: hex("#50626e"), TextMuted: hex("#8295a2"),
		ShadowRGB: [3]uint8{14, 34, 48}, ShadowBaseAlpha: 1.02, InnerLightAlpha: 0.88,
		DotColor: s.RGBA(14, 34, 48, 0.085), CanvasDot: s.RGBA(14, 34, 48, 0.11),
		Backdrop:        s.RGBA(14, 34, 48, 0.24),
		PreviewSwatches: [3]s.Color{hex("#dfeaee"), hex("#eef4f7"), hex("#ffffff")},
	},
	SlateDark: {
		ID: SlateDark, Name: "暮色灰", Hint: "Windows 11 深色 Mica 的温柔版本", IsDark: true,
		Shell: hex("#13161d"), PaneSide: hex("#1b2029"), PaneMain: hex("#202631"),
		Surface: hex("#282f3c"), SurfaceAlt: hex("#232935"), SurfaceHover: hex("#2f3747"),
		Sunken: hex("#161a22"), ActiveRow: hex("#2b3342"), UserBubble: hex("#29344a"),
		CodeBg:      hex("#171b24"),
		TextPrimary: hex("#eef2f7"), TextSecondary: hex("#a4afc0"), TextMuted: hex("#6d788b"),
		ShadowRGB: [3]uint8{0, 0, 0}, ShadowBaseAlpha: 3.1, InnerLightAlpha: 0.065,
		DotColor: s.RGBA(238, 242, 247, 0.065), CanvasDot: s.RGBA(238, 242, 247, 0.1),
		Backdrop:        s.RGBA(5, 7, 12, 0.5),
		PreviewSwatches: [3]s.Color{hex("#13161d"), hex("#1b2029"), hex("#282f3c")},
	},
	ObsidianDark: {
		ID: ObsidianDark, Name: "午夜墨", Hint: "沉稳深邃，给 OLED 屏幕省点电", IsDark: true,
		Shell: hex("#0b0c0f"), PaneSide: hex("#13151a"), PaneMain: hex("#181a20"),
		Surface: hex("#21242c"), SurfaceAlt: hex("#1b1e25"), SurfaceHover: hex("#282c36"),
		Sunken: hex("#0f1115"), ActiveRow: hex("#252933"), UserBubble: hex("#242834"),
		CodeBg:      hex("#111318"),
		TextPrimary: hex("#f2f4f7"), TextSecondary: hex("#9ca3b0"), TextMuted: hex("#646b78"),
		ShadowRGB: [3]uint8{0, 0, 0}, ShadowBaseAlpha: 3.8, InnerLightAlpha: 0.07,
		DotColor: s.RGBA(255, 255, 255, 0.055), CanvasDot: s.RGBA(255, 255, 255, 0.09),
		Backdrop:        s.RGBA(0, 0, 0, 0.6),
		PreviewSwatches: [3]s.Color{hex("#0b0c0f"), hex("#13151a"), hex("#21242c")},
	},
	DeepOcean: {
		ID: DeepOcean, Name: "深海夜", Hint: "静谧蓝调夜航，看久了眼睛也很放松", IsDark: true,
		Shell: hex("#0d131d"), PaneSide: hex("#141d2b"), PaneMain: hex("#192334"),
		Surface: hex("#212e42"), SurfaceAlt: hex("#1b2738"), SurfaceHover: hex("#28374f"),
		Sunken: hex("#101824"), ActiveRow: hex("#25344b"), UserBubble: hex("#243652"),
		CodeBg:      hex("#121b28"),
		TextPrimary: hex("#edf3fa"), TextSecondary: hex("#9fb0c7"), TextMuted: hex("#687b96"),
		ShadowRGB: [3]uint8{0, 4, 12}, ShadowBaseAlpha: 3.3, InnerLightAlpha: 0.07,
		DotColor: s.RGBA(220, 235, 255, 0.065), CanvasDot: s.RGBA(220, 235, 255, 0.1),
		Backdrop:        s.RGBA(4, 8, 16, 0.54),
		PreviewSwatches: [3]s.Color{hex("#0d131d"), hex("#141d2b"), hex("#212e42")},
	},
}

// ThemeOrder lists the presets in the order the settings page shows them.
var ThemeOrder = []ThemeID{MicaLight, WarmPaper, SkyMist, SlateDark, ObsidianDark, DeepOcean}

// AccentSwatches are the accent colours offered next to the free colour picker.
var AccentSwatches = []struct{ Name, Value string }{
	{"钴蓝", "#3b6ef6"},
	{"陶土", "#d96b43"},
	{"苔绿", "#25906a"},
	{"鸢尾", "#6d5ce7"},
	{"莓果", "#d44d7a"},
	{"湖青", "#0d9488"},
	{"琥珀", "#d97706"},
}

// Appearance is what the user configures; Tokens is what it comes to.
type Appearance struct {
	Scene       string `json:",omitempty"` // empty: local seasonal selection, off, or a fixed scene ID
	Theme       ThemeID
	Accent      string // hex
	AmbientTint float32
	Material    Material
	FontScale   FontScale
	MonoFont    MonoFont
}

var DefaultAppearance = Appearance{
	Theme:       MicaLight,
	Accent:      "#3b6ef6",
	AmbientTint: 45,
	Material:    MaterialMica,
	FontScale:   FontNormal,
	MonoFont:    MonoJetBrains,
}

// Tokens are the values every element reads: the colours and shadows of the
// current appearance.
type Tokens struct {
	Shell, PaneSide, PaneMain, Surface, SurfaceAlt, SurfaceHover s.Color
	Sunken, ActiveRow, UserBubble, CodeBg                        s.Color
	TextPrimary, TextSecondary, TextMuted                        s.Color

	Accent, AccentHover, AccentSoft, AccentGlow         s.Color
	StatusOk, StatusOkSoft, StatusWarn, StatusWarnSoft  s.Color
	StatusDanger, StatusDangerSoft                      s.Color
	MicaGlow1, MicaGlow2, DotColor, CanvasDot, Backdrop s.Color

	ShadowPane, ShadowCard, ShadowCardHover []s.BoxShadow
	ShadowFloat, ShadowPill, ShadowInset    []s.BoxShadow
	ShadowWindow                            []s.BoxShadow

	IsDark    bool
	FontScale float32
	MonoFont  string
	UIFont    string
}

var monoFonts = map[MonoFont]string{
	MonoJetBrains: "JetBrains Mono, Cascadia Code, Consolas, monospace",
	MonoCascadia:  "Cascadia Code, JetBrains Mono, Consolas, monospace",
	MonoConsolas:  "Consolas, Cascadia Mono, JetBrains Mono, monospace",
}

const uiFont = "Inter, Segoe UI Variable, Segoe UI, Noto Sans SC, Microsoft YaHei UI, system-ui"

// Derive turns an appearance into the tokens the views read.
func Derive(a Appearance) Tokens {
	p, ok := Palettes[a.Theme]
	if !ok {
		p = Palettes[MicaLight]
	}
	accent, err := s.ParseHex(a.Accent)
	if err != nil {
		accent = s.Hex(DefaultAppearance.Accent)
	}
	ar, ag, ab := accent.R, accent.G, accent.B

	tint := clamp(a.AmbientTint/100, 0, 1)
	dark := p.IsDark
	pick := func(darkV, lightV float32) float32 {
		if dark {
			return darkV
		}
		return lightV
	}

	t := Tokens{
		Shell:        p.Shell.Mix(accent, pick(tint*0.08, tint*0.045)),
		PaneSide:     p.PaneSide.Mix(accent, pick(tint*0.05, tint*0.025)),
		PaneMain:     p.PaneMain,
		Surface:      p.Surface,
		SurfaceAlt:   p.SurfaceAlt,
		SurfaceHover: p.SurfaceHover,
		Sunken:       p.Sunken,
		ActiveRow:    p.ActiveRow,
		UserBubble:   p.UserBubble.Mix(accent, pick(0.12, 0.07)+tint*0.08),
		CodeBg:       p.CodeBg,

		TextPrimary:   p.TextPrimary,
		TextSecondary: p.TextSecondary,
		TextMuted:     p.TextMuted,

		Accent:      accent,
		AccentHover: accent.Mix(s.RGB(0, 0, 0), 0.11),
		AccentSoft:  s.RGBA(ar, ag, ab, pick(0.2, 0.11)),
		AccentGlow:  s.RGBA(ar, ag, ab, pick(0.38, 0.26)),

		StatusOk:         s.Hex("#1ea866"),
		StatusOkSoft:     s.RGBA(30, 168, 102, 0.12),
		StatusWarn:       s.Hex("#d9822b"),
		StatusWarnSoft:   s.RGBA(217, 130, 43, 0.13),
		StatusDanger:     s.Hex("#e04848"),
		StatusDangerSoft: s.RGBA(224, 72, 72, 0.12),

		DotColor:  p.DotColor,
		CanvasDot: p.CanvasDot,
		Backdrop:  p.Backdrop,

		IsDark: dark,
	}

	glowScale := 0.25 + tint*1.15
	t.MicaGlow1 = s.RGBA(ar, ag, ab, pick(0.16, 0.11)*glowScale)
	t.MicaGlow2 = s.RGBA(
		uint8(min(int(ar)+50, 255)),
		uint8(max(int(ag)-15, 0)),
		uint8(min(int(ab)+35, 255)),
		pick(0.1, 0.07)*glowScale,
	)

	t.ShadowPane, t.ShadowCard, t.ShadowCardHover = shadows(p, dark)
	t.ShadowPill, t.ShadowFloat, t.ShadowInset = shadows2(p)
	t.ShadowWindow = []s.BoxShadow{
		{Y: 28, Blur: 80, Spread: -18, Color: s.RGBA(15, 23, 42, 0.34)},
		{Y: 8, Blur: 24, Spread: -8, Color: s.RGBA(15, 23, 42, 0.16)},
	}

	switch a.FontScale {
	case FontCompact:
		t.FontScale = 0.94
	case FontRelaxed:
		t.FontScale = 1.06
	default:
		t.FontScale = 1
	}
	if mono, ok := monoFonts[a.MonoFont]; ok {
		t.MonoFont = mono
	} else {
		t.MonoFont = monoFonts[MonoJetBrains]
	}
	t.UIFont = uiFont
	return t
}

// BaseFontSize is the size of body text in the current appearance.
func (t Tokens) BaseFontSize() float32 { return baseFontSize * t.FontScale }

// shadows builds the pane, card and hovered card shadows of a palette.
func shadows(p Palette, dark bool) (pane, card, cardHover []s.BoxShadow) {
	d := float32(shadowDepth)
	k := p.ShadowBaseAlpha * d
	rgb := p.ShadowRGB
	shade := func(v, limit float32) s.Color {
		return s.RGBA(rgb[0], rgb[1], rgb[2], min(v*k, limit))
	}
	light := p.InnerLightAlpha
	if dark {
		light *= 1.25
	}
	top := s.BoxShadow{Y: 1, Color: s.RGBA(255, 255, 255, light), Inset: true}

	pane = []s.BoxShadow{
		{Y: 3 * d, Blur: 14 * d, Spread: -3, Color: shade(0.068, 0.55)},
		{Y: 1, Blur: 3.5 * d, Color: shade(0.036, 0.38)},
		top,
	}
	card = []s.BoxShadow{
		{Y: 4.5 * d, Blur: 15 * d, Spread: -4, Color: shade(0.08, 0.6)},
		{Y: 1, Blur: 3.5 * d, Color: shade(0.042, 0.4)},
		top,
	}
	cardHover = []s.BoxShadow{
		{Y: 9 * d, Blur: 24 * d, Spread: -6, Color: shade(0.12, 0.68)},
		{Y: 2, Blur: 7 * d, Color: shade(0.055, 0.45)},
		top,
	}
	return pane, card, cardHover
}

// shadows2 builds the pill, floating and inset shadows of a palette.
func shadows2(p Palette) (pill, float_, inset []s.BoxShadow) {
	d := float32(shadowDepth)
	k := p.ShadowBaseAlpha * d
	rgb := p.ShadowRGB
	shade := func(v, limit float32) s.Color {
		return s.RGBA(rgb[0], rgb[1], rgb[2], min(v*k, limit))
	}
	light := p.InnerLightAlpha
	if p.IsDark {
		light *= 1.25
	}
	top := s.BoxShadow{Y: 1, Color: s.RGBA(255, 255, 255, light), Inset: true}

	pill = []s.BoxShadow{
		{Y: 2 * d, Blur: 8 * d, Spread: -1.5, Color: shade(0.085, 0.55)},
		{Y: 1, Blur: 2, Color: shade(0.042, 0.38)},
		top,
	}
	float_ = []s.BoxShadow{
		{Y: 18 * d, Blur: 48 * d, Spread: -12, Color: shade(0.19, 0.75)},
		{Y: 4, Blur: 14, Spread: -4, Color: shade(0.08, 0.5)},
		top,
	}
	inset = []s.BoxShadow{
		{Y: 1.5, Blur: 3 * d, Color: shade(0.068, 0.45), Inset: true},
	}
	return pill, float_, inset
}

func clamp(v, lo, hi float32) float32 { return max(lo, min(v, hi)) }
