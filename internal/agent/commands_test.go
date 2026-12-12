package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSlashNames(t *testing.T) {
	rows := commands([]Command{{Name: "/skill:中文-1", Description: "token=secret-value"}, {Name: "skill:中文-1"}, {Name: "unsafe\nthing"}, {Name: "__hidden"}, {Name: "../file"}, {Name: "/one more"}})
	if len(rows) != 1 || rows[0].Name != "skill:中文-1" || strings.Contains(rows[0].Description, "secret-value") {
		t.Fatalf("commands: %+v", rows)
	}
	for _, text := range []string{"see /path", "/etc/hosts", "//server", "https://abc", "/foo/bar arg"} {
		if _, _, ok := ParseCommand(text); ok {
			t.Fatal(text)
		}
	}
	if name, args, ok := ParseCommand("/skill:中文-1 my arg\nsecond"); !ok || name != rows[0].Name || args != "my arg\nsecond" {
		t.Fatal(name, args, ok)
	}
	if _, err := (Catalog{Commands: rows}).command("/other"); err == nil {
		t.Fatal("accepted stale command")
	}
}

func TestSlashSDKCatalog(t *testing.T) {
	for _, id := range []string{Codex, Claude} {
		t.Run(id, func(t *testing.T) {
			if id == Claude {
				if _, err := claudeNode(); err != nil {
					t.Skip(err)
				}
			}
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(t.TempDir(), "项目 空间")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("MYADE_TEST_PROVIDER", id)
			p, _ := Lookup(id)
			cat, err := p.Driver.(CatalogDriver).ReadCatalog(t.Context(), Config{Executable: exe, Cwd: dir})
			if err != nil || len(cat.Commands) != 1 {
				t.Fatalf("%v: %+v", err, cat.Commands)
			}
			cmd := cat.Commands[0]
			if id == Claude {
				if cmd.Name != "review" || cmd.Hint != "file" {
					t.Fatal(cmd)
				}
				return
			}
			if cmd.Name != "$explain" || cmd.Description != "解释" {
				t.Fatal(cmd)
			}
			s := codexSession{catalog: cat}
			input, err := s.commandInput("/$explain main.go")
			if err != nil || len(input) != 2 || input[0]["text"] != "$explain main.go" || input[1]["type"] != "skill" || input[1]["name"] != "explain" || input[1]["path"] != "/fixture/SKILL.md" {
				t.Fatal(input, err)
			}
			if _, err := s.commandInput("/review"); err == nil {
				t.Fatal("TUI-only command must not be sent as plain text")
			}
		})
	}
}

type piCommandBuffer struct{ bytes.Buffer }

func (*piCommandBuffer) Close() error { return nil }

func TestSlashPiRPC(t *testing.T) {
	buf := new(piCommandBuffer)
	s := &piSession{session: session{rpc: newPeer(&process{in: buf}, "")}, incoming: make(chan piEvent, 5)}
	for i, response := range []struct{ cmd, data string }{
		{"get_state", "{}"},
		{"get_available_models", `{"models":[]}`},
		{"get_commands", `{"commands":[{"name":"skill:explain","description":"解释","source":"skill"},{"name":"summary","source":"prompt"},{"name":"hello","source":"extension"}]}`},
		{"prompt", `{"disposition":"handled"}`},
		{"get_session_stats", `{}`},
	} {
		s.incoming <- piEvent{Type: "response", ID: fmt.Sprint(i + 1), Command: response.cmd, Success: true, Data: json.RawMessage(response.data)}
	}
	if err := s.Prompt(t.Context(), "/skill:explain main.go", nil); err != nil {
		t.Fatal(err)
	}
	if len(s.catalog.Commands) != 3 || !strings.Contains(buf.String(), `"type":"get_commands"`) || !strings.Contains(buf.String(), `"message":"/skill:explain main.go"`) {
		t.Fatal(s.catalog.Commands, buf.String())
	}
}

func TestSlashOpenCodeTransport(t *testing.T) {
	var sent atomic.Int32
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/command":
			if r.URL.Query().Get("location[directory]") != "workspace" {
				t.Error(r.URL)
			}
			fmt.Fprint(w, `{"data":[{"name":"review","description":"review code","template":"ignored"},{"name":"review"}]}`)
		case "/api/event":
			fmt.Fprint(w, "data: "+`{"type":"session.execution.succeeded","data":{"sessionID":"s"}}`+"\n\n")
		case "/api/session/s/command":
			var data map[string]string
			if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&data) != nil || len(data) != 2 || data["name"] != "review" || data["text"] != "two args" {
				t.Error(data)
			}
			if sent.Add(1) > 1 {
				http.Error(w, "unavailable", 404)
				return
			}
			w.WriteHeader(204)
		default:
			t.Errorf("unexpected fallback: %s", r.URL)
			w.WriteHeader(500)
		}
	}))
	defer h.Close()
	server := &ocServer{client: h.Client(), base: h.URL + "/api", location: "?location[directory]=workspace"}
	s := &ocSession{ocServer: server, id: "s", mode: "build", path: "/session/s", catalog: Catalog{Commands: server.commands(t.Context())}}
	if len(s.catalog.Commands) != 1 {
		t.Fatal(s.catalog.Commands)
	}
	sink := func(Event) {}
	if err := s.Prompt(t.Context(), "/review two args", sink); err != nil {
		t.Fatal(err)
	}
	if err := s.Prompt(t.Context(), "/review two args", sink); err == nil {
		t.Fatal("expected endpoint failure")
	}
	if err := s.Prompt(t.Context(), "/gone", sink); err == nil || sent.Load() != 2 {
		t.Fatal("unexpected command transport", err)
	}
}
