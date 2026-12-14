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
func sceneBackdrop(el ui.Element, t design.Tokens, id string, guide bool) bool {
	clip, err := scenes.Load(id)
	if err != nil {
		return false
	}
	ctx := ui.Current()
	active, hidden := ctx.WindowActive(), ctx.WindowHidden()
	ui.Watch(active.Get, func(_, _ bool) { el.Repaint() })
	ui.Watch(hidden.Get, func(_, _ bool) { el.Repaint() })
	start := ctx.Now()
	last := -1
	var bitmap *ui.Bitmap
	var buffers [2]*image.RGBA
	next := 0
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 || hidden.Peek() {
			return
		}
		fit := ui.Cover
		if !guide {
			w := sceneWidth(r.W, r.H)
			if w <= 0 {
				return
			}
			fit = ui.Contain
			r = ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-w*.5)/2 - 49, W: w, H: w * .5}
		}
		f := scenes.Frames - 1
		if clip != nil && active.Peek() && !p.ReduceMotion() {
			elapsed := max(0, p.Now().Sub(start))
			f = min(f, int(elapsed/scenes.FrameTime))
			if f < scenes.Frames-1 {
				p.RepaintAfter(scenes.FrameTime - elapsed%scenes.FrameTime)
			}
		}
		if f != last {
			if buffers[next] == nil {
				buffers[next] = image.NewRGBA(image.Rect(0, 0, scenes.Width*4, scenes.Height*4))
			}
			img := buffers[next]
			paintScene(img, clip, f, t.IsDark, guide)
			if bitmap == nil {
				bitmap = ui.NewBitmap(img)
			} else {
				bitmap.Update(img)
			}
			last = f
			next = 1 - next
			if f == scenes.Frames-1 {
				clip = nil
				buffers = [2]*image.RGBA{}
			}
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
func paintScene(img *image.RGBA, clip *scenes.Clip, f int, dark, guide bool) {
	var tiles [256][4][16]byte
	for index, rgb := range clip.Palette {
		red, green, blue := float64(rgb[0]), float64(rgb[1]), float64(rgb[2])
		luma := red*.26 + green*.62 + blue*.12
		saturation, opacity := 1.0, .84
		if guide {
			saturation = .56
			opacity = .46
		}
		tone := func(c float64) float64 {
			base := luma
			if !dark {
				base = math.Min(luma, 134)
			}
			return min(255, max(0, base+(c-luma)*saturation))
		}
		red, green, blue = tone(red), tone(green), tone(blue)
		for size := 1; size <= 3; size++ {
			tile := &tiles[size<<6|index]
			radius := [4]float64{0, .54, 1.15, 1.77}[size]
			for y := range 4 {
				for x := range 4 {
					a := opacity * max(0, min(1, radius+.5-math.Hypot(float64(y)-1.5, float64(x)-1.5)))
					tile[y][4*x] = byte(red * a)
					tile[y][4*x+1] = byte(green * a)
					tile[y][4*x+2] = byte(blue * a)
					tile[y][4*x+3] = byte(255 * a)
				}
			}
		}
	}
	cells := clip.Cells[f*scenes.Width*scenes.Height:][:scenes.Width*scenes.Height]
	for j, v := range cells {
		x, y := j%scenes.Width, j/scenes.Width
		edge := 16
		if !guide {
			edge = min(16, x, scenes.Width-1-x, 2*y, 2*(scenes.Height-1-y))
		}
		for k := range 4 {
			offset := (4*y+k)*img.Stride + x*16
			row := img.Pix[offset : offset+16]
			copy(row, tiles[v][k][:])
			if edge < 16 {
				for i, c := range row {
					row[i] = byte(int(c) * edge / 16)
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
		settingChoice(t, "新会话背景", "本机时间择景，动效播放一次", []string{"时令随机", "固定场景", "关闭"}, mode, func(i int) {
			next := a.appearance.Peek()
			if i == mode {
				return
			}
			next.Scene = []string{"", scenes.Select("", time.Now()), scenes.Off}[i]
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
