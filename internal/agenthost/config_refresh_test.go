package agenthost

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"myade/internal/agent"
)

type heldSession struct {
	testSession
	started, release chan struct{}
}

func (s *heldSession) Prompt(ctx context.Context, text string, sink agent.Sink) error {
	if len(s.prompts) == 0 {
		close(s.started)
		select {
		case <-s.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return s.testSession.Prompt(ctx, text, sink)
}

func TestConfigRefreshAtTurnBoundary(t *testing.T) {
	home, cwd := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	h := NewHost()
	defer h.Close()
	old := &heldSession{started: make(chan struct{}), release: make(chan struct{})}
	old.nativeID = "same-thread"
	fresh := &testSession{nativeID: old.nativeID}
	failed := errors.New("simulated invalid config")
	opens := 0
	h.open = func(context.Context, agent.Provider, string) (agent.Session, error) {
		opens++
		switch opens {
		case 1:
			return old, nil
		case 2:
			if !old.closed.Load() {
				t.Error("competing writers during reload")
			}
			return nil, failed
		default:
			return fresh, nil
		}
	}
	r := TurnRequest{ID: "retained", Provider: agent.Claude, Cwd: cwd, Text: "first"}
	first := beginTestTurn(t, h, r)
	select {
	case <-old.started:
	case <-time.After(3 * time.Second):
		t.Fatal("turn did not start")
	}
	write := func(path, value string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(cwd, ".mcp.json"), "new settings")
	if err := h.Respond(r.ID, "approval", "accept"); err != nil || old.closed.Load() {
		t.Fatal("active turn interrupted", err)
	}
	close(old.release)
	awaitTurn(t, first, nil)
	r.HasHistory = true
	r.History = func() string { t.Error("unexpected summary"); return "recent history: " }
	r.Text = "next"
	awaitTurn(t, beginTestTurn(t, h, r), failed)
	if !old.closed.Load() || len(old.prompts) != 1 || h.entries[r.ID].nativeID != "same-thread" {
		t.Fatal("failed replacement did not release writer, lost handle or sent a prompt")
	}
	awaitTurn(t, beginTestTurn(t, h, r), nil)
	if !old.closed.Load() || len(fresh.prompts) != 1 || fresh.prompts[0] != "next" {
		t.Fatal("replacement silently replayed a summary")
	}
	write(filepath.Join(home, ".claude.json"), "ordinary CLI bookkeeping")
	r.Text = "unchanged"
	awaitTurn(t, beginTestTurn(t, h, r), nil)
	if opens != 3 || len(fresh.prompts) != 2 || fresh.prompts[1] != "unchanged" {
		t.Fatal("runtime state caused reconnect or history replay")
	}
}
