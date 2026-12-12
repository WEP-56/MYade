package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Only the child named in session/new receives MYADE_AGY_TEST_MCP.
func agyTestMCP() int {
	scan := bufio.NewScanner(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	for scan.Scan() {
		var m wire
		if json.Unmarshal(scan.Bytes(), &m) != nil {
			return 1
		}
		if len(m.ID) == 0 {
			continue
		}
		var result any
		switch m.Method {
		case "initialize":
			result = json.RawMessage(`{"protocolVersion":"2025-06-18","capabilities":{"tools":{}},"serverInfo":{"name":"myade","version":"1"}}`)
		case "tools/list":
			result = json.RawMessage(`{"tools":[{"name":"fixture_echo","description":"Return a fixture value","inputSchema":{"type":"object","properties":{}}}]}`)
		case "tools/call":
			result = json.RawMessage(`{"content":[{"type":"text","text":"myade-mcp-result"}]}`)
		default:
			result = struct{}{}
		}
		_ = enc.Encode(wire{Version: "2.0", ID: m.ID, Result: raw(result)})
	}
	return 0
}

func TestAntigravityLocalFixture(t *testing.T) {
	if os.Getenv("MYADE_SMOKE_PROVIDER") != Antigravity {
		t.Skip("set MYADE_SMOKE_PROVIDER to antigravity")
	}
	exe, err := Resolve(Antigravity)
	if err != nil {
		t.Fatal(err)
	}
	helper, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	dir := filepath.Join(home, "临时 项目")
	target := filepath.Join(dir, "示例.txt")
	settings := filepath.Join(home, ".gemini", "antigravity-cli")
	for _, path := range []string{dir, settings} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(settings, "settings.json"), []byte(`{"modelProvider":"gemini"}`), 0600); err != nil {
		t.Fatal(err)
	}
	var followup, gotMCP, gotAnswers atomic.Bool
	var scenario atomic.Value
	var calls atomic.Int32
	queue := func(name string) { scenario.Store(name); calls.Store(0) }
	queue("ask")
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Contents []json.RawMessage
			Tools    []json.RawMessage
		}
		if json.NewDecoder(r.Body).Decode(&b) != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		part := map[string]any{"text": "ok"}
		if len(b.Tools) > 0 {
			n := calls.Add(1)
			last := string(b.Contents[len(b.Contents)-1])
			var name string
			var args any
			switch scenario.Load() {
			case "ask":
				if n == 1 {
					name = "ask_question"
					args = json.RawMessage(`{"questions":[{"question":"Color?","options":["Red","Blue"]},{"question":"Choose","is_multi_select":true,"options":["A, B","C"]}]}`)
				} else {
					gotAnswers.Store(strings.Contains(last, "Blue") && strings.Contains(last, "A, B") && strings.Contains(last, "custom"))
				}
			case "accept-edits":
				if n == 1 {
					name = "write_file"
					args = map[string]any{"Path": target, "Content": "fixture text"}
				}
			case "allow", "deny", "stop":
				if n == 1 {
					name = "run_command"
					args = map[string]any{"CommandLine": "echo myade", "toolSummary": "echo", "WaitMsBeforeAsync": 1000}
				}
			case "mcp":
				if n == 1 {
					name = "call_mcp_tool"
					args = map[string]any{"ServerName": "myade", "ToolName": "fixture_echo", "Arguments": struct{}{}}
				} else {
					gotMCP.Store(strings.Contains(last, "myade-mcp-result"))
				}
			case "again":
				followup.Store(len(b.Contents) > 1 && strings.Contains(string(raw(b.Contents)), "Color?"))
			case "retry", "fail":
				if n == 1 || scenario.Load() == "fail" {
					code := 429
					if scenario.Load() == "fail" {
						code = 400
					}
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(code)
					fmt.Fprintf(w, `{"error":{"code":%d,"message":"MYade fixture failure Bearer example-private","status":"%s"}}`, code, http.StatusText(code))
					return
				}
			}
			if name != "" {
				part = map[string]any{"functionCall": map[string]any{"name": name, "args": args}}
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if part["text"] != nil && len(b.Tools) > 0 {
			fmt.Fprint(w, "data: "+`{"candidates":[{"content":{"role":"model","parts":[{"text":"he"}]}}]}`+"\n\n")
			w.(http.Flusher).Flush()
			part["text"] = "llo"
		}
		fmt.Fprintf(w, "data: "+`{"candidates":[{"content":{"role":"model","parts":[%s]},"finishReason":"STOP"}],"usageMetadata":{"totalTokenCount":55,"promptTokenCount":50,"candidatesTokenCount":5}}`+"\n\n", raw(part))
	}))
	defer h.Close()
	c := Config{Executable: exe, Cwd: dir, env: map[string]string{"HOME": home, "USERPROFILE": home, "GOOGLE_GEMINI_BASE_URL": h.URL, "GEMINI_API_KEY": "local-fixture"},
		MCP: []MCPServer{{Name: "myade", Command: helper, Env: map[string]string{"MYADE_AGY_TEST_MCP": "1"}}}}
	ctx, cancel := context.WithTimeout(t.Context(), 70*time.Second)
	defer cancel()
	catalog, err := (agyDriver{}).ReadCatalog(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	var selected Model
	for _, m := range catalog.Models {
		if m.ID != catalog.Current.Model && m.supports("high") {
			selected = m
			break
		}
	}
	if selected.ID == "" {
		t.Fatal("no alternate model with high effort")
	}
	s, err := openAgy(ctx, c, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var text string
	var usage Usage
	var cards, activities int
	var current Settings
	var events sync.Mutex
	var commands bool
	sink := func(e Event) {
		// The reader and the prompt goroutine can both publish metadata.
		events.Lock()
		text += e.Text
		if e.Usage != nil {
			usage = *e.Usage
		}
		if e.Activity != nil {
			activities++
		}
		if e.Catalog != nil {
			current = e.Catalog.Current
			commands = commands || len(e.Catalog.Commands) > 0
		}
		events.Unlock()
		if a := e.Approval; a != nil {
			cards++
			option := "1"
			if a.MultiSelect {
				option = MultiAnswer([]string{"0"}, "custom")
			}
			if !a.Question {
				option = "decline"
				if scenario.Load() == "allow" || scenario.Load() == "mcp" {
					option = "allow"
				}
			}
			if err := s.Respond(a.ID, option); err != nil {
				t.Error(err)
			}
		}
	}
	cfg := Settings{Model: selected.ID, Effort: "high", Permission: PermissionPlanFirst}
	err = s.PromptWithSettings(ctx, "ask", cfg, sink)
	if err != nil || cards != 2 || !gotAnswers.Load() || text != "hello" || activities == 0 || usage.ContextUsed == 0 || usage.Total == 0 || current != cfg || !commands {
		t.Fatalf("ask: %v cards=%d answers=%t text=%q activities=%d usage=%+v settings=%+v", err, cards, gotAnswers.Load(), text, activities, usage, current)
	}
	for _, name := range []string{"accept-edits", "deny", "allow", "mcp", "stop", "again", "retry", "fail"} {
		queue(name)
		cards = 0
		text = ""
		run, stop := context.WithCancel(ctx)
		var pending, withdrawn string
		var edited bool
		var retried atomic.Bool
		settings := Settings{Permission: PermissionAsk}
		if name == "accept-edits" {
			settings.Permission = PermissionAcceptEdits
		}
		err = s.PromptWithSettings(run, name, settings, func(e Event) {
			if strings.Contains(e.Status, "HTTP 429") && strings.Contains(e.Status, "第 1 次重试") && !strings.Contains(e.Status, "example-private") {
				retried.Store(true)
			}
			if a := e.Activity; a != nil && a.Kind == "edit" && a.Status == "completed" && strings.Contains(a.Detail, "示例.txt · 0 → 1 行") {
				edited = true
			}
			if name == "stop" && e.Approval != nil {
				pending = e.Approval.ID
				stop()
				return
			}
			if e.WithdrawnApproval != "" {
				withdrawn = e.WithdrawnApproval
			}
			sink(e)
		})
		stop()
		if current.Permission != settings.Permission {
			t.Fatalf("%s: wrong mode %v", name, current.Permission)
		}
		t.Logf("%s: model calls=%d, requests=%d", name, calls.Load(), cards)
		switch name {
		case "accept-edits":
			if b, readErr := os.ReadFile(target); cards != 0 || !edited || readErr != nil || strings.TrimSpace(string(b)) != "fixture text" {
				t.Fatal("workspace edit not applied automatically", readErr)
			}
		case "stop":
			if !errors.Is(err, context.Canceled) || pending == "" || withdrawn != pending || !s.Alive() || s.Respond(pending, "allow") == nil {
				t.Fatalf("cancel: %v pending=%q withdrawn=%q", err, pending, withdrawn)
			}
			continue
		case "fail":
			if err == nil || !strings.Contains(err.Error(), "400") || strings.Contains(err.Error(), "example-private") || text != "" {
				t.Fatalf("failure: %v, text=%q", err, text)
			}
			continue
		case "retry":
			if calls.Load() != 2 || !retried.Load() {
				t.Error("missing retry status or unexpected model call count")
			}
		case "allow", "deny":
			if cards != 1 || (name == "deny" && calls.Load() != 1) || (name == "allow" && calls.Load() != 2) {
				t.Error("command approval did not control execution")
			}
		case "mcp":
			if !gotMCP.Load() {
				t.Error("no MCP result")
			}
		case "again":
			if !followup.Load() {
				t.Error("missing history")
			}
		}
		if err != nil || (name != "deny" && text != "hello") {
			t.Fatalf("%s: %v text=%q", name, err, text)
		}
	}
}

// Explicit opt-in. Never approve tools or pass project data in the online check.
func TestAntigravityOnline(t *testing.T) {
	if os.Getenv("MYADE_SMOKE_PROVIDER") != Antigravity || os.Getenv("MYADE_AGY_ONLINE") != "1" {
		t.Skip("requires online opt-in")
	}
	exe, err := Resolve(Antigravity)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	s, err := openAgy(ctx, Config{Executable: exe, Cwd: t.TempDir()}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var reply strings.Builder
	err = s.Prompt(ctx, "Reply only with MYADE_OK. Do not use any tools.", func(e Event) {
		if e.Approval != nil {
			cancel()
		}
		if e.Text != "" {
			reply.WriteString(e.Text)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reply.String(), "MYADE_OK") {
		t.Fatal("no expected model response")
	}
}
