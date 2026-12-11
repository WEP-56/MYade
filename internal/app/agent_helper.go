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
	running bool
	result  agent.Installation
}

func (a *App) inspectAgent(id string) {
	if a.host == nil || a.closed {
		return
	}
	if state := a.installations[id]; state != nil && state.running {
		return
	}
	a.installations[id] = &inspectionState{running: true}
	a.bump(a.agentRev)
	post := a.post
	go func() {
		result := agent.Inspect(context.Background(), id)
		post(func() {
			if a.closed {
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
	ui.Text("检查本机程序和版本，不验证登录。安装和更新请按官方指南操作。").Style(s.FontSize(12), s.TextColor(t.TextMuted), s.MinWidth(0))
	for _, p := range agent.Providers() {
		ag := a.agent(p.ID)
		if ag == nil {
			continue
		}
		state := func() *inspectionState { a.agentRev.Get(); return a.installations[p.ID] }
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(10), s.Gap(7), s.Background(t.Sunken), s.Radius(design.RadiusControl)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				agentIcon(ag.Icon, ag.Color, 22)
				ui.Text(p.Name).Style(s.Grow(1), s.FontSize(13), s.FontWeight(s.Semibold))
				button(t, BtnSoft, BtnXS, func() { a.inspectAgent(p.ID) }, func() { ui.Text("检查本机") }).Label("检查 " + p.Name).Disabled(func() bool { x := state(); return x != nil && x.running })
			})
			ui.Text(func() string {
				x := state()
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
			ui.Row().Style(s.Gap(5), s.Wrap(true), s.MinWidth(0)).Children(func() {
				button(t, BtnGhost, BtnXS, func() { c.OpenURL(p.DocsURL) }, func() { treeIcon(icons.ExternalLink, 12); ui.Text("官方安装 / 更新") }).Label(p.Name + " 官方安装和更新")
				if p.BridgeURL != "" {
					button(t, BtnGhost, BtnXS, func() { c.OpenURL(p.BridgeURL) }, func() { treeIcon(icons.ExternalLink, 12); ui.Text("ACP 桥接器说明") })
				}
			})
		})
	}
}
