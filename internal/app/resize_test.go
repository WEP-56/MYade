package app

import (
	"image"
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestPaneResizeGrips(t *testing.T) {
	a := New()
	t.Cleanup(func() { _ = a.Close() })
	p := newPanelProjectState(t.TempDir())
	a.panelStates["test"] = p
	a.draftProject.Set("test")
	a.workspaceWidth.Set(650)
	a.openWorkspaceTab("files")
	v := ui.NewTester(a.View, 1280, 720)
	t.Cleanup(v.Close)
	find := func(label string) ui.Rect {
		t.Helper()
		r, ok := v.Find(label)
		if !ok {
			t.Fatalf("missing %s", label)
		}
		return r
	}

	// Compare the painted grip to the full hit rectangle, not just its layout.
	for _, scale := range []float32{1, 1.25, 1.5} {
		v.SetScale(scale)
		v.MoveTo(ui.Point{})
		v.Advance(time.Second)
		before := v.Image()
		for _, label := range []string{"调整侧边栏宽度", "调整工作区宽度", "调整目录栏宽度"} {
			r := find(label)
			at := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
			v.MoveTo(at)
			v.Advance(time.Second)
			if v.Cursor() != s.CursorResizeEW {
				t.Errorf("%s at %gx: no resize cursor over grip", label, scale)
			}
			after := v.Image()
			var grip image.Rectangle
			for y := int(r.Y * scale); y < int((r.Y+r.H)*scale); y++ {
				for x := int(r.X * scale); x < int((r.X+r.W)*scale); x++ {
					if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
						grip = grip.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
			dx := float64(float32(grip.Min.X+grip.Max.X)/2 - at.X*scale)
			dy := float64(float32(grip.Min.Y+grip.Max.Y)/2 - at.Y*scale)
			if grip.Empty() || math.Abs(dx) > 1 || math.Abs(dy) > 1 {
				t.Errorf("%s at %gx: painted %v off-center in %+v", label, scale, grip, r)
			}
		}
	}

	for _, label := range []string{"调整侧边栏宽度", "调整目录栏宽度"} {
		r := find(label)
		at := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
		v.Drag(at, ui.Point{X: at.X + 12, Y: at.Y})
		v.Advance(time.Second)
		if moved := find(label).X - r.X; moved != 12 {
			t.Errorf("%s moved %g, want 12", label, moved)
		}
	}

	// After a window shrink start at the card's visible edge and resize
	// relative to its actual (clamped) width, not the old preference.
	v.Resize(1160, 650)
	v.Advance(time.Second)
	edge := find("项目目录").X - 6 // file panel's inner padding
	r := find("调整工作区宽度")
	at := ui.Point{X: edge - 1, Y: r.Y + 100}
	v.Drag(at, ui.Point{X: at.X + 21, Y: at.Y})
	v.Advance(time.Second)
	if moved := find("项目目录").X - 6 - edge; moved != 21 {
		t.Errorf("right edge moved %g, want 21", moved)
	}
}
