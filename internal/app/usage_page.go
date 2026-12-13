package app

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
)

func (a *App) usageButton(t design.Tokens) {
	ui.ButtonBase().Label("用量统计").Style(treeRowStyle(t, 36, 10), s.Justify(s.Start), s.Gap(8), s.When(a.usageOpen.Get, s.Background(t.AccentSoft), s.TextColor(t.Accent))).OnClick(func() {
		a.usageOpen.Set(!a.usageOpen.Peek())
		a.extensionTab.Set("")
	}).Children(func() {
		ui.Row().Style(s.Height(15), s.Width(15), s.Align(s.End), s.Gap(2)).Children(func() {
			for _, h := range []float32{8, 15, 11} {
				ui.Box().Style(s.Width(3.5), s.Height(h), s.Background(t.Accent), s.Radius(1))
			}
		})
		ui.Text("用量统计").Style(s.FontWeight(s.Medium))
	})
}

func usageAgent(id string) string {
	if id == "antigravity" {
		return "AGY"
	}
	for _, ag := range data.Agents {
		if ag.ID == id {
			return ag.Name
		}
	}
	return id
}

func usageColor(id string) s.Color {
	switch id {
	case "codex":
		return s.Hex("#407CFF")
	case "claude-code":
		return s.Hex("#9065EC")
	case "pi":
		return s.Hex("#22B6A4")
	case "opencode":
		return s.Hex("#7895C7")
	case "antigravity":
		return s.Hex("#EC9843")
	default:
		return s.Hex("#919DB0")
	}
}

func usageNumber(n int64) string {
	v := strconv.FormatInt(n, 10)
	for i := len(v) - 3; i > 0; i -= 3 {
		v = v[:i] + "," + v[i:]
	}
	return v
}

func usageShort(n int64) string {
	for _, unit := range []struct {
		n      int64
		suffix string
	}{{1_000_000_000, "B"}, {1_000_000, "M"}, {1_000, "K"}} {
		if n >= unit.n {
			return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", float64(n)/float64(unit.n)), "0"), ".") + unit.suffix
		}
	}
	return strconv.FormatInt(n, 10)
}

func usageOption(t design.Tokens, label string, active func() bool, choose func()) {
	ui.ButtonBase().Label(label).OnClick(choose).Style(
		s.Height(30), s.Padding(0, 13), s.Align(s.Center), s.Radius(6), s.FontSize(12), s.TextColor(t.TextSecondary),
		s.Cursor(s.CursorPointer), s.When(func() bool { return !active() }, s.Hover(s.Background(t.SurfaceHover))), s.FocusVisible(s.BorderWidth(1), s.BorderColor(t.Accent)),
		s.When(active, s.Background(t.Accent), s.TextColor(s.RGB(255, 255, 255)), s.FontWeight(s.Semibold)),
	).Children(func() { ui.Text(label) })
}

func (a *App) usagePage(t design.Tokens) {
	provider, days := ui.NewSignal(""), ui.NewSignal(30)
	byModel := ui.NewSignal(true)
	type filters struct {
		id             string
		days, revision int
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.Overflow(s.Scroll)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1320), s.MarginX(s.AutoMargin), s.Padding(18, 22, 20), s.Gap(13), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text("用量统计").Style(s.FontSize(23), s.FontWeight(s.Bold))
				ui.Text("本机记录").Style(s.Grow(1), s.FontSize(12), s.TextColor(t.TextMuted))
				button(t, BtnGhost, BtnSM, func() { a.usageOpen.Set(false) }, func() { treeIcon(icons.ArrowLeft, 13); ui.Text("返回对话") }).Label("返回对话")
			})
			seg := s.Of(s.Gap(2), s.Padding(3), s.Wrap(true), s.Background(t.Sunken), s.Radius(9), s.MaxWidth(s.Fill))
			ui.Row().Style(s.Gap(10), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ui.Row().Style(seg).Children(func() {
					usageOption(t, "全部 Agent", func() bool { return provider.Get() == "" }, func() { provider.Set("") })
					for _, ag := range data.Agents {
						usageOption(t, usageAgent(ag.ID), func() bool { return provider.Get() == ag.ID }, func() { provider.Set(ag.ID) })
					}
				})
				ui.Row().Style(seg).Children(func() {
					for _, opt := range []struct {
						n    int
						name string
					}{{7, "7 天"}, {30, "30 天"}, {0, "全部时间"}} {
						usageOption(t, opt.name, func() bool { return days.Get() == opt.n }, func() { days.Set(opt.n) })
					}
				})
			})
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.TextColor(t.TextSecondary)).Children(func() {
				treeIcon(icons.Info, 13)
				ui.Text("所有工作区 · 仅统计 MYade 在本机记录的已结束回合，不代表账号额度。").Style(s.FontSize(12), s.MinWidth(0))
			})
			ui.DynamicOn(func() filters { return filters{provider.Get(), days.Get(), a.usageRev.Get()} }, func(f filters) {
				report := summarizeUsage(a.convs, f.id, f.days, time.Now())
				usageCards(t, report)
				usageChart(t, report)
				usageTable(t, report, byModel)
			})
			ui.Text("按回合开始时的本地日期统计，含归档会话和移出列表的工作区。删除会话后，其记录也会移除。重试和改发分别计数，分支复制的历史不重复计数。").Style(s.MinWidth(0), s.FontSize(11.5), s.TextColor(t.TextMuted), s.LineHeight(1.55))
		})
	})
}

func usageSurface(t design.Tokens) s.Attr {
	return s.Of(s.MinWidth(0), s.Padding(13, 16), s.Gap(8), s.Background(t.Surface), s.Radius(11), s.BorderWidth(1), s.BorderColor(t.SurfaceHover))
}

func usageCards(t design.Tokens, report usageSummary) {
	r := report.totals
	tokens, detail := "—", "暂无记录"
	if r.Reported > 0 {
		tokens, detail = usageShort(r.Tokens), usageNumber(r.Tokens)+" Token"
	} else if r.Turns > 0 {
		detail = "未上报 Token"
	}
	ui.Row().Style(s.Gap(11), s.Width(s.Fill)).Children(func() {
		card := func(label, value, tip string) {
			ui.Column().Tooltip(tip).Style(usageSurface(t), s.Grow(1), s.Basis(s.Px(0)), s.Gap(4)).Children(func() {
				ui.Text(label).Style(s.FontSize(12), s.TextColor(t.TextSecondary))
				ui.Text(value).Style(s.FontSize(25), s.FontWeight(s.Semibold), s.SingleLine(true), s.MinWidth(0))
			})
		}
		card("已记录 Token", tokens, detail)
		card("回合数", usageNumber(int64(r.Turns)), "已结束的发送尝试，包含失败及停止的回合")
		card("活跃会话", usageNumber(int64(report.chats)), "所选范围内发生过回合的独立会话")
	})
}

func usageDot(id string) {
	ui.Box().Style(s.Width(10), s.Height(10), s.NoShrink(true), s.Radius(2.5), s.Background(usageColor(id)))
}

func usageTable(t design.Tokens, report usageSummary, byModel *ui.Signal[bool]) {
	ui.Column().Style(usageSurface(t), s.Width(s.Fill), s.Gap(0)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MarginBottom(6), s.Wrap(true)).Children(func() {
			ui.Row().Style(s.Padding(3), s.Gap(2), s.Background(t.Sunken), s.Radius(9)).Children(func() {
				usageOption(t, "模型明细", byModel.Get, func() { byModel.Set(true) })
				usageOption(t, "Agent 明细", func() bool { return !byModel.Get() }, func() { byModel.Set(false) })
			})
			ui.Text("输入含已上报的缓存 Token").Style(s.FontSize(11), s.TextColor(t.TextMuted))
		})
		ui.Show(byModel.Get, func() { usageModelTable(t, report.models) }, func() { usageAgentTable(t, report) })
		if r := report.totals; r.Turns > r.Reported || r.Reported > r.Split {
			ui.Text(fmt.Sprintf("共 %d 个回合，%d 个上报总量，%d 个上报输入和输出。仅汇总已上报的数值。", r.Turns, r.Reported, r.Split)).Style(s.FontSize(11), s.TextColor(t.TextSecondary), s.MarginTop(8), s.MinWidth(0))
		}
	})
}

func usageAgentTable(t design.Tokens, report usageSummary) {
	row := func(id string, cells ...string) {
		ui.Row().Style(s.Height(32), s.Padding(0, 9), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(t.SurfaceHover), s.FontSize(12)).Children(func() {
			ui.Row().Style(s.Width(s.Percent(24)), s.Align(s.Center), s.Gap(7), s.MinWidth(0)).Children(func() {
				if id != "" {
					usageDot(id)
					ui.Text(usageAgent(id)).Style(s.SingleLine(true), s.MinWidth(0))
				} else {
					ui.Text("Agent").Style(s.FontWeight(s.Semibold))
				}
			})
			for _, text := range cells {
				ui.Row().Style(s.Grow(1), s.Basis(s.Px(0)), s.MinWidth(0), s.Justify(s.End)).Children(func() {
					cell := ui.Text(text).Tooltip(text).Style(s.SingleLine(true), s.MinWidth(0))
					if id == "" {
						cell.Style(s.FontWeight(s.Semibold))
					} else if strings.HasPrefix(text, "—") {
						cell.Style(s.TextColor(t.TextMuted))
					}
				})
			}
		})
	}
	row("", "输入 Token", "输出 Token", "已记录 Token", "回合数")
	for _, r := range report.agents {
		input, output, total := "—", "—", "—"
		if r.Turns > 0 {
			input, output, total = "— 未上报", "— 未上报", "— 未上报"
		}
		if r.Split > 0 {
			input, output = usageNumber(r.Input), usageNumber(r.Output)
		}
		if r.Reported > 0 {
			total = usageNumber(r.Tokens)
		}
		row(r.AgentID, input, output, total, usageNumber(int64(r.Turns)))
	}
}

func usageModelTable(t design.Tokens, rows []modelRow) {
	if len(rows) == 0 {
		ui.Text("所选范围内暂无模型记录").Style(s.Padding(12, 0), s.TextColor(t.TextMuted), s.FontSize(12))
		return
	}
	row := func(id, model string, cells ...string) {
		ui.Row().Style(s.Height(32), s.Padding(0, 9), s.Align(s.Center), s.Gap(7), s.BorderWidth(0, 0, 1, 0), s.BorderColor(t.SurfaceHover), s.FontSize(12)).Children(func() {
			if id != "" {
				usageDot(id)
			}
			label := ui.Text(model).Tooltip(model).Style(s.Grow(1.65), s.Basis(s.Px(0)), s.MinWidth(0), s.SingleLine(true))
			if id == "" {
				label.Style(s.FontWeight(s.Semibold))
			}
			for _, text := range cells {
				ui.Row().Style(s.Grow(1), s.Basis(s.Px(0)), s.MinWidth(0), s.Justify(s.End)).Children(func() {
					cell := ui.Text(text).Tooltip(text).Style(s.SingleLine(true), s.MinWidth(0))
					if id == "" {
						cell.Style(s.FontWeight(s.Semibold))
					} else if strings.HasPrefix(text, "—") {
						cell.Style(s.TextColor(t.TextMuted))
					}
				})
			}
		})
	}
	row("", "模型", "Agent", "输入 Token", "输出 Token", "已记录 Token")
	const size = 8
	page := ui.NewSignal(0)
	ui.DynamicOn(page.Get, func(i int) {
		for _, m := range rows[i*size : min(len(rows), (i+1)*size)] {
			in, out, total := "— 未上报", "— 未上报", "— 未上报"
			if m.Split {
				in, out = usageNumber(m.Input), usageNumber(m.Output)
			}
			if m.Tokens > 0 {
				total = usageNumber(m.Tokens)
			}
			row(m.agent, m.name(), usageAgent(m.agent), in, out, total)
		}
	})
	if len(rows) > size {
		ui.Row().Style(s.Justify(s.End), s.Align(s.Center), s.Gap(6), s.MarginTop(6)).Children(func() {
			button(t, BtnGhost, BtnXS, func() { page.Set(max(0, page.Peek()-1)) }, func() { ui.Text("上一页") }).Label("上一页模型").Disabled(func() bool { return page.Get() == 0 })
			ui.Text(func() string { return fmt.Sprintf("%d / %d", page.Get()+1, (len(rows)+size-1)/size) }).Style(s.FontSize(11))
			button(t, BtnGhost, BtnXS, func() { page.Set(min((len(rows)-1)/size, page.Peek()+1)) }, func() { ui.Text("下一页") }).Label("下一页模型").Disabled(func() bool { return (page.Get()+1)*size >= len(rows) })
		})
	}
	ui.Text("按 Agent 上报的模型或已确认的会话配置归类。无法确定时单列，不用当前选择补填历史。").Style(s.FontSize(11), s.TextColor(t.TextSecondary), s.MarginTop(7), s.MinWidth(0))
}
