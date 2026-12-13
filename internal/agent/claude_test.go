package agent

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Stand in for the CLI, leaving the bundled SDK and MYade bridge in the test.
func claudeFixture() int {
	cwd, _ := os.Getwd()
	if !strings.Contains(cwd, "空间") {
		return 2
	}
	mcp := strings.Contains(strings.Join(os.Args, " "), "example-readonly")
	in := bufio.NewScanner(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	var turn int
	var mode, model, effort string
	result := func() {
		fmt.Println(`{"type":"result","subtype":"success","is_error":false,"result":"hello","session_id":"fixture"}`)
	}
	for in.Scan() {
		var msg struct {
			Type    string
			ID      string `json:"request_id"`
			Request struct {
				Subtype, Mode, Model string
				Settings             struct{ EffortLevel string }
			}
			Response struct{ Response struct{ Behavior string } }
			Message  struct{ Content string }
		}
		if json.Unmarshal(in.Bytes(), &msg) != nil {
			return 3
		}
		switch msg.Type {
		case "control_request":
			var data any = map[string]any{}
			switch msg.Request.Subtype {
			case "initialize":
				mcp = mcp || strings.Contains(in.Text(), "example-readonly")
				data = map[string]any{"mcp_servers_applied": mcp, "commands": []any{map[string]string{"name": "review", "argumentHint": "file", "description": "Review"}}, "models": []any{map[string]any{"value": "fixture-model", "displayName": "Fixture", "supportedEffortLevels": []string{"high"}}}}
			case "set_permission_mode":
				mode = msg.Request.Mode
				data = map[string]any{"mode": mode}
			case "set_model":
				model = msg.Request.Model
			case "apply_flag_settings":
				effort = msg.Request.Settings.EffortLevel
			case "interrupt":
				if turn != 2 {
					return 4
				}
				result()
			}
			_ = out.Encode(map[string]any{"type": "control_response", "response": map[string]any{"subtype": "success", "request_id": msg.ID, "response": data}})
		case "user":
			turn++
			if msg.Message.Content == "plan-fixture" {
				if mode != "plan" || model != "fixture-model" || effort != "high" {
					return 8
				}
				result()
				continue
			}
			if msg.Message.Content == "consult-fixture" {
				if mcp || os.Getenv("MYADE_MCP_SERVERS") != "" {
					return 20
				}
				for _, flag := range []string{"--tools=", "--setting-sources=", "--max-turns=1", "--strict-mcp-config", "--no-session-persistence"} {
					if !slices.Contains(os.Args, flag) {
						return 21
					}
				}
			} else if mode != "default" || !mcp || (model != "" && model != "default") || effort != "" {
				return 5
			}
			if msg.Message.Content == "media-fixture" {
				fmt.Println(`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Read","id":"tool1","input":{}}]},"parent_tool_use_id":null}`)
				// Do not echo a user image, failed result, replay, child agent,
				// URL source or second copy of the same successful result.
				image := `{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + providerTestPNG + `"}}`
				fmt.Println(`{"type":"user","message":{"role":"user","content":[` + image + `,{"type":"tool_result","tool_use_id":"failed","is_error":true,"content":[` + image + `]}]},"parent_tool_use_id":null}`)
				fmt.Println(`{"type":"user","isReplay":true,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"old","content":[` + image + `]}]},"parent_tool_use_id":null}`)
				fmt.Println(`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"child","content":[` + image + `]}]},"parent_tool_use_id":"subagent"}`)
				for range 2 {
					fmt.Println(`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tool1","content":[{"type":"text","text":"thumbnail"},{"type":"image","source":{"type":"url","url":"https://example.invalid/p.png"}},` + image + `]}]},"parent_tool_use_id":null}`)
				}
				result()
				continue
			}
			if msg.Message.Content == "cancel-me" {
				continue
			}
			if msg.Message.Content == "quota-fixture" {
				fmt.Println(`{"type":"system","subtype":"api_retry","attempt":1,"max_retries":2,"error":"rate_limit","error_status":429,"retry_delay_ms":1500}`)
				fmt.Println(`{"type":"assistant","error":"rate_limit","message":{"role":"assistant","content":[{"type":"text","text":"quota exceeded · Bearer example-private"}]},"parent_tool_use_id":null}`)
				fmt.Println(`{"type":"result","subtype":"success","is_error":true,"api_error_status":429,"result":"quota exceeded","session_id":"fixture"}`)
				continue
			}
			fmt.Println(`{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hello"}},"parent_tool_use_id":null}`)
			fmt.Println(`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"hello"},{"type":"tool_use","name":"Read","id":"r1","input":{}}]},"parent_tool_use_id":null}`)
			fmt.Println(`{"type":"control_request","request_id":"permission-1","request":{"subtype":"can_use_tool","tool_name":"Read","input":{"file_path":"fixture"},"tool_use_id":"r1"}}`)
		case "control_response":
			if msg.Response.Response.Behavior != "deny" {
				return 6
			}
			result()
		}
	}
	return 0
}

func TestConsultClaudeSDK(t *testing.T) {
	if _, err := claudeNode(); err != nil {
		t.Skip(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MYADE_TEST_PROVIDER", Claude)
	t.Setenv("MYADE_CLAUDE_CLI_PATH", exe)
	t.Setenv("MYADE_MCP_SERVERS", "must not reach worker")
	dir := filepath.Join(t.TempDir(), "咨询 空间")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	s, err := OpenConsultant(t.Context(), Claude, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var output string
	if err := s.Prompt(t.Context(), "consult-fixture", func(e Event) {
		if e.Approval != nil {
			t.Error("consultant passed an approval up to the host")
		}
		output += e.Text
	}); err != nil || output != "hello" {
		t.Fatalf("reply %q err %v", output, err)
	}
}
