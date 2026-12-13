package app

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
)

const overviewTab = "看板"

type campAgent struct {
	Agent                data.Agent
	Needs, Working, Done int
}

type campGroup int

const (
	campWaiting campGroup = iota
	campWorking
	campDone
)

type campTask struct {
	id, agent, title, project, stamp, badge string
	group                                   campGroup
}

// New requests arrive on running turns, not in a settled transcript.
// Avoid walking every old conversation on every streamed text update.
// A pending group can still change in-place; never cache a positive match.
type campSettled struct {
	agent    string
	messages int
	last     *data.Turn
}
type campIdle map[string]campSettled

func (seen campIdle) needsYou(c *data.Conversation, m *data.Message) bool {
	if m.Turn.State == data.TurnRunning {
		delete(seen, c.ID)
		return campNeedsYou(c)
	}
	key := campSettled{c.AgentID, len(c.Messages), m.Turn}
	if seen[c.ID] == key {
		return false
	}
	if campNeedsYou(c) {
		delete(seen, c.ID)
		return true
	}
	seen[c.ID] = key
	return false
}

// Kettu overview/model.ts: active requests take precedence. Project only
// the current MYade turn, never infer a running task from a native binding,
// a timestamp or a provider's installation state. Keep stable sidebar order.
func (a *App) campTasks(seen campIdle) []campTask {
	projects := map[string]string{}
	for _, p := range a.projectList() {
		projects[p.ID] = p.Name
	}
	var rows []campTask
	for i := range a.convList() {
		c := &a.convs[i]
		project, visible := projects[c.ProjectID]
		if c.ID == "" || c.Archived || !visible {
			continue
		}
		m := lastMessage(c)
		if m == nil || m.Turn == nil {
			continue
		}
		row := campTask{id: c.ID, agent: c.AgentID, title: strings.TrimSpace(c.Title), project: project, stamp: m.Timestamp}
		if row.title == "" {
			row.title = messageTitle(*m)
		}
		if row.title == "" {
			row.title = "未命名会话"
		}
		switch {
		case seen.needsYou(c, m):
			row.group = campWaiting
		case m.Turn.State == data.TurnRunning:
			row.group = campWorking
			if m.Turn.Stopping {
				row.badge = "正在停止"
			}
		case m.Turn.State == data.TurnDone || m.Turn.State == data.TurnStopped || m.Turn.State == data.TurnFailed:
			row.group = campDone
			switch {
			case m.Unsent:
				row.badge = "未发送"
			case m.Turn.State == data.TurnFailed:
				row.badge = "失败"
			case m.Turn.State == data.TurnStopped:
				row.badge = "已停止"
			}
		default:
			continue
		}
		rows = append(rows, row)
	}
	return rows
}

func (a *App) campAgents(rows []campTask) []campAgent {
	counts := make(map[string][3]int)
	for _, r := range rows {
		c := counts[r.agent]
		c[r.group]++
		counts[r.agent] = c
	}
	var out []campAgent
	for _, ag := range a.enabledAgents() {
		c := counts[ag.ID]
		out = append(out, campAgent{ag, c[campWaiting], c[campWorking], c[campDone]})
	}
	return out
}

func (a *App) overviewPage(t design.Tokens) {
	selected := ui.NewSignal("")
	seen := campIdle{}
	all := ui.NewMemoFunc(func() []campTask { return a.campTasks(seen) }, slices.Equal)
	agents := func() []campAgent { return a.campAgents(all.Get()) }
	ui.Watch(func() bool { return selected.Get() == "" || a.agentEnabled(selected.Get()) }, func(ok, _ bool) {
		if !ok {
			selected.Set("")
		}
	})
	page := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.Overflow(s.Scroll))
	page.Children(func() {
		compact := func() bool { return page.Size().Get().Width < 590 }
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1100), s.MarginX(s.AutoMargin), s.Padding(18, 24, 32), s.Gap(12), s.When(compact, s.Padding(12, 10, 20), s.Gap(9)), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
				ui.Text(overviewTab).Style(s.FontSize(22), s.FontWeight(s.Bold), s.NoShrink(true))
				ui.Text(func() string {
					if ag := a.agent(selected.Get()); ag != nil {
						return ag.Name
					}
					return ""
				}).Style(s.FontSize(12), s.TextColor(t.TextMuted), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
				a.campNewTask(t, selected)
			})
			a.campHero(t, selected, agents)
			for group, label := range []string{"需要你", "工作中", "已完成"} {
				g := campGroup(group)
				rows := ui.NewMemoFunc(func() []campTask {
					id := selected.Get()
					var visible []campTask
					for _, r := range all.Get() {
						if r.group == g && (id == "" || id == r.agent) {
							visible = append(visible, r)
						}
					}
					return visible
				}, slices.Equal)
				a.campSection(t, g, label, rows.Get)
			}
		})
	})
}

func campChevron(t design.Tokens, open func() bool) {
	ui.Icon(icons.ChevronRight).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(t.TextMuted), s.When(open, s.Rotate(90)), ui.Animate(&ui.Transition{Animation: glide}))
}

func (a *App) campSection(t design.Tokens, g campGroup, label string, rows func() []campTask) {
	open := ui.NewSignal(g == campWaiting)
	color := []s.Color{t.StatusWarn, t.Accent, t.StatusOk}[g]
	icon := []*ui.SVG{icons.Hand, icons.SquareTerminal, icons.CheckCircle2}[g]
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Radius(14), s.Background(t.Surface), s.Shadow(t.ShadowCard)).Children(func() {
		ui.ButtonBase().Label(label).Expanded(open.Get).Description(func() string { return fmt.Sprintf("%d 个会话", len(rows())) }).
			OnClick(func() { open.Set(!open.Peek()) }).Style(s.Width(s.Fill), s.Height(50), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Start), s.Padding(0, 16), s.Gap(9), s.Radius(14), s.Cursor(s.CursorPointer), s.Hover(s.Background(t.SurfaceHover))).Children(func() {
			ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(color))
			ui.Text(label).Style(s.FontSize(14), s.FontWeight(s.Semibold))
			ui.Text(func() string { return fmt.Sprint(len(rows())) }).Style(s.FontSize(12), s.TextColor(t.TextSecondary), s.Grow(1))
			campChevron(t, open.Get)
		})
		ui.Show(open.Get, func() {
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Padding(0, 8, 8), s.Gap(4), s.Enter(s.Opacity(0), s.Y(-3)), ui.Animate(&ui.Transition{Animation: fade})).Children(func() {
				ui.Show(func() bool { return len(rows()) == 0 }, func() {
					ui.Text(func() string {
						if g == campWaiting && len(a.projectList()) == 0 {
							return "还没有工作区。在左侧添加项目就能开始。"
						}
						return []string{"暂时没有需要你处理的请求。", "没有正在运行的任务。", "还没有结束的任务。"}[g]
					}).Style(s.TextColor(t.TextMuted), s.FontSize(12), s.Padding(4, 10, 9))
				})
				ui.ForStore(rows, func(r campTask) string { return r.id }, func(item *ui.Store[campTask]) { a.campTaskRow(t, item) })
			})
		})
	})
}

// Keep the disclosure and input subtree mounted across stream updates. The
// per-row store changes content in place unless a task moves categories.
func (a *App) campTaskRow(t design.Tokens, item *ui.Store[campTask]) {
	id := item.Peek().id
	open := ui.NewSignal(false)
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.MinWidth(0), s.Radius(10), s.When(open.Get, s.Background(t.SurfaceAlt))).Children(func() {
		ui.ButtonBase().Label("会话任务："+id).Expanded(open.Get).Description(func() string { r := item.Get(); return r.title + " · " + r.project + " " + r.badge }).
			OnClick(func() { open.Set(!open.Peek()) }).Style(s.Width(s.Fill), s.Height(58), s.NoShrink(true), s.Justify(s.Start), s.Align(s.Center), s.Gap(10), s.Padding(0, 11), s.Cursor(s.CursorPointer), s.Radius(10), s.Hover(s.Background(t.SurfaceHover))).Children(func() {
			ui.DynamicOn(func() string { return item.Get().agent }, func(id string) {
				if ag := a.agent(id); ag != nil {
					agentIcon(ag.Icon, ag.Color, 21)
				} else {
					treeIcon(icons.SquareTerminal, 20)
				}
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(func() string { return item.Get().title }).Style(s.FontWeight(s.Medium), s.FontSize(13.5), s.SingleLine(true), s.MinWidth(0))
				ui.Text(func() string {
					r := item.Get()
					agent := r.agent
					if ag := a.agent(agent); ag != nil {
						agent = ag.Name
					}
					if !a.agentEnabled(r.agent) {
						agent += "（已停用）"
					}
					text := agent + " · " + r.project
					if r.stamp != "" {
						text += " · " + r.stamp
					}
					return text
				}).Style(s.TextColor(t.TextMuted), s.FontSize(11.5), s.SingleLine(true), s.MinWidth(0))
			})
			ui.Show(func() bool { return item.Get().badge != "" }, func() {
				ui.Text(func() string { return item.Get().badge }).Style(s.NoShrink(true), s.FontSize(11.5), s.TextColor(t.TextSecondary), s.When(func() bool { return item.Get().badge == "失败" || item.Get().badge == "未发送" }, s.TextColor(t.StatusDanger)))
			})
			campChevron(t, open.Get)
		})
		ui.Show(open.Get, func() {
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(10), s.NoShrink(true), s.Padding(4, 13, 13), s.Enter(s.Opacity(0), s.Y(-3)), ui.Animate(&ui.Transition{Animation: fade})).Children(func() {
				if item.Peek().group != campWaiting {
					a.campLatest(t, id)
				}
				a.campActions(t, id)
				button(t, BtnGhost, BtnXS, func() { a.selectConversation(id) }, func() { ui.Text("查看会话"); treeIcon(icons.ArrowUpRight, 13) }).Label("查看会话：" + id).Style(s.AlignSelf(s.End))
			})
		})
	})
}

func (a *App) campLatest(t design.Tokens, id string) {
	preview := ui.NewMemo(func() [2]string {
		c := a.convByID(id)
		m := lastMessage(c)
		if m == nil || m.Turn == nil {
			return [2]string{}
		}
		prompt, reply := railPreview(*m)
		if prompt == c.Title {
			prompt = ""
		}
		if m.Turn.State == data.TurnRunning {
			reply = railText(turnStatus(m.Turn), 120)
			if e := m.Turn.Entries; len(e) > 0 && e[len(e)-1].Kind == data.EntryText {
				reply = railText(e[len(e)-1].Text, 260)
			}
		}
		return [2]string{prompt, reply}
	})
	ui.Show(func() bool { return preview.Get()[0] != "" }, func() {
		ui.Text(func() string { return preview.Get()[0] }).Style(s.Width(s.Fill), s.FontSize(12.5), s.TextColor(t.TextSecondary), s.MaxLines(2))
	})
	ui.Text(func() string { return preview.Get()[1] }).Style(s.Width(s.Fill), s.FontSize(13), s.LineHeight(1.4), s.MaxLines(5))
}
