package agent

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestOpenCodeLocalFixture(t *testing.T) {
	if os.Getenv("MYADE_SMOKE_PROVIDER") != OpenCode {
		t.Skip("set MYADE_SMOKE_PROVIDER to opencode")
	}
	var status atomic.Int32
	var resumed atomic.Bool
	var handle atomic.Value
	var anchor string
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "next-after-restart") && strings.Contains(string(body), "hello world") {
			resumed.Store(true)
		}
		if code := status.Load(); code != 0 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(int(code))
			fmt.Fprintf(w, `{"error":{"message":"MYade test %d","type":"invalid_request_error"}}`, code)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"id":"test","object":"chat.completion.chunk","model":"local-model","created":1,"choices":[{"index":0,"delta":{"role":"assistant","content":"hello"}}]}

data: {"id":"test","object":"chat.completion.chunk","model":"local-model","created":1,"choices":[{"index":0,"delta":{"content":" world"},"finish_reason":"stop"}],"usage":{"prompt_tokens":11,"completion_tokens":2,"total_tokens":13}}

data: [DONE]

`)
	}))
	defer h.Close()
	dir := t.TempDir()
	exe, err := Resolve(OpenCode)
	if err != nil {
		t.Fatal(err)
	}
	config := fmt.Sprintf(`{"model":"local-test/local-model","enabled_providers":["local-test"],"provider":{"local-test":{"npm":"@ai-sdk/openai-compatible","name":"Local","options":{"baseURL":"%s/v1","apiKey":"local-only"},"models":{"local-model":{"name":"Local","limit":{"context":128000,"output":8192}}}}}}`, h.URL)
	ctx, done := context.WithTimeout(t.Context(), 30*time.Second)
	defer done()
	params := Config{Executable: exe, Cwd: dir, env: map[string]string{"OPENCODE_CONFIG_CONTENT": config, "XDG_DATA_HOME": dir, "XDG_CONFIG_HOME": dir, "XDG_STATE_HOME": dir, "XDG_CACHE_HOME": dir, "HOME": dir, "OPENCODE_DISABLE_MODELS_FETCH": "1", "OPENCODE_DISABLE_AUTOUPDATE": "1"}}
	session, err := (openCodeDriver{}).Open(ctx, params)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	s := session.(*ocSession)
	cfg := Settings{Model: "local-test/local-model"}
	var text string
	sink := func(e Event) {
		if e.NativeID != "" {
			handle.Store(e.NativeID)
		}
		if anchor == "" && e.NativeTurnID != "" {
			anchor = e.NativeTurnID
		}
		text += e.Text
	}
	if err := s.PromptWithSettings(ctx, "test", cfg, sink); err != nil || text != "hello world" {
		t.Fatalf("stream %q: %v", text, err)
	}
	status.Store(400)
	err = s.PromptWithSettings(ctx, "fail", cfg, sink)
	if err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("missing failure %v", err)
	}
	status.Store(429)
	run, cancel := context.WithCancel(ctx)
	defer cancel()
	retried := false
	err = s.PromptWithSettings(run, "retry", cfg, func(e Event) {
		if strings.Contains(e.Status, "重试") && strings.Contains(e.Status, "429") {
			retried = true
			cancel()
		}
	})
	if !retried || err != context.Canceled || !s.Alive() {
		t.Fatalf("retry=%v cancel=%v alive=%v", retried, err, s.Alive())
	}
	status.Store(0)
	text = ""
	cfg.Permission = PermissionPlan
	if err := s.PromptWithSettings(ctx, "again", cfg, sink); err != nil || text != "hello world" {
		t.Fatalf("resume %q: %v", text, err)
	}
	params.NativeID = s.NativeID()
	s.Close()
	if params.NativeID == "" || handle.Load() != params.NativeID {
		t.Fatal("OpenCode didn't provide an ID")
	}
	again, err := (openCodeDriver{}).Open(ctx, params)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if err = again.(*ocSession).PromptWithSettings(ctx, "next-after-restart", cfg, func(Event) {}); err != nil || !resumed.Load() || again.(*ocSession).NativeID() != params.NativeID {
		t.Fatalf("OpenCode failed to resume with previous output: %v", err)
	}
	again.Close()
	if anchor == "" {
		t.Fatal("OpenCode omitted the durable prompt receipt")
	}
	rows, err := ReadOpenCodeHistory(ctx, params, anchor)
	if err != nil || len(rows) != 5 || rows[0].ID != anchor || rows[1].Status != "failed" || rows[2].Status != "interrupted" || rows[3].UserText != "again" || rows[4].UserText != "next-after-restart" || rows[4].AssistantText != "hello world" || rows[4].Status != "completed" {
		t.Fatalf("OpenCode history: %v, rows=%+v", err, rows)
	}
}
