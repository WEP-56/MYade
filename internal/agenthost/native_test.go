package agenthost

import (
	"context"
	"errors"
	"os"
	"testing"

	"myade/internal/agent"
	"myade/internal/data"
)

type captureDriver struct{ config agent.Config }

func (d *captureDriver) Open(_ context.Context, cfg agent.Config) (agent.Session, error) {
	d.config = cfg
	return &testSession{nativeID: cfg.NativeID}, nil
}

func TestNativeResumeUsesExactProviderHandle(t *testing.T) {
	h := NewHost()
	defer h.Close()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MYADE_CODEX_PATH", exe)
	t.Setenv("MYADE_MCP_SERVERS", "")
	cwd := t.TempDir()
	driver := &captureDriver{}
	p, _ := agent.Lookup(agent.Codex)
	p.Driver = driver
	r := TurnRequest{ID: "local", Provider: p.ID, Cwd: cwd, Text: "follow up", HasHistory: true,
		Native:  data.NativeBinding{Provider: p.ID, Cwd: cwd, ID: "native-original", TurnID: "cursor"},
		History: func() string { t.Error("replayed on restart"); return "summary" }}
	e := &entry{cwd: cwd, providerID: p.ID, nativeID: r.Native.ID}
	h.entries[r.ID] = e
	if err := h.run(t.Context(), r, e, p, nil); err != nil {
		t.Fatal(err)
	}
	if driver.config.NativeID != r.Native.ID || driver.config.Cwd != cwd {
		t.Fatal("wrong resume target")
	}
	if got := e.session.(*testSession).prompts; len(got) != 1 || got[0] != "follow up" {
		t.Fatal(got)
	}
}

func TestNativeResumeNoGuessOrFallback(t *testing.T) {
	h := NewHost()
	defer h.Close()
	attempts := 0
	locked := errors.New("already has an active writer")
	wrong, original := &testSession{nativeID: "other"}, &testSession{nativeID: "original"}
	h.open = func(context.Context, agent.Provider, string) (agent.Session, error) {
		attempts++
		switch attempts {
		case 1:
			return nil, locked
		case 2:
			return wrong, nil
		}
		return original, nil
	}
	r := TurnRequest{ID: "chat", Provider: agent.Codex, Cwd: "workspace", Text: "continue", HasHistory: true, History: func() string { t.Error("unexpected projection"); return "summary" }}
	if err := h.StartTurn(r, nil, nil); !errors.Is(err, ErrNoNative) {
		t.Fatal(err)
	}
	r.Native = data.NativeBinding{ID: "original", Provider: agent.Claude, Cwd: r.Cwd}
	if err := h.StartTurn(r, nil, nil); !errors.Is(err, ErrNativeScope) {
		t.Fatal(err)
	}
	r.Native.Provider, r.Native.Cwd = agent.Codex, "elsewhere"
	if err := h.StartTurn(r, nil, nil); !errors.Is(err, ErrNativeScope) {
		t.Fatal(err)
	}
	r.Native.Cwd = r.Cwd
	awaitTurn(t, beginTestTurn(t, h, r), locked)
	if attempts != 1 || h.entries[r.ID].nativeID != "original" {
		t.Fatal("lost binding or automatically retried")
	}
	awaitTurn(t, beginTestTurn(t, h, r), ErrNativeScope)
	if !wrong.closed.Load() || len(wrong.prompts) > 0 || attempts != 2 {
		t.Fatal("accepted wrong session")
	}
	awaitTurn(t, beginTestTurn(t, h, r), nil)
	if attempts != 3 || len(original.prompts) != 1 || original.prompts[0] != r.Text {
		t.Fatal("retry failed")
	}
}

func TestNativeBranchIsExplicitAndIndependent(t *testing.T) {
	h := NewHost()
	defer h.Close()
	s := &testSession{nativeID: "copy"}
	h.open = func(context.Context, agent.Provider, string) (agent.Session, error) { return s, nil }
	r := TurnRequest{ID: "fork", Provider: agent.Codex, Cwd: "workspace", Text: "answer", HasHistory: true, Branch: true, History: func() string { return "branch " }}
	done := make(chan error, 1)
	var captured string
	if err := h.StartTurn(r, func(ev agent.Event) { captured = ev.NativeID }, func(err error) { done <- err }); err != nil {
		t.Fatal(err)
	}
	awaitTurn(t, done, nil)
	if captured != "copy" || len(s.prompts) != 1 || s.prompts[0] != "branch answer" {
		t.Fatal("no branch seed or handle")
	}
	r.Branch = false
	r.Native = data.NativeBinding{Provider: agent.Codex, Cwd: r.Cwd, ID: captured}
	awaitTurn(t, beginTestTurn(t, h, r), nil)
	if len(s.prompts) != 2 || s.prompts[1] != "answer" {
		t.Fatal("replayed branch seed")
	}
}
