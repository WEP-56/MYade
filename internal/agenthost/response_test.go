package agenthost

import (
	"testing"
	"time"
)

type delayedResponseSession struct {
	testSession
	started, release chan struct{}
}

func (s *delayedResponseSession) Respond(string, string) error {
	close(s.started)
	<-s.release
	return nil
}

func TestResponsePinsOneTurn(t *testing.T) {
	h := NewHost()
	defer h.Close()
	s := &delayedResponseSession{started: make(chan struct{}), release: make(chan struct{})}
	e := &entry{providerID: "codex", cwd: "dir", session: s, cancel: func() {}, turnNumber: 1}
	h.entries["owner"] = e
	late := h.PrepareResponse("owner", "reused", "allow")
	e.turnNumber++
	if late() == nil {
		t.Fatal("stale answer reached a different turn")
	}
	done := make(chan error, 1)
	send := h.PrepareResponse("owner", "reused", "allow")
	go func() { done <- send() }()
	select {
	case <-s.started:
	case <-time.After(time.Second):
		t.Fatal("not started")
	}
	h.mu.Lock()
	e.cancel = nil
	h.mu.Unlock()
	if h.StartTurn(TurnRequest{ID: "owner", Provider: "codex", Cwd: "dir"}, nil, nil) == nil {
		t.Fatal("connection reused during answer")
	}
	close(s.release)
	if err := <-done; err != nil || e.responding != 0 {
		t.Fatal(err)
	}
}
