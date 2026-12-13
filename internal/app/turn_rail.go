package app

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/design"
)

type railRow struct {
	id string
	at int
}

// A steer is already inside its turn. Collapse retry chains to the latest
// attempt, so every mark represents a distinct sent user prompt.
func railRows(messages []data.Message) []railRow {
	var rows []railRow
	for i := range messages {
		m := &messages[i]
		if m.Role != "user" || m.Turn == nil || m.Unsent || m.ID == "" {
			continue
		}
		if n := len(rows); n > 0 && rows[n-1].id == m.RetryOf {
			rows[n-1] = railRow{m.ID, i}
		} else {
			rows = append(rows, railRow{m.ID, i})
		}
	}
	return rows
}

// Kettu outline/rail.ts: a compact left gutter and a bounded, evenly
// sampled set of dashes. Keyboard travel always visits every actual turn.
type railLayout struct {
	width, height, top float32
	count              int
}

func railGeometry(size ui.Size, n int) railLayout {
	w := min(float32(36), 18+max(0, (size.Width-700)/2))
	h := min(float32(n)*8, size.Height*.68)
	return railLayout{w, h, (size.Height - h) / 2, min(n, max(1, int(h/5)))}
}

func (g railLayout) dash(index, n int) int {
	if index < 0 || n == 0 {
		return -1
	}
	return min(g.count-1, index*g.count/n)
}

// Only the hovered row is projected. Do not parse Markdown, resolve
// references, load thumbnails or expose a tool result in the floating card.
func railText(value string, limit int) string {
	var b strings.Builder
	space := false
	for _, r := range value {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			space = b.Len() > 0
			continue
		}
		if limit <= 0 {
			b.WriteRune('…')
			break
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(r)
		limit--
	}
	return b.String()
}

func railPreview(m data.Message) (string, string) {
	title := railText(m.Content, 90)
	if title == "" {
		title = "未附文字"
		if len(m.Attachments) > 0 {
			title = fmt.Sprintf("%d 个附件", len(m.Attachments))
		}
	}
	if m.Turn == nil {
		return title, "没有文字回复"
	}
	body := railText(finalReply(m.Turn), 260)
	if body == "" {
		body = "没有文字回复"
		switch m.Turn.State {
		case data.TurnRunning:
			body = "正在回复…"
		case data.TurnFailed:
			body = "本轮失败"
		case data.TurnStopped:
			body = "本轮已停止"
		default:
			for _, e := range m.Turn.Entries {
				if e.Kind == data.EntryMedia && e.Media != nil {
					body = "回复包含媒体附件"
					break
				}
			}
		}
	}
	return title, body
}

func turnRail(t design.Tokens, viewport ui.Element, scroll *ui.ScrollState, messages func() []data.Message, anchors map[string]ui.Element) {
	size := viewport.Size()
	rows := ui.NewMemoFunc(func() []railRow { return railRows(messages()) }, slices.Equal)
	ui.Show(func() bool { return len(rows.Get()) >= 5 && size.Get().Height >= 84 && size.Get().Width >= 120 }, func() {
		layout := ui.NewMemo(func() railLayout { return railGeometry(size.Get(), len(rows.Get())) })
		selected := ui.NewSignal(-1)
		// Use real laid-out turn bounds. Long code blocks, open work groups
		// and embedded images have very different scroll weights.
		reading := ui.NewMemo(func() int {
			list := rows.Get()
			if scroll.MaxY()-scroll.Y() < 3 {
				return len(list) - 1
			}
			line := viewport.Bounds().Y + min(44, size.Get().Height*.18)
			return max(0, sort.Search(len(list), func(i int) bool {
				anchor, ok := anchors[list[i].id]
				if !ok { // ForStore can still be reconciling the next row.
					return true
				}
				r := anchor.Bounds()
				return r.H <= 0 || r.Y > line
			})-1)
		})
		pick := func(_, y float32) {
			n := len(rows.Peek())
			selected.Set(max(0, min(n-1, int(y*float32(n)/max(1, layout.Peek().height)))))
		}
		at := func() int {
			if i := selected.Peek(); i >= 0 {
				return i
			}
			return reading.Peek()
		}
		bar := ui.ButtonBase().KeepFocus().FocusRingOffset(0).FocusRingColor(t.Accent.Alpha(.68)).Label("会话时间线").Description(func() string {
			i := selected.Get()
			if i < 0 {
				i = reading.Get()
			}
			return fmt.Sprintf("第 %d / %d 轮，上下选择，回车跳转", i+1, len(rows.Get()))
		}).Style(s.Position(s.Absolute), s.Left(1), s.Top(func() float32 { return layout.Get().top }),
			s.Width(func() float32 { return layout.Get().width }), s.Height(func() float32 { return layout.Get().height }), s.Radius(6), s.Cursor(s.CursorPointer))
		bar.OnPointerMove(pick).OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 0 {
				pick(ev.X, ev.Y)
			}
		}).OnHover(func(over bool) {
			if !over {
				selected.Set(-1)
			}
		}).OnFocus(func(on bool) {
			if !on {
				selected.Set(-1)
			} else if selected.Peek() < 0 {
				selected.Set(reading.Peek())
			}
		}).OnKey(func(k ui.KeyEvent) bool {
			if k.Mods != 0 {
				return false
			}
			i, end := at(), len(rows.Peek())-1
			switch k.Key {
			case ui.KeyUp:
				i--
			case ui.KeyDown:
				i++
			case ui.KeyHome:
				i = 0
			case ui.KeyEnd:
				i = end
			case ui.KeyEscape:
				selected.Set(-1)
				return true
			default:
				return false
			}
			selected.Set(max(0, min(i, end)))
			return true
		}).OnClick(func() {
			i, list := at(), rows.Peek()
			if i >= 0 && i < len(list) {
				if anchor, ok := anchors[list[i].id]; ok {
					// A bounded ease lands even very long jumps without a spring tail.
					anchor.ScrollIntoView(ui.ScrollIntoViewOptions{
						Align: s.Start, Animation: &ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.EaseOut},
					})
				}
			}
			selected.Set(-1)
		})
		ui.WatchFunc(rows.Get, func(_, _ []railRow) { selected.Set(-1); bar.Repaint() }, slices.Equal)
		ui.Watch(selected.Get, func(_, _ int) { bar.Repaint() })
		ui.Watch(reading.Get, func(_, _ int) { bar.Repaint() })
		ui.Watch(layout.Get, func(_, _ railLayout) { bar.Repaint() })
		var widths []float32
		var last time.Time
		bar.Draw(func(p *ui.Painter, box ui.Rect) {
			g, n := layout.Peek(), len(rows.Peek())
			peak, current := g.dash(selected.Peek(), n), g.dash(reading.Peek(), n)
			if len(widths) != g.count {
				widths = make([]float32, g.count)
			}
			fraction := min(float32(1), max(.2, float32(p.Now().Sub(last))/float32(65*time.Millisecond)))
			if p.Now().Sub(last) > 100*time.Millisecond {
				fraction = .22
			}
			last = p.Now()
			moving := false
			for i := range widths {
				amount := float32(0)
				if peak >= 0 {
					d := max(i-peak, peak-i)
					if d < 4 {
						amount = [...]float32{1, .64, .32, .12}[d]
					}
				}
				delta := amount - widths[i]
				if !p.ReduceMotion() && (delta > .015 || delta < -.015) {
					widths[i] += fraction * delta
					moving = true
				} else {
					widths[i] = amount
				}
				w := widths[i]
				length := 6 + w*min(float32(19), box.W-12)
				color := t.TextPrimary.Alpha(.22 + .74*w)
				if i == current && peak < 0 {
					color = t.TextPrimary.Alpha(.58)
					length = max(length, 9)
				}
				y := box.Y + (float32(i)+.5)*box.H/float32(g.count)
				p.Fill(ui.Rect{X: box.X + 5, Y: float32(math.Round(float64(y))) - 1, W: length, H: 2}, color, 1)
			}
			if moving {
				p.AnimationFrame()
			}
		})
		index := func() int { return min(selected.Get(), len(rows.Get())-1) }
		ui.Show(func() bool { return index() >= 0 }, func() {
			preview := ui.NewMemo(func() [2]string {
				i, list, msgs := index(), rows.Get(), messages()
				if i < 0 || i >= len(list) || list[i].at >= len(msgs) || msgs[list[i].at].ID != list[i].id {
					return [2]string{}
				}
				title, reply := railPreview(msgs[list[i].at])
				return [2]string{title, reply}
			})
			height := func() float32 { return min(158, max(72, size.Get().Height-12)) }
			ui.Column().PassThrough(true).Label("回合预览").Style(s.Position(s.Absolute),
				s.Left(func() float32 { return layout.Get().width + 7 }),
				s.Top(func() float32 {
					g := layout.Get()
					y := g.top + (float32(index())+.5)*g.height/float32(max(1, len(rows.Get())))
					return max(6, min(y-height()/2, size.Get().Height-height()-6))
				}), s.Width(func() float32 { return min(320, max(1, size.Get().Width-layout.Get().width-16)) }), s.Height(height),
				s.Overflow(s.Clip), s.PaddingX(14), s.PaddingY(func() float32 { return min(14, max(6, (height()-58)/2)) }), s.Gap(6), s.Background(t.Surface), s.Radius(13),
				s.BorderWidth(1), s.BorderColor(t.SurfaceHover), s.Shadow(t.ShadowFloat), s.Enter(s.Opacity(0)), ui.Animate(&ui.Transition{Animation: fade})).Children(func() {
				ui.Text(func() string { return preview.Get()[0] }).Style(s.Width(s.Fill), s.MaxLines(1), s.NoShrink(true), s.FontWeight(s.Semibold), s.FontSize(13.5), s.LineHeight(1.35), s.TextColor(t.TextPrimary))
				ui.Text(func() string { return preview.Get()[1] }).Style(s.Width(s.Fill), s.MaxLines(func() int { return max(1, min(4, int((height()-60)/24))) }), s.FontSize(12.5), s.LineHeight(1.4), s.TextColor(t.TextSecondary))
			})
		})
	})
}
