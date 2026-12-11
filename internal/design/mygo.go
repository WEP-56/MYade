package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Theme maps the design tokens onto a mygo theme, so that the built-in
// controls (buttons, inputs, tooltips, menus, scrollbars, focus rings) take
// the colours, curvature and type of the current appearance.
func Theme(t Tokens) *ui.Theme {
	th := ui.LightTheme()
	if t.IsDark {
		th = ui.DarkTheme()
	}

	th.Dark = t.IsDark
	th.Background = t.Shell
	th.Surface = t.Surface
	th.SurfaceHover = t.SurfaceHover
	th.SurfacePressed = t.SurfaceAlt
	th.Border = t.SurfaceHover
	th.BorderStrong = t.TextMuted
	th.Text = t.TextPrimary
	th.TextMuted = t.TextMuted

	th.Accent = t.Accent
	th.AccentHover = t.AccentHover
	th.AccentPressed = t.AccentHover.Mix(s.RGB(0, 0, 0), 0.12)
	th.AccentText = s.RGB(255, 255, 255)
	th.InactiveAccent = t.TextMuted

	th.Danger = t.StatusDanger
	th.Warning = t.StatusWarn
	th.Success = t.StatusOk
	th.Selection = t.AccentSoft
	th.Focus = t.Accent
	th.FocusRingWidth = 2.5
	th.FocusRingOffset = 0

	th.Inverse = t.TextPrimary
	th.InverseText = t.PaneMain

	th.Radius = RadiusControl
	th.FontSize = t.BaseFontSize()
	th.Font = t.UIFont
	th.Spacing = 4

	th.ScrollbarStyle = ui.ScrollbarStyle{
		TrackWidth: 6,
		ThumbWidth: 6,
		Radius:     3,
		Flush:      true,
		Track:      s.Transparent,
		Thumb:      s.RGBA(120, 130, 148, 0.28),
		Hover:      s.RGBA(120, 130, 148, 0.45),
		Active:     s.RGBA(120, 130, 148, 0.55),
	}
	return th
}
