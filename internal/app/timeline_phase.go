package app

import (
	"fmt"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/design"
)

// Match Kettu's nine-cell patterns. Only the small painted area ticks.
func dotOpacity(kind data.ActivityKind, index int, ms int64) float32 {
	x, y := float64(index%3), float64(index/3)
	cycle := func(period int64, offset float64) float64 {
		v := float64(ms%period)/float64(period) - offset
		return v - math.Floor(v)
	}
	trail := func(f float64) float64 { return max(0, 1-f/.4) }
	var light float64
	switch kind {
	case data.ActivityThought:
		offset := [9]float64{0, .53, .21, .78, .37, .91, .12, .66, .45}
		light = max(0, 1-math.Abs(cycle(2000, offset[index])-.15)/.15)
	case data.ActivityRead:
		light = trail(cycle(1500, (y*1.2+x*.3)/3.6))
	case data.ActivitySearch:
		f := cycle(1600, 0)
		light = max(0, 1-math.Abs(x-(2-math.Abs(4*f-2))))
	case data.ActivityEdit:
		light = 1 - math.Abs(2*cycle(1400, (x+y)/2)-1)
	case "fetch", "compact":
		d := math.Hypot(x-1, y-1)
		if kind == "compact" {
			d = math.Sqrt2 - d
		}
		light = trail(cycle(1200, d/2.6))
	case "writing":
		light = min(1, max(0, (.62-cycle(1800, float64(index)*.05))/.07))
	default:
		ring := [9]int{0, 1, 2, 7, -1, 3, 6, 5, 4}
		if ring[index] >= 0 {
			light = trail(cycle(960, float64(ring[index])/8))
		}
	}
	return .22 + .78*float32(light)
}

func workDots(t design.Tokens) { phaseDots(t, "") }

func phaseDots(t design.Tokens, kind data.ActivityKind) ui.Element {
	c := ui.Current()
	active, hidden := c.WindowActive(), c.WindowHidden()
	animate := ui.NewMemo(func() bool { return active.Get() && !hidden.Get() })
	dots := ui.Box().Style(s.Width(12), s.Height(12), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		var ms int64
		if animate.Peek() && !p.ReduceMotion() {
			ms = p.Now().UnixMilli()
			p.RepaintAfter(60 * time.Millisecond)
		}
		for i := 0; i < 9; i++ {
			dot := ui.Rect{X: r.X + float32(i%3)*4 + .5, Y: r.Y + float32(i/3)*4 + .5, W: 3, H: 3}
			p.Fill(dot, t.Accent.Alpha(dotOpacity(kind, i, ms)), 1.5)
		}
	})
	// Restart only the painted region when the foreground window returns.
	ui.Watch(animate.Get, func(_, _ bool) { dots.Repaint() })
	return dots
}

func currentPhase(turn *data.Turn) data.ActivityKind {
	if turn.Stopping {
		return "stopping"
	}
	for _, e := range turn.Entries {
		if e.Request == data.RequestPending && (e.Kind == data.EntryApproval || e.Kind == data.EntryQuestion && !e.NonBlocking) {
			return "waiting"
		}
	}
	if turn.Status != "" {
		return data.ActivityThought
	}
	for i := len(turn.Entries) - 1; i >= 0; i-- {
		e := turn.Entries[i]
		if e.Kind == data.EntryText && i == len(turn.Entries)-1 {
			return "writing"
		}
		if isWork(e) && workRunning(e.ActivityStatus) {
			return e.Activity
		}
	}
	return ""
}

func (a *App) timelinePhase(t design.Tokens, m *ui.Store[data.Message]) {
	c := ui.Current()
	start := m.Peek().Turn.StartedAt
	// Use the window clock for ticks, including the tester's fixed clock.
	elapsed := time.Duration(0)
	if !start.IsZero() {
		elapsed = max(0, time.Since(start))
	}
	base := c.Now().Add(-elapsed)
	seconds := ui.NewSignal(int(elapsed.Seconds()))
	var cancel func()
	var schedule func()
	schedule = func() {
		cancel = c.After(time.Second, func() {
			seconds.Set(int(c.Now().Sub(base).Seconds()))
			schedule()
		})
	}
	schedule()
	ui.OnCleanup(func() { cancel() })
	phase := ui.NewMemo(func() data.ActivityKind { return currentPhase(m.Get().Turn) })
	ui.Row().Style(s.Gap(7), s.Align(s.Center), s.Padding(3, 1), s.MinWidth(0), s.TextColor(t.TextMuted)).Children(func() {
		ui.DynamicOn(phase.Get, func(k data.ActivityKind) {
			if k == "waiting" || k == "stopping" {
				ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(t.StatusWarn))
			} else {
				phaseDots(t, k)
			}
		})
		ui.Text(func() string { return turnStatus(m.Get().Turn) }).Style(s.FontSize(12), s.MinWidth(0))
		ui.Text(func() string { n := seconds.Get(); return fmt.Sprintf("· %d:%02d", n/60, n%60) }).Style(s.FontSize(11), s.NoShrink(true))
		timelineTokens(m)
	})
}

func timelineTokens(m *ui.Store[data.Message]) {
	ui.Show(func() bool {
		turn := m.Get().Turn
		return turn.TotalTokens > 0 || turn.ContextWindow > 0
	}, func() {
		ui.Text(func() string {
			turn := m.Get().Turn
			if turn.ContextWindow > 0 {
				return fmt.Sprintf("· 上下文 %d/%d · %d tokens", turn.ContextUsed, turn.ContextWindow, turn.TotalTokens)
			}
			return fmt.Sprintf("· %d tokens", turn.TotalTokens)
		}).Tooltip("Agent 报告的用量").Style(s.FontSize(11), s.SingleLine(true), s.MinWidth(0))
	})
}
