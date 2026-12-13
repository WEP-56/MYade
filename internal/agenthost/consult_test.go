package agenthost

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"myade/internal/agent"
	"myade/internal/myademcp"
	"myade/internal/workspace"
)

type consultSession struct {
	testSession
	run func(context.Context, string, agent.Sink) error
}

func (s *consultSession) Prompt(ctx context.Context, text string, sink agent.Sink) error {
	return s.run(ctx, text, sink)
}

func TestConsultLifetime(t *testing.T) {
	for _, mode := range []string{"disabled", "no-ui", "no-ui-diff", "parent-stop", "disable", "withdraw", "worker-approval", "worker-limit"} {
		t.Run(mode, func(t *testing.T) {
			h := NewHost()
			defer h.Close()
			h.SetMYadeMCP(mode != "disabled")
			ready, release := make(chan struct{}), make(chan struct{})
			parent := &consultSession{run: func(ctx context.Context, _ string, _ agent.Sink) error {
				close(ready)
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-release:
					return nil
				}
			}}
			h.open = func(context.Context, agent.Provider, string) (agent.Session, error) { return parent, nil }
			started := make(chan struct{})
			worker := &consultSession{run: func(ctx context.Context, _ string, sink agent.Sink) error {
				close(started)
				if mode == "worker-approval" {
					sink(agent.Event{Approval: &agent.Approval{ID: "native"}})
				}
				if mode == "worker-limit" {
					sink(agent.Event{Text: string(make([]byte, myademcp.MaxReply+1))})
				}
				<-ctx.Done()
				return ctx.Err()
			}}
			h.openWorker = func(context.Context, string, string) (agent.Session, error) { return worker, nil }
			events, finished := make(chan agent.Event, 5), make(chan error, 1)
			var sink agent.Sink = func(e agent.Event) { events <- e }
			r := TurnRequest{ID: "s", Provider: agent.Pi, Cwd: t.TempDir(), Text: "ask"}
			if mode == "no-ui" || mode == "no-ui-diff" {
				sink = nil
			}
			if mode == "no-ui-diff" {
				r.Diff = func(*workspace.TurnDiff) {}
			}
			if err := h.StartTurn(r, sink, func(err error) { finished <- err }); err != nil {
				t.Fatal(err)
			}
			select {
			case <-ready:
			case <-time.After(3 * time.Second):
				t.Fatal("parent not ready")
			}
			h.mu.Lock()
			e := h.entries["s"]
			b, c := e.bridge, e.consult
			h.mu.Unlock()
			if mode == "disabled" || sink == nil {
				if c != nil || mode == "disabled" && b != nil {
					t.Fatal("opened without permission")
				}
				close(release)
				awaitTurn(t, finished, nil)
				return
			}
			client, disconnect := context.WithCancel(t.Context())
			defer disconnect()
			done := make(chan error, 1)
			call := func() error {
				_, err := h.ask(client, e, b, myademcp.Request{Agent: agent.Codex, Task: "advice"})
				return err
			}
			go func() { done <- call() }()
			var req *agent.Approval
			select {
			case ev := <-events:
				req = ev.Approval
			case <-time.After(2 * time.Second):
				t.Fatal("no approval")
			}
			if req == nil || call() == nil || h.Respond("s", req.ID, "invalid") == nil {
				t.Fatal("unexpected authorization")
			}
			var want error
			if mode == "withdraw" {
				disconnect()
				select {
				case ev := <-events:
					if ev.WithdrawnApproval != req.ID {
						t.Fatal(ev)
					}
				case <-time.After(2 * time.Second):
					t.Fatal("approval not withdrawn")
				}
			} else {
				if err := h.Respond("s", req.ID, "allow"); err != nil {
					t.Fatal(err)
				}
				select {
				case <-started:
				case <-time.After(2 * time.Second):
					t.Fatal("worker not started")
				}
				switch mode {
				case "parent-stop":
					h.Cancel("s")
					want = context.Canceled
				case "disable":
					h.SetMYadeMCP(false)
				}
			}
			select {
			case err := <-done:
				if err == nil {
					t.Fatal("canceled request succeeded")
				}
			case <-time.After(2 * time.Second):
				t.Fatal("leaked worker")
			}
			if h.Respond("s", req.ID, "allow") == nil || call() == nil || mode != "withdraw" && !worker.closed.Load() {
				t.Fatal("stale authorization, replay, or worker not closed")
			}
			close(release)
			awaitTurn(t, finished, want)
		})
	}
}

func TestManagedMCPCollisions(t *testing.T) {
	h := NewHost()
	defer h.Close()
	cwd := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MYADE_CODEX_PATH", exe)
	t.Setenv("MYADE_MCP_SERVERS", `[{"name":"MYade","command":"unused"}]`)
	h.SetMYadeMCP(true)
	if _, err = h.openSession(t.Context(), agent.Provider{ID: agent.Codex}, cwd, "", &desktopBridge{}); err == nil {
		t.Fatal("legacy collision")
	}
	cfg := agent.Config{Cwd: cwd, MCP: []agent.MCPServer{{Name: "old"}}}
	var revision [32]byte
	h.SetManagedMCP(func(id, path string) ([]agent.MCPServer, error) {
		if id != agent.Codex || path != cwd {
			t.Fatal("wrong scope")
		}
		return []agent.MCPServer{{Name: "new"}}, nil
	}, func() [32]byte { return revision })
	if err = h.appendManaged(agent.Codex, &cfg); err != nil || len(cfg.MCP) != 2 || cfg.MCP[0].Name != "old" || cfg.MCP[1].Name != "new" {
		t.Fatal("merge", err)
	}
	if h.appendManaged(agent.Codex, &cfg) == nil {
		t.Fatal("managed collision")
	}
	old := h.InspectConfig(agent.Codex, cwd)
	revision[0]++
	if old == h.InspectConfig(agent.Codex, cwd) {
		t.Fatal("old revision retained")
	}
	collision := errors.New("native collision")
	h.SetBuiltInMCPGuard(func(string, string) error { return collision })
	awaitTurn(t, beginTestTurn(t, h, TurnRequest{ID: "s", Provider: agent.Codex, Cwd: cwd, Text: "test"}), collision)
}
