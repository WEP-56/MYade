package app

import (
	"os"
	"path/filepath"
	"testing"

	"myade/internal/agent"
	"myade/internal/agenthost"
	"myade/internal/extensions"
)

func TestManagedConfigRevisionFollowsExplicitConfigChanges(t *testing.T) {
	h := agenthost.NewHost()
	defer h.Close()
	dir := t.TempDir()
	cwd := t.TempDir()
	configureMCPLibrary(h, dir)
	inspect := func() agent.ConfigRevision { return h.InspectConfig(agent.Codex, cwd) }
	before := inspect()
	if got := inspect(); got != before {
		t.Fatal("idle revision changed without writes")
	}
	if err := os.WriteFile(extensions.MCPPath(dir), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	after := inspect()
	if after.User == before.User || after.Project != before.Project || inspect() != after {
		t.Fatal("managed config write not reflected as a stable user revision")
	}
	if err := os.Remove(extensions.MCPPath(dir)); err != nil {
		t.Fatal(err)
	}
	if got := inspect(); got != before {
		t.Fatal("managed config deletion not reflected")
	}
}

func TestBuiltInMCPNewAndRestoredPreferences(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "sessions.json")
	newDesktop := func() *App {
		a := New()
		h := agenthost.NewHost()
		a.bindHost(h)
		if err := a.attachLocal(storePath); err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := newDesktop()
	if a.builtInMCPEnabled() {
		t.Fatal("built-in MCP must be off by default")
	}
	if err := a.setBuiltInMCP(true); err != nil {
		t.Fatal(err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	b := newDesktop()
	defer func() {
		if err := b.Close(); err != nil {
			t.Error(err)
		}
	}()
	if !b.builtInMCPEnabled() {
		t.Fatal("choice did not persist")
	}
	if err := b.setBuiltInMCP(false); err != nil || b.builtInMCPEnabled() {
		t.Fatalf("could not revoke opt in: %v", err)
	}
}

func TestIntelligentUIPreferenceIndependent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	newOne := func() *App {
		a := New()
		a.bindHost(agenthost.NewHost())
		if err := a.attachLocal(path); err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := newOne()
	if !a.intelligentUIEnabled() || a.builtInMCPEnabled() {
		t.Fatal("default UI/collaboration permission mismatch")
	}
	if err := a.setIntelligentUI(false); err != nil {
		t.Fatal(err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	b := newOne()
	defer b.Close()
	if b.intelligentUIEnabled() || b.builtInMCPEnabled() {
		t.Fatal("toggle did not persist, or changed collaboration")
	}
	if err := b.setIntelligentUI(true); err != nil {
		t.Fatal(err)
	}
	if !b.intelligentUIEnabled() || b.builtInMCPEnabled() {
		t.Fatal("toggle changed collaboration")
	}
}
