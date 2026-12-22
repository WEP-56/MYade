package app

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/myademcp"
)

// Real desktop, host, child process, stdio MCP and loopback link. Only
// the two vendor executables are substituted, without any model traffic.
func TestMain(m *testing.M) {
	// Real CLIs may filter inherited environment variables; the authenticated
	// desktop MCP child must behave exactly like main.exe regardless of the
	// fixture-only vendor flag.
	if len(os.Args) > 1 && os.Args[1] == myademcp.Flag {
		if myademcp.Run() != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	if os.Getenv("MYADE_TEST_CONSULT_CLI") == "fixture" && len(os.Args) > 1 {
		switch os.Args[1] {
		case "--mode":
			os.Exit(consultPiFixture())
		case "app-server":
			os.Exit(consultCodexFixture())
		}
	}
	os.Exit(m.Run())
}

const consultQuestion = "Check [this literal](sample.md) without editing."

func consultPiFixture() int {
	var servers []agent.MCPServer
	if json.Unmarshal([]byte(os.Getenv("MYADE_MCP_SERVERS")), &servers) != nil || len(servers) != 1 || servers[0].Name != "myade" {
		return 2
	}
	s := servers[0]
	exe, _ := os.Executable()
	if s.Command != exe || !slices.Equal(s.Args, []string{myademcp.Flag}) {
		return 3
	}
	in := bufio.NewScanner(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	for in.Scan() {
		var msg struct{ ID, Type string }
		if json.Unmarshal(in.Bytes(), &msg) != nil {
			return 4
		}
		body := map[string]any{}
		if msg.Type == "prompt" {
			body["disposition"] = "started"
		}
		_ = out.Encode(map[string]any{"type": "response", "id": msg.ID, "success": true, "command": msg.Type, "data": body})
		if msg.Type != "prompt" {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		cmd := exec.CommandContext(ctx, exe, myademcp.Flag)
		cmd.Env = os.Environ()
		for k, v := range s.Env {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
		stdin, _ := cmd.StdinPipe()
		stdout, _ := cmd.StdoutPipe()
		if cmd.Start() != nil {
			cancel()
			return 5
		}
		enc, dec := json.NewEncoder(stdin), json.NewDecoder(stdout)
		_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{
			"_meta": map[string]any{"io.modelcontextprotocol/protocolVersion": "2026-07-28", "io.modelcontextprotocol/clientCapabilities": map[string]any{}},
			"name":  "ask_agent", "arguments": map[string]string{"agent": "codex", "task": consultQuestion},
		}})
		var reply struct {
			Result struct{ Content []struct{ Text string } }
		}
		err := dec.Decode(&reply)
		stdin.Close()
		_ = cmd.Wait()
		cancel()
		if err != nil || len(reply.Result.Content) != 1 {
			return 6
		}
		_ = out.Encode(map[string]any{"type": "message_update", "assistantMessageEvent": map[string]string{"type": "text_delta", "delta": reply.Result.Content[0].Text}})
		fmt.Println(`{"type":"agent_settled","aborted":false}`)
	}
	return 0
}

func consultCodexFixture() int {
	if os.Getenv("MYADE_MCP_SERVERS") != "" || os.Getenv("MYADE_SESSION_KEY") != "" || !slices.Contains(os.Args, "mcp_servers={}") {
		return 1
	}
	if err := os.WriteFile("worker-opened", nil, 0600); err != nil {
		return 2
	}
	in := bufio.NewScanner(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	for in.Scan() {
		var msg struct {
			ID     json.RawMessage
			Method string
			Params struct {
				Sandbox, ApprovalPolicy string
				Ephemeral               bool
				Environments            []any
				SandboxPolicy           struct {
					Type          string
					NetworkAccess *bool
				}
				Input []struct{ Text string }
			}
		}
		if json.Unmarshal(in.Bytes(), &msg) != nil {
			return 3
		}
		p := msg.Params
		result := `{}`
		switch msg.Method {
		case "initialize":
		case "initialized":
			continue
		case "thread/start":
			if !p.Ephemeral || p.Sandbox != "read-only" || p.ApprovalPolicy != "never" || p.Environments == nil || len(p.Environments) != 0 {
				return 4
			}
			result = `{"thread":{"id":"t","ephemeral":true},"sandbox":{"type":"readOnly","networkAccess":false},"approvalPolicy":"never"}`
		case "mcpServerStatus/list":
			result = `{"data":[]}`
		case "turn/start":
			if p.ApprovalPolicy != "never" || p.SandboxPolicy.Type != "readOnly" || p.SandboxPolicy.NetworkAccess == nil || *p.SandboxPolicy.NetworkAccess || len(p.Input) != 1 || p.Input[0].Text != consultQuestion || p.Environments == nil || len(p.Environments) != 0 {
				return 5
			}
			result = `{"turn":{"id":"run"}}`
		default:
			return 6
		}
		_ = out.Encode(map[string]any{"id": msg.ID, "result": json.RawMessage(result)})
		if msg.Method == "turn/start" {
			fmt.Println(`{"method":"item/agentMessage/delta","params":{"threadId":"t","turnId":"run","itemId":"a","delta":"consulted-once"}}`)
			fmt.Println(`{"method":"turn/completed","params":{"threadId":"t","turn":{"id":"run","status":"completed"}}}`)
		}
	}
	return 0
}

func TestConsultDesktop(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MYADE_TEST_CONSULT_CLI", "fixture")
	t.Setenv("MYADE_MCP_SERVERS", "")
	t.Setenv("MYADE_PI_PATH", exe)
	t.Setenv("MYADE_CODEX_PATH", exe)
	t.Setenv("CODEX_HOME", t.TempDir())
	t.Setenv("PI_CODING_AGENT_DIR", t.TempDir())
	for _, allow := range []bool{false, true} {
		t.Run(fmt.Sprint(allow), func(t *testing.T) {
			v := newLiveTestUI(t, t.TempDir())
			a := v.app
			v.host.Host.SetMYadeMCP(true)
			a.host = v.host.Host
			a.draftAgent.Set(agent.Pi)
			v.Frame()
			if err := v.Focus("会话内容"); err != nil {
				t.Fatal(err)
			}
			v.Type("与另一位 Agent 讨论")
			v.Key(0, ui.KeyEnter)
			v.Frame()
			wait := func(ok func() bool) {
				t.Helper()
				for deadline := time.Now().Add(8 * time.Second); !ok(); {
					if time.Now().After(deadline) || a.runningTurn() == nil {
						t.Fatalf("consultation did not progress: %v", v.Texts())
					}
					time.Sleep(5 * time.Millisecond)
					v.Frame()
				}
			}
			wait(func() bool { return v.HasExactText("允许本次协作") })
			if !v.HasText(consultQuestion) {
				t.Fatal("task markup hid approval details")
			}
			v.capture(t, "myade-mcp-approval")
			path := filepath.Join(v.root, "worker-opened")
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("worker ran before approval")
			}
			label, want := "拒绝协作", "用户拒绝了本次协作"
			if allow {
				label, want = "允许本次协作", "consulted-once"
			}
			v.click(t, label)
			wait(func() bool { return a.runningTurn() == nil })
			if !strings.Contains(strings.Join(v.Texts(), " "), want) || len(a.convs) != 1 || len(a.convs[0].Messages) != 1 || a.convs[0].Messages[0].Turn.State != data.TurnDone {
				t.Fatal(v.Texts())
			}
			if _, err := os.Stat(path); (err == nil) != allow {
				t.Fatal("unexpected worker startup or CWD")
			}
		})
	}
}
