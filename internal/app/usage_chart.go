package app

import (
	"fmt"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/design"
)

func usageChart(t design.Tokens, r usageSummary) {
	ui.Column().Style(usageSurface(t), s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text("用量趋势").Style(s.FontSize(16), s.FontWeight(s.Semibold))
			unit := "按日"
			if r.span > 1 {
				unit = fmt.Sprintf("每 %d 天", r.span)
			}
			ui.Text(unit+" · Token").Style(s.FontSize(11.5), s.TextColor(t.TextMuted))
		})
		if r.peak == 0 {
			hint := "所选范围内暂无回合记录"
			if r.totals.Turns > 0 {
				hint = "已有回合，但 Agent 未上报 Token 用量"
			}
			ui.Box().Style(s.Height(154), s.Align(s.Center), s.Justify(s.Center), s.Background(t.Sunken), s.Radius(8)).Children(func() {
				ui.Text(hint).Style(s.FontSize(13), s.TextColor(t.TextSecondary))
			})
			return
		}
		const height float32 = 154
		step := math.Pow10(int(math.Floor(math.Log10(float64(r.peak) / 4))))
		top := int64(math.Ceil(float64(r.peak)/4/step)*step) * 4
		top = max(top, 4)
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.MarginTop(4), s.Align(s.Start)).Children(func() {
			ui.Column().Style(s.Width(54), s.Height(height), s.Align(s.End)).Children(func() {
				for i := range 5 {
					ui.Text(usageShort(top*int64(4-i)/4)).Style(s.Position(s.Absolute), s.Top(float32(i)*height/4-6), s.Right(0), s.FontSize(10.5), s.TextColor(t.TextMuted))
				}
			})
			ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(7)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(height), s.Align(s.End)).Children(func() {
					for i := range 5 {
						ui.Box().Style(s.Position(s.Absolute), s.Top(float32(i)*height/4), s.Left(0), s.Right(0), s.Height(1), s.Background(t.SurfaceHover))
					}
					for _, b := range r.series {
						label := b.from.Format(time.DateOnly)
						if !b.from.Equal(b.to) {
							label += " 至 " + b.to.Format(time.DateOnly)
						}
						if b.total == 0 {
							label += " · 无 Token 记录"
						} else {
							label += " · " + usageNumber(b.total) + " Token"
							if len(r.agents) > 1 {
								for i, n := range b.values {
									if n > 0 {
										label += "\n" + usageAgent(r.agents[i].AgentID) + "  " + usageNumber(n)
									}
								}
							}
						}
						ui.Column().Label(label).Tooltip(label).Style(s.Height(height), s.Grow(1), s.Basis(s.Px(0)), s.MinWidth(0), s.Justify(s.End), s.Align(s.Center), s.Hover(s.Background(t.AccentSoft))).Children(func() {
							for i := len(b.values) - 1; i >= 0; i-- {
								if n := b.values[i]; n > 0 {
									ui.Box().Style(s.Width(s.Percent(66)), s.MaxWidth(54), s.Height(height*float32(n)/float32(top)), s.Background(usageColor(r.agents[i].AgentID)))
								}
							}
						})
					}
				})
				// Use exactly the bar widths, including for a single day. Keep
				// labels sparse and let them extend beyond their narrow column.
				ui.Row().Style(s.Width(s.Fill), s.Height(14)).Children(func() {
					n := len(r.series)
					next := 0
					for i, b := range r.series {
						ui.Box().Style(s.Grow(1), s.Basis(s.Px(0)), s.MinWidth(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							if i != next*(n-1)/max(1, min(n, 7)-1) {
								return
							}
							next++
							format := "01-02"
							if r.span > 12 {
								format = "06-01"
							}
							ui.Text(b.from.Format(format)).Style(s.Position(s.Absolute), s.Width(44), s.TextAlign(s.Center), s.FontSize(10.5), s.TextColor(t.TextMuted))
						})
					}
				})
			})
		})
		ui.Row().Style(s.Gap(17), s.Justify(s.Center), s.Wrap(true)).Children(func() {
			for _, ag := range r.agents {
				if ag.Reported == 0 {
					continue
				}
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					usageDot(ag.AgentID)
					ui.Text(usageAgent(ag.AgentID)).Style(s.FontSize(11.5), s.TextColor(t.TextSecondary))
				})
			}
		})
	})
}
