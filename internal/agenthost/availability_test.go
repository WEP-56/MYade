package agenthost

import (
	"context"
	"errors"
	"testing"
	"time"

	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/myademcp"
)

func TestDisabledProviderGates(t *testing.T) {
	h := NewHost()
	defer h.Close()
	idle := &testSession{}
	h.entries["idle"] = &entry{providerID: agent.Pi, session: idle}
	ready, release := make(chan struct{}), make(chan struct{})
	live := &consultSession{run: func(ctx context.Context, _ string, _ agent.Sink) error {
		close(ready)
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}}
	h.open = func(context.Context, agent.Provider, string) (agent.Session, error) { return live, nil }
	done := beginTestTurn(t, h, TurnRequest{ID: "live", Provider: agent.Pi, Text: "task", Cwd: t.TempDir()})
	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		t.Fatal("not ready")
	}
	disabled := map[string]bool{agent.Pi: true}
	h.SetDisabledAgents(disabled)
	clear(disabled)
	if !idle.closed.Load() || live.closed.Load() {
		t.Fatal("closed wrong session")
	}
	if err := h.StartTurn(TurnRequest{ID: "other", Provider: agent.Pi}, nil, nil); !errors.Is(err, errAgentDisabled) {
		t.Fatal(err)
	}
	if _, err := h.ReadCatalog(t.Context(), agent.Pi); !errors.Is(err, errAgentDisabled) {
		t.Fatal(err)
	}
	if _, err := h.ReadNativeHistory(t.Context(), data.NativeBinding{Provider: agent.Pi}); !errors.Is(err, errAgentDisabled) {
		t.Fatal(err)
	}
	close(release)
	awaitTurn(t, done, nil)
	if !live.closed.Load() {
		t.Fatal("retained disabled worker")
	}
}

func TestDisableDuringConsultApproval(t *testing.T) {
	h := NewHost()
	defer h.Close()
	h.SetMYadeMCP(true)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events := make(chan agent.Event, 3)
	e := &entry{providerID: agent.Pi, bridge: &desktopBridge{}, cancel: cancel}
	h.entries["main"] = e
	defer func() { e.bridge = nil }()
	end := h.beginConsult(ctx, e, e.bridge, func(ev agent.Event) { events <- ev })
	defer end()
	h.openWorker = func(context.Context, string, string) (agent.Session, error) {
		t.Error("disabled consultant started")
		return nil, errors.New("no")
	}
	ask := func() error {
		_, err := h.ask(ctx, e, e.bridge, myademcp.Request{Agent: agent.Codex, Task: "advice"})
		return err
	}
	h.SetDisabledAgents(map[string]bool{agent.Codex: true})
	if !errors.Is(ask(), errAgentDisabled) || len(events) != 0 {
		t.Fatal("asked for disabled provider")
	}
	h.SetDisabledAgents(nil)
	done := make(chan error, 1)
	go func() { done <- ask() }()
	select {
	case event := <-events:
		h.SetDisabledAgents(map[string]bool{agent.Codex: true})
		if event.Approval == nil || h.Respond("main", event.Approval.ID, "allow") == nil {
			t.Fatal("accepted stale approval")
		}
	case <-time.After(time.Second):
		t.Fatal("no approval")
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("disabled consult allowed")
		}
	case <-time.After(time.Second):
		t.Fatal("approval was not canceled")
	}
}
