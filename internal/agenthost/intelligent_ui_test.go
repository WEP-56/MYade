package agenthost

import (
	"context"
	"encoding/json"
	"myade/internal/agent"
	"strings"
	"testing"
	"time"
)

func TestIntelligentUITurnScope(t *testing.T) {
	h := NewHost()
	defer h.Close()
	h.SetIntelligentUI(true)
	ready, release := make(chan struct{}), make(chan struct{})
	parent := &consultSession{run: func(ctx context.Context, _ string, _ agent.Sink) error {
		close(ready)
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}}
	h.open = func(context.Context, agent.Provider, string) (agent.Session, error) { return parent, nil }
	events, finish := make(chan agent.Event, 10), make(chan error, 1)
	if err := h.Start("x", agent.Pi, t.TempDir(), "ui", func(e agent.Event) { events <- e }, func(err error) { finish <- err }); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("not ready")
	}
	h.mu.Lock()
	e := h.entries["x"]
	b := e.bridge
	h.mu.Unlock()
	raw := json.RawMessage(`{"spec":{"root":{"type":"text","text":"unique"}}}`)
	receipt, err := h.renderUI(t.Context(), e, b, raw)
	if err != nil || strings.Contains(receipt, "unique") {
		t.Fatal(receipt, err)
	}
	var id string
	select {
	case r := <-events:
		if r.IntelligentUI == nil {
			t.Fatal(r)
		}
		id = r.IntelligentUI.ID
	case <-time.After(time.Second):
		t.Fatal("no UI event")
	}
	raw = json.RawMessage(`{"update_id":"` + id + `","spec":{"root":{"type":"text","text":"updated"}}}`)
	if _, err := h.renderUI(t.Context(), e, b, raw); err != nil {
		t.Fatal(err)
	}
	if x := <-events; x.IntelligentUI.Revision != 2 || x.IntelligentUI.ID != id {
		t.Fatal(x)
	}
	if _, err := h.renderUI(t.Context(), e, b, json.RawMessage(`{"update_id":"bad","spec":{"root":{"type":"text","text":"bad"}}}`)); err == nil {
		t.Fatal("unowned ID accepted")
	}
	close(release)
	awaitTurn(t, finish, nil)
	if _, err := h.renderUI(t.Context(), e, b, raw); err == nil {
		t.Fatal("late update accepted")
	}
}
