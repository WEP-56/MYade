package agenthost

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"myade/internal/agent"
	"myade/internal/intelligentui"
	"strings"
)

type uiTurn struct {
	ctx       context.Context
	sink      agent.Sink
	revisions map[string]int
	calls     int
}

// A session bridge can outlive a turn. Only the currently active, authenticated
// turn may emit a surface, and updates can target only its own issued IDs.
func (h *Host) renderUI(ctx context.Context, e *entry, b *desktopBridge, raw json.RawMessage) (string, error) {
	req, err := intelligentui.Decode(raw)
	if err != nil {
		return "", err
	}
	h.mu.Lock()
	locked := true
	defer func() {
		if locked {
			h.mu.Unlock()
		}
	}()
	t := e.uiTurn
	if h.closed || !h.intelligentUI || e.bridge != b || e.stopping || h.disabled[e.providerID] || t == nil || t.ctx.Err() != nil || ctx.Err() != nil {
		return "", errors.New("UI is unavailable outside the active turn")
	}
	if t.calls >= 24 {
		return "", errors.New("UI turn limit reached")
	}
	id := req.UpdateID
	if id != "" {
		if _, ok := t.revisions[id]; !ok {
			return "", errors.New("unknown current-turn UI ID")
		}
	} else {
		if len(t.revisions) >= 8 {
			return "", errors.New("too many UI surfaces in this turn")
		}
		id = "ui-" + strings.ToLower(rand.Text())
	}
	t.revisions[id]++
	t.calls++
	surface := &intelligentui.Surface{ID: id, Revision: t.revisions[id], Spec: req.Spec}
	sink, turnCtx := t.sink, t.ctx
	h.mu.Unlock()
	locked = false
	if ctx.Err() != nil || turnCtx.Err() != nil {
		return "", errors.New("UI turn ended")
	}
	sink(agent.Event{IntelligentUI: surface})
	// An acceptance receipt, never source text or a copy of the component tree.
	return fmt.Sprintf("OK: %s (revision %d), accepted", id, surface.Revision), nil
}
