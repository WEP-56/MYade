package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Exercise the bundled SDK and the installed CLI against a loopback Messages API.
func TestClaudeLocalQuestions(t *testing.T) {
	if os.Getenv("MYADE_SMOKE_PROVIDER") != Claude {
		t.Skip("set MYADE_SMOKE_PROVIDER to claude-code")
	}
	var calls atomic.Int32
	var resumed atomic.Bool
	var handle atomic.Value
	var received atomic.Pointer[string]
	var toolID atomic.Pointer[string]
	var next atomic.Pointer[string]
	queue := func(tool string) {
		received.Store(nil)
		next.Store(&tool)
	}
	queue("AskUserQuestion")
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			http.NotFound(w, r)
			return
		}
		var body struct {
			Messages []struct{ Content json.RawMessage }
			Stream   bool
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		if !body.Stream || len(body.Messages) == 0 {
			http.NotFound(w, r)
			return
		}
		if b := string(raw(body.Messages)); strings.Contains(b, "next-after-restart") && strings.Contains(b, "resume") && strings.Contains(b, "done") {
			resumed.Store(true)
		}
		n := calls.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		event := func(kind string, data map[string]any) {
			data["type"] = kind
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, raw(data))
		}
		event("message_start", map[string]any{"message": map[string]any{"id": fmt.Sprintf("msg_%d", n), "model": "claude-sonnet-4-6", "role": "assistant", "type": "message", "content": []any{}, "usage": map[string]int{"input_tokens": 10, "output_tokens": 1}}})
		stop := "end_turn"
		if tool := next.Swap(nil); tool != nil {
			stop = "tool_use"
			id := fmt.Sprintf("toolu_test_%d", n)
			toolID.Store(&id)
			event("content_block_start", map[string]any{"index": 0, "content_block": map[string]any{"type": "tool_use", "id": id, "name": *tool, "input": map[string]any{}}})
			args := `{"questions":[{"header":"选择","question":"选哪个？","multiSelect":false,"options":[{"label":"选项甲","description":"第一个"},{"label":"选项乙","description":"第二个"}]},{"header":"颜色","question":"选哪些颜色？","multiSelect":true,"options":[{"label":"蓝色","description":"蓝"},{"label":"绿色","description":"绿"}]}]}`
			switch *tool {
			case "ExitPlanMode":
				args = `{"plan":"测试计划"}`
			case "Write":
				args = `{"file_path":"only-test.txt","content":"fixture"}`
			}
			event("content_block_delta", map[string]any{"index": 0, "delta": map[string]string{"type": "input_json_delta", "partial_json": args}})
		} else {
			for _, msg := range body.Messages {
				var blocks []struct {
					ToolUseID string `json:"tool_use_id"`
					Content   json.RawMessage
				}
				if json.Unmarshal(msg.Content, &blocks) != nil {
					continue
				}
				for _, b := range blocks {
					if id := toolID.Load(); id != nil && b.ToolUseID == *id {
						result := string(b.Content)
						received.Store(&result)
					}
				}
			}
			event("content_block_start", map[string]any{"index": 0, "content_block": map[string]string{"type": "text", "text": ""}})
			event("content_block_delta", map[string]any{"index": 0, "delta": map[string]string{"type": "text_delta", "text": "done"}})
		}
		event("content_block_stop", map[string]any{"index": 0})
		event("message_delta", map[string]any{"delta": map[string]any{"stop_reason": stop, "stop_sequence": nil}, "usage": map[string]int{"output_tokens": 5}})
		event("message_stop", map[string]any{})
	}))
	defer h.Close()
	dir := t.TempDir()
	exe, err := claudeCLI()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	cfg := Config{Executable: exe, Cwd: dir, env: map[string]string{"CLAUDE_CONFIG_DIR": dir, "ANTHROPIC_BASE_URL": h.URL, "ANTHROPIC_API_KEY": "local-fixture", "ANTHROPIC_AUTH_TOKEN": "local-fixture", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1", "CLAUDE_CODE_DISABLE_CLAUDE_MDS": "1"}}
	s, err := openClaude(ctx, cfg, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var text string
	cards := 0
	err = s.Prompt(ctx, "ask", func(e Event) {
		if e.NativeID != "" {
			handle.Store(e.NativeID)
		}
		text += e.Text
		if a := e.Approval; a != nil {
			cards++
			if !a.Question || len(a.Options) != 2 || a.Input == nil || a.MultiSelect != (cards == 2) {
				t.Error("invalid question")
				cancel()
				return
			}
			option := "0"
			if cards == 2 {
				option = "value:蓝色, 绿色"
			}
			if err := s.Respond(a.ID, option); err != nil {
				t.Error(err)
			}
		}
	})
	answers := received.Load()
	if err != nil || text != "done" || cards != 2 || answers == nil || !strings.Contains(*answers, "选项甲") || !strings.Contains(*answers, "蓝色, 绿色") || !strings.Contains(*answers, "选哪个？") || !strings.Contains(*answers, "选哪些颜色？") {
		t.Fatalf("cards %d, calls %d, missing answers or unexpected result %q: %v", cards, calls.Load(), text, err)
	}
	for _, test := range []struct {
		tool, option string
		mode         Permission
	}{
		{"Write", "decline", PermissionAsk},
		{"Write", "allow", PermissionAsk},
		{"ExitPlanMode", "decline", PermissionPlan},
		{"ExitPlanMode", "allow", PermissionPlan},
		{"AskUserQuestion", "cancel", PermissionAsk},
	} {
		queue(test.tool)
		handled := false
		err = s.PromptWithSettings(ctx, "check", Settings{Permission: test.mode}, func(e Event) {
			if a := e.Approval; a != nil {
				if test.tool == "ExitPlanMode" && a.Detail != "测试计划" {
					t.Error("plan preview missing")
				}
				handled = true
				if err := s.Respond(a.ID, test.option); err != nil {
					t.Error(err)
					cancel()
				}
			}
		})
		result := received.Load()
		if err != nil || !handled || result == nil {
			t.Fatalf("%s %s handled %t: %v", test.tool, test.option, handled, err)
		}
		if test.option != "allow" && !strings.Contains(*result, "Permission denied by MYade") {
			t.Errorf("%s denial not delivered", test.tool)
		}
		if test.tool == "ExitPlanMode" && test.option == "allow" && !strings.Contains(*result, "approved exiting plan mode") {
			t.Error("plan approval not delivered")
		}
		if test.tool == "Write" {
			content, err := os.ReadFile(filepath.Join(dir, "only-test.txt"))
			if test.option == "decline" && !os.IsNotExist(err) || test.option == "allow" && string(content) != "fixture" {
				t.Errorf("unexpected write result after %s: %v", test.option, err)
			}
		}
	}
	queue("AskUserQuestion")
	run, stop := context.WithCancel(ctx)
	defer stop()
	var pending string
	err = s.Prompt(run, "stop", func(e Event) {
		if a := e.Approval; a != nil {
			pending = a.ID
			stop()
		}
	})
	if err != context.Canceled || pending == "" || s.Respond(pending, "0") == nil || !s.Alive() {
		t.Fatalf("stop %v, pending %s, alive %t", err, pending, s.Alive())
	}
	text = ""
	var cursor string
	if err := s.Prompt(ctx, "resume", func(e Event) {
		text += e.Text
		if e.NativeTurnID != "" {
			cursor = e.NativeTurnID
		}
	}); err != nil || text != "done" {
		t.Fatalf("resume %q: %v", text, err)
	}
	cfg.NativeID = s.NativeID()
	if cursor == "" {
		t.Fatal("no cursor")
	}
	if rows, err := ReadClaudeHistory(ctx, cfg, cursor); err != nil || len(rows) != 1 {
		t.Fatalf("immediate cursor: %v %v", rows, err)
	}
	s.Close()
	if cfg.NativeID == "" || handle.Load() != cfg.NativeID {
		t.Fatal("Claude didn't provide an ID")
	}
	again, err := openClaude(ctx, cfg, false)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if err = again.Prompt(ctx, "next-after-restart", func(Event) {}); err != nil || !resumed.Load() || again.NativeID() != cfg.NativeID {
		t.Fatalf("Claude failed to resume with previous output: %v", err)
	}
	again.Close()
	cfg.Executable = "" // history doesn't start a CLI
	n := calls.Load()
	rows, err := ReadClaudeHistory(ctx, cfg, cursor)
	if err != nil || len(rows) != 2 || rows[0].ID != cursor || rows[1].UserText != "next-after-restart" || rows[1].AssistantText != "done" || rows[1].Status != "completed" || calls.Load() != n {
		t.Fatalf("external Claude history: %+v %v", rows, err)
	}
}
