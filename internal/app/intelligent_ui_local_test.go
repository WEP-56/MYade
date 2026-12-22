package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"myade/internal/myademcp"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"myade/internal/agent"
	"myade/internal/agenthost"
)

// Runs the actual installed clients in isolated config directories against
// loopback model responses. No API keys or genuine model tokens are used.
func TestIntelligentUILocalCLI(t *testing.T) {
	target := os.Getenv("MYADE_UI_TEST_PROVIDER")
	if target == "" {
		t.Skip("set MYADE_UI_TEST_PROVIDER to provider ID or all")
	}
	for _, p := range agent.Providers() {
		if target == "all" || target == p.ID {
			t.Run(p.ID, func(t *testing.T) { testIntelligentUILocalCLI(t, p.ID) })
		}
	}
}
func findUIName(v any) string {
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			if s := findUIName(item); s != "" {
				return s
			}
		}
	case map[string]any:
		if name, ok := x["name"].(string); ok && strings.HasSuffix(name, "render_ui") {
			return name
		}
		for _, item := range x {
			if s := findUIName(item); s != "" {
				return s
			}
		}
	}
	return ""
}
func fixtureNamespace(v any) string {
	switch x := v.(type) {
	case []any:
		for _, i := range x {
			if name := fixtureNamespace(i); name != "" {
				return name
			}
		}
	case map[string]any:
		if x["type"] == "namespace" && findUIName(x["tools"]) != "" {
			name, _ := x["name"].(string)
			return name
		}
		for _, i := range x {
			if name := fixtureNamespace(i); name != "" {
				return name
			}
		}
	}
	return ""
}
func fixtureToolNames(v any) []string {
	out := []string{}
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case []any:
			for _, i := range x {
				walk(i)
			}
		case map[string]any:
			if name, ok := x["name"].(string); ok {
				out = append(out, name)
			}
			for k, i := range x {
				if k != "properties" && k != "parameters" && k != "input_schema" {
					walk(i)
				}
			}
		}
	}
	walk(v)
	if len(out) > 40 {
		out = out[:40]
	}
	return out
}

type fixtureUIDesign struct{}

func (fixtureUIDesign) DesignBinding(string) string { return "fixture-canvas" }
func (fixtureUIDesign) DesignTools(string) []myademcp.DesignTool {
	return []myademcp.DesignTool{{Name: "vetd_status", Description: "Inspect the selected test design canvas", InputSchema: json.RawMessage([]byte("{\"type\":\"object\",\"properties\":{}}"))}}
}
func (fixtureUIDesign) CallDesignTool(context.Context, string, string, json.RawMessage) (json.RawMessage, error) {
	return nil, fmt.Errorf("fixture does not call design tools")
}

func testIntelligentUILocalCLI(t *testing.T, id string) {
	const prompt = "MYADE_NATIVE_UI_TEST"
	const spec = `{"spec":{"title":"CLI rendered dashboard","root":{"type":"metric","label":"Pass","text":"42"}}}`
	var didCall, receipt, advertised, instructions, allBuiltIns atomic.Bool
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
		if err != nil {
			http.Error(w, "bad", 400)
			return
		}
		var b map[string]any
		if json.Unmarshal(raw, &b) != nil {
			http.Error(w, "bad", 400)
			return
		}
		name := findUIName(b["tools"])
		contents := string(raw)
		if name != "" {
			advertised.Store(true)
			names := fixtureToolNames(b["tools"])
			has := func(suffix string) bool {
				for _, name := range names {
					if strings.HasSuffix(name, suffix) {
						return true
					}
				}
				return false
			}
			allBuiltIns.Store(has("ask_agent") && has("vetd_status") && has("get_ui_catalog"))
			if strings.Contains(contents, "MYade can show native interactive answers") {
				instructions.Store(true)
			}
		}
		// Independent title requests and discovery do not count as model turns.
		if !strings.Contains(contents, prompt) {
			// Like the existing steer fixture, reject unrelated probes rather
			// than fabricate an invalid model completion.
			if id != agent.OpenCode {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: [DONE]\n\n")
			return
		}
		n := requests.Add(1)
		first := name != "" && didCall.CompareAndSwap(false, true)
		if name == "" {
			t.Logf("UI tool missing in %s: tool names %v", id, fixtureToolNames(b["tools"]))
		}
		if !first && strings.Contains(contents, "accepted") && strings.Contains(contents, "revision 1") {
			receipt.Store(true)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		quote := func(v string) string { b, _ := json.Marshal(v); return string(b) }
		if first {
			t.Logf("model-visible tool: %s (server instructions included: %t)", name, instructions.Load())
			switch id {
			case agent.Codex:
				fmt.Fprintf(w, "event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"resp-%d\"}}\n\n", n)
				itemMap := map[string]any{"type": "function_call", "id": "fc_1", "call_id": "call_ui_1", "name": name, "arguments": spec, "status": "completed"}
				if ns := fixtureNamespace(b["tools"]); ns != "" {
					itemMap["namespace"] = ns
				}
				itemBytes, _ := json.Marshal(itemMap)
				item := string(itemBytes)
				fmt.Fprintf(w, "event: response.output_item.done\ndata: {\"type\":\"response.output_item.done\",\"item\":%s}\n\n", item)
				fmt.Fprintf(w, "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp-%d\",\"usage\":{\"input_tokens\":10,\"output_tokens\":1,\"total_tokens\":11}}}\n\n", n)
			case agent.Claude:
				fmt.Fprint(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\",\"model\":\"claude-sonnet-4-6\",\"role\":\"assistant\",\"type\":\"message\",\"content\":[],\"usage\":{\"input_tokens\":10,\"output_tokens\":1}}}\n\n")
				fmt.Fprintf(w, "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"tool_use\",\"id\":\"toolu_ui_1\",\"name\":%s,\"input\":{}}}\n\n", quote(name))
				fmt.Fprintf(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":%s}}\n\n", quote(spec))
				fmt.Fprint(w, "event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\nevent: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"tool_use\"},\"usage\":{\"output_tokens\":5}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
			case agent.Antigravity:
				fmt.Fprintf(w, "data: {\"candidates\":[{\"content\":{\"role\":\"model\",\"parts\":[{\"functionCall\":{\"name\":%s,\"args\":%s}}]},\"finishReason\":\"STOP\"}],\"usageMetadata\":{\"totalTokenCount\":30,\"promptTokenCount\":25,\"candidatesTokenCount\":5}}\n\n", quote(name), strings.Replace(spec, "{", "{\"toolSummary\":\"Render test dashboard\",", 1))
			default:
				fmt.Fprintf(w, "data: {\"id\":\"test-1\",\"object\":\"chat.completion.chunk\",\"model\":\"test\",\"created\":1,\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"tool_calls\":[{\"index\":0,\"id\":\"call_ui_1\",\"type\":\"function\",\"function\":{\"name\":%s,\"arguments\":%s}}]}}]}\n\n", quote(name), quote(spec))
				fmt.Fprint(w, "data: {\"id\":\"test-1\",\"object\":\"chat.completion.chunk\",\"model\":\"test\",\"created\":1,\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"tool_calls\"}],\"usage\":{\"prompt_tokens\":11,\"completion_tokens\":2,\"total_tokens\":13}}\n\ndata: [DONE]\n\n")
			}
			return
		}
		switch id {
		case agent.Codex:
			fmt.Fprintf(w, "event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"resp-%d\"}}\n\nevent: response.output_item.done\ndata: {\"type\":\"response.output_item.done\",\"item\":{\"type\":\"message\",\"id\":\"msg-%d\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":\"done\"}]}}\n\nevent: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp-%d\",\"usage\":{\"input_tokens\":10,\"output_tokens\":1,\"total_tokens\":11}}}\n\n", n, n, n)
		case agent.Claude:
			fmt.Fprint(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_2\",\"model\":\"claude-sonnet-4-6\",\"role\":\"assistant\",\"type\":\"message\",\"content\":[],\"usage\":{\"input_tokens\":10,\"output_tokens\":1}}}\n\nevent: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\nevent: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"done\"}}\n\nevent: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\nevent: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":5}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
		case agent.Antigravity:
			fmt.Fprint(w, "data: {\"candidates\":[{\"content\":{\"role\":\"model\",\"parts\":[{\"text\":\"done\"}]},\"finishReason\":\"STOP\"}],\"usageMetadata\":{\"totalTokenCount\":30,\"promptTokenCount\":25,\"candidatesTokenCount\":5}}\n\n")
		default:
			fmt.Fprint(w, "data: {\"id\":\"test-2\",\"object\":\"chat.completion.chunk\",\"model\":\"test\",\"created\":1,\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"done\"}}]}\n\ndata: {\"id\":\"test-2\",\"object\":\"chat.completion.chunk\",\"model\":\"test\",\"created\":1,\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":11,\"completion_tokens\":2,\"total_tokens\":13}}\n\ndata: [DONE]\n\n")
		}
	}))
	defer server.Close()
	dir := t.TempDir()
	save := func(name, contents string) {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(contents), 0600); err != nil {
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
	t.Setenv("MYADE_TEST_CONSULT_CLI", "fixture")
	switch id {
	case agent.Codex:
		t.Setenv("CODEX_HOME", dir)
		save("config.toml", fmt.Sprintf("model = \"gpt-5.5\"\nmodel_provider = \"mock_provider\"\n[model_providers.mock_provider]\nname = \"Local\"\nbase_url = \"%s/v1\"\nwire_api = \"responses\"\nrequest_max_retries = 0\nstream_max_retries = 0\n", server.URL))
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
	}
	h := agenthost.NewHost()
	defer h.Close()
	h.SetIntelligentUI(true)
	h.SetMYadeMCP(true)
	h.SetDesignMCP(fixtureUIDesign{})
	done := make(chan error, 1)
	var received atomic.Bool
	sink := func(e agent.Event) {
		if e.IntelligentUI != nil && e.IntelligentUI.Spec.Title == "CLI rendered dashboard" {
			received.Store(true)
		}
		if e.Approval != nil {
			// This test's only model-issued tool is render_ui. Never approve a
			// command or an unrelated permission request.
			a := e.Approval
			desc := a.Title + " " + a.Detail
			if strings.Contains(desc, "render_ui") {
				for _, o := range a.Options {
					if o.Allow || o.ID == "allow" {
						go func() { _ = h.Respond("ui-test", a.ID, o.ID) }()
						break
					}
				}
			}
		}
		if e.Notice != "" {
			t.Log("notice:", e.Notice)
		}
	}
	settings := agent.Settings{}
	if id == agent.OpenCode {
		settings.Model = "local-test/test"
	}
	if err := h.StartWithSettings("ui-test", id, dir, prompt, settings, sink, func(err error) { done <- err }); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("turn error=%v advertised=%v calls=%d received=%v", err, advertised.Load(), requests.Load(), received.Load())
		}
	case <-time.After(35 * time.Second):
		h.Cancel("ui-test")
		t.Fatalf("timeout advertised=%v calls=%d received=%v", advertised.Load(), requests.Load(), received.Load())
	}
	if !advertised.Load() || !received.Load() || !receipt.Load() || !allBuiltIns.Load() {
		t.Fatalf("advertised=%v received=%v shortReceipt=%v allBuiltIns=%v calls=%d", advertised.Load(), received.Load(), receipt.Load(), allBuiltIns.Load(), requests.Load())
	}
	t.Logf("actual CLI advertised UI, design and consultation tools; render_ui returned a short receipt in %d model requests", requests.Load())
}
