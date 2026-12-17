package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Allow the initial ACP prompt through. Fail the actual steer write to
// exercise both payload encoding and propagation of transport failures.
type steerWire struct {
	imageWire
	skip int
}

func (w *steerWire) Write(p []byte) (int, error) {
	if w.skip > 0 {
		w.skip--
		return len(p), nil
	}
	return w.imageWire.Write(p)
}
func TestSteerImagesRPC(t *testing.T) {
	for _, provider := range []string{Codex, Claude, Pi, Antigravity} {
		t.Run(provider, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			out := &steerWire{}
			empty := func() io.ReadCloser { return io.NopCloser(strings.NewReader("")) }
			peer := newPeer(&process{in: out, out: empty(), stderr: empty(), kill: func() {}}, "2.0")
			ready := make(chan struct{}, 1)
			finished := make(chan error, 1)
			sink := func(e Event) {
				if e.SteerReady {
					ready <- struct{}{}
				}
			}
			var s SteerInputSession
			switch provider {
			case Codex:
				s = &codexSession{session: session{rpc: peer}, thread: "thread", turn: &codexTurn{id: "current"}}
			case Claude:
				s = &claudeSession{session: session{rpc: peer}, steerID: "current"}
			case Pi:
				p := &piSession{session: session{rpc: peer}, incoming: make(chan piEvent)}
				p.setSink(sink)
				s = p
				go func() { finished <- (&piTurn{s: p}).run(ctx) }()
			case Antigravity:
				out.skip = 1
				a := &agySession{session: session{rpc: peer}, acceptsImages: true, id: "acp", config: []agyOption{{Category: "mode", CurrentValue: "default", Options: []struct{ Value, Name string }{{Value: "default"}}}}}
				s = a
				go func() { finished <- a.Prompt(ctx, "first", sink) }()
			}
			if provider == Pi || provider == Antigravity {
				select {
				case <-ready:
				case err := <-finished:
					t.Fatal(err)
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
			}
			err := s.CaptureSteer()("more", []PromptImage{{MIME: "image/png", Base64: "Zm9v"}})
			if !errors.Is(err, io.ErrClosedPipe) {
				t.Fatal("steer write failed silently", err)
			}
			if provider == Pi || provider == Antigravity {
				select {
				case <-finished:
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
			}
			var b struct {
				Type, Message, Method string
				Images                []map[string]string
				Params                struct {
					Text, Turn, ExpectedTurnID, SessionID string
					Input, Images, Prompt                 []map[string]string
				}
			}
			if err := json.Unmarshal(out.message, &b); err != nil {
				t.Fatal(err)
			}
			match := func(v []map[string]string) bool {
				return len(v) == 1 && v[0]["mimeType"] == "image/png" && v[0]["data"] == "Zm9v"
			}
			p := b.Params
			switch provider {
			case Codex:
				if b.Method != "turn/steer" || p.ExpectedTurnID != "current" || len(p.Input) != 2 || p.Input[0]["text"] != "more" || p.Input[1]["url"] != "data:image/png;base64,Zm9v" {
					t.Fatal(b)
				}
			case Claude:
				if b.Method != "steer" || p.Turn != "current" || p.Text != "more" || !match(p.Images) {
					t.Fatal(b)
				}
			case Pi:
				if b.Type != "steer" || b.Message != "more" || !match(b.Images) {
					t.Fatal(b)
				}
			case Antigravity:
				if b.Method != "session/prompt" || p.SessionID != "acp" || len(p.Prompt) != 2 || p.Prompt[0]["text"] != "more" || !match(p.Prompt[1:]) {
					t.Fatal(b)
				}
			}
		})
	}
}
func TestSteerOpenCodeImages(t *testing.T) {
	done := make(chan struct{})
	ready := make(chan struct{}, 1)
	received := make(chan []byte, 1)
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/event":
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(200)
			w.(http.Flusher).Flush()
			select {
			case <-done:
				fmt.Fprint(w, "data: {\"type\":\"session.execution.succeeded\",\"data\":{\"sessionID\":\"x\"}}\n\n")
			case <-r.Context().Done():
			}
		case "/session/x/prompt":
			b, _ := io.ReadAll(r.Body)
			if bytes.Contains(b, []byte("first")) {
				fmt.Fprint(w, "{}")
				return
			}
			received <- b
			http.Error(w, "fixture", http.StatusBadRequest)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer h.Close()
	defer h.CloseClientConnections()
	s := &ocSession{ocServer: &ocServer{base: h.URL, client: h.Client()}, id: "x", path: "/session/x", mode: "build"}
	finished := make(chan error, 1)
	go func() {
		finished <- s.Prompt(t.Context(), "first", func(e Event) {
			if e.SteerReady {
				ready <- struct{}{}
			}
		})
	}()
	select {
	case <-ready:
	case err := <-finished:
		t.Fatal(err)
	case <-time.After(3 * time.Second):
		t.Fatal("not ready")
	}
	err := s.CaptureSteer()("more", []PromptImage{{MIME: "image/png", Base64: "Zm9v"}})
	close(done)
	if err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatal(err)
	}
	var b struct {
		Text, Delivery string
		Files          []struct{ URI string }
	}
	select {
	case raw := <-received:
		if json.Unmarshal(raw, &b) != nil || b.Delivery != "steer" || b.Text != "more" || len(b.Files) != 1 || b.Files[0].URI != "data:image/png;base64,Zm9v" {
			t.Fatal(string(raw))
		}
	default:
		t.Fatal("no steer")
	}
	select {
	case err := <-finished:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("stream did not finish")
	}
}
