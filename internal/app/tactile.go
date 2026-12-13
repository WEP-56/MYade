package app

import (
	"fmt"

	"myade/internal/design"
	"myade/internal/icons"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// BtnVariant is the look of a tactile button.
type BtnVariant int

const (
	BtnSurface BtnVariant = iota
	BtnPrimary
	BtnSoft
	BtnGhost
	BtnDanger
)

// BtnSize is the size of a tactile button.
type BtnSize int

const (
	BtnXS BtnSize = iota
	BtnSM
	BtnMD
	BtnIconSM
	BtnIcon
)

// button is the button of the interface: a colour block with a soft
// shadow, which lifts a little under the pointer and gives under the
// press.
func button(t design.Tokens, variant BtnVariant, size BtnSize, onClick func(), children func()) ui.Element {
	h, px, fs, gap := float32(36), float32(14), float32(13), float32(8)
	switch size {
	case BtnXS:
		h, px, fs, gap = 28, 10, 12, 6
	case BtnSM:
		h, px, fs, gap = 32, 12, 12.5, 6
	case BtnMD:
		h, px, fs, gap = 36, 14, 13, 8
	case BtnIconSM:
		h, px, fs, gap = 28, 0, 12.5, 0
	case BtnIcon:
		h, px, fs, gap = 32, 0, 12.5, 0
	}

	bg, fg := t.Surface, t.TextPrimary
	shadow := t.ShadowPill
	lift := float32(-1)
	hoverBG := t.Surface
	switch variant {
	case BtnPrimary:
		bg, fg = t.Accent, s.RGB(255, 255, 255)
		shadow = []s.BoxShadow{{Y: 4, Blur: 12, Spread: -2, Color: t.AccentGlow}}
		hoverBG = t.AccentHover
	case BtnSoft:
		bg, fg, shadow = t.AccentSoft, t.Accent, nil
		hoverBG = t.AccentSoft
	case BtnGhost:
		bg, fg, shadow, lift = s.Transparent, t.TextSecondary, nil, 0
		hoverBG = t.SurfaceHover
	case BtnDanger:
		bg, fg, shadow = t.StatusDangerSoft, t.StatusDanger, nil
		hoverBG = t.StatusDangerSoft
	}

	el := ui.ButtonBase().Style(
		s.Height(h), s.Width(func() s.Length {
			if size == BtnIconSM || size == BtnIcon {
				return s.Px(h)
			}
			return s.Auto
		}),
		s.Padding(0, px),
		s.Gap(gap),
		s.FontSize(fs),
		s.FontWeight(s.Medium),
		s.Radius(design.RadiusControl),
		s.Background(bg),
		s.TextColor(fg),
		s.Shadow(shadow),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(hoverBG), s.Translate(0, lift)),
		s.Pressed(s.Scale(0.95)),
		ui.Animate(&ui.Transition{Animation: press}),
	)
	if onClick != nil {
		el = el.OnClick(onClick)
	}
	if children != nil {
		el = el.Children(children)
	}
	return el
}

// iconButton is a square button holding one icon.
func iconButton(t design.Tokens, variant BtnVariant, size BtnSize, svg *ui.SVG, iconSize float32, label, tip string, onClick func()) ui.Element {
	b := button(t, variant, size, onClick, func() {
		ui.Icon(svg).Style(s.Width(iconSize), s.Height(iconSize))
	})
	if label != "" {
		b = b.Label(label)
	}
	if tip != "" {
		b = b.Tooltip(tip)
	}
	return b
}

// Agent slots retain their old hit target and alignment. ui.Icon tints the
// entire glyph as a mask; ui.Image preserves each product's colors.
func agentIcon(key icons.AgentKey, color string, size float32) ui.Element {
	slot := ui.Box().Style(s.Width(size), s.Height(size), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
	return slot.Children(func() {
		// Aim at integral contours at 1x, in particular the four-pixel Pi
		// grid and OpenCode's 4:5 outline. No colored backplates.
		switch key {
		case icons.AgentOpenCode:
			h := float32(int(size/5) * 5)
			ui.Image(icons.Agent(key)).Style(s.Width(h*4/5), s.Height(h))
			return
		case icons.AgentPi:
			edge := float32(int(size/4) * 4)
			ui.Image(icons.Agent(key)).Style(s.Width(edge), s.Height(edge))
			return
		case icons.AgentClaude, icons.AgentCodex:
			ui.Image(icons.Agent(key)).Style(s.Width(size), s.Height(size))
			return
		case icons.AgentAntigravity:
			if icons.AntigravityColor != nil {
				ui.Image(icons.AntigravityColor).Style(s.Width(size), s.Height(size))
				return
			}
		}
		ui.Icon(icons.Agent(key)).Style(s.Width(size), s.Height(size), s.TextColor(s.Hex(color)))
	})
}

// logo is the MYade emblem.
func logo(t design.Tokens, size float32) ui.Element {
	return ui.Box().Style(
		s.Width(size), s.Height(size),
		s.Radius(size*8.5/28),
		s.Background(t.Accent),
		s.Align(s.Center), s.Justify(s.Center),
		s.NoShrink(true),
	).Children(func() {
		ui.Icon(icons.Emblem).Style(s.Width(size), s.Height(size), s.TextColor(s.RGB(255, 255, 255)))
	})
}

// badge is a small tinted label.
func badge(t design.Tokens, tone string, children func()) ui.Element {
	bg, fg := t.Sunken, t.TextSecondary
	switch tone {
	case "accent":
		bg, fg = t.AccentSoft, t.Accent
	case "ok":
		bg, fg = t.StatusOkSoft, t.StatusOk
	case "warn":
		bg, fg = t.StatusWarnSoft, t.StatusWarn
	}
	return ui.Box().Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
		s.Padding(2, 8),
		s.Radius(design.RadiusSm),
		s.Background(bg), s.TextColor(fg),
		s.FontSize(11), s.FontWeight(s.Medium),
		s.NoShrink(true),
	).Children(children)
}

// keycap is the small key hint of a shortcut.
func keycap(t design.Tokens, text string) ui.Element {
	return ui.Box().Style(
		s.Padding(1, 6),
		s.Radius(999),
		s.Background(t.Sunken), s.TextColor(t.TextSecondary),
		s.FontSize(10.5), s.Font(t.MonoFont),
		s.NoShrink(true),
	).Children(func() {
		ui.Text(text)
	})
}

// matchKey is the identity a sliding thumb shares with the one it
// replaces, as framer-motion's layoutId.
type matchKey string

// segOption is one choice of a segmented control.
type segOption struct {
	Value string
	Label string
	Icon  *ui.SVG
	Badge func() int
}

// segmented is a row of choices in a sunken track, the chosen one a
// raised block that glides from where the last one was. change, if given,
// runs as the user picks one.
func segmented(t design.Tokens, id matchKey, value *ui.Signal[string], small bool, change func(string), options ...segOption) ui.Element {
	h, px, fs := float32(32), float32(12), float32(12.5)
	if small {
		h, px, fs = 28, 10, 12
	}
	radius := float32(design.RadiusControl - 3)

	return ui.Row().Style(
		s.Padding(4), s.Gap(2),
		s.Radius(design.RadiusControl),
		s.Background(t.Sunken), s.Shadow(t.ShadowInset),
		s.NoShrink(true),
	).Children(func() {
		for _, opt := range options {
			opt := opt
			active := func() bool { return value.Get() == opt.Value }
			ui.ButtonBase().Style(
				s.Height(h), s.Padding(0, px), s.Gap(6),
				s.Radius(radius),
				s.FontSize(fs), s.FontWeight(s.Medium),
				s.TextColor(func() s.Color {
					if active() {
						return t.TextPrimary
					}
					return t.TextSecondary
				}),
				s.Cursor(s.CursorPointer),
				ui.Animate(&ui.Transition{Animation: fade}),
			).Label(opt.Label).OnClick(func() {
				if value.Peek() == opt.Value {
					return
				}
				value.Set(opt.Value)
				if change != nil {
					change(opt.Value)
				}
			}).Children(func() {
				ui.Show(active, func() {
					ui.Box().Style(
						s.Position(s.Absolute),
						s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
						s.Radius(radius),
						s.Background(t.Surface), s.Shadow(t.ShadowPill),
						ui.Animate(&ui.Transition{Match: id, Animation: glide}),
					)
				})
				if opt.Icon != nil {
					ui.Icon(opt.Icon).Style(s.Width(13), s.Height(13), s.NoShrink(true))
				}
				ui.Text(opt.Label)
				if opt.Badge != nil {
					ui.Show(func() bool { return opt.Badge() > 0 }, func() {
						ui.Text(func() string { return fmt.Sprint(opt.Badge()) }).Style(
							s.Padding(1, 6),
							s.Radius(999),
							s.FontSize(10.5), s.Font(t.MonoFont),
							s.Background(func() s.Color {
								if active() {
									return t.AccentSoft
								}
								return s.RGBA(128, 136, 152, 0.14)
							}),
							s.TextColor(func() s.Color {
								if active() {
									return t.Accent
								}
								return t.TextMuted
							}),
							s.NoShrink(true),
						)
					})
				}
			})
		}
	})
}
