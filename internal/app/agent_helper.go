package app

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/design"
	"myade/internal/icons"
)

type inspectionState struct {
	cancel  context.CancelFunc
	running bool
	result  agent.Installation
}

func (a *App) inspectAgent(id string) {
	if a.host == nil || a.closed || !a.agentEnabled(id) {
		return
	}
	if state := a.installations[id]; state != nil && state.running {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.installations[id] = &inspectionState{running: true, cancel: cancel}
	a.bump(a.agentRev)
	post, inspect := a.post, a.inspectLocalAgent
	go func() {
		result := inspect(ctx, id)
		post(func() {
			defer cancel()
			if a.closed || ctx.Err() != nil || !a.agentEnabled(id) {
				return
			}
			a.installations[id] = &inspectionState{result: result}
			a.bump(a.agentRev)
		})
	}()
}

func (a *App) agentInstallations(t design.Tokens) {
	if a.host == nil {
		ui.Text("离线演练不检查或启动本机 Agent。").Style(s.FontSize(12), s.TextColor(t.TextMuted))
		return
	}
	c := ui.Current()
	ui.Text("停用后不再检查或启动该 Agent。当前任务会继续完成，历史和本机配置保留。").Style(s.FontSize(12), s.TextColor(t.TextMuted), s.MinWidth(0))
	for _, p := range a.host.Providers() {
		ag := a.agent(p.ID)
		if ag == nil {
			continue
		}
		state := func() *inspectionState { a.agentRev.Get(); return a.installations[p.ID] }
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.MinWidth(0), s.Padding(10), s.Gap(7), s.Background(t.Sunken), s.Radius(design.RadiusControl)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				agentIcon(ag.Icon, ag.Color, 22)
				ui.Text(p.Name).Style(s.Grow(1), s.FontSize(13), s.FontWeight(s.Semibold))
				button(t, BtnSoft, BtnXS, func() { a.inspectAgent(p.ID) }, func() { ui.Text("检查本机") }).Label("检查 " + p.Name).Disabled(func() bool { x := state(); return !a.agentEnabled(p.ID) || x != nil && x.running })
				enabled := ui.NewSignal(ag.Enabled)
				ui.Watch(func() bool { return a.agentEnabled(p.ID) }, func(on, _ bool) { enabled.Set(on) })
				ui.Switch(enabled, "").Label("启用 " + p.Name).OnChange(func() {
					selected := a.enabledAgentSet()
					selected[p.ID] = enabled.Peek()
					a.setEnabledAgents(selected)
				})
			})
			ui.Text(func() string {
				x := state()
				if !a.agentEnabled(p.ID) {
					return "已停用"
				}
				if x == nil {
					return "未检查"
				}
				if x.running {
					return "正在检查…"
				}
				if x.result.Problem != "" {
					if x.result.Version != "" {
						return x.result.Version + " · " + x.result.Problem
					}
					return x.result.Problem
				}
				return "本机程序可启动 · " + x.result.Version
			}).Selectable().Style(s.FontSize(11.5), s.TextColor(t.TextSecondary), s.MinWidth(0))
			ui.Show(func() bool { x := state(); return x != nil && x.result.Path != "" }, func() {
				ui.Text(func() string {
					if x := state(); x != nil {
						return x.result.Path
					}
					return ""
				}).Selectable().Style(s.FontSize(11), s.MinWidth(0), s.TextColor(t.TextMuted))
			})
			if p.Setup != "" {
				ui.Text(p.Setup).Selectable().Style(s.FontSize(11.5), s.TextColor(t.TextSecondary), s.MinWidth(0))
			}
			ui.Row().Style(s.Gap(5), s.Wrap(true), s.MinWidth(0)).Children(func() {
				button(t, BtnGhost, BtnXS, func() { c.OpenURL(p.DocsURL) }, func() { treeIcon(icons.ExternalLink, 12); ui.Text("官方安装 / 更新") }).Label(p.Name + " 官方安装和更新")
			})
		})
	}
}
