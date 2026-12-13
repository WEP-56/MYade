package app

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

// Nothing in the guide is an app preference until the user confirms the
// workspace step. In particular, going Back or cancelling a rerun is free.
type setupGuide struct {
	app            *App
	first          bool
	step           *ui.Signal[int]
	agents, paths  *ui.Set[string]
	sources        map[string]bool
	result         *ui.Signal[*workspaceDiscovery]
	cancel         context.CancelFunc
	generation     int
	added, skipped int
}

func (a *App) startSetup(first bool) {
	if a.closed || a.onboarding.Peek() != nil {
		return
	}
	g := &setupGuide{app: a, first: first, step: ui.NewSignal(0), agents: ui.NewSet[string](), paths: ui.NewSet[string](), result: ui.NewSignal[*workspaceDiscovery](nil)}
	enabled := a.enabledAgentSet()
	for _, ag := range a.agents {
		on := enabled[ag.ID]
		if first {
			state := a.installations[ag.ID]
			on = state != nil && state.result.Path != ""
		}
		g.agents.Set(ag.ID, on)
	}
	a.settingsOpen.Set(false)
	a.onboarding.Set(g)
}

func setupChoices(set *ui.Set[string]) map[string]bool {
	m := make(map[string]bool, set.PeekLen())
	for _, k := range set.PeekKeys() {
		m[k] = true
	}
	return m
}

func (g *setupGuide) stopDiscovery() {
	g.generation++
	if g.cancel != nil {
		g.cancel()
		g.cancel = nil
	}
}

func (g *setupGuide) scan(retry bool) {
	a := g.app
	enabled := setupChoices(g.agents)
	if !retry && maps.Equal(g.sources, enabled) && g.result.Peek() != nil {
		return
	}
	g.stopDiscovery()
	g.sources = enabled
	g.result.Set(nil)
	if len(enabled) == 0 {
		g.paths.Clear()
		g.result.Set(&workspaceDiscovery{})
		return
	}
	generation := g.generation
	post, discover, projects := a.post, a.discoverSetup, slices.Clone(a.projects)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	g.cancel = cancel
	go func() {
		defer cancel()
		found := discover(ctx, enabled, projects)
		if ctx.Err() == context.DeadlineExceeded {
			if found.Notes == nil {
				found.Notes = map[string]string{}
			}
			found.Notes[""] = "读取超时，只显示已找到的工作区。"
		}
		post(func() {
			if a.closed || a.onboarding.Peek() != g || generation != g.generation {
				return
			}
			// Never import selections hidden by revised sources or a retry.
			var keep []string
			for _, r := range found.Rows {
				if g.paths.PeekHas(r.Path) {
					keep = append(keep, r.Path)
				}
			}
			g.paths.Replace(keep...)
			g.result.Set(&found)
		})
	}()
}

func (g *setupGuide) back() {
	switch g.step.Peek() {
	case 1:
		g.step.Set(0)
	case 2:
		g.stopDiscovery()
		g.step.Set(1)
	}
}

func (g *setupGuide) next() {
	a := g.app
	if a.closed || a.onboarding.Peek() != g {
		return
	}
	switch g.step.Peek() {
	case 0:
		g.step.Set(1)
	case 1:
		g.scan(false)
		g.step.Set(2)
	case 2:
		found := g.result.Peek()
		if found == nil {
			return
		}
		g.stopDiscovery()
		// The importer validates the final selection and saves the project list;
		// the preference writer snapshots both agent prefs and first-run state.
		if g.paths.PeekLen() > 0 {
			g.added, g.skipped = a.importDiscoveredWorkspaces(*found, setupChoices(g.paths), g.sources)
		}
		a.setupPending = false
		a.setEnabledAgents(g.sources)
		g.step.Set(3)
	case 3:
		g.leave("")
	}
}

func (g *setupGuide) leave(tab string) {
	a := g.app
	if a.onboarding.Peek() != g {
		return
	}
	g.stopDiscovery()
	if g.step.Peek() != 3 {
		if g.first {
			return
		}
		a.settingsTab.Set("appearance")
		a.settingsOpen.Set(true)
	} else {
		switch tab {
		case "appearance":
			a.settingsTab.Set("appearance")
			a.settingsOpen.Set(true)
		case designTab, "MCP", "Skills":
			a.usageOpen.Set(false)
			a.extensionTab.Set(tab)
		}
	}
	a.onboarding.Set(nil)
}

func (g *setupGuide) summary() string {
	summary := fmt.Sprintf("已启用 %d 个 Agent，导入 %d 个工作区。", g.agents.PeekLen(), g.added)
	if g.skipped > 0 {
		return summary + fmt.Sprintf("另有 %d 个目录重复或不可用，已跳过。", g.skipped)
	}
	if g.agents.PeekLen() == 0 {
		return "暂未启用 Agent。需要对话时，随时可以在设置里启用。"
	}
	return summary + " 选一项试试，或直接进入工作台。"
}
