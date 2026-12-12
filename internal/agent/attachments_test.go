package agent

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestResolveAttachments(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "项目 notes.md")
	img := filepath.Join(dir, "image.dat")
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(doc, []byte("private text stays local"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(img, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	files := []Attachment{{Path: doc}, {Path: img, Image: true}}
	text, images, err := ResolveAttachments(t.Context(), "look", files, true)
	if err != nil || !strings.Contains(text, strconv.Quote(doc)) || strings.Contains(text, img) || strings.Contains(text, "private text") || len(images) != 1 || images[0].MIME != "image/png" || images[0].Base64 != base64.StdEncoding.EncodeToString(b.Bytes()) {
		t.Fatalf("resolution: %s %v %v", text, images, err)
	}
	text, images, err = ResolveAttachments(t.Context(), "", files, false)
	if err != nil || len(images) != 0 || !strings.Contains(text, strconv.Quote(img)) || !strings.Contains(text, strconv.Quote(doc)) {
		t.Fatalf("reference fallback: %s %v %v", text, images, err)
	}
	if _, _, err := ResolveAttachments(t.Context(), "", []Attachment{{Path: doc, Image: true}}, true); err == nil {
		t.Fatal("sent text file as picture")
	}
	if _, _, err := ResolveAttachments(t.Context(), "", []Attachment{{Path: dir}}, false); err == nil {
		t.Fatal("sent directory")
	}
	if err := os.Truncate(img, MaxImageBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ResolveAttachments(t.Context(), "", files, true); err == nil {
		t.Fatal("oversize")
	}
	if _, _, err := ResolveAttachments(t.Context(), "", make([]Attachment, MaxAttachments+1), true); err == nil {
		t.Fatal("too many files")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := ResolveAttachments(ctx, "", files, true); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// Run adapter serialization all the way to the CLI transport without a
// live account. Stop at the prompt write; Pi performs three catalog RPCs first.
type imageWire struct{ message []byte }

func (w *imageWire) Close() error { return nil }
func (w *imageWire) Write(b []byte) (int, error) {
	var cmd struct{ Type string }
	_ = json.Unmarshal(b, &cmd)
	if cmd.Type == "get_state" || cmd.Type == "get_available_models" || cmd.Type == "get_commands" {
		return len(b), nil
	}
	w.message = bytes.Clone(b)
	return 0, io.ErrClosedPipe
}

func TestNativePictureRequests(t *testing.T) {
	if (&agySession{}).SupportsImages() {
		t.Fatal("ACP image input requires affirmative capability")
	}
	for _, provider := range []string{Codex, Claude, Pi, Antigravity} {
		t.Run(provider, func(t *testing.T) {
			out := &imageWire{}
			empty := func() io.ReadCloser { return io.NopCloser(strings.NewReader("")) }
			rpc := newPeer(&process{in: out, out: empty(), stderr: empty(), kill: func() {}}, "2.0")
			var s ImageSession
			switch provider {
			case Codex:
				s = &codexSession{thread: "thread", session: session{rpc: rpc}}
			case Claude:
				s = &claudeSession{session: session{rpc: rpc}}
			case Pi:
				pi := &piSession{session: session{rpc: rpc}, incoming: make(chan piEvent, 3)}
				for i, cmd := range []string{"get_state", "get_available_models", "get_commands"} {
					pi.incoming <- piEvent{Type: "response", Command: cmd, Success: true, ID: strconv.Itoa(i + 1), Data: json.RawMessage("{}")}
				}
				s = pi
			case Antigravity:
				s = &agySession{session: session{rpc: rpc}, acceptsImages: true, id: "acp", config: []agyOption{{Category: "mode", CurrentValue: "default", Options: []struct{ Value, Name string }{{Value: "default"}}}}}
			}
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			err := s.PromptWithImages(ctx, "test", Settings{}, []PromptImage{{MIME: "image/png", Base64: "Zm9v"}}, func(Event) {})
			if !errors.Is(err, io.ErrClosedPipe) {
				t.Fatal(err)
			}
			var body struct {
				Type, Message string
				Images        []map[string]string
				Params        struct {
					Text                  string
					Images, Input, Prompt []map[string]string
				}
			}
			if err := json.Unmarshal(out.message, &body); err != nil {
				t.Fatal(err)
			}
			match := func(items []map[string]string) bool {
				return len(items) == 1 && items[0]["type"] == "image" && items[0]["mimeType"] == "image/png" && items[0]["data"] == "Zm9v"
			}
			switch provider {
			case Codex:
				got := body.Params.Input
				if len(got) != 2 || got[0]["text"] != "test" || got[1]["type"] != "image" || got[1]["url"] != "data:image/png;base64,Zm9v" {
					t.Fatal(got)
				}
			case Claude:
				got := body.Params.Images
				if body.Params.Text != "test" || len(got) != 1 || got[0]["mimeType"] != "image/png" || got[0]["data"] != "Zm9v" {
					t.Fatal(body)
				}
			case Pi:
				if body.Type != "prompt" || body.Message != "test" || !match(body.Images) {
					t.Fatal(body)
				}
			case Antigravity:
				got := body.Params.Prompt
				if len(got) != 2 || got[0]["text"] != "test" || !match(got[1:]) {
					t.Fatal(got)
				}
			}
		})
	}
}

func TestOpenCodeImageRequest(t *testing.T) {
	captured := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/event":
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(200)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		case "/session/x/prompt":
			b, _ := io.ReadAll(r.Body)
			captured <- string(b)
			http.Error(w, "fixture: stop after prompt", http.StatusBadRequest)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	s := &ocSession{ocServer: &ocServer{base: server.URL, client: server.Client()}, id: "x", path: "/session/x", mode: "build"}
	err := s.PromptWithImages(t.Context(), "test", Settings{}, []PromptImage{{MIME: "image/png", Base64: "Zm9v"}}, func(Event) {})
	if err == nil {
		t.Fatal("fixture should reject")
	}
	select {
	case got := <-captured:
		var body struct {
			Text  string
			Files []struct{ URI string }
		}
		if err := json.Unmarshal([]byte(got), &body); err != nil || body.Text != "test" || len(body.Files) != 1 || body.Files[0].URI != "data:image/png;base64,Zm9v" {
			t.Fatal(got, err)
		}
	default:
		t.Fatal("no prompt received")
	}
}
