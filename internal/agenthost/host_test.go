package agenthost

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"myade/internal/agent"
)

type testSession struct {
	nativeID string
	closed   atomic.Bool
	prompts  []string
	fail     error
}

func (s *testSession) NativeID() string             { return s.nativeID }
func (s *testSession) Alive() bool                  { return !s.closed.Load() }
func (s *testSession) Close()                       { s.closed.Store(true) }
func (s *testSession) Respond(string, string) error { return nil }
func (s *testSession) Prompt(ctx context.Context, text string, _ agent.Sink) error {
	s.prompts = append(s.prompts, text)
	return s.fail
}
func beginTestTurn(t *testing.T, h *Host, r TurnRequest) <-chan error {
	t.Helper()
	done := make(chan error, 1)
	if err := h.StartTurn(r, nil, func(err error) { done <- err }); err != nil {
		t.Fatal(err)
	}
	return done
}
func awaitTurn(t *testing.T, done <-chan error, want error) {
	t.Helper()
	select {
	case err := <-done:
		if !errors.Is(err, want) {
			t.Fatalf("got %v, want %v", err, want)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("turn did not finish")
	}
}

func TestSwitchReservationAndCancel(t *testing.T) {
	h := NewHost()
	defer h.Close()
	old, target := &testSession{}, &testSession{}
	h.entries["a"] = &entry{session: old, providerID: agent.Codex, cwd: "dir"}
	opened := make(chan struct{})
	release := make(chan struct{})
	h.open = func(_ context.Context, p agent.Provider, _ string) (agent.Session, error) {
		if p.ID == agent.Claude {
			close(opened)
			<-release
			return target, nil
		}
		return &testSession{}, nil
	}
	source := TurnRequest{ID: "a", Provider: agent.Codex, Cwd: "dir", Text: "original"}
	r := TurnRequest{ID: "a", Provider: agent.Claude, From: agent.Codex, Cwd: "dir", Text: "switch", Opened: func() { t.Error("committed canceled handoff") }}
	done := beginTestTurn(t, h, r)
	<-opened
	if h.StartTurn(source, nil, nil) == nil || h.StartTurn(r, nil, nil) == nil || h.Respond("a", "old", "yes") == nil {
		t.Fatal("reservation did not block concurrent operation")
	}
	other := source
	other.ID = "b"
	awaitTurn(t, beginTestTurn(t, h, other), nil)
	h.Cancel("a")
	close(release)
	awaitTurn(t, done, context.Canceled)
	if !target.closed.Load() || old.closed.Load() || len(target.prompts) != 0 {
		t.Fatal("wrong cleanup")
	}
	awaitTurn(t, beginTestTurn(t, h, source), nil)
	if len(old.prompts) != 1 {
		t.Fatal("original session was lost")
	}
}

func TestSwitchCommitAndReconnect(t *testing.T) {
	h := NewHost()
	defer h.Close()
	old := &testSession{}
	h.entries["a"] = &entry{session: old, providerID: agent.Codex, cwd: "dir"}
	failure := errors.New("fixture failure")
	opened := 0
	r := TurnRequest{ID: "a", Provider: agent.Claude, From: agent.Codex, Cwd: "dir", Text: "new", Opened: func() { opened++ }, History: func() string { return "history " }}
	h.open = func(context.Context, agent.Provider, string) (agent.Session, error) { return nil, failure }
	awaitTurn(t, beginTestTurn(t, h, r), failure)
	if old.closed.Load() || opened != 0 {
		t.Fatal("failed Open changed original session")
	}
	target := &testSession{nativeID: "claude-original", fail: failure}
	h.open = func(context.Context, agent.Provider, string) (agent.Session, error) { return target, nil }
	awaitTurn(t, beginTestTurn(t, h, r), failure)
	if !old.closed.Load() || opened != 1 || len(target.prompts) != 1 || target.prompts[0] != "history new" {
		t.Fatal("missing history or commit")
	}
	if h.StartTurn(r, nil, nil) == nil {
		t.Fatal("accepted stale switch")
	}
	r.From = ""
	target.fail = nil
	r.Text = "follow up"
	awaitTurn(t, beginTestTurn(t, h, r), nil)
	if opened != 1 || target.prompts[1] != "follow up" {
		t.Fatal("replayed context on live session")
	}
	target.Close()
	r.HasHistory = true
	target = &testSession{nativeID: "claude-original"}
	awaitTurn(t, beginTestTurn(t, h, r), nil)
	if opened != 2 || target.prompts[0] != "follow up" {
		t.Fatal("no reconnect after disconnection")
	}
	r.Cwd = "changed"
	if h.StartTurn(r, nil, nil) == nil {
		t.Fatal("silently changed working directory")
	}
}

type idleCommandSession struct {
	testSession
	reads int
}

func (s *idleCommandSession) ReadCommands(ctx context.Context) []agent.Command {
	s.reads++
	return []agent.Command{{Name: "live"}}
}

func TestReadSessionCommandsIdleOnly(t *testing.T) {
	h := NewHost()
	defer h.Close()
	current := &idleCommandSession{}
	e := &entry{session: current, providerID: agent.Antigravity}
	h.entries["conversation"] = e
	if got := h.ReadSessionCommands(t.Context(), "conversation"); len(got) != 1 || got[0].Name != "live" {
		t.Fatal(got)
	}
	if h.ReadSessionCommands(t.Context(), "another") != nil {
		t.Fatal("queried another conversation")
	}
	e.cancel = func() {}
	if h.ReadSessionCommands(t.Context(), "conversation") != nil {
		t.Fatal("read during a turn")
	}
	e.cancel = nil
	h.Drop("conversation")
	if h.ReadSessionCommands(t.Context(), "conversation") != nil || current.reads != 1 {
		t.Fatal("reopened a dropped session")
	}
}
