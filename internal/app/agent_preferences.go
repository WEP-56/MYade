package app

import "myade/internal/data"

// Kettu stores opt-outs rather than a second registry. Keep the complete
// registry for history, icons, and the management pane; filter only new work.
func (a *App) agentEnabled(id string) bool {
	a.agentRev.Get()
	ag := a.agent(id)
	return ag != nil && ag.Enabled
}

func (a *App) enabledAgentSet() map[string]bool {
	a.agentRev.Get()
	selected := make(map[string]bool, len(a.agents))
	for _, ag := range a.agents {
		if ag.Enabled {
			selected[ag.ID] = true
		}
	}
	return selected
}

func (a *App) disabledAgents() map[string]bool {
	disabled := map[string]bool{}
	for _, ag := range a.agents {
		if !ag.Enabled {
			disabled[ag.ID] = true
		}
	}
	return disabled
}

// The onboarding selection is tentative until the user confirms. No device
// inspection, installation or configuration file edits are implied by a toggle.
func (a *App) setEnabledAgents(selected map[string]bool) {
	disabled := map[string]bool{}
	for _, ag := range a.agents {
		if !selected[ag.ID] {
			disabled[ag.ID] = true
		}
	}
	a.applyDisabledAgents(disabled)
	a.savePreferences()
}

func (a *App) applyDisabledAgents(disabled map[string]bool) {
	first := ""
	for i := range a.agents {
		ag := &a.agents[i]
		ag.Enabled = !disabled[ag.ID]
		if ag.Enabled {
			if first == "" {
				first = ag.ID
			}
			continue
		}
		if x := a.installations[ag.ID]; x != nil && x.cancel != nil {
			x.cancel()
		}
		delete(a.installations, ag.ID)
		if probe := a.probes[ag.ID]; probe.cancel != nil {
			probe.cancel()
		}
		delete(a.probes, ag.ID)
	}
	if a.host != nil {
		a.host.SetDisabledAgents(disabled)
	}
	for i := range a.convs {
		c := &a.convs[i]
		if !disabled[c.AgentID] {
			continue
		}
		if r := a.historyRead; r != nil && r.id == c.ID {
			a.cancelHistoryRead()
		}
		delete(a.catalogs, c.ID)
		// Re-enabling must not rearm a previously queued send.
		if q := a.queued[c.ID]; q != nil && !q.sending {
			a.queued[c.ID] = &queuedPrompt{localDraft: q.localDraft}
		}
	}
	// Never rewrite the owner of an existing conversation or redirect a
	// pending handoff. Only a new draft gets a new, supervised default.
	if ag := a.agent(a.draftAgent.Peek()); ag == nil || !ag.Enabled {
		a.draftAgent.Set(first)
		a.draftModel.Set("default")
		a.draftEffort.Set("default")
		a.permission.Set(data.PermissionSupervised)
	}
	a.bump(a.agentRev)
	a.bump(a.convRev)
}

func (a *App) composerUnavailable() bool {
	return a.host != nil && !a.agentEnabled(a.currentComposerConfig().agent)
}

func (a *App) openAgentSettings() {
	a.settingsTab.Set("agents")
	a.settingsOpen.Set(true)
}
