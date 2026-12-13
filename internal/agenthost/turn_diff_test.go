package agenthost

import (
	"context"
	"myade/internal/agent"
	"myade/internal/workspace"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

type editFixture struct {
	testSession
	activity agent.Activity
	change   func() error
}

func (s *editFixture) Prompt(ctx context.Context, text string, sink agent.Sink) error {
	sink(agent.Event{Activity: &s.activity})
	return s.change()
}
func TestHostDiffDelivery(t *testing.T) {
	dir := t.TempDir()
	if err := exec.Command("git", "init", "-q", dir).Run(); err != nil {
		t.Fatal(err)
	}
	h := NewHost()
	defer h.Close()
	path := filepath.Join(dir, "changed.go")
	session := &editFixture{activity: agent.Activity{Kind: "edit", EditPaths: []string{path}}, change: func() error {
		if err := os.WriteFile(filepath.Join(dir, "unrelated.txt"), []byte("elsewhere\n"), 0600); err != nil {
			return err
		}
		return os.WriteFile(path, []byte("hello\n"), 0600)
	}}
	h.open = func(context.Context, agent.Provider, string) (agent.Session, error) { return session, nil }
	var got *workspace.TurnDiff
	req := TurnRequest{ID: "a", Provider: agent.Codex, Cwd: dir, Text: "edit", Diff: func(d *workspace.TurnDiff) { got = d }}
	awaitTurn(t, beginTestTurn(t, h, req), nil)
	if got == nil || len(got.Files) != 1 || got.Files[0].Path != "changed.go" || got.Files[0].Added != 1 {
		t.Fatalf("before finish: %+v", got)
	}
	got = nil
	awaitTurn(t, beginTestTurn(t, h, req), nil)
	if got != nil {
		t.Fatalf("empty turn: %+v", got)
	}
	session.activity = agent.Activity{Kind: "read"}
	session.change = func() error { return os.WriteFile(path, []byte("external\n"), 0600) }
	awaitTurn(t, beginTestTurn(t, h, req), nil)
	if got != nil {
		t.Fatalf("read-only tool: %+v", got)
	}
	first, endFirst := h.observeChanges(t.Context(), req, nil)
	second, endSecond := h.observeChanges(t.Context(), req, nil)
	first(agent.Event{Activity: &agent.Activity{Kind: "command"}})
	second(agent.Event{Activity: &agent.Activity{Kind: "edit"}})
	if err := os.WriteFile(path, []byte("concurrent\n"), 0600); err != nil {
		t.Fatal(err)
	}
	endFirst()
	endSecond()
	if got != nil || len(h.captures) > 0 {
		t.Fatal("overlapping turns must not claim the same workspace")
	}
}
