package app

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
)

// A cell describes the last successful scan. Invoking it may open a review;
// never mark a target installed just because someone clicked the box.
type matrixCell struct {
	Checked bool
	Hint    string
	Click   func() // nil: checked = read-only, unchecked = unavailable
}

type matrixRow struct {
	Name, Detail, Scope string
	Cells               map[string]matrixCell
	Actions             func()
}

const (
	matrixColumnWidth  = 36
	matrixActionsWidth = 64
)

func (l *extensionLibrary) matrix(rows []matrixRow, limit int) {
	t := l.t
	// Header and body share the same fixed tracks. Only the name and
	// description shrink, even when a row has no actions or a very long path.
	line := s.Of(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Align(s.Center), s.Padding(0, 8, 0, 14))
	leading := s.Of(s.MinWidth(0), s.Grow(1), s.Basis(s.Px(0)), s.MarginRight(6))
	actions := s.Of(s.Width(matrixActionsWidth), s.NoShrink(true), s.Align(s.Center), s.Justify(s.End), s.Gap(2))
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Background(t.Surface),
		s.Radius(design.RadiusCard), s.BorderWidth(1), s.BorderColor(t.SurfaceHover), s.Overflow(s.Clip)).Children(func() {
		ui.Row().Style(line, s.Position(s.Sticky), s.Top(0), s.ZIndex(1), s.Height(44), s.Background(t.SurfaceAlt)).Children(func() {
			ui.Text("名称").Style(leading, s.SingleLine(true), s.FontSize(12), s.TextColor(t.TextSecondary))
			for _, ag := range data.Agents {
				// The count follows the current filter, not the "load more" page.
				n := 0
				for _, row := range rows {
					if row.Cells[ag.ID].Checked {
						n++
					}
				}
				count := strconv.Itoa(n)
				label := ag.Name + " · " + count
				ui.Column().Role(ui.RoleColumnHeader).Label(label).Tooltip(label).Style(
					s.Width(matrixColumnWidth), s.NoShrink(true), s.Align(s.Center), s.Gap(1)).Children(func() {
					agentIcon(ag.Icon, ag.Color, 20)
					ui.Text(count).Style(s.FontSize(10.5), s.TextColor(t.TextSecondary), s.SingleLine(true))
				})
			}
			ui.Box().Style(actions)
		})
		for _, row := range rows[:min(len(rows), limit)] {
			ui.Row().Style(line, s.MinHeight(56), s.BorderWidth(1, 0, 0, 0), s.BorderColor(t.SurfaceHover),
				s.Hover(s.Background(t.SurfaceAlt))).Children(func() {
				ui.Column().Style(leading, s.Gap(3), s.Overflow(s.Clip)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.MinWidth(0), s.Gap(6)).Children(func() {
						ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(t.TextMuted), s.NoShrink(true))
						ui.Text(row.Name).Tooltip(row.Name).Style(s.MinWidth(0), s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary))
						if row.Scope != "" {
							ui.Text(row.Scope).Tooltip(row.Scope).Style(s.MinWidth(0), s.MaxWidth(s.Percent(42)), s.SingleLine(true), s.FontSize(11), s.TextColor(t.TextMuted))
						}
					})
					if row.Detail != "" {
						ui.Text(row.Detail).Tooltip(row.Detail).Style(s.MinWidth(0), s.SingleLine(true), s.Font(t.MonoFont), s.FontSize(11.5), s.TextColor(t.TextSecondary))
					}
				})
				for _, ag := range data.Agents {
					l.matrixCheckbox(row.Name+" · "+ag.Name, row.Cells[ag.ID])
				}
				bar := ui.Row().Style(actions)
				if row.Actions != nil {
					bar.Children(row.Actions)
				}
			})
		}
	})
}

func (l *extensionLibrary) matrixCheckbox(label string, cell matrixCell) {
	t := l.t
	fixed := cell.Click == nil
	hint := label
	if cell.Hint != "" {
		hint += "：" + cell.Hint
	}
	ui.ButtonBase().Role(ui.RoleCheckBox).Label(label).Checked(cell.Checked).Tooltip(hint).
		Disabled(func() bool { return l.busy.Get() || fixed }).
		OnClick(func() {
			if !fixed && !l.busy.Peek() {
				cell.Click()
			}
		}).Style(
		s.Width(matrixColumnWidth), s.Height(34), s.Radius(6),
		s.When(!fixed, s.Cursor(s.CursorPointer), s.Hover(s.Background(t.AccentSoft))),
		s.FocusVisible(s.BorderWidth(1), s.BorderColor(t.Accent)),
		s.Disabled(s.Opacity(1)),
	).Children(func() {
		if fixed && !cell.Checked {
			ui.Icon(icons.Minus).Style(s.Width(13), s.Height(13), s.TextColor(t.TextMuted))
			return
		}
		ui.Box().Style(s.Width(16), s.Height(16), s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
			s.BorderWidth(1), s.BorderColor(t.TextMuted.Alpha(.55)),
			s.When(cell.Checked, s.Background(t.Accent), s.BorderColor(t.Accent), s.TextColor(s.RGB(255, 255, 255))),
			s.When(fixed, s.Background(t.AccentSoft), s.BorderColor(t.Accent.Alpha(.65)), s.TextColor(t.Accent)),
		).Children(func() {
			if cell.Checked {
				treeIcon(icons.Check, 13)
			}
		})
		if fixed {
			ui.Icon(icons.Lock).Style(s.Position(s.Absolute), s.Bottom(1), s.Right(3), s.Width(10), s.Height(10), s.TextColor(t.TextSecondary), s.Background(t.Surface), s.Radius(2))
		}
	})
}
