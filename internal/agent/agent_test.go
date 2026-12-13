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
	if os.Getenv("MYADE_TEST_PROVIDER") == Antigravity {
		os.Exit(agyFixture())
	}
	if os.Getenv("MYADE_AGY_TEST_MCP") == "1" {
		os.Exit(agyTestMCP())
	}
	if os.Getenv("MYADE_TEST_VERSION") == "yes" && len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("fixture 1.2.3")
		os.Exit(0)
	}
	if os.Getenv("MYADE_TEST_PROVIDER") == Claude {
		os.Exit(claudeFixture())
	}
	if os.Getenv("MYADE_TEST_PROVIDER") == Codex {
		os.Exit(protocolFixture())
	}
	os.Exit(m.Run())
}

// A fake executable at the OS boundary: real stdio, real process ownership,
// no account, network or tool execution.
func protocolFixture() int {
	if mode := os.Getenv("MYADE_CODEX_RESUME_FIXTURE"); mode != "" {
		return resumeFixture(mode)
	}
	enc := json.NewEncoder(os.Stdout)
	scan := bufio.NewScanner(os.Stdin)
	if strings.Join(os.Args[1:], " ") != "app-server --listen stdio://" {
		return 2
	}
	reply := func(id json.RawMessage, out any) { _ = enc.Encode(wire{ID: id, Result: raw(out)}) }
	evt := func(method string, body string) {
		_ = enc.Encode(wire{Method: method, Params: json.RawMessage(body)})
	}
	approved := false
	for scan.Scan() {
		var msg wire
		if json.Unmarshal(scan.Bytes(), &msg) != nil || msg.Version != "" {
			return 3
		}
		switch msg.Method {
		case "initialize":
			reply(msg.ID, map[string]any{"protocolVersion": 1})
		case "initialized":
		case "skills/list":
			var in struct{ Cwds []string }
			if json.Unmarshal(msg.Params, &in) != nil || len(in.Cwds) != 1 || in.Cwds[0] == "" {
				return 16
			}
			reply(msg.ID, json.RawMessage(`{"data":[{"skills":[{"name":"explain","description":"详细说明","shortDescription":"解释","path":"/fixture/SKILL.md","enabled":true},{"name":"nope","path":"/disabled","enabled":false}]}]}`))
		case "model/list":
			if mode := os.Getenv("MYADE_TEST_MODEL_LIST"); mode != "" {
				var args map[string]any
				if json.Unmarshal(msg.Params, &args) != nil || args == nil {
					return 17
				}
				// Both profiles use the v2 ModelListResponse wire shape. A
				// neutral probe must not choose a provider or ask for hidden rows.
				if cursor, ok := args["cursor"]; ok {
					if cursor != "2" || len(args) != 1 {
						return 18
					}
					reply(msg.ID, json.RawMessage(`{"data":[{"id":"other","model":"other","description":"","displayName":"Other","isDefault":false,"hidden":false,"defaultReasoningEffort":"medium","supportedReasoningEfforts":[]}],"nextCursor":null}`))
					continue
				}
				if len(args) != 0 {
					return 19
				}
				if mode == "chatgpt" {
					evt("account/updated", `{"authMode":"chatgpt","planType":"plus","reason":"workspaceRoutingReady"}`)
					// Slower than MYade's old 3 s cutoff, within Codex's 5 s refresh.
					time.Sleep(3300 * time.Millisecond)
				}
				reply(msg.ID, json.RawMessage(`{"data":[{"id":"private","model":"private","description":"","displayName":"Hidden","isDefault":false,"hidden":true,"defaultReasoningEffort":"low","supportedReasoningEfforts":[]},{"id":"visible","model":"visible","description":"Fixture","displayName":"Visible","isDefault":true,"hidden":false,"defaultReasoningEffort":"high","supportedReasoningEfforts":[{"reasoningEffort":"high","description":"High"}],"inputModalities":["text","image"],"upgrade":null,"serviceTiers":[]}],"nextCursor":"2"}`))
				continue
			}
			reply(msg.ID, map[string]any{"data": []map[string]any{{"id": "fixture-model", "displayName": "Fixture", "isDefault": true, "supportedReasoningEfforts": []map[string]string{{"reasoningEffort": "high"}}}}})
		case "thread/start":
			if os.Getenv("MYADE_TEST_CATALOG_ONLY") == "yes" {
				return 11
			}
			cwd, _ := os.Getwd()
			if !strings.Contains(string(msg.Params), "空间") || !strings.Contains(cwd, "空间") || !strings.Contains(string(msg.Params), "example-readonly") {
				return 4
			}
			reply(msg.ID, map[string]any{"thread": map[string]string{"id": "thread-1"}})
		case "turn/start":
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
			reply(msg.ID, map[string]any{"turn": map[string]string{"id": "turn-1"}})
			if strings.Contains(string(msg.Params), "quota-fixture") {
				evt("error", `{"threadId":"thread-1","turnId":"turn-1","willRetry":true,"error":{"message":"retry","codexErrorInfo":{"httpConnectionFailed":{"httpStatusCode":429}}}}`)
				evt("error", `{"threadId":"thread-1","turnId":"turn-1","willRetry":false,"error":{"message":"quota exceeded","additionalDetails":"Bearer example-private","codexErrorInfo":{"httpConnectionFailed":{"httpStatusCode":429}}}}`)
				evt("turn/completed", `{"threadId":"thread-1","turn":{"id":"turn-1","status":"failed","error":{"message":"quota exceeded"}}}`)
				continue
			}
			if strings.Contains(string(msg.Params), "cancel-me") {
				continue
			}
			evt("item/agentMessage/delta", `{"threadId":"another-thread","turnId":"turn-1","itemId":"item","delta":"ignored"}`)
			evt("item/agentMessage/delta", `{"threadId":"thread-1","turnId":"turn-1","itemId":"item","delta":"hello"}`)
			_ = enc.Encode(wire{ID: raw("permission-1"), Method: "item/commandExecution/requestApproval", Params: json.RawMessage(`{"threadId":"thread-1","turnId":"turn-1","command":"fixture only","availableDecisions":["accept","decline"]}`)})
		case "":
			if string(msg.ID) != `"permission-1"` {
				return 5
			}
			approved = strings.Contains(string(msg.Result), "decline")
			if !approved {
				return 6
			}
			evt("item/completed", `{"threadId":"thread-1","turnId":"turn-1","item":{"id":"item","type":"agentMessage","text":"hello"}}`)
			evt("turn/completed", `{"threadId":"thread-1","turn":{"id":"turn-1","status":"completed"}}`)
		case "turn/interrupt":
			if !approved {
				return 7
			}
			reply(msg.ID, map[string]any{})
			evt("turn/completed", `{"threadId":"thread-1","turn":{"id":"turn-1","status":"interrupted"}}`)
		default:
			return 8
		}
	}
	return 0
}

func TestCodexTurnProgress(t *testing.T) {
	s := &codexSession{thread: "t", turn: &codexTurn{id: "run"}}
	var events []Event
	s.setSink(func(e Event) { events = append(events, e) })
	send := func(method, body string) {
		s.handle(wire{Method: method, Params: json.RawMessage(body)})
	}
	send("warning", `{"threadId":"other","message":"ignored"}`)
	for range 2 {
		send("warning", `{"threadId":"t","message":"model warning"}`)
	}
	send("thread/tokenUsage/updated", `{"threadId":"t","turnId":"run","tokenUsage":{"last":{"totalTokens":42},"total":{"totalTokens":150},"modelContextWindow":200}}`)
	send("turn/plan/updated", `{"threadId":"t","turnId":"run","plan":[{"step":"read","status":"completed"},{"step":"edit","status":"inProgress"}]}`)
	send("item/mcpToolCall/progress", `{"threadId":"t","turnId":"run","itemId":"call","message":"fetching"}`)
	send("item/completed", `{"threadId":"t","turnId":"run","item":{"id":"call","type":"mcpToolCall","server":"demo","tool":"read","status":"failed","error":{"message":"not found"}}}`)
	s.ask(raw(37), "request", "", nil, nil)
	send("serverRequest/resolved", `{"threadId":"t","requestId":37}`)
	if len(events) != 7 || events[0].Notice != "model warning" || events[1].Usage == nil || *events[1].Usage != (Usage{ContextUsed: 42, ContextWindow: 200, Total: 150}) {
		t.Fatalf("wrong notifications: %+v", events)
	}
	if events[2].Activity.Title != "执行计划 1/2" || events[3].Activity.Detail != "fetching" || events[4].Activity.Detail != "not found" || events[5].Approval.ID != events[6].WithdrawnApproval {
		t.Fatal("wrong progress or approval")
	}
}

func TestProviderConversation(t *testing.T) {
	for _, id := range []string{Codex, Claude, Antigravity} {
		t.Run(id, func(t *testing.T) {
			t.Setenv("MYADE_TEST_PROVIDER", id)
			p, _ := Lookup(id)
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			if id == Claude {
				if _, err := claudeNode(); err != nil {
					t.Skip(err)
				}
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
					if e.Text != "" {
						output.WriteString(e.Text)
					}
				})
			}()
			select {
			case a := <-events:
				if err := s.Respond(a.ID, "decline"); err != nil {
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
			// A cancelled SDK prompt must already be in flight; likewise Codex must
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
			if id == Claude || id == Antigravity {
				cfg := Settings{Model: "fixture-model", Effort: "high", Permission: PermissionPlan}
				if id == Antigravity {
					cfg.Permission = PermissionPlanFirst
				}
				if err := s.(ConfigurableSession).PromptWithSettings(ctx, "plan-fixture", cfg, nil); err != nil {
					t.Fatal(err)
				}
			}
			if id == Codex {
				// A skills-only session after a failed catalog read must
				// revalidate the explicit picker choice on the same connection.
				session := s.(*codexSession)
				session.catalog.Models = nil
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
				if len(session.catalog.Models) == 0 || len(session.catalog.Commands) == 0 {
					t.Fatal("recovering live Codex models dropped session metadata")
				}
			}
			if err := prompt(ctx, "third", func(e Event) {
				if e.Approval != nil {
					_ = s.Respond(e.Approval.ID, "decline")
				}
			}); err != nil {
				t.Fatal(err)
			}
			var retry bool
			err = prompt(ctx, "quota-fixture", func(e Event) {
				if strings.Contains(e.Status, "重试") && strings.Contains(e.Status, "429") {
					retry = true
				}
				if strings.Contains(e.Status, "example-private") || e.Text != "" {
					t.Error("raw error exposed")
				}
			})
			// agy retries internally without publishing intermediate ACP events.
			if (!retry && id != Antigravity) || err == nil || !strings.Contains(err.Error(), "429") || !strings.Contains(err.Error(), "quota exceeded") || strings.Contains(err.Error(), "example-private") || strings.Contains(err.Error(), "success") {
				t.Fatalf("retry=%t, error=%v", retry, err)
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
	got = Inspect(t.Context(), Claude)
	if got.Version != "fixture 1.2.3" || got.Path != exe {
		t.Fatalf("wrong CLI: %+v", got)
	}
}

func TestLocalProviderHandshake(t *testing.T) {
	id := os.Getenv("MYADE_SMOKE_PROVIDER")
	if id == "" {
		t.Skip("set MYADE_SMOKE_PROVIDER to codex, claude-code, pi, opencode or antigravity")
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
	defer s.Close()
	if ag, ok := s.(*agySession); ok {
		cat, err := p.Driver.(CatalogDriver).ReadCatalog(ctx, c)
		if err != nil || len(cat.Models) == 0 || len(ag.current().Models) == 0 {
			t.Fatalf("Antigravity catalog: %v", err)
		}
		t.Logf("Antigravity returned %d models and %d modes", len(cat.Models), len(cat.Permissions))
	}
	if oc, ok := s.(*ocSession); ok {
		t.Logf("OpenCode returned %d enabled models", len(oc.catalog.Models))
		if len(oc.catalog.Models) == 0 {
			t.Fatal("OpenCode returned no enabled models")
		}
	}
	if ps, ok := s.(*piSession); ok {
		turn := piTurn{s: ps}
		if err := turn.readCatalog(ctx); err != nil {
			t.Fatal(err)
		}
		cat, err := p.Driver.(CatalogDriver).ReadCatalog(ctx, c)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("Pi returned %d session models, %d discovery models", len(ps.catalog.Models), len(cat.Models))
	}
	if cs, ok := s.(*claudeSession); ok {
		catalog, err := p.Driver.(CatalogDriver).ReadCatalog(ctx, Config{Executable: c.Executable, Cwd: c.Cwd})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("Claude SDK returned %d session models, %d discovery models", len(cs.catalog.Models), len(catalog.Models))
		if len(cs.catalog.Models) == 0 || len(catalog.Models) == 0 {
			t.Fatal("no models")
		}
	}
	t.Logf("initialized %s without a prompt", p.Name)
}

func TestCodexCatalogProfiles(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MYADE_TEST_PROVIDER", Codex)
	t.Setenv("MYADE_TEST_CATALOG_ONLY", "yes")
	for _, mode := range []string{"chatgpt", "custom"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("MYADE_TEST_MODEL_LIST", mode)
			cat, err := (codexDriver{}).ReadCatalog(t.Context(), Config{Executable: exe, Cwd: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			if len(cat.Models) != 2 || cat.Models[0].ID != "visible" || cat.Models[1].ID != "other" ||
				cat.Current.Model != "visible" || cat.Current.Effort != "high" || !cat.Models[0].supports("high") {
				t.Fatalf("unexpected model catalog: %+v", cat)
			}
		})
	}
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
