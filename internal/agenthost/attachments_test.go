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

func TestLocalFileReferenceForTextOnlySession(t *testing.T) {
	h := NewHost()
	defer h.Close()
	stub := &testSession{}
	h.open = func(context.Context, agent.Provider, string) (agent.Session, error) { return stub, nil }
	dir := t.TempDir()
	path := filepath.Join(dir, "file.png")
	if err := os.WriteFile(path, []byte("reference only"), 0600); err != nil {
		t.Fatal(err)
	}
	r := TurnRequest{ID: "test", Provider: agent.Antigravity, Cwd: dir, Text: "what", Attachments: []agent.Attachment{{Path: path, Image: true}}}
	var notice string
	done := make(chan error, 1)
	if err := h.StartTurn(r, func(e agent.Event) { notice = e.Notice }, func(err error) { done <- err }); err != nil {
		t.Fatal(err)
	}
	awaitTurn(t, done, nil)
	if len(stub.prompts) != 1 || !strings.Contains(stub.prompts[0], strconv.Quote(path)) || !strings.Contains(notice, "路径引用") {
		t.Fatal(stub.prompts, notice)
	}
	r.Text = "next"
	r.Attachments = nil
	awaitTurn(t, beginTestTurn(t, h, r), nil)
	if len(stub.prompts) != 2 || stub.prompts[1] != "next" {
		t.Fatal("previous picture leaked into next turn", stub.prompts)
	}
}
