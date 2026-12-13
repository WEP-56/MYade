package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/design"
	"myade/internal/icons"
)

// selectionToolbar shares a box with the selectable source. Like Kettu's
// ReplyToSelection, it waits for release and leaves focus on the passage.
// Only the action knows about the destination (e.g. the current composer).
func selectionToolbar(t design.Tokens, source ui.Element, quote func(string)) {
	var start, end ui.Point
	var released, canceled bool
	var invoke func()
	source.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			start = ui.Point{X: ev.X, Y: ev.Y}
			released, canceled = false, false
		case ui.PointerRelease:
			end, released = ui.Point{X: ev.X, Y: ev.Y}, true
		case ui.PointerCancel:
			canceled = true
		}
	}).OnKey(func(k ui.KeyEvent) bool {
		if k.Mods == ui.Ctrl && k.Key == ui.KeyEnter && invoke != nil {
			invoke()
			return true
		}
		if k.Mods&ui.Shift != 0 || k.Mods == ui.Cmd && k.Key == ui.KeyA {
			released, canceled = false, false
		}
		return false
	})
	ui.Dynamic(func() {
		if source.Selecting() || canceled {
			return
		}
		parts := source.SelectedTexts()
		if len(parts) == 0 || !ui.Untrack(source.FocusWithin) {
			return
		}
		passage := selectedPassage(parts)
		if strings.TrimSpace(passage) == "" {
			return
		}
		// MyGo exposes selected paragraphs, not per-glyph rectangles.
		// Anchor to the release within the end paragraph. Keyboard selection
		// uses the first selected paragraph instead of a stale mouse position.
		part, side := parts[0], ui.SideTop
		if released && end.Y > start.Y+12 {
			part, side = parts[len(parts)-1], ui.SideBottom
		}
		box, line := source.Bounds(), part.Element.Bounds()
		x, y := line.X+line.W/2-box.X, line.Y-box.Y
		if released {
			x, y = end.X, max(y, min(end.Y, y+line.H))
			if end.Y >= start.Y-12 && end.Y <= start.Y+12 {
				x = (start.X + end.X) / 2
			}
		}
		anchor := ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Width(1), s.Height(1),
			s.Left(max(0, min(x, box.W-1))), s.Top(max(0, min(y, box.H-1))))
		open := ui.NewSignal(true)
		// Scrolling moves the anchor with the source. A reflow invalidates the
		// position, so dismiss rather than leave a button over unrelated text.
		ui.Watch(source.Size().Get, func(size, _ ui.Size) {
			if size.Width > 0 && size.Width != box.W {
				open.Set(false)
			}
		})
		// Respect the chat's clip (not just the outer window) at both edges.
		visible := anchor.InView(ui.InViewOptions{})
		invoke = func() {
			if !open.Peek() || !visible.Get() {
				return
			}
			open.Set(false)
			if selectedPassage(source.SelectedTexts()) == passage {
				quote(passage)
			}
		}
		ui.OnCleanup(func() { invoke = nil })
		above := anchor.InView(ui.InViewOptions{Margin: s.Edges{Top: -56}})
		below := anchor.InView(ui.InViewOptions{Margin: s.Edges{Bottom: -56}})
		ui.DynamicOn(func() ui.Side {
			if !visible.Get() {
				return 0
			}
			if !above.Get() {
				return ui.SideBottom
			}
			if !below.Get() {
				return ui.SideTop
			}
			return side
		}, func(side ui.Side) {
			if side == 0 {
				return
			}
			ui.PopoverBase(anchor, open, func(panel ui.Element) {
				panel.KeepFocus().Style(menuStyle(t), s.Padding(2), s.Radius(9), s.Direction(s.Horizontal))
				ui.Watch(func() bool { return source.FocusWithin() || panel.FocusWithin() }, func(focused, _ bool) {
					if !focused {
						open.Set(false)
					}
				})
				button(t, BtnGhost, BtnXS, invoke, func() {
					treeIcon(icons.StickyNote, 13)
					ui.Text("引用")
				}).Label("引用所选文本").Tooltip("引用所选文本 · Ctrl+Enter")
			}, ui.Placement{Side: side, Align: s.Center, Offset: 18, EdgeMargin: 8})
		})
	})
}
