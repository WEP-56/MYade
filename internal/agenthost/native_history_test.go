package agenthost

import (
	"context"
	"testing"

	"myade/internal/agent"
	"myade/internal/data"
)

func TestNativeHistoryHostScopeAndCancellation(t *testing.T) {
	h := NewHost()
	defer h.Close()
	b := data.NativeBinding{Provider: agent.Antigravity, Cwd: t.TempDir(), ID: "id", TurnID: "anchor"}
	if _, err := h.ReadNativeHistory(t.Context(), b); err == nil {
		t.Fatal("unsupported provider reported empty success")
	}
	for _, provider := range []string{agent.Codex, agent.Claude, agent.Pi, agent.OpenCode} {
		if agent.HistoryReader(provider) == nil {
			t.Fatal("missing reader", provider)
		}
		b.Provider = provider
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := h.ReadNativeHistory(ctx, b); err != context.Canceled {
			t.Fatal("did not stop before opening reader", provider, err)
		}
		for _, invalid := range []data.NativeBinding{{Provider: provider, Cwd: b.Cwd, ID: "id"}, {Provider: provider, Cwd: b.Cwd, TurnID: "a"}, {Provider: provider, Cwd: ".", ID: "id", TurnID: "a"}} {
			if _, err := h.ReadNativeHistory(t.Context(), invalid); err == nil {
				t.Fatal("unscoped read", invalid)
			}
		}
	}
	if len(h.entries) != 0 {
		t.Fatal("history created a live session")
	}
}

func TestNativeHistoryPromptingAfterPreflight(t *testing.T) {
	h := NewHost()
	defer h.Close()
	s := &testSession{nativeID: "session"}
	h.open = func(context.Context, agent.Provider, string) (agent.Session, error) { return s, nil }
	r := TurnRequest{ID: "chat", Provider: agent.Pi, Cwd: t.TempDir(), Text: "test"}
	r.Native = data.NativeBinding{Provider: r.Provider, Cwd: r.Cwd, ID: "session", TurnID: "anchor"}
	calls := 0
	r.Prompting = func() { calls++ }
	r.Settings.Model = "not-supported"
	select {
	case err := <-beginTestTurn(t, h, r):
		if err == nil {
			t.Fatal("expected rejected preflight")
		}
	case <-t.Context().Done():
		t.Fatal(t.Context().Err())
	}
	if calls != 0 {
		t.Fatal("cleared anchor before preflight completed")
	}
	r.Settings.Model = ""
	awaitTurn(t, beginTestTurn(t, h, r), nil)
	if calls != 1 || len(s.prompts) != 1 {
		t.Fatal("bad prompt callback count", calls)
	}
}
