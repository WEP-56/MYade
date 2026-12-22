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

type pendingRenderer struct {
	*designFixture
	waiting, ready chan struct{}
}

func (d *pendingRenderer) WaitDesignTools(ctx context.Context, cwd string) (bool, error) {
	if cwd != d.cwd {
		return false, nil
	}
	close(d.waiting)
	select {
	case <-ctx.Done():
		return true, ctx.Err()
	case <-d.ready:
		return true, nil
	}
}

func TestDesignFirstPromptAndRevocation(t *testing.T) {
	for _, mode := range []string{"ready", "revoked", "switched", "cancel", "unrelated"} {
		t.Run(mode, func(t *testing.T) {
			h := NewHost()
			defer h.Close()
			d := &pendingRenderer{&designFixture{cwd: t.TempDir()}, make(chan struct{}), make(chan struct{})}
			h.SetDesignMCP(d)
			s := &testSession{}
			opened := make(chan struct{})
			h.open = func(context.Context, agent.Provider, string) (agent.Session, error) {
				close(opened)
				if mode == "switched" {
					d.binding.Store("different-project")
				}
				return s, nil
			}
			r := TurnRequest{ID: "test", Provider: agent.Pi, Cwd: d.cwd, Text: "design"}
			if mode == "unrelated" {
				r.Cwd = t.TempDir()
			}
			done := beginTestTurn(t, h, r)
			if mode == "unrelated" {
				awaitTurn(t, done, nil)
				if h.entries[r.ID].bridge != nil {
					t.Fatal("unexpected tools")
				}
				return
			}
			select {
			case <-d.waiting:
			case <-time.After(time.Second):
				t.Fatal("registration was not awaited")
			}
			select {
			case <-opened:
				t.Fatal("provider started before tool registration")
			default:
			}
			d.binding.Store("bound-project")
			if mode == "revoked" {
				h.SetDesignMCP(nil)
			}
			if mode == "cancel" {
				h.Cancel(r.ID)
				awaitTurn(t, done, context.Canceled)
				return
			}
			close(d.ready)
			if mode == "ready" {
				awaitTurn(t, done, nil)
				if h.entries[r.ID].bridge == nil || len(s.prompts) != 1 {
					t.Fatal("first turn missed design")
				}
			} else {
				awaitTurn(t, done, errDesignChanged)
				if len(s.prompts) != 0 || h.entries[r.ID].bridge != nil {
					t.Fatal("stale session connected")
				}
			}
		})
	}
}

// Opt-in smoke test against an installed Codex. No turn/start, model API,
// login or remote MCP needed. The provider launches this test binary using
// the same --myade-mcp command as the desktop.
func TestCodexDesignInventoryLocal(t *testing.T) {
	if os.Getenv("MYADE_SMOKE_PROVIDER") != agent.Codex {
		t.Skip("set MYADE_SMOKE_PROVIDER=codex")
	}
	cfg := t.TempDir()
	t.Setenv("CODEX_HOME", cfg)
	t.Setenv("MYADE_MCP_SERVERS", "")
	config := `model = "gpt-6.3-astra"
model_provider = "local_qa"
check_for_update_on_startup = false
[model_providers.local_qa]
name = "Local inventory test"
base_url = "http://127.0.0.1:1/v1"
wire_api = "responses"
request_max_retries = 0
stream_max_retries = 0
[analytics]
enabled = false
`
	if err := os.WriteFile(filepath.Join(cfg, "config.toml"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	h := NewHost()
	defer h.Close()
	d := &designFixture{cwd: filepath.Join(t.TempDir(), "设计 workspace")}
	if err := os.Mkdir(d.cwd, 0700); err != nil {
		t.Fatal(err)
	}
	d.binding.Store("bound-project")
	h.SetDesignMCP(d)
	selection, tools, err := h.turnDesign(t.Context(), d.cwd)
	if err != nil {
		t.Fatal(err)
	}
	e := &entry{cwd: d.cwd, providerID: agent.Codex}
	b, err := h.newBridge(e, agent.Codex, false, false, selection, tools)
	if err != nil {
		t.Fatal(err)
	}
	defer b.close()
	p, _ := agent.Lookup(agent.Codex)
	s, err := h.openSession(t.Context(), p, d.cwd, "", b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for range 2 {
		if err := h.verifyDesign(t.Context(), p.ID, d.cwd, s, b, selection, tools); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCodexNoFalseDesignActivation(t *testing.T) {
	h := NewHost()
	defer h.Close()
	d := &designFixture{cwd: t.TempDir()}
	d.binding.Store("bound-project")
	h.SetDesignMCP(d)
	s := &testSession{}
	h.open = func(context.Context, agent.Provider, string) (agent.Session, error) { return s, nil }
	done := beginTestTurn(t, h, TurnRequest{ID: "s", Provider: agent.Codex, Cwd: d.cwd, Text: "do not send"})
	select {
	case err := <-done:
		if !errors.Is(err, errDesignChanged) || len(s.prompts) != 0 || !s.closed.Load() {
			t.Fatal("missing proof accepted", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("prompt stuck")
	}
}
