package agent

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPiLocalFixture(t *testing.T) {
	if os.Getenv("MYADE_SMOKE_PROVIDER") != Pi {
		t.Skip("set MYADE_SMOKE_PROVIDER to pi")
	}
	var succeed, resumed atomic.Bool
	var handle atomic.Value
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "next-after-restart") && strings.Contains(string(body), "hello world") {
			resumed.Store(true)
		}
		if succeed.Load() {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, `data: {"id":"test","object":"chat.completion.chunk","model":"test","created":1,"choices":[{"index":0,"delta":{"role":"assistant","content":"hello"}}]}

data: {"id":"test","object":"chat.completion.chunk","model":"test","created":1,"choices":[{"index":0,"delta":{"content":" world"},"finish_reason":"stop"}],"usage":{"prompt_tokens":11,"completion_tokens":2,"total_tokens":13}}

data: [DONE]

`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(429)
		fmt.Fprint(w, `{"error":{"message":"HTTP 429 MYade test overload","type":"rate_limit_error","code":"rate_limit_exceeded"}}`)
	}))
	defer h.Close()
	dir := t.TempDir()
	exe, err := Resolve(Pi)
	if err != nil {
		t.Fatal(err)
	}
	save := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	save("models.json", fmt.Sprintf(`{"providers":{"local-test":{"api":"openai-completions","apiKey":"local-only","baseUrl":"%s/v1","models":[{"id":"test","name":"Fake","reasoning":true,"contextWindow":32000,"maxTokens":1024}]}}}`, h.URL))
	save("settings.json", `{"defaultProvider":"local-test","defaultModel":"test","retry":{"enabled":true,"maxRetries":1,"baseDelayMs":100}}`)
	if err := os.Mkdir(filepath.Join(dir, "extensions"), 0700); err != nil {
		t.Fatal(err)
	}
	save("extensions/test.js", `export default (pi)=>{
 pi.registerCommand("check-mcp",{handler:async(_,ctx)=>{
 if(pi.getMcpServers().some(x=>x.name==="myade_test"))ctx.ui.notify("registered")
 }})
 pi.registerCommand("wait-ui",{handler:async(_,ctx)=>{await ctx.ui.input("wait")}})
 pi.registerCommand("check-ui",{handler:async(_,ctx)=>{
 const c=await ctx.ui.confirm("ok","check")
 const s=await ctx.ui.select("s",["a","b"])
 const i=await ctx.ui.input("i","value")
 const e=await ctx.ui.editor("e","example")
 ctx.ui.notify([c,s,i,e].join("-"))
 }})
 }`)
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	s, err := startPi(ctx, Config{Executable: exe, Cwd: dir, env: map[string]string{"PI_CODING_AGENT_DIR": dir}, MCP: []MCPServer{{Name: "myade_test", Command: "node", Args: []string{"--version"}}}}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var success, retried bool
	sink := func(e Event) {
		if e.NativeID != "" {
			handle.Store(e.NativeID)
		}
		if a := e.Approval; a != nil {
			ans := map[string]string{"ok": "yes", "s": "1", "i": "value:cancel", "e": "value:done"}[a.Title]
			if err := s.Respond(a.ID, ans); err != nil {
				t.Error(err)
			}
		}
		if e.Notice == "true-b-cancel-done" {
			success = true
		}
		if strings.Contains(e.Status, "重试") {
			retried = true
		}
	}
	if err := s.PromptWithSettings(ctx, "/check-ui", Settings{Model: "local-test/test", Effort: "high"}, sink); err != nil || !success {
		t.Fatalf("dialog success %v err %v", success, err)
	}
	err = s.Prompt(ctx, "offline-test", sink)
	if err == nil || !strings.Contains(err.Error(), "429") || !retried {
		t.Fatalf("retried %v err %v", retried, err)
	}
	t.Log("Pi confirmed extension, select, input, editor, retry, final 429")
	for _, text := range []string{"try-cancel", "/wait-ui"} {
		run, stop := context.WithCancel(ctx)
		err = s.Prompt(run, text, func(e Event) {
			if strings.Contains(e.Status, "重试") || e.Approval != nil {
				stop()
			}
		})
		stop()
		if err != context.Canceled || !s.Alive() {
			t.Fatalf("failed cancellation %s %v alive %v", text, err, s.Alive())
		}
		registered := false
		err = s.Prompt(ctx, "/check-mcp", func(e Event) {
			if e.Notice == "registered" {
				registered = true
			}
		})
		if err != nil || !registered {
			t.Fatalf("MCP registered %v err %v", registered, err)
		}
		t.Logf("%s cancellation and MCP registration passed", text)
	}
	succeed.Store(true)
	var text string
	var usage Usage
	var cursor string
	err = s.Prompt(ctx, "success", func(e Event) {
		text += e.Text
		if e.NativeTurnID != "" {
			cursor = e.NativeTurnID
		}
		if e.Usage != nil {
			usage = *e.Usage
		}
	})
	if err != nil || text != "hello world" || usage.Total < 13 {
		t.Fatalf("success response %q usage %+v err %v", text, usage, err)
	}
	id := s.NativeID()
	cfg := Config{NativeID: id, Cwd: dir, env: map[string]string{"PI_CODING_AGENT_DIR": dir}}
	if cursor == "" {
		t.Fatal("missing cursor")
	}
	if rows, err := ReadPiHistory(ctx, cfg, cursor); err != nil || len(rows) != 1 {
		t.Fatalf("Pi immediate read %v %v", rows, err)
	}
	s.Close()
	if id == "" || handle.Load() != id {
		t.Fatal("Pi didn't provide an ID")
	}
	again, err := startPi(ctx, Config{Executable: exe, Cwd: dir, env: map[string]string{"PI_CODING_AGENT_DIR": dir}, NativeID: id}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if err = again.Prompt(ctx, "next-after-restart", func(Event) {}); err != nil || !resumed.Load() || again.NativeID() != id {
		t.Fatalf("Pi failed to resume with previous output: %v", err)
	}
	again.Close()
	rows, err := ReadPiHistory(ctx, cfg, cursor)
	if err != nil || len(rows) != 2 || rows[0].ID != cursor || rows[1].UserText != "next-after-restart" || rows[1].AssistantText != "hello world" || rows[1].Status != "completed" {
		t.Fatalf("external Pi history: %+v %v", rows, err)
	}
}
