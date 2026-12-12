package agenthost

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"myade/internal/agent"
)

func TestWorkspaceReferenceProviders(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "image 1.png")
	if err := os.WriteFile(path, []byte("file-contents-never-sent"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, provider := range []string{agent.Codex, agent.Claude, agent.Pi, agent.OpenCode, agent.Antigravity} {
		t.Run(provider, func(t *testing.T) {
			h := NewHost()
			defer h.Close()
			stub := &testSession{}
			h.open = func(context.Context, agent.Provider, string) (agent.Session, error) { return stub, nil }
			req := TurnRequest{ID: "ref", Provider: provider, Cwd: root, Text: "check", Attachments: []agent.Attachment{{Path: path, WorkspaceOnly: true}}}
			awaitTurn(t, beginTestTurn(t, h, req), nil)
			if len(stub.prompts) != 1 || !strings.Contains(stub.prompts[0], strconv.Quote(path)) || strings.Contains(stub.prompts[0], "file-contents-never-sent") {
				t.Fatalf("bad reference %q", stub.prompts)
			}
		})
	}
}

func TestWorkspaceReferenceChangedBeforePrompt(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	parent := filepath.Join(root, "parent")
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(parent, "a.txt")
	for _, file := range []string{full, filepath.Join(outside, "a.txt")} {
		if err := os.WriteFile(file, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(root, "alias")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	h := NewHost()
	defer h.Close()
	stub := &testSession{}
	h.open = func(context.Context, agent.Provider, string) (agent.Session, error) {
		if err := os.Rename(parent, filepath.Join(root, "before")); err != nil {
			t.Error(err)
		}
		if err := os.Rename(link, parent); err != nil {
			t.Error(err)
		}
		return stub, nil
	}
	req := TurnRequest{ID: "ref", Provider: agent.Codex, Cwd: root, Text: "check", Attachments: []agent.Attachment{{Path: full, WorkspaceOnly: true}}}
	if err := <-beginTestTurn(t, h, req); err == nil || len(stub.prompts) != 0 {
		t.Fatalf("accepted a swapped parent: %v, %v", err, stub.prompts)
	}
}
