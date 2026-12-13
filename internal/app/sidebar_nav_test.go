package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/design"
)

func TestSidebarNavigationHighlight(t *testing.T) {
	for _, theme := range []design.ThemeID{design.MicaLight, design.SlateDark} {
		t.Run(string(theme), func(t *testing.T) {
			v := newLiveTestUI(t, t.TempDir())
			defer v.Close()
			ap := v.app.appearance.Peek()
			ap.Theme = theme
			v.app.appearance.Set(ap)
			v.Frame()
			const draft, usage, thread = "新建会话", "用量统计", "会话：整理需求"
			bounds := func(name string) ui.Rect {
				t.Helper()
				button, ok := v.AccessByRole(ui.RoleButton, name)
				if !ok || !button.Focusable || button.Offscreen {
					t.Fatalf("missing accessible sidebar control %q", name)
				}
				return button.Bounds
			}
			top, board, stats := bounds(draft), bounds(overviewTab), bounds(usage)
			previous := top
			for _, next := range []ui.Rect{board, stats} {
				if gap := next.Y - previous.Y - previous.H; gap != 4 || previous.X != next.X || previous.W != next.W {
					t.Fatalf("sidebar actions not aligned: %v %v, gap %v", previous, next, gap)
				}
				previous = next
			}

			// Sample the flat left padding after moving the pointer off the
			// sidebar so a hover never counts as the current-page highlight.
			colorAt := func(r ui.Rect) (int, int) { return int(r.X + 4), int(r.Y + r.H/2) }
			first := v.Image()
			on, off := first.RGBAAt(colorAt(top)), first.RGBAAt(colorAt(stats))
			if on == off {
				t.Fatal("only the new draft should be highlighted at startup")
			}
			check := func(current string, shot string) {
				t.Helper()
				v.MoveTo(ui.Point{X: 650, Y: 50})
				v.Advance(300 * time.Millisecond)
				image := v.Image()
				for _, name := range []string{draft, overviewTab, usage, thread} {
					want := off
					if current == name {
						want = on
					}
					if got := image.RGBAAt(colorAt(bounds(name))); got != want {
						t.Errorf("on %q: %q background %v, want %v", current, name, got, want)
					}
				}
				v.capture(t, "sidebar-"+string(theme)+"-"+shot)
			}
			run := v.send(t, "整理需求")
			run.finish(nil)
			v.Frame()
			check(thread, "thread")
			v.click(t, overviewTab)
			check(overviewTab, "board")
			v.click(t, usage)
			check(usage, "usage")
			v.click(t, thread)
			check(thread, "return")
			v.click(t, draft)
			check(draft, "draft")
			v.click(t, usage)
			check(usage, "from-draft")
			v.Key(ui.Ctrl, ui.KeyN)
			check(draft, "shortcut")
		})
	}
}
