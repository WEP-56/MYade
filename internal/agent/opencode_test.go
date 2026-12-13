package agent

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestOpenCodeColdCatalog(t *testing.T) {
	var calls atomic.Int32
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/plugin":
			if calls.Add(1) == 1 {
				fmt.Fprint(w, `{"data":[]}`)
				return
			}
			fmt.Fprint(w, `{"data":[{}]}`)
		case "/model":
			if calls.Load() < 2 {
				t.Error("requested models before plugins were ready")
			}
			fmt.Fprint(w, `{"data":[{"id":"free","name":"Free","providerID":"opencode","enabled":true,"variants":[{"id":"default"},{"id":"low"}]},{"id":"disabled","enabled":false}]}`)
		case "/model/default":
			fmt.Fprint(w, `{"data":{"id":"free","providerID":"opencode"}}`)
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	}))
	defer h.Close()
	s := ocServer{base: h.URL, client: h.Client(), location: "?location[directory]=test"}
	c, _, err := s.models(t.Context())
	if err != nil || len(c.Models) != 1 || c.Current.Model != "opencode/free" || !c.Models[0].supports("low") || c.Models[0].supports("default") {
		t.Fatalf("catalog %+v %v", c, err)
	}
}
func TestOpenCodeDialogs(t *testing.T) {
	var replies atomic.Int32
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Decision string
			Answer   map[string]string
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		switch r.URL.Path {
		case "/session/s/permission/p/reply":
			if body.Decision != "reject" {
				t.Error("unexpected decision")
			}
		case "/session/s/form/f/reply":
			if body.Answer["key"] != "a" || body.Answer["comment"] != "cancel" {
				t.Errorf("answer %v", body.Answer)
			}
		default:
			t.Error(r.URL.Path)
		}
		replies.Add(1)
		w.WriteHeader(204)
	}))
	defer h.Close()
	s := &ocSession{ocServer: &ocServer{client: h.Client(), base: h.URL}, id: "s", path: "/session/s", pending: map[string]*ocRequest{}}
	frames := make(chan ocFrame, 8)
	readOCStream(t.Context(), s.id, io.NopCloser(strings.NewReader(`data: {"type":"session.execution.failed","data":{"sessionID":"other","error":"unrelated"}}

data: {"type":"permission.asked","data":{"id":"p","action":"edit","sessionID":"s"}}

data: {"type":"form.created","data":{"form":{"id":"f","sessionID":"s","title":"选择","fields":[{"type":"string","key":"key","options":[{"label":"A","value":"a"}]},{"type":"string","key":"comment","when":[{"op":"eq","key":"key","value":"a"}]}]}}}

`)), frames)
	var shown []*Approval
	turn := ocTurn{s: s, sink: func(e Event) {
		if e.Approval != nil {
			shown = append(shown, e.Approval)
		}
	}}
	for f := range frames {
		if f.err != nil {
			t.Fatal(f.err)
		}
		if done, err := turn.handle(f.event); done || err != nil {
			t.Fatal("foreign session affected turn")
		}
	}
	if len(shown) != 2 || shown[0].Question || !shown[1].Question {
		t.Fatal("missing requests")
	}
	if s.Respond(shown[0].ID, "always") == nil {
		t.Fatal("unsupported permission accepted")
	}
	for i, answer := range []string{"reject", "0", "value:cancel"} {
		if i >= len(shown) {
			t.Fatal("missing field")
		}
		if err := s.Respond(shown[i].ID, answer); err != nil {
			t.Fatal(err)
		}
	}
	if replies.Load() != 2 || len(s.pending) != 0 {
		t.Fatal("requests did not settle")
	}
}

func TestOpenCodeResume(t *testing.T) {
	for _, test := range []string{"ok", "missing", "mismatch", "other-directory", "active", "busy", "archived", "invalid"} {
		t.Run(test, func(t *testing.T) {
			root := t.TempDir()
			h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" {
					t.Error("resume must be read-only")
				}
				switch r.URL.Path {
				case "/session/ses_test":
					if test == "missing" {
						http.NotFound(w, r)
						return
					}
					d := map[string]any{"id": "ses_test", "agent": "plan", "location": map[string]string{"directory": root}}
					switch test {
					case "mismatch":
						d["id"] = "different"
					case "busy":
						d["time"] = map[string]int{"busy": 4, "idle": 3}
					case "archived":
						d["time"] = map[string]int{"archived": 9}
					case "other-directory":
						d["location"] = map[string]string{"directory": root + "other"}
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"data": d})
				case "/session/active":
					if test == "active" {
						fmt.Fprint(w, `{"data":{"ses_test":{"type":"running"}}}`)
						return
					}
					fmt.Fprint(w, `{"data":{}}`)
				default:
					t.Errorf("unexpected endpoint %s", r.URL.Path)
				}
			}))
			defer h.Close()
			s := &ocSession{cwd: root, ocServer: &ocServer{client: h.Client(), base: h.URL}}
			id := "ses_test"
			if test == "invalid" {
				id = "../active"
			}
			err := s.resume(t.Context(), id)
			if test == "ok" {
				if err != nil || s.NativeID() != id || s.path != "/session/"+id || s.mode != "plan" {
					t.Fatalf("failed to bind: %v", err)
				}
			} else if err == nil || s.NativeID() != "" {
				t.Fatalf("unexpected resume: %v", err)
			}
		})
	}
}
