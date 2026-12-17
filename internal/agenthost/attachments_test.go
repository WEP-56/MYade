package agenthost

import (
	"context"
	"image"
	"image/png"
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

type steerAttachmentStub struct {
	testSession
	enabled  bool
	pictures []agent.PromptImage
}

func (s *steerAttachmentStub) SupportsImages() bool { return s.enabled }
func (s *steerAttachmentStub) PromptWithImages(context.Context, string, agent.Settings, []agent.PromptImage, agent.Sink) error {
	panic("must not submit another turn")
}
func (s *steerAttachmentStub) CaptureSteer() func(string, []agent.PromptImage) error {
	return func(text string, images []agent.PromptImage) error {
		s.prompts = append(s.prompts, text)
		s.pictures = images
		return nil
	}
}
func TestSteerAttachmentOwnership(t *testing.T) {
	h := NewHost()
	stub := &steerAttachmentStub{enabled: true}
	dir := t.TempDir()
	doc := filepath.Join(dir, "hello.md")
	pic := filepath.Join(dir, "sample.png")
	if err := os.WriteFile(doc, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(pic)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	f.Close()
	e := &entry{session: stub, providerID: agent.Antigravity, cwd: dir, cancel: func() {}, turnNumber: 5}
	h.entries["c"] = e
	files := []agent.Attachment{{Path: doc, WorkspaceOnly: true}, {Path: pic, Image: true}}
	send, fallback := h.PrepareSteerAttachments("c", "more", files)
	files[0].Path = "changed"
	if err := send(); err != nil || fallback || len(stub.pictures) != 1 || !strings.Contains(stub.prompts[0], strconv.Quote(doc)) || strings.Contains(stub.prompts[0], pic) {
		t.Fatal(err, stub.prompts)
	}
	files[0].Path = doc
	stub.enabled = false
	send, fallback = h.PrepareSteerAttachments("c", "", files)
	if err := send(); err != nil || !fallback || len(stub.pictures) != 0 || !strings.Contains(stub.prompts[1], strconv.Quote(pic)) {
		t.Fatal(err, stub.prompts)
	}
	stale, _ := h.PrepareSteerAttachments("c", "stale", files)
	e.turnNumber++
	if stale() == nil {
		t.Fatal("late steer reached another turn")
	}
	outside := filepath.Join(t.TempDir(), "other.md")
	if err := os.WriteFile(outside, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	bad, _ := h.PrepareSteerAttachments("c", "", []agent.Attachment{{Path: outside, WorkspaceOnly: true}})
	if bad() == nil || len(stub.prompts) != 2 {
		t.Fatal("forwarded outside @ reference", stub.prompts)
	}
}
