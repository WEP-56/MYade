package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("MYADE_TEST_VERSION") == "yes" && len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("fixture 1.2.3")
		os.Exit(0)
	}
	if flavor := os.Getenv("MYADE_TEST_PROVIDER"); flavor != "" && (len(os.Args) == 1 || os.Args[1] == "app-server") {
		os.Exit(protocolFixture(flavor))
	}
	os.Exit(m.Run())
}

// A fake executable at the OS boundary: real stdio, real process ownership,
// no account, network or tool execution.
func protocolFixture(flavor string) int {
	enc := json.NewEncoder(os.Stdout)
	scan := bufio.NewScanner(os.Stdin)
	v := ""
	if flavor == Claude {
		v = "2.0"
	}
	if flavor == Codex && strings.Join(os.Args[1:], " ") != "app-server --listen stdio://" {
		return 2
	}
	reply := func(id json.RawMessage, out any) { _ = enc.Encode(wire{Version: v, ID: id, Result: raw(out)}) }
	evt := func(method string, body string) {
		_ = enc.Encode(wire{Version: v, Method: method, Params: json.RawMessage(body)})
	}
	var promptID json.RawMessage
	approved := false
	for scan.Scan() {
		var msg wire
		if json.Unmarshal(scan.Bytes(), &msg) != nil || msg.Version != v {
			return 3
		}
		switch msg.Method {
		case "initialize":
			reply(msg.ID, map[string]any{"protocolVersion": 1})
		case "initialized":
		case "model/list":
			reply(msg.ID, map[string]any{"data": []map[string]any{{"id": "fixture-model", "displayName": "Fixture", "isDefault": true, "supportedReasoningEfforts": []map[string]string{{"reasoningEffort": "high"}}}}})
		case "thread/start", "session/new":
			if os.Getenv("MYADE_TEST_CATALOG_ONLY") == "yes" {
				return 11
			}
			cwd, _ := os.Getwd()
			if !strings.Contains(string(msg.Params), "空间") || !strings.Contains(cwd, "空间") || !strings.Contains(string(msg.Params), "example-readonly") {
				return 4
			}
			if flavor == Codex {
				reply(msg.ID, map[string]any{"thread": map[string]string{"id": "thread-1"}})
			} else {
				reply(msg.ID, map[string]string{"sessionId": "session-1"})
			}
		case "turn/start", "session/prompt":
			if flavor == Codex {
				var cfg struct {
					Model, Effort, ApprovalPolicy, ApprovalsReviewer string
					SandboxPolicy                                    struct{ Type string }
				}
				if json.Unmarshal(msg.Params, &cfg) != nil {
					return 12
				}
				switch {
				case strings.Contains(string(msg.Params), "review-fixture"):
					if cfg.ApprovalPolicy != "on-request" || cfg.ApprovalsReviewer != "auto_review" || cfg.SandboxPolicy.Type != "workspaceWrite" || cfg.Model != "fixture-model" || cfg.Effort != "high" {
						return 13
					}
				case strings.Contains(string(msg.Params), "full-fixture"):
					if cfg.ApprovalPolicy != "never" || cfg.SandboxPolicy.Type != "dangerFullAccess" {
						return 14
					}
				default:
					if cfg.ApprovalPolicy != "on-request" || cfg.ApprovalsReviewer != "user" || cfg.SandboxPolicy.Type != "workspaceWrite" {
						return 15
					}
				}
			}
			promptID = msg.ID
			if flavor == Codex {
				reply(msg.ID, map[string]any{"turn": map[string]string{"id": "turn-1"}})
			}
			if strings.Contains(string(msg.Params), "cancel-me") {
				continue
			}
			if flavor == Codex {
				evt("item/agentMessage/delta", `{"threadId":"another-thread","turnId":"turn-1","itemId":"item","delta":"ignored"}`)
				evt("item/agentMessage/delta", `{"threadId":"thread-1","turnId":"turn-1","itemId":"item","delta":"hello"}`)
				_ = enc.Encode(wire{ID: raw("permission-1"), Method: "item/commandExecution/requestApproval", Params: json.RawMessage(`{"threadId":"thread-1","turnId":"turn-1","command":"fixture only","availableDecisions":["accept","decline"]}`)})
			} else {
				evt("session/update", `{"sessionId":"another-session","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"ignored"}}}`)
				evt("session/update", `{"sessionId":"session-1","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"hello"}}}`)
				_ = enc.Encode(wire{Version: v, ID: raw("permission-1"), Method: "session/request_permission", Params: json.RawMessage(`{"sessionId":"session-1","toolCall":{"title":"fixture only"},"options":[{"optionId":"native-no","name":"Native reject","kind":"reject_once"}]}`)})
			}
		case "":
			if string(msg.ID) != `"permission-1"` {
				return 5
			}
			approved = strings.Contains(string(msg.Result), "decline") || strings.Contains(string(msg.Result), "native-no")
			if !approved {
				return 6
			}
			if flavor == Codex {
				evt("item/completed", `{"threadId":"thread-1","turnId":"turn-1","item":{"id":"item","type":"agentMessage","text":"hello"}}`)
				evt("turn/completed", `{"threadId":"thread-1","turn":{"id":"turn-1","status":"completed"}}`)
			} else {
				reply(promptID, map[string]string{"stopReason": "end_turn"})
			}
		case "turn/interrupt":
			if !approved {
				return 7
			}
			reply(msg.ID, map[string]any{})
			evt("turn/completed", `{"threadId":"thread-1","turn":{"id":"turn-1","status":"interrupted"}}`)
		case "session/cancel":
			if !approved {
				return 7
			}
			reply(promptID, map[string]string{"stopReason": "cancelled"})
		default:
			return 8
		}
	}
	return 0
}

func TestProviderConversation(t *testing.T) {
	for _, id := range []string{Codex, Claude} {
		t.Run(id, func(t *testing.T) {
			t.Setenv("MYADE_TEST_PROVIDER", id)
			p, _ := Lookup(id)
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			if id == Claude {
				t.Setenv("MYADE_CLAUDE_CLI_PATH", exe)
			}
			dir := filepath.Join(t.TempDir(), "项目 空间")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			s, err := p.Driver.Open(t.Context(), Config{Executable: exe, Cwd: dir, MCP: []MCPServer{{Name: "example-readonly", Command: exe}}})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			var output strings.Builder
			events := make(chan Approval, 1)
			finished := make(chan error, 1)
			go func() {
				finished <- s.Prompt(ctx, "first", func(e Event) {
					if e.Approval != nil {
						events <- *e.Approval
					}
					output.WriteString(e.Text)
				})
			}()
			select {
			case a := <-events:
				opt := "decline"
				if id == Claude {
					opt = "native-no"
				}
				if err := s.Respond(a.ID, opt); err != nil {
					t.Fatal(err)
				}
			case err := <-finished:
				t.Fatalf("finished before approval: %v", err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			select {
			case err := <-finished:
				if err != nil {
					t.Fatal(err)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if output.String() != "hello" {
				t.Fatalf("wrong delta or duplicate: %q", output.String())
			}
			turn, cancelTurn := context.WithCancel(ctx)
			defer cancelTurn()
			go func() { finished <- s.Prompt(turn, "cancel-me", nil) }()
			// A cancelled ACP prompt must already be in flight; likewise Codex must
			// have the turn ID to test protocol interrupt instead of startup timeout.
			time.AfterFunc(200*time.Millisecond, cancelTurn)
			select {
			case err := <-finished:
				if !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if !s.Alive() {
				t.Fatal("agent should remain connected after acknowledged cancel")
			}
			prompt := s.Prompt
			if id == Codex {
				for _, tc := range []struct {
					text string
					mode Permission
				}{{"review-fixture", PermissionReview}, {"full-fixture", PermissionFull}} {
					if err := s.(ConfigurableSession).PromptWithSettings(ctx, tc.text, Settings{Model: "fixture-model", Effort: "high", Permission: tc.mode}, func(e Event) {
						if e.Approval != nil {
							_ = s.Respond(e.Approval.ID, "decline")
						}
					}); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := prompt(ctx, "third", func(e Event) {
				if e.Approval != nil {
					opt := "decline"
					if id == Claude {
						opt = "native-no"
					}
					_ = s.Respond(e.Approval.ID, opt)
				}
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Targeted opt-in smoke: no prompt, no model call; uses the installed process.
func TestInstallationRunsVersionWithoutOpeningSession(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MYADE_TEST_VERSION", "yes")
	t.Setenv("MYADE_CODEX_PATH", exe)
	got := Inspect(t.Context(), Codex)
	if got.Path != exe || got.Version != "fixture 1.2.3" || got.Problem != "" {
		t.Fatalf("unexpected installation: %+v", got)
	}
	t.Setenv("MYADE_CLAUDE_CLI_PATH", exe)
	t.Setenv("MYADE_CLAUDE_ACP_PATH", filepath.Join(t.TempDir(), "missing-acp.exe"))
	got = Inspect(t.Context(), Claude)
	if got.Version != "fixture 1.2.3" || got.Problem == "" {
		t.Fatalf("missing bridge reported as ready: %+v", got)
	}
}

func TestLocalProviderHandshake(t *testing.T) {
	id := os.Getenv("MYADE_SMOKE_PROVIDER")
	if id == "" {
		t.Skip("set MYADE_SMOKE_PROVIDER to codex or claude-code")
	}
	p, ok := Lookup(id)
	if !ok {
		t.Fatal(id)
	}
	c, err := ConfigFromEnv(id, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	s, err := p.Driver.Open(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	t.Log(fmt.Sprintf("initialized %s; session opened and closed without a prompt", p.Name))
}

func TestCodexCatalogWithoutOpeningThread(t *testing.T) {
	dir := t.TempDir()
	var exe string
	if os.Getenv("MYADE_SMOKE_PROVIDER") == Codex {
		var err error
		if exe, err = Resolve(Codex); err != nil {
			t.Fatal(err)
		}
	} else {
		var err error
		if exe, err = os.Executable(); err != nil {
			t.Fatal(err)
		}
		t.Setenv("MYADE_TEST_PROVIDER", Codex)
		t.Setenv("MYADE_TEST_CATALOG_ONLY", "yes")
	}
	cat, err := (codexDriver{}).ReadCatalog(t.Context(), Config{Executable: exe, Cwd: dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Models) == 0 {
		t.Fatal("did not receive any models")
	}
	t.Logf("discovered %d models without starting a thread or sending a prompt", len(cat.Models))
}
