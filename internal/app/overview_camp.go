package app

import (
	"embed"
	"fmt"
	"math"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/design"
)

//go:embed camp/*.png
var campArt embed.FS

func campScene(path string) func() *ui.Bitmap {
	return sync.OnceValue(func() *ui.Bitmap {
		raw, _ := campArt.ReadFile(path)
		b, err := ui.DecodeBitmap(raw)
		if err != nil {
			return nil
		}
		return b.Pixelated()
	})
}

var campDawn = campScene("camp/dawn.png")
var campDusk = campScene("camp/dusk.png")

// Keep both sun and shoreline in view. Wide windows extend the landscape
// either side of the sun without stretching the sun or its reflection.
func drawCampScene(p *ui.Painter, r ui.Rect, dark bool) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	scene, sun, ground := campDawn, float32(.68), float32(.67)
	if dark {
		scene, sun, ground = campDusk, .55, .58
	}
	art := scene()
	if art == nil {
		return
	}
	iw, ih := art.Size()
	w, h := float32(iw), float32(ih)
	sh := min(h*.80, max(h*.49, w*r.H/r.W))
	sw := min(w, sh*r.W/r.H)
	crop := ui.Rect{X: (w - sw) / 2, Y: min(h-sh, max(0, ground*h-sh*.74)), W: sw, H: sh}
	if sw*r.H >= sh*r.W-1 {
		p.ImageRegion(art, crop, r)
		return
	}
	mid := float32(math.Round(float64(sun * r.W)))
	half := float32(math.Round(float64(.08 * w * r.H / sh)))
	src := [4]float32{0, (sun - .08) * w, (sun + .08) * w, w}
	dst := [4]float32{0, mid - half, mid + half, r.W}
	for i := range 3 {
		p.ImageRegion(art, ui.Rect{X: src[i], Y: crop.Y, W: src[i+1] - src[i], H: sh}, ui.Rect{X: r.X + dst[i], Y: r.Y, W: dst[i+1] - dst[i], H: r.H})
	}
}

func (a *App) campHero(t design.Tokens, selected *ui.Signal[string], agents func() []campAgent) {
	hero := ui.Box().Style(s.Width(s.Fill), s.NoShrink(true), s.MinWidth(0), s.Background(t.SurfaceAlt), s.Overflow(s.Clip), s.Radius(14))
	size := hero.Size()
	hero.Style(s.Height(func() float32 { return min(226, max(180, size.Get().Width*.25)) }))
	hero.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Clip(r, 14, func() { drawCampScene(p, r, t.IsDark) })
	})
	ctx := ui.Current()
	active, hidden := ctx.WindowActive(), ctx.WindowHidden()
	animate := ui.NewMemo(func() bool { return active.Get() && !hidden.Get() })
	hero.Children(func() {
		ui.Show(func() bool { return len(agents()) > 0 }, func() {
			all := func() bool { return selected.Get() == "" }
			ui.ButtonBase().Label("筛选：全部").Checked(all).OnClick(func() { selected.Set("") }).
				Style(s.Position(s.Absolute), s.Left(12), s.Top(12), s.Height(26), s.PaddingX(13), s.Align(s.Center), s.Justify(s.Center), s.Radius(8),
					s.Cursor(s.CursorPointer), s.Background(campPlaque), s.TextColor(campWhite), s.FontSize(12), s.FontWeight(s.Semibold),
					s.When(all, s.Background(campWhite), s.TextColor(campNavy)), s.Hover(s.Background(campAqua), s.TextColor(campNavy))).
				Children(func() { ui.Text("全部") })
			ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(12), s.Justify(s.Center), s.Align(s.End),
				s.PaddingX(func() float32 { return max(0, (size.Get().Width-490)*.32) })).Children(func() {
				ui.ForStore(agents, func(c campAgent) string { return c.Agent.ID }, func(c *ui.Store[campAgent]) {
					campButton(c, selected, animate)
				})
			})
		}, func() {
			ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(18), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Padding(7, 10), s.Gap(10), s.Align(s.Center), s.Background(campPlaque), s.TextColor(campWhite), s.Radius(10)).Children(func() {
					ui.Text("尚未启用 Agent").Style(s.FontSize(12))
					button(t, BtnPrimary, BtnXS, a.openAgentSettings, func() { ui.Text("管理 Agent") }).Label("管理 Agent")
				})
			})
		})
	})
}

var (
	campNavy   = s.Hex("#19213b")
	campWhite  = s.Hex("#fffef4")
	campAqua   = s.Hex("#84f6ff")
	campPlaque = s.RGBA(18, 22, 48, .81)
)

func campButton(c *ui.Store[campAgent], selected *ui.Signal[string], animate *ui.Memo[bool]) {
	ag := c.Peek().Agent
	ctx := ui.Current()
	isSelected := func() bool { return selected.Get() == ag.ID }
	title := func() string {
		v := c.Get()
		if v.Needs+v.Working+v.Done == 0 {
			return ag.Name + " · 空闲"
		}
		return fmt.Sprintf("%s · 需要你 %d · 工作中 %d · 已完成 %d", ag.Name, v.Needs, v.Working, v.Done)
	}
	var tapped time.Time
	hovered := ui.NewSignal(false)
	btn := ui.ButtonBase().Label("筛选："+ag.Name).Description(title).Tooltip(title).Checked(isSelected).OnHover(hovered.Set).
		Style(s.Basis(s.Px(0)), s.Grow(1), s.MinWidth(0), s.MaxWidth(158), s.Height(122), s.Align(s.Center), s.Direction(s.Vertical), s.Justify(s.End), s.Radius(10), s.Cursor(s.CursorPointer))
	narrow := func() bool { return btn.Size().Get().Width < 86 }
	btn.Children(func() {
		var sprite ui.Element
		btn.OnClick(func() {
			tapped = ctx.Now()
			if selected.Peek() == ag.ID {
				selected.Set("")
			} else {
				selected.Set(ag.ID)
			}
			sprite.Repaint()
		})
		sprite = ui.Box().Style(s.Width(s.Fill), s.Height(100), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
			drawCamperFrame(p, r, c.Peek(), selected.Peek() == ag.ID, animate.Peek(), tapped)
		})
		ui.Watch(animate.Get, func(_, _ bool) { sprite.Repaint() })
		ui.Watch(isSelected, func(_, _ bool) { sprite.Repaint() })
		ui.Watch(func() [3]int { v := c.Get(); return [3]int{v.Needs, v.Working, v.Done} }, func(now, prev [3]int) {
			// One brief cheer on finishing. Old completions are static badges.
			if now[2] > prev[2] && now[0]+now[1] == 0 && animate.Peek() {
				tapped = ctx.Now()
			}
			sprite.Repaint()
		})
		ui.Box().Style(s.PaddingX(9), s.MaxWidth(s.Percent(98)), s.Height(22), s.Background(campPlaque), s.TextColor(campWhite), s.Radius(7), s.Align(s.Center), s.Justify(s.Center),
			s.FontSize(12), s.FontWeight(s.Semibold), s.When(narrow, s.FontSize(10.5), s.PaddingX(4)), s.When(hovered.Get, s.Background(campWhite), s.TextColor(campNavy)), s.When(isSelected, s.Background(campAqua), s.TextColor(campNavy))).Children(func() {
			ui.Text(func() string {
				if narrow() {
					switch ag.ID {
					case "antigravity":
						return "Agy"
					case "opencode":
						if btn.Size().Get().Width < 64 {
							return "OC"
						}
					}
				}
				return ag.ShortName
			}).Style(s.SingleLine(true), s.MinWidth(0))
		})
	})
}

// Only the sprite asks for another paint. Offscreen elements are culled
// by MyGo and never reschedule. Hidden or inactive windows rest as well.
func drawCamperFrame(p *ui.Painter, r ui.Rect, v campAgent, selected, foreground bool, tap time.Time) {
	row := campRows[v.Agent.Icon]
	now := p.Now()
	move := foreground && !p.ReduceMotion()
	ms := now.UnixMilli() + int64(421*row)
	pose, dy, beat := campRest, 0, 0
	if v.Needs == 0 && v.Working > 0 {
		pose = campTapLeft
	}
	if move {
		switch {
		case !tap.IsZero() && now.Sub(tap) < 480*time.Millisecond:
			pose = campWave
			dy = []int{2, 5, 8, 9, 8, 6, 3, 1}[max(0, now.Sub(tap).Milliseconds()/60)]
			p.RepaintAfter(60 * time.Millisecond)
		case v.Needs > 0:
			if ms/510%2 == 0 {
				pose = campWave
				dy = 2
			}
			p.RepaintAfter(510 * time.Millisecond)
		case v.Working > 0:
			beat = int(ms / 220 % 6)
			pose = campTapLeft + beat%2
			dy = beat % 2
			p.RepaintAfter(220 * time.Millisecond)
		default:
			// One short blink every few seconds, no frame loop while idle.
			phase := ms % 4200
			wait := 4200 - phase
			if phase < 165 {
				pose = campBlink
				wait = 165 - phase
			}
			p.RepaintAfter(time.Duration(wait) * time.Millisecond)
		}
	}
	scale := p.Scale()
	unit := max(1, float32(math.Floor(float64(min(3, r.W/campTile)*scale)))) / scale
	cx, feet := r.X+r.W*.5, r.Y+r.H-11
	// Stepped ellipses keep the focus ring on the ground plane when the
	// character jumps, rather than highlighting a rectangular hit target.
	if selected {
		for i, w := range [...]float32{.56, .84, 1, 1, .84, .56} {
			half := (unit*9 + 5) * w
			p.Fill(ui.Rect{X: cx - half, Y: feet - 5 + float32(2*i), W: half * 2, H: 2}, campAqua, 0)
		}
	}
	for i, w := range [...]float32{.76, 1, 1, .76} {
		half := unit * 8.5 * w
		p.Fill(ui.Rect{X: cx - half, Y: feet - 3 + float32(2*i), W: half * 2, H: 2}, s.RGBA(14, 13, 37, .68), 0)
	}
	edge := campTile * unit
	dst := ui.Rect{X: cx - edge/2, Y: feet - 26*unit - float32(dy), W: edge, H: edge}
	p.ImageRegion(campSheet(), ui.Rect{X: float32(pose * campTile), Y: float32(row * campTile), W: campTile, H: campTile}, dst)
	// Shorter silhouettes leave breathing room for their speech bubbles.
	y := dst.Y + []float32{2, 8, 2, 4, 5}[row]*unit - 24
	if v.Needs > 0 || v.Working > 0 || v.Done > 0 {
		campBubble(p, cx, max(r.Y-2, y), v, beat)
	}
}

func campBubble(p *ui.Painter, cx, y float32, v campAgent, beat int) {
	bg := campWhite
	switch {
	case v.Needs > 0:
		bg = s.Hex("#ffcf61")
	case v.Working == 0:
		bg = s.Hex("#82efbf")
	}
	p.Fill(ui.Rect{X: cx - 13, Y: y, W: 26, H: 18}, campNavy, 6)
	p.Fill(ui.Rect{X: cx - 12, Y: y + 1, W: 24, H: 16}, bg, 5)
	p.Fill(ui.Rect{X: cx - 2, Y: y + 16, W: 4, H: 4}, bg, 0)
	switch {
	case v.Needs > 0:
		p.Fill(ui.Rect{X: cx - 1.5, Y: y + 3, W: 3, H: 7}, campNavy, 0)
		p.Fill(ui.Rect{X: cx - 1.5, Y: y + 12, W: 3, H: 3}, campNavy, 0)
	case v.Working > 0:
		for i := range 3 {
			height := float32(0)
			if beat/2 == i {
				height = 2
			}
			p.Fill(ui.Rect{X: cx - 7 + float32(i)*5, Y: y + 8 - height, W: 3, H: 3}, campNavy, 1)
		}
	default:
		for i, step := range [...]float32{8, 10, 12, 10, 8, 6, 4} {
			p.Fill(ui.Rect{X: cx - 7 + 2*float32(i), Y: y + step, W: 3, H: 3}, campNavy, 0)
		}
	}
}
