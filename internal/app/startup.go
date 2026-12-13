package app

import (
	"context"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/design"
	"myade/internal/icons"
)

// Desktop alone preloads local provider metadata. The offline views and
// fixture views never start real processes unless explicitly configured.
func (a *App) startAgentSync() {
	if a.startupCancel != nil || !a.starting.Peek() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	a.startupCancel = cancel
	ids := make([]string, 0, len(a.agents))
	for _, ag := range a.agents {
		if ag.Enabled {
			ids = append(ids, ag.ID)
		}
	}
	id := a.draftAgent.Peek()
	selected := a.agent(id)
	preload := !a.setupPending && selected != nil && selected.Enabled && a.providers[id].Catalog
	project := ui.Untrack(a.activeProject)
	inspect := a.inspectLocalAgent
	post := a.post
	host := a.host
	go func() {
		defer cancel()
		var wg sync.WaitGroup
		results := make([]agent.Installation, len(ids))
		var result catalogResult
		for i, id := range ids {
			wg.Go(func() { results[i] = inspect(ctx, id) })
		}
		if preload {
			wg.Go(func() { result = checkCatalog(ctx, host, id, project.Path, agent.ConfigRevision{}) })
		}
		wg.Wait()
		post(func() {
			if a.closed {
				return
			}
			for i, id := range ids {
				if a.agentEnabled(id) {
					a.installations[id] = &inspectionState{result: results[i]}
				}
			}
			a.bump(a.agentRev)
			if preload {
				a.applyCatalog(id, project.ID, result)
			}
			if a.setupPending {
				a.startSetup(true)
			}
			a.starting.Set(false)
		})
	}()
}

func startupView(t design.Tokens) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(14), s.Padding(20)).Children(func() {
		ui.Box().Style(s.Width(52), s.Height(52), s.Radius(15), s.Background(t.AccentSoft), s.TextColor(t.Accent), s.Align(s.Center), s.Justify(s.Center)).Children(func() { treeIcon(icons.SquareTerminal, 25) })
		ui.Text("MYade").Style(s.FontSize(24), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary))
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Spinner().Label("同步进度").Style(s.TextColor(t.Accent))
			ui.Text("正在同步本机 Agent 配置…").Style(s.FontSize(12), s.TextColor(t.TextSecondary))
		})
	})
}
