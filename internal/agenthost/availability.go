package agenthost

import (
	"errors"
	"maps"

	"myade/internal/agent"
)

var errAgentDisabled = errors.New("此 Agent 已停用，请在设置的 Agent 管理中启用")

// Availability is local app policy, not a change to an agent's installation
// or MCP configuration. Stop retaining idle processes; let accepted turns
// finish normally, including any outstanding request for the user's input.
func (h *Host) SetDisabledAgents(disabled map[string]bool) {
	h.mu.Lock()
	h.disabled = maps.Clone(disabled)
	var closeAfter []agent.Session
	for id, e := range h.entries {
		if c := e.consult; c != nil && !c.started && (disabled[e.providerID] || disabled[c.target]) {
			c.cancel()
		}
		if session := h.releaseDisabled(id, e); session != nil {
			closeAfter = append(closeAfter, session)
		}
	}
	h.mu.Unlock()
	for _, s := range closeAfter {
		s.Close()
	}
}

// Caller holds mu. A new handoff can still start from the previous native ID.
func (h *Host) releaseDisabled(id string, e *entry) agent.Session {
	if !h.disabled[e.providerID] || e.cancel != nil || h.entries[id] != e {
		return nil
	}
	delete(h.entries, id)
	e.bridge.close()
	return e.session
}

func (h *Host) unavailable(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.disabled[id]
}
