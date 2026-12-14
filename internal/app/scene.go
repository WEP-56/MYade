package app

import (
	"image"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/design"
	"myade/internal/scenes"
)

// Keep the artwork out of the input and accessibility trees. The parent
// painter runs after its base colour but before any of the real controls.
func sceneBackdrop(el ui.Element, t design.Tokens, id string, guide bool, idleMotion func() bool) bool {
	clip, err := scenes.Load(id)
	if err != nil {
		return false
	}
	ctx := ui.Current()
	active, hidden := ctx.WindowActive(), ctx.WindowHidden()
	var play sceneAnimation
	ui.Watch(hidden.Get, func(_, _ bool) { el.Repaint() })
	mayPlay := func() bool { return active.Get() && !hidden.Get() && (idleMotion == nil || idleMotion()) }
	ui.Watch(mayPlay, func(on, _ bool) {
		if !on {
			play.last = time.Time{}
		}
		el.Repaint()
	})
	stamps := newSceneStamps(clip, t.IsDark, guide)
	fade := sceneFade(t.IsDark, guide)

	last := -1
	var bitmap *ui.Bitmap
	var buffers [2]*image.RGBA
	next := 0
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		visible := r.W > 0 && r.H > 0 && !hidden.Peek()
		fit := ui.Cover
		if visible && !guide {
			w := sceneWidth(r.W, r.H)
			visible = w > 0
			fit = ui.Contain
			r = ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-w*.5)/2 - 49, W: w, H: w * .5}
		}
		f, nextPaint := play.tick(p.Now(), visible && active.Peek() && (idleMotion == nil || idleMotion()), p.ReduceMotion())
		if !visible {
			return
		}
		if nextPaint > 0 {
			p.RepaintAfter(nextPaint)
		}

		if f != last {
			if buffers[next] == nil {
				buffers[next] = image.NewRGBA(image.Rect(0, 0, scenes.Width*4, scenes.Height*4))
			}
			img := buffers[next]
			paintScene(img, clip, f, stamps, fade)
			if bitmap == nil {
				bitmap = ui.NewBitmap(img)
			} else {
				bitmap.Update(img)
			}
			last = f
			next = 1 - next
		}
		p.Clip(r, 0, func() { p.Image(bitmap, r, fit) })
	})
	return true
}

func sceneWidth(w, h float32) float32 {
	if h < 190 || w < 170 {
		return 0
	}
	return min(w*.92, 770, h*1.18, 2*(h-112))
}

// Each grid cell is a four-pixel tile. Precompute the ink for each
// palette/diameter pair, then stamp into a reusable native bitmap instead
// of creating thousands of text nodes or draw operations per frame.
type sceneAnimation struct {
	elapsed time.Duration
	last    time.Time
}

const sceneCycle = 2 * (scenes.Frames - 1)

func (a *sceneAnimation) tick(now time.Time, on, reduce bool) (int, time.Duration) {
	if on && !reduce {
		if !a.last.IsZero() {
			a.elapsed = (a.elapsed + max(0, now.Sub(a.last))) % (sceneCycle * scenes.FrameTime)
		}
		a.last = now
	} else {
		a.last = time.Time{}
	}
	step := int(a.elapsed / scenes.FrameTime)
	// Reflection makes both turnarounds adjacent without repeatedly
	// holding endpoints or cutting from the last frame to the first.
	f := min(step, sceneCycle-step)
	if reduce {
		return (scenes.Frames - 1) / 2, 0
	}
	if !on {
		return f, 0
	}
	return f, scenes.FrameTime - a.elapsed%scenes.FrameTime
}

type sceneStamps [256][4][16]byte

// Same lightness hierarchy on paper and on dark glass: the near
// treeline stays darker than the sky and the sun stays a highlight.
// Paper uses subtractive halftone (shadows carry more ink); reusing
// emissive dot coverage on paper would reverse foreground and sky.
func newSceneStamps(clip *scenes.Clip, dark, guide bool) *sceneStamps {
	tiles := new(sceneStamps)
	ground := [3]float64{17, 25, 31}
	saturation, opacity := 1.0, .84
	if guide {
		saturation = .58
		opacity = .40
	}
	for index, rgb := range clip.Palette {
		for size := 0; size <= 3; size++ {
			r, g, b := float64(rgb[0]), float64(rgb[1]), float64(rgb[2])
			alpha := opacity
			radius := [4]float64{0, .54, 1.15, 1.77}[size]
			if dark {
				if size == 0 {
					continue
				}
				lum := r*.26 + g*.62 + b*.12
				r, g, b = lum+(r-lum)*saturation, lum+(g-lum)*saturation, lum+(b-lum)*saturation
			} else {
				cover := [4]float64{0, .30, .60, 1}[size]
				r, g, b = ground[0]+(r-ground[0])*cover, ground[1]+(g-ground[1])*cover, ground[2]+(b-ground[2])*cover
				lum := r*.26 + g*.62 + b*.12
				ink := 87 + .50*lum
				tint := .64
				alpha = .88 - .47*lum/255
				if guide {
					alpha *= .64
					tint = .44
				}
				r, g, b = ink+(r-lum)*tint, ink+(g-lum)*tint, ink+(b-lum)*tint
				radius = 1.44 - .41*lum/255
			}
			tile := &tiles[size<<6|index]
			for y := range 4 {
				for x := range 4 {
					a := alpha * max(0, min(1, radius+.5-math.Hypot(float64(y)-1.5, float64(x)-1.5)))
					tile[y][4*x] = byte(min(255, max(0, r)) * a)
					tile[y][4*x+1] = byte(min(255, max(0, g)) * a)
					tile[y][4*x+2] = byte(min(255, max(0, b)) * a)
					tile[y][4*x+3] = byte(255 * a)
				}
			}
		}
	}
	return tiles
}

// Fade out the edges so the illustration doesn't read as a boxed
// photograph. The guide is deliberately full bleed instead.
func sceneFade(dark, guide bool) *[scenes.Width * scenes.Height]uint8 {
	if guide {
		return nil
	}
	fade := new([scenes.Width * scenes.Height]uint8)
	for j := range fade {
		x, y := j%scenes.Width, j/scenes.Width
		e := min(x, scenes.Width-1-x, 2*y, 2*(scenes.Height-1-y))
		if dark {
			fade[j] = uint8(min(255, 16*e))
			continue
		}
		p := float64(min(36, e)) / 36
		fade[j] = uint8(255 * p * p * (3 - 2*p))
	}
	return fade
}

func paintScene(img *image.RGBA, clip *scenes.Clip, f int, tiles *sceneStamps, fade *[scenes.Width * scenes.Height]uint8) {
	cells := clip.Cells[f*scenes.Width*scenes.Height:][:scenes.Width*scenes.Height]
	for j, v := range cells {
		x, y := j%scenes.Width, j/scenes.Width
		edge := 255
		if fade != nil {
			edge = int(fade[j])
		}
		for k := range 4 {
			offset := (4*y+k)*img.Stride + x*16
			row := img.Pix[offset : offset+16]
			copy(row, tiles[v][k][:])
			if edge < 255 {
				for i, c := range row {
					row[i] = byte(int(c) * edge / 255)
				}
			}
		}
	}
}

func (a *App) sceneSettings(t design.Tokens, ap design.Appearance) {
	settingsCard(t, func() {
		mode := 0
		switch {
		case ap.Scene == scenes.Off:
			mode = 2
		case scenes.Name(ap.Scene) != "":
			mode = 1
		}
		settingChoice(t, "新会话背景", "本机时间与主题择景，支持系统减少动态效果", []string{"时令随机", "固定场景", "关闭"}, mode, func(i int) {
			next := a.appearance.Peek()
			if i == mode {
				return
			}
			next.Scene = []string{"", scenes.Select("", time.Now(), t.IsDark), scenes.Off}[i]
			a.appearance.Set(next)
		})
		if mode == 1 {
			current := ui.NewSignal(scenes.Name(ap.Scene))
			names := make([]string, len(scenes.Catalog))
			for i, v := range scenes.Catalog {
				names[i] = v.Name
			}
			ui.Select(current, names).Label("选择固定场景").Style(s.Width(s.Fill))
			ui.Watch(current.Get, func(name, _ string) {
				for _, v := range scenes.Catalog {
					if v.Name == name {
						next := a.appearance.Peek()
						next.Scene = v.ID
						a.appearance.Set(next)
						return
					}
				}
			})
		}
	})
}
