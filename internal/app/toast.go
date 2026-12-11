package app

import (
	"time"

	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// pushToast shows a note at the bottom of the window for a few seconds;
// the last three stay on screen.
func (a *App) pushToast(text, tone string) {
	id := a.uid("toast")
	a.toasts = append(a.toasts, data.Toast{ID: id, Text: text, Tone: tone})
	if len(a.toasts) > 3 {
		a.toasts = a.toasts[len(a.toasts)-3:]
	}
	a.bump(a.toastRev)
	ui.Current().After(3100*time.Millisecond, func() { a.dismissToast(id) })
}

func (a *App) dismissToast(id string) {
	kept := make([]data.Toast, 0, len(a.toasts))
	for _, toast := range a.toasts {
		if toast.ID != id {
			kept = append(kept, toast)
		}
	}
	if len(kept) == len(a.toasts) {
		return
	}
	a.toasts = kept
	a.bump(a.toastRev)
}

// toastLayer is the stack of notes above everything, in the middle of the
// window's bottom edge.
func (a *App) toastLayer(t design.Tokens) {
	ui.Show(func() bool { return len(a.toastList()) > 0 }, func() {
		ui.Overlay(func() {
			ui.Column().PassThrough(true).Style(
				s.Position(s.Absolute), s.Bottom(16), s.Left(0), s.Right(0),
				s.Align(s.Center), s.Gap(8),
			).Children(func() {
				ui.ForStore(a.toastList, func(x data.Toast) string { return x.ID }, func(x *ui.Store[data.Toast]) {
					a.toastPill(t, x)
				})
			})
		})
	})
}

func (a *App) toastPill(t design.Tokens, x *ui.Store[data.Toast]) {
	glyph, color := icons.Info, t.Accent
	switch x.Peek().Tone {
	case "success":
		glyph, color = icons.CheckCircle2, t.StatusOk
	case "accent":
		glyph, color = icons.Sparkles, t.Accent
	case "warn":
		glyph, color = icons.AlertCircle, t.StatusWarn
	}
	id := x.Peek().ID
	ui.ButtonBase().Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.MaxWidth(560), s.Padding(8, 16),
		s.Radius(999),
		s.Background(t.Surface), s.TextColor(t.TextPrimary),
		s.Shadow(t.ShadowFloat),
		s.Cursor(s.CursorPointer),
		s.Enter(s.Opacity(0), s.Y(16), s.Scale(0.92)),
		s.Exit(s.Opacity(0), s.Y(8), s.Scale(0.94)),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Stiffness: 520, Damping: 30}}}),
	).Label(x.Peek().Text).OnClick(func() { a.dismissToast(id) }).Children(func() {
		ui.Icon(glyph).Style(s.Width(14.5), s.Height(14.5), s.TextColor(color), s.NoShrink(true))
		ui.Text(func() string { return x.Get().Text }).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.MinWidth(0), s.SingleLine(true))
	})
}
