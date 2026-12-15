package app

import (
	"image"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/design"
	"myade/internal/voice"
)

const voiceBarHeight float32 = 44

// Keep the editor, attachment tiles and suggestion state mounted. The plate
// morphs around them, anchored at its lower edge; neither the message list
// nor the workspace moves even when the draft is several lines tall.
type voiceMotion struct{ dial *ui.Animated }

func (v *voicePane) motion() voiceMotion {
	return voiceMotion{ui.AnimateTo(func() float32 {
		if v.held.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.Linear})}
}

func smoothVoice(start, end, value float32) float32 {
	x := min(1, max(0, (value-start)/(end-start)))
	return x * x * (3 - 2*x)
}

func (m voiceMotion) content() float32 { return 1 - smoothVoice(0, .37, m.dial.Get()) }

func (a *App) composerCard(t design.Tokens, m voiceMotion, contents func()) {
	v := a.voice
	card := ui.Column().Style(s.Width(s.Fill))
	a.bindVoiceComposer(card)
	bounds := card.Size()
	topInset := func() float32 {
		return max(0, bounds.Get().Height-voiceBarHeight) * smoothVoice(.14, .95, m.dial.Get())
	}
	card.Children(func() {
		plate := ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0),
			s.Top(topInset),
			s.Radius(func() float32 { return design.RadiusPane + 3*m.dial.Get() }),
			s.Background(func() s.Color { return t.Surface.Mix(t.PaneMain, .64*m.dial.Get()) }),
			s.Shadow(t.ShadowCardHover), s.BorderWidth(1),
			s.BorderColor(func() s.Color { return t.TextSecondary.Alpha(.56 * m.dial.Get()) }))
		a.attachmentTarget(ui.Column(), t).Disabled(v.held).DimDisabled(false).Style(
			s.Width(s.Fill), s.Padding(11, 12, 9), s.Gap(8), s.Radius(design.RadiusPane), s.Opacity(m.content)).Children(contents)
		v.voiceArtwork(t, m, plate.Size())
	})
}

func (v *voicePane) voiceArtwork(t design.Tokens, m voiceMotion, plate ui.Reader[ui.Size]) {
	layer := ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0),
		s.Height(voiceBarHeight+orbSize), s.Opacity(func() float32 { return smoothVoice(.23, .86, m.dial.Get()) }))
	var art orbArt
	ui.Watch(plate.Get, func(_, _ ui.Size) { layer.Repaint() })
	ui.Watch(v.state.Get, func(_, _ *voice.State) {
		if m.dial.Peek() > 0 {
			layer.Repaint()
		}
	})
	ui.Watch(m.dial.Get, func(at, _ float32) {
		if at == 0 {
			art = orbArt{}
		}
		layer.Repaint()
	})
	layer.Draw(func(p *ui.Painter, r ui.Rect) {
		at := m.dial.Peek()
		if at <= .23 || r.W < 80 {
			return
		}
		st := v.state.Peek()
		ready := st.Phase == "recording"
		if art.advance(p.Now(), st, p.ReduceMotion()) {
			p.RepaintAfter(time.Second / 60)
		}
		top := r.Y + r.H - voiceBarHeight
		center := r.X + r.W*.5
		// Fade and fold down into the centre of the strip on release,
		// independently of the editor's own opacity curve.
		open := smoothVoice(.26, 1, at)
		size := min(orbSize, r.W-18) * (.68 + .32*open)
		box := ui.Rect{X: center - size/2, Y: top + 6 - size + 51*(1-open), W: size, H: size}
		if edge := r.Y + r.H - plate.Peek().Height; open > 0 && edge > box.Y {
			p.Clip(ui.Rect{X: box.X, Y: box.Y, W: size, H: min(size, edge-box.Y)}, 0, func() {
				p.Image(art.bitmap(t, p.ReduceMotion()), box, ui.Contain)
			})
		}

		ink := s.RGB(58, 126, 246)
		if t.IsDark {
			ink = s.RGB(110, 179, 255)
		}
		indicator := t.TextSecondary
		if ready {
			indicator = s.RGB(226, 67, 73)
		}
		p.Fill(ui.Rect{X: r.X + 19, Y: top + 16, W: 12, H: 12}, indicator, 6)
		step := min(float32(9.4), (r.W-78)/21)
		for i, b := range art.bands {
			height := float32(3 + 24*math.Sqrt(b))
			p.Fill(ui.Rect{X: center + float32(i-10)*step - 1.6, Y: top + 31 - height, W: 3.2, H: height}, ink, 1.6)
		}
	})
}

// One transparent, double-buffered layer instead of a widget for each dot.
// Camera-facing light ribbons, ordered stipple and a narrow rim give the
// silhouette depth even in stillness. No artificial microphone activity:
// motion integrates the real level; each column responds to its own band.
const (
	orbGrid = 64
	dotSize = 6
	orbSize = orbGrid * dotSize / 2
)

type orbArt struct {
	last         time.Time
	level, phase float64
	bands        [21]float64
	buffers      [2]*image.RGBA
	next         int
	image        *ui.Bitmap
	dirty        bool
}

func (a *orbArt) advance(now time.Time, st *voice.State, reduced bool) bool {
	seconds := min(.07, max(0, now.Sub(a.last).Seconds()))
	if a.last.IsZero() {
		seconds = 1.0 / 45
	}
	a.last = now
	if reduced {
		a.bands = st.Bands
		if a.level != 0 || a.phase != 0 {
			a.level, a.phase = 0, 0
			a.dirty = true
		}
		return false
	}
	needs := false
	approach := func(dst *float64, target float64) {
		tau := .035
		if target < *dst {
			tau = .11
		}
		if math.Abs(target-*dst) < .004 {
			*dst = target
			return
		}
		*dst += (target - *dst) * (1 - math.Exp(-seconds/tau))
		needs = true
	}
	approach(&a.level, st.Level)
	for i, b := range st.Bands {
		approach(&a.bands[i], b)
	}
	if a.level > .005 {
		a.phase += seconds * a.level * 5.1
		needs = true
	}
	a.dirty = a.dirty || needs
	return needs
}

func (a *orbArt) bitmap(t design.Tokens, reduced bool) *ui.Bitmap {
	if a.image != nil && !a.dirty {
		return a.image
	}
	if a.buffers[a.next] == nil {
		a.buffers[a.next] = image.NewRGBA(image.Rect(0, 0, orbGrid*dotSize, orbGrid*dotSize))
	}
	dst := a.buffers[a.next]
	a.paint(dst, t, reduced)
	if a.image == nil {
		a.image = ui.NewBitmap(dst)
	} else {
		a.image.Update(dst)
	}
	a.next = 1 - a.next
	a.dirty = false
	return a.image
}

// Fixed spatial noise, not frame noise: highlights glide without flicker.
func voiceGrain(x, y int) float64 {
	h := uint32(y*orbGrid+x+11) * 0x9e3779b1
	h = (h ^ (h >> 16)) * 0x7feb352d
	h = (h ^ (h >> 15)) * 0x846ca68b
	return float64(h^(h>>16)) / 4294967296
}

func (a *orbArt) paint(dst *image.RGBA, t design.Tokens, reduced bool) {
	clear(dst.Pix)
	shade, mid, glint := s.RGB(45, 91, 158), s.RGB(75, 149, 242), s.RGB(203, 237, 255)
	if !t.IsDark {
		shade, mid, glint = s.RGB(82, 101, 135), s.RGB(38, 62, 106), s.RGB(14, 32, 66)
	}
	rank := [16]float64{0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5}
	amp, phase := math.Sqrt(a.level), a.phase
	for col := 0; col < orbGrid; col++ {
		x := (float64(col) - 31.5) / 22.7
		local := float64(0)
		if !reduced {
			local = a.bands[min(20, max(0, int(x*10+10)))]
		}
		curve := .24 + .4*x - .11*x*x + .038*math.Sin(x*4.3-1+phase) + .10*amp*math.Sin(phase*1.35+x*3) + .055*local
		for row := 0; row < orbGrid; row++ {
			y := (float64(row) - 31.5) / 22.7
			r := math.Hypot(x, y)
			if r > 1.34 {
				continue
			}
			noise := voiceGrain(col, row)
			theta := math.Atan2(y, x)
			boundary := .984 + .011*math.Sin(theta*3+phase) + .016*math.Sin(theta*5-1+phase) + amp*(.035+.044*math.Sin(theta*4-phase)+.019*math.Sin(theta*7+phase)) + .031*local
			depth := boundary - r
			var value, rad float64
			if depth < 0 {
				if noise > .19+depth*.56 {
					continue
				}
				value = .3 + .63*voiceGrain(row, col)
				rad = .52 + 1.05*value
			} else {
				// A folded band with bright edge and diffuse reflection,
				// plus a thin reflected light on the far side of the globe.
				d := y + curve
				seam := 1 / (1 + 510*d*d)
				fold := max(0, 1-math.Abs(d+.14)*3.25)
				edge := max(0, 1-5*depth)
				lower := math.Max(0, math.Sin(theta*2.2-1.0))
				rim := edge * (.4 + .48*lower)
				reflected := max(0, 1-3*math.Abs(y+.29*x-.86))
				light := .67*seam + .36*fold + rim + .49*reflected + .22*max(0, -x)
				grain := .64*noise + .36*(rank[(row&3)*4+(col&3)]/16)
				value = min(1, .08+light+.07*local+.08*amp+.28*(grain-.5))
				if grain+.84*light < .48 {
					continue
				}
				rad = .55 + 2.13*value + .34*grain
			}
			c := shade.Mix(mid, float32(min(1, value*1.63))).Mix(glint, float32(max(0, value*2.5-1.5)))
			stampVoiceDot(dst, col*dotSize, row*dotSize, c, rad, min(1, value*1.35+.22))
		}
	}
}

func stampVoiceDot(img *image.RGBA, x, y int, ink s.Color, radius, opacity float64) {
	for i := range dotSize {
		line := (y+i)*img.Stride + x*4
		for j := range dotSize {
			dx, dy := float64(j)-2.5, float64(i)-2.5
			alpha := min(1, max(0, radius+.5-math.Sqrt(dx*dx+dy*dy))) * opacity
			if alpha == 0 {
				continue
			}
			pix := img.Pix[line+4*j:][:4]
			pix[0], pix[1], pix[2], pix[3] = uint8(float64(ink.R)*alpha), uint8(float64(ink.G)*alpha), uint8(float64(ink.B)*alpha), uint8(255*alpha)
		}
	}
}
