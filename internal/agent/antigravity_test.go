package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func agyFixture() int {
	args := strings.Join(os.Args[1:], " ")
	probe := args == "acp --stdio --include-default-customizations=false"
	remote := os.Getenv("MYADE_TEST_AGY_MCP_HTTP") == "yes"
	resume := os.Getenv("MYADE_TEST_AGY_RESUME")
	if !probe && args != "acp --stdio" {
		return 1
	}
	enc := json.NewEncoder(os.Stdout)
	scan := bufio.NewScanner(os.Stdin)
	send := func(m wire) { m.Version = "2.0"; _ = enc.Encode(m) }
	update := func(id string, v any) {
		send(wire{Method: "session/update", Params: raw(map[string]any{"sessionId": id, "update": v})})
	}
	text := func(id, value string) {
		update(id, map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]string{"type": "text", "text": value}})
	}
	var prompt json.RawMessage
	mode := "default"
	effort := "low"
	config := func() any {
		return json.RawMessage(fmt.Sprintf(`{"sessionId":"s","configOptions":[{"category":"model","id":"model","currentValue":"fixture-model","options":[{"value":"fixture-model"}]},{"category":"thought_level","id":"level","currentValue":"%s","options":[{"value":"low"},{"value":"high"}]},{"category":"mode","id":"mode","currentValue":"%s","options":[{"value":"default"},{"value":"plan"}]}]}`, effort, mode))
	}
	done := func(stop string) { send(wire{ID: prompt, Result: raw(map[string]string{"stopReason": stop})}) }
	for scan.Scan() {
		var m wire
		if json.Unmarshal(scan.Bytes(), &m) != nil || m.Version != "2.0" {
			return 2
		}
		var p struct {
			ProtocolVersion                 int
			Cwd, SessionID, ConfigID, Value string
			Prompt                          []struct{ Text, Type string }
			MCPServers                      []struct {
				Name, Command, Type, URL string
				Headers                  []map[string]string
				Args                     []string
				Env                      []any
			}
		}
		if m.Method != "" && json.Unmarshal(m.Params, &p) != nil {
			return 3
		}
		switch m.Method {
		case "initialize":
			if p.ProtocolVersion != 1 || !strings.Contains(string(m.Params), "elicitation") {
				return 4
			}
			result := map[string]any{"protocolVersion": 1}
			if remote {
				result["agentCapabilities"] = map[string]any{"mcpCapabilities": map[string]bool{"http": true}}
			}
			switch resume {
			case "load", "mismatch", "failed":
				result["agentCapabilities"] = map[string]any{"loadSession": true, "sessionCapabilities": map[string]any{"resume": struct{}{}}}
			case "resume":
				result["agentCapabilities"] = map[string]any{"sessionCapabilities": map[string]any{"resume": struct{}{}}}
			}
			send(wire{ID: m.ID, Result: raw(result)})
		case "session/load", "session/resume":
			cwd, _ := os.Getwd()
			if p.Cwd != cwd || p.SessionID != "s" || p.MCPServers == nil || len(p.MCPServers) != 0 {
				return 22
			}
			switch resume {
			case "failed":
				send(wire{ID: m.ID, Error: &rpcError{Code: -32000, Message: "private"}})
			case "mismatch":
				send(wire{ID: m.ID, Result: raw(map[string]string{"sessionId": "different"})})
			default:
				if m.Method != "session/"+resume {
					return 23
				}
				text("s", "prior output")
				var d agyConfig
				_ = json.Unmarshal(raw(config()), &d)
				send(wire{ID: m.ID, Result: raw(map[string]any{"configOptions": d.ConfigOptions})})
			}
		case "session/new":
			cwd, _ := os.Getwd()
			if p.Cwd != cwd || (probe && (p.MCPServers == nil || len(p.MCPServers) != 0)) {
				return 5
			}
			if !probe {
				if len(p.MCPServers) != 1 || p.MCPServers[0].Name != "example-readonly" {
					return 5
				}
				mcp := p.MCPServers[0]
				if !remote && (mcp.Args == nil || mcp.Env == nil || mcp.Type != "") {
					return 5
				}
				if remote && (mcp.Type != "http" || mcp.URL != "https://example.invalid/mcp" || len(mcp.Headers) != 1 || mcp.Headers[0]["name"] != "Authorization" || mcp.Headers[0]["value"] != "Bearer sample" || mcp.Command != "") {
					return 5
				}
			}
			send(wire{ID: m.ID, Result: raw(config())})
			// Simulate an ACP command list arriving after model options.
			// A different session must not satisfy the pending advertisement.
			if probe || os.Getenv("MYADE_TEST_DELAYED_AGY_COMMANDS") == "yes" {
				update("other", json.RawMessage(`{"sessionUpdate":"available_commands_update","availableCommands":[{"name":"wrong"}]}`))
				time.Sleep(65 * time.Millisecond)
				update("s", json.RawMessage(`{"sessionUpdate":"available_commands_update","availableCommands":[{"name":"plan","description":"Planning","input":{"hint":"task"}}]}`))
			}
		case "session/set_config_option":
			if p.SessionID != "s" {
				return 6
			}
			switch p.ConfigID {
			case "mode":
				mode = p.Value
			case "level":
				effort = p.Value
			default:
				return 7
			}
			send(wire{ID: m.ID, Result: raw(config())})
		case "session/prompt":
			if probe {
				return 14
			}
			if p.SessionID != "s" || len(p.Prompt) != 1 || p.Prompt[0].Type != "text" {
				return 8
			}
			prompt = m.ID
			switch p.Prompt[0].Text {
			case "/plan example":
				text("s", "command received")
				done("end_turn")
			case "cancel-me":
				continue
			case "first":
				text("other", "wrong")
				text("s", "he")
				send(wire{ID: raw("approval"), Method: "session/request_permission", Params: json.RawMessage(`{"sessionId":"s","toolCall":{"title":"Run","toolCallId":"1"},"options":[{"optionId":"deny","kind":"reject_once"},{"optionId":"yes","kind":"allow_once"}]}`)})
			case "plan-fixture":
				if mode != "plan" || effort != "high" {
					return 9
				}
				done("end_turn")
			case "third":
				if mode != "default" {
					return 10
				}
				done("end_turn")
			case "quota-fixture":
				text("s", "\n⚠ agent executor error: Error 429, Message: quota exceeded Bearer example-private\n")
				done("end_turn")
			}
		case "session/cancel":
			if p.SessionID != "s" || len(m.ID) != 0 {
				return 11
			}
			done("cancelled")
		case "":
			if string(m.ID) != `"approval"` || !strings.Contains(string(m.Result), `"optionId":"deny"`) {
				return 12
			}
			text("s", "llo")
			done("end_turn")
		default:
			return 13
		}
	}
	return 0
}

func TestAgyEvents(t *testing.T) {
	var out codexReplies
	s := &agySession{id: "s", active: true}
	s.rpc = newPeer(&process{in: &out}, "2.0")
	var events []Event
	s.setSink(func(e Event) { events = append(events, e) })
	send := func(method, body string) {
		m := wire{Method: method, Params: json.RawMessage(body)}
		if method != "session/update" {
			m.ID = raw(30)
		}
		s.handle(m)
	}
	update := func(body string) { send("session/update", `{"sessionId":"s","update":`+body+"}") }
	update(`{"sessionUpdate":"agent_thought_chunk","content":{"type":"text","text":"private"}}`)
	update(`{"sessionUpdate":"plan","entries":[{"content":"one","status":"completed"},{"content":"two","status":"in_progress"}]}`)
	update(`{"sessionUpdate":"usage_update","size":200,"used":123}`)
	update(`{"sessionUpdate":"tool_call","kind":"execute","toolCallId":"x","status":"pending","title":"example"}`)
	send("session/request_permission", `{"sessionId":"s","toolCall":{"toolCallId":"x","rawInput":{"token":"example-private"}},"options":[{"kind":"allow_once","optionId":"yes"}]}`)
	update(`{"sessionUpdate":"tool_call_update","toolCallId":"x","status":"failed","content":[{"type":"content","content":{"type":"text","text":"refused"}}]}`)
	if len(events) != 7 || events[0].Status == "" || events[1].Activity.Title != "执行计划 1/2" || events[2].Usage.ContextUsed != 123 || events[3].Activity.Kind != "command" || events[6].Activity.Detail != "refused" {
		t.Fatal(events)
	}
	card := events[4].Approval
	if card.ID != events[5].WithdrawnApproval || strings.Contains(card.Detail, "example-private") || s.Respond(card.ID, "allow") == nil || !strings.Contains(out.String(), "cancelled") {
		t.Fatal("withdrawal")
	}
	out.Reset()
	form := `{"sessionId":"s","mode":"form","requestedSchema":{"type":"object","properties":{"q1":{"type":"string","title":"Choose","oneOf":[{"const":"1","title":"A"}]},"q1_other":{"type":"string"},"q2":{"type":"array","title":"Multiple","items":{"anyOf":[{"const":"v","title":"x, y"},{"const":"w","title":"x, y"}]}},"q2_other":{"type":"string"}}}}`
	send("elicitation/create", form)
	id := events[len(events)-1].Approval.ID
	if s.Respond(id, "value:custom") != nil || out.Len() != 0 {
		t.Fatal("answered early")
	}
	a := events[len(events)-1].Approval
	if !a.MultiSelect || s.Respond(a.ID, MultiAnswer([]string{"1", "2"}, "")) == nil || s.Respond(a.ID, MultiAnswer([]string{"1"}, "a, b")) != nil {
		t.Fatal("multi select")
	}
	if !strings.Contains(out.String(), `"content":{"q1_other":"custom","q2":["w"],"q2_other":"a, b"}`) {
		t.Fatal(out.String())
	}
	out.Reset()
	send("elicitation/create", form)
	if s.Respond(events[len(events)-1].Approval.ID, "cancel") != nil || !strings.Contains(out.String(), `"action":"cancel"`) {
		t.Fatal(out.String())
	}
	for _, stop := range []string{"max_tokens", "refusal", "max_turn_requests", "unknown", "cancelled"} {
		err := s.finish(wire{Result: raw(map[string]string{"stopReason": stop})})
		if err == nil || errors.Is(err, context.Canceled) != (stop == "cancelled") {
			t.Fatal(stop, err)
		}
	}
}

func TestAgySplitWarnings(t *testing.T) {
	for _, test := range []struct {
		chunks []string
		want   string
	}{
		{[]string{"⚠", "️ agent exec", "utor error: HTTP 429 Bear", "er example-private"}, "HTTP 429"},
		{[]string{"⚠ failed to construct ", "executor: unavailable"}, "unavailable"},
		{[]string{"\n⚠ request fai", "led (code 503): ", `{"error":{"code":"model_not_found","message":"Bearer example-private"}}`, "\n"}, "model_not_found"},
		{[]string{"⚠", "️ 普通警告", "，继续"}, ""},
	} {
		s := &agySession{}
		var output strings.Builder
		s.setSink(func(e Event) { output.WriteString(e.Text) })
		for _, chunk := range test.chunks {
			s.message(chunk, false)
		}
		err := s.finish(wire{Result: json.RawMessage(`{"stopReason":"end_turn"}`)})
		if test.want == "" {
			if err != nil || output.String() != strings.Join(test.chunks, "") {
				t.Fatal("warning lost", err, output.String())
			}
		} else if output.Len() != 0 || err == nil || !strings.Contains(err.Error(), test.want) || strings.Contains(err.Error(), "example-private") {
			t.Fatal("split error exposed or lost")
		}
	}
}

func TestAgyDynamicOptions(t *testing.T) {
	s := &agySession{id: "live", active: true}
	var catalogs []*Catalog
	s.setSink(func(e Event) {
		if e.Catalog == nil {
			t.Fatal("unexpected event")
		}
		catalogs = append(catalogs, e.Catalog)
	})
	update := func(body string) {
		s.handle(wire{Method: "session/update", Params: json.RawMessage(`{"sessionId":"live","update":` + body + "}")})
	}
	update(`{"sessionUpdate":"config_option_update","configOptions":[{"category":"model","id":"model","currentValue":"one","options":[{"value":"one"},{"value":"two"}]},{"category":"thought_level","currentValue":"low","options":[{"value":"low"}]},{"category":"mode","currentValue":"default","options":[{"value":"default"},{"value":"plan"},{"value":"unknown"}]}]}`)
	update(`{"sessionUpdate":"available_commands_update","availableCommands":[{"name":"/review","input":{"hint":"file"}},{"name":"review"},{"name":"bad command"}]}`)
	update(`{"sessionUpdate":"current_mode_update","currentModeId":"plan"}`)
	update(`{"sessionUpdate":"future_update"}`)
	update(`{"sessionUpdate":"config_option_update","configOptions":[{"category":"model","id":"model","currentValue":"two","options":[{"value":"one"},{"value":"two"}]}]}`)
	if len(catalogs) != 4 || len(catalogs[0].Permissions) != 2 || catalogs[0].Current.Permission != PermissionAsk || catalogs[2].Current.Permission != PermissionPlanFirst {
		t.Fatal("stale mode or unknown update")
	}
	last := catalogs[3]
	if len(last.Commands) != 1 || last.Commands[0].Hint != "file" || last.Commands[0].Name != "review" || last.Permissions == nil || len(last.Permissions) != 0 || !last.Models[0].supports("low") || last.Models[1].Efforts == nil || len(last.Models[1].Efforts) > 0 {
		t.Fatalf("bad dynamic catalog %+v", last)
	}
	if !errors.Is(s.configure(t.Context(), "thought_level", "low"), errEffort) || !errors.Is(s.configure(t.Context(), "model", "missing"), errModel) || s.configure(t.Context(), "mode", "plan") == nil {
		t.Fatal("accepted unsupported setting")
	}
}

func TestAgyLateRequestsAndFormTypes(t *testing.T) {
	var out codexReplies
	s := &agySession{id: "s", active: true}
	s.rpc = newPeer(&process{in: &out}, "2.0")
	var cards []*Approval
	s.setSink(func(e Event) {
		if e.Approval != nil {
			cards = append(cards, e.Approval)
		}
	})
	form := wire{ID: raw("question"), Method: "elicitation/create", Params: json.RawMessage(`{"sessionId":"s","mode":"form","requestedSchema":{"type":"object","properties":{"q1":{"title":"Pick","type":"array","items":{"enum":["one","two"]}},"q2":{"type":"boolean"}}}}`)}
	s.handle(form)
	if len(cards) != 1 || cards[0].Input != nil || !cards[0].MultiSelect || s.Respond(cards[0].ID, MultiAnswer(nil, "other")) == nil || s.Respond(cards[0].ID, MultiAnswer([]string{"1", "1"}, "")) == nil {
		t.Fatal("unexpected multi-select input")
	}
	if s.Respond(cards[0].ID, MultiAnswer([]string{"1"}, "")) != nil || len(cards) != 2 || s.Respond(cards[1].ID, "1") != nil || !strings.Contains(out.String(), `"content":{"q1":["two"],"q2":false}`) {
		t.Fatal(out.String())
	}
	out.Reset()
	req := wire{ID: raw(5), Method: "session/request_permission", Params: json.RawMessage(`{"sessionId":"s","toolCall":{"title":"Run","rawInput":{"CommandLine":"echo ok","Cwd":"workspace","password":"example-private with spaces"}},"options":[{"optionId":"once","kind":"allow_once"},{"optionId":"always-exact","kind":"allow_always","name":"only this command"},{"optionId":"always-specific","kind":"allow_always","name":"directory"},{"optionId":"never","kind":"reject_always"}]}`)}
	s.handle(req)
	a := cards[len(cards)-1]
	if len(a.Options) != 4 || !strings.Contains(a.Detail, "命令 · echo ok\n工作目录 · workspace") || strings.Contains(a.Detail, "example-private") || s.Respond(a.ID, a.Options[2].ID) != nil || !strings.Contains(out.String(), `"optionId":"always-specific"`) {
		t.Fatal("lost approval details or scope")
	}
	out.Reset()
	s.stopRequests()
	s.handle(req)
	s.handle(form)
	if len(cards) != 3 || !strings.Contains(out.String(), `"outcome":"cancelled"`) || !strings.Contains(out.String(), `"action":"cancel"`) {
		t.Fatal("late requests left open")
	}
}

func TestAgyTypedForm(t *testing.T) {
	var out codexReplies
	s := &agySession{id: "s", active: true}
	s.rpc = newPeer(&process{in: &out}, "2.0")
	var card *Approval
	s.setSink(func(e Event) { card = e.Approval })
	s.handle(wire{ID: raw("form"), Method: "elicitation/create", Params: json.RawMessage(`{"sessionId":"s","requestedSchema":{"type":"object","properties":{"q10":{"type":"number"},"q2":{"type":"integer"},"q1":{"type":"string","format":"password"}}}}`)})
	if card == nil || card.Input == nil || !card.Input.Secret || s.Respond(card.ID, "value:sample") != nil || card.Title != "q2" {
		t.Fatal("form order or password input")
	}
	for _, invalid := range []string{"1.5", "null", "NaN", `"1"`} {
		if s.Respond(card.ID, "value:"+invalid) == nil || out.Len() != 0 {
			t.Fatal("accepted invalid integer", invalid)
		}
	}
	if s.Respond(card.ID, "value:2") != nil || card.Title != "q10" || s.Respond(card.ID, "value:0.25") != nil || !strings.Contains(out.String(), `"content":{"q1":"sample","q10":0.25,"q2":2}`) {
		t.Fatal("lost numeric types")
	}
}

func TestAntigravityDelayedCommandDiscovery(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	config := Config{Executable: exe, Cwd: root, MCP: []MCPServer{{Name: "example-readonly", Command: exe}}, env: map[string]string{
		"HOME": root, "USERPROFILE": root, "MYADE_TEST_PROVIDER": Antigravity, "MYADE_TEST_DELAYED_AGY_COMMANDS": "yes",
	}}
	t.Run("cold probe", func(t *testing.T) {
		cat, err := (agyDriver{}).ReadCatalog(t.Context(), config)
		if err != nil || len(cat.Models) != 1 || len(cat.Commands) != 1 || cat.Commands[0].Name != "plan" || cat.Commands[0].Hint != "task" {
			t.Fatalf("models=%d commands=%v err=%v", len(cat.Models), cat.Commands, err)
		}
	})
	t.Run("first slash on new connection", func(t *testing.T) {
		s, err := openAgy(t.Context(), config, false)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		var mu sync.Mutex
		var text string
		err = s.Prompt(ctx, "/plan example", func(e Event) {
			mu.Lock()
			text += e.Text
			mu.Unlock()
		})
		mu.Lock()
		got := text
		mu.Unlock()
		if err != nil || got != "command received" {
			t.Fatalf("command text %q err=%v", got, err)
		}
	})
}

func TestAntigravityMissingAndEmptyCommandUpdates(t *testing.T) {
	s := &agySession{commandsReady: make(chan struct{}), id: "correct"}
	s.rpc = newPeer(&process{}, "2.0")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if rows := s.ReadCommands(ctx); rows != nil {
		t.Fatal("missing notification must stay unknown")
	}
	send := func(list string) {
		s.handle(wire{Method: "session/update", Params: json.RawMessage(`{"sessionId":"correct","update":{"sessionUpdate":"available_commands_update","availableCommands":` + list + `}}`)})
	}
	send(`[]`)
	if rows := s.ReadCommands(t.Context()); rows == nil || len(rows) != 0 {
		t.Fatal("explicitly empty must be authoritative")
	}
	send(`[{"name":"first"}]`)
	first := s.ReadCommands(t.Context())
	send(`[{"name":"second"}]`)
	second := s.ReadCommands(t.Context())
	if len(first) != 1 || len(second) != 1 || first[0].Name != "first" || second[0].Name != "second" {
		t.Fatal("idle commands not replaced", first, second)
	}
}

func TestAGYMCPTransportNegotiation(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cfg := Config{Executable: exe, Cwd: dir, env: map[string]string{"MYADE_TEST_PROVIDER": Antigravity, "HOME": dir, "USERPROFILE": dir}, MCP: []MCPServer{{
		Name: "example-readonly", Type: "http", URL: "https://example.invalid/mcp", Headers: map[string]string{"authorization": "Bearer sample"},
	}}}
	if _, err := openAgy(t.Context(), cfg, false); err == nil || !strings.Contains(err.Error(), "HTTP MCP") || strings.Contains(err.Error(), "Bearer sample") {
		t.Fatalf("expected sanitized unavailable-transport error, got %v", err)
	}
	cfg.env["MYADE_TEST_AGY_MCP_HTTP"] = "yes"
	s, err := openAgy(t.Context(), cfg, false)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
}

func TestAntigravityResume(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, capability := range []string{"load", "resume", "none", "mismatch", "failed"} {
		t.Run(capability, func(t *testing.T) {
			root := t.TempDir()
			cfg := Config{Executable: exe, Cwd: root, NativeID: "s", env: map[string]string{"HOME": root, "USERPROFILE": root, "MYADE_TEST_PROVIDER": Antigravity, "MYADE_TEST_AGY_RESUME": capability}}
			s, err := openAgy(t.Context(), cfg, false)
			if capability != "load" && capability != "resume" {
				if s != nil {
					s.Close()
				}
				if err == nil || strings.Contains(err.Error(), "private") {
					t.Fatalf("expected a safe error: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if s.NativeID() != "s" {
				t.Fatal("lost session ID")
			}
			err = s.PromptWithSettings(t.Context(), "plan-fixture", Settings{Permission: PermissionPlanFirst, Effort: "high"}, func(e Event) {
				if e.Text != "" || e.Approval != nil {
					t.Error("old history leaked into new turn")
				}
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
