package app

import (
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

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
)

// Real CLI, host and desktop composer. Hold the first model call open until
// the provider accepts a steer. Only a subsequent request can earn a receipt.
func TestDesktopSteerLocal(t *testing.T) {
	target := os.Getenv("MYADE_STEER_TEST")
	if target == "" {
		t.Skip("set MYADE_STEER_TEST to all or a provider ID")
	}
	if _, ok := agent.Lookup(target); target != "all" && !ok {
		t.Fatalf("unknown provider %q", target)
	}
	for _, p := range agent.Providers() {
		if target == "all" || target == p.ID {
			t.Run(p.ID, func(t *testing.T) { testDesktopSteer(t, p.ID) })
		}
	}
}

func testDesktopSteer(t *testing.T, id string) {
	const first, extra, seen, stop = "MYade-first-412", "MYade-change-839", "MYade-received-527", "MYade-stop-848"
	var calls atomic.Int32
	var got, stopping atomic.Bool
	release := make(chan struct{})
	shutdown := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Input, Messages, Contents, Tools []json.RawMessage
			Stream                           bool
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			http.NotFound(w, r)
			return
		}
		messages := req.Messages
		switch id {
		case agent.Codex:
			messages = req.Input
		case agent.Antigravity:
			messages = req.Contents
		}
		b, _ := json.Marshal(messages)
		content := string(b)
		// OpenCode also asks the same model to name the session.
		// Its independent title generation must never release the test gate.
		if id == agent.OpenCode && len(req.Tools) == 0 {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: [DONE]\n\n")
			return
		}
		if !strings.Contains(content, first) && !strings.Contains(content, stop) && !strings.Contains(content, extra) || (id == agent.Antigravity && len(req.Tools) == 0) || (id == agent.Claude && !req.Stream) {
			http.NotFound(w, r)
			return
		}
		n := calls.Add(1)
		answer := "initial"
		if strings.Contains(content, stop) {
			stopping.Store(true)
			select {
			case <-shutdown:
			case <-r.Context().Done():
			}
			return
		}
		if n == 1 {
			select {
			case <-release:
			case <-shutdown:
				return
			case <-r.Context().Done():
				return
			}
		} else if strings.Contains(content, extra) {
			got.Store(true)
			answer = seen
		}
		w.Header().Set("Content-Type", "text/event-stream")
		switch id {
		case agent.Codex:
			fmt.Fprintf(w, "event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"resp-%d\"}}\n\n", n)
			fmt.Fprintf(w, `event: response.output_item.done
data: {"type":"response.output_item.done","item":{"type":"message","id":"msg-%d","role":"assistant","content":[{"type":"output_text","text":"%s"}]}}

event: response.completed
data: {"type":"response.completed","response":{"id":"resp-%d","usage":{"input_tokens":10,"output_tokens":1,"total_tokens":11}}}

`, n, answer, n)
		case agent.Antigravity:
			fmt.Fprintf(w, `data: {"candidates":[{"content":{"role":"model","parts":[{"text":"%s"}]},"finishReason":"STOP"}],"usageMetadata":{"totalTokenCount":30,"promptTokenCount":25,"candidatesTokenCount":5}}

`, answer)
		case agent.Claude:
			fmt.Fprintf(w, `event: message_start
data: {"type":"message_start","message":{"id":"msg_%d","model":"claude-sonnet-4-6","role":"assistant","type":"message","content":[],"usage":{"input_tokens":10,"output_tokens":1}}}

event: content_block_start
data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"%s"}}

event: content_block_stop
data: {"type":"content_block_stop","index":0}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":5}}

event: message_stop
data: {"type":"message_stop"}

`, n, answer)
		default:
			fmt.Fprintf(w, `data: {"id":"test-%d","object":"chat.completion.chunk","model":"test","created":1,"choices":[{"index":0,"delta":{"role":"assistant","content":"%s"}}]}

data: {"id":"test-%d","object":"chat.completion.chunk","model":"test","created":1,"choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":11,"completion_tokens":2,"total_tokens":13}}

data: [DONE]

`, n, answer, n)
		}
	}))
	defer server.Close()
	defer close(shutdown)
	dir := t.TempDir()
	save := func(name, contents string) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	exe, err := agent.Resolve(id)
	if err != nil {
		t.Fatal(err)
	}
	provider, _ := agent.Lookup(id)
	if provider.PathEnv != "" {
		t.Setenv(provider.PathEnv, exe)
	}
	t.Setenv("MYADE_MCP_SERVERS", "")
	switch id {
	case agent.Codex:
		t.Setenv("CODEX_HOME", dir)
		save("config.toml", fmt.Sprintf(`model = "gpt-6.3-astra"
model_provider = "mock_provider"
[model_providers.mock_provider]
name = "Local"
base_url = "%s/v1"
wire_api = "responses"
request_max_retries = 0
stream_max_retries = 0
`, server.URL))
	case agent.Claude:
		for k, v := range map[string]string{"CLAUDE_CONFIG_DIR": dir, "ANTHROPIC_BASE_URL": server.URL, "ANTHROPIC_API_KEY": "local-fixture", "ANTHROPIC_AUTH_TOKEN": "local-fixture", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1", "CLAUDE_CODE_DISABLE_CLAUDE_MDS": "1"} {
			t.Setenv(k, v)
		}
	case agent.Pi:
		t.Setenv("PI_CODING_AGENT_DIR", dir)
		save("models.json", fmt.Sprintf(`{"providers":{"local-test":{"api":"openai-completions","apiKey":"local-only","baseUrl":"%s/v1","models":[{"id":"test","name":"Fake","reasoning":true,"contextWindow":32000,"maxTokens":1024}]}}}`, server.URL))
		save("settings.json", `{"defaultProvider":"local-test","defaultModel":"test"}`)
	case agent.OpenCode:
		for _, k := range []string{"XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
			t.Setenv(k, dir)
		}
		t.Setenv("OPENCODE_CONFIG_CONTENT", fmt.Sprintf(`{"model":"local-test/test","enabled_providers":["local-test"],"provider":{"local-test":{"npm":"@ai-sdk/openai-compatible","name":"Local","options":{"baseURL":"%s/v1","apiKey":"local-only"},"models":{"test":{"name":"Local","limit":{"context":128000,"output":8192}}}}}}`, server.URL))
	case agent.Antigravity:
		for k, v := range map[string]string{"HOME": dir, "USERPROFILE": dir, "GOOGLE_GEMINI_BASE_URL": server.URL, "GEMINI_API_KEY": "local-fixture"} {
			t.Setenv(k, v)
		}
		save(".gemini/antigravity-cli/settings.json", `{"modelProvider":"gemini"}`)
	default:
		t.Fatal("missing local fixture")
	}
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	a.host = v.host.Host
	a.draftAgent.Set(id)
	if id == agent.OpenCode {
		a.draftModel.Set("local-test/test")
	}
	v.Frame()
	wait := func(what string, ok func() bool) {
		t.Helper()
		tick := time.NewTicker(12 * time.Millisecond)
		defer tick.Stop()
		for deadline := time.Now().Add(23 * time.Second); !ok(); {
			if time.Now().After(deadline) || a.runningTurn() == nil {
				t.Fatalf("%s: calls=%d got=%t UI=%q", what, calls.Load(), got.Load(), v.Texts())
			}
			<-tick.C
			v.Frame()
		}
	}
	send := func(text string) {
		t.Helper()
		if err := v.Focus("会话内容"); err != nil {
			t.Fatal(err)
		}
		v.Type(text)
		v.Key(0, ui.KeyEnter)
		v.Frame()
	}
	confirmed := func() bool {
		t := a.runningTurn()
		if t == nil {
			return false
		}
		for _, e := range t.Entries {
			if e.Kind == data.EntrySteer && e.Request == data.RequestAnswered {
				return true
			}
		}
		return false
	}
	send(first)
	wait("first model request", func() bool { return calls.Load() > 0 && a.runningTurn() != nil && a.runningTurn().SteerReady })
	send(extra)
	v.click(t, "立即插话")
	wait("steer confirmation", confirmed)
	v.visible(t, extra, true)
	v.visible(t, "你调整了本轮方向", false)
	v.checkDisabled(t, false, "停止本轮")
	close(release)
	wait("turn completion", func() bool { return a.runningTurn() == nil })
	c := a.activeConversation()
	if !got.Load() || len(c.Messages) != 1 || c.Messages[0].Turn.State != data.TurnDone || !v.HasText(seen) {
		t.Fatalf("steer delivery calls=%d got=%t UI=%q", calls.Load(), got.Load(), v.Texts())
	}
	v.capture(t, "steer-"+id)
	t.Log("received mid-run instruction and rendered reply in original turn")
	send(stop)
	wait("second turn", func() bool { return stopping.Load() && a.runningTurn() != nil && a.runningTurn().SteerReady })
	v.checkDisabled(t, false, "停止本轮")
	v.Type("MYade-before-stop")
	v.Frame()
	v.visible(t, "停止本轮", false)
	v.checkDisabled(t, false, "加入待发")
	v.click(t, "加入待发")
	v.click(t, "立即插话")
	wait("second steer", confirmed)
	v.visible(t, "立即插话", false)
	v.click(t, "停止本轮")
	wait("stop", func() bool { return a.runningTurn() == nil })
	if len(c.Messages) != 2 || c.Messages[1].Turn.State != data.TurnStopped {
		t.Fatalf("stop failed: %q", v.Texts())
	}
	t.Log("stopped after a second steer")
}
