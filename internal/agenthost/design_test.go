package agenthost

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"myade/internal/agent"
	"myade/internal/myademcp"
)

// Run the real stdio executable's entry point in a child process, with
// the same environment its native Agent adapter would pass.
func TestDesignStdioFixture(t *testing.T) {
	if os.Getenv("MYADE_TEST_DESIGN_STDIO") != "yes" {
		return
	}
	if myademcp.Run() != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

type designFixture struct {
	cwd     string
	binding atomic.Value
	calls   atomic.Int32
}

func (d *designFixture) DesignBinding(cwd string) string {
	if cwd != d.cwd {
		return ""
	}
	id, _ := d.binding.Load().(string)
	return id
}

func (d *designFixture) DesignTools(cwd string) []myademcp.DesignTool {
	if d.DesignBinding(cwd) == "" {
		return nil
	}
	return []myademcp.DesignTool{
		{Name: "vetd_status", Description: "renderer status", InputSchema: json.RawMessage(`{"type":"object","properties":{}}`)},
		{Name: "vetd_restore", Description: "renderer restore", InputSchema: json.RawMessage(`{"type":"object","properties":{"version":{"type":"string"}},"required":["version"]}`)},
		{Name: "vetd_install", Description: "not supported", InputSchema: json.RawMessage(`{"type":"object"}`)},
	}
}

func (d *designFixture) CallDesignTool(ctx context.Context, cwd, name string, args json.RawMessage) (json.RawMessage, error) {
	if myademcp.DesignBinding(ctx) != "bound-project" || cwd != d.cwd || ctx.Err() != nil {
		return nil, errors.New("wrong binding")
	}
	d.calls.Add(1)
	switch {
	case name == "vetd_status" && string(args) == "{}":
		return json.RawMessage(`{"content":[{"type":"text","text":"status"},{"type":"image","mimeType":"image/png","data":"YQ=="}]}`), nil
	case name == "vetd_restore" && string(args) == `{"version":"v3"}`:
		return json.RawMessage(`{"content":[{"type":"text","text":"restored-v3"}]}`), nil
	default:
		return nil, errors.New("wrong call")
	}
}

func TestDesignBridgeStdio(t *testing.T) {
	h := NewHost()
	defer h.Close()
	d := &designFixture{cwd: t.TempDir()}
	h.SetDesignMCP(d)
	ready, release := make(chan struct{}, 1), make(chan struct{}, 1)
	opens := 0
	h.open = func(context.Context, agent.Provider, string) (agent.Session, error) {
		opens++
		return &consultSession{run: func(ctx context.Context, _ string, _ agent.Sink) error {
			ready <- struct{}{}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-release:
				return nil
			}
		}}, nil
	}
	choices := make(chan string, 3)
	choices <- "deny"
	choices <- "allow"
	choices <- "switch"
	sink := func(ev agent.Event) {
		a := ev.Approval
		if a == nil || !strings.HasPrefix(a.ID, designPrefix) || !strings.Contains(a.Detail, `vetd_restore {"version":"v3"}`) {
			t.Errorf("unexpected approval: %#v", ev)
			return
		}
		var choice string
		select {
		case choice = <-choices:
		default:
			t.Error("extra approval")
			choice = "deny"
		}
		if choice == "switch" {
			d.binding.Store("different-project")
			choice = "allow"
		}
		if h.Respond("s", a.ID, choice) != nil || h.Respond("s", a.ID, choice) == nil {
			t.Error("wrong approval lifetime")
		}
	}
	start := func() (*desktopBridge, func()) {
		t.Helper()
		done := make(chan error, 1)
		if err := h.Start("s", agent.Pi, d.cwd, "prompt", sink, func(err error) { done <- err }); err != nil {
			t.Fatal(err)
		}
		select {
		case <-ready:
		case <-time.After(3 * time.Second):
			t.Fatal("native prompt never started")
		}
		h.mu.Lock()
		b := h.entries["s"].bridge
		h.mu.Unlock()
		return b, func() { release <- struct{}{}; awaitTurn(t, done, nil) }
	}
	b, end := start()
	if b != nil {
		t.Fatal("exposed design before selecting renderer")
	}
	end()
	d.binding.Store("bound-project")
	if s, _ := h.designSnapshot(t.TempDir()); s.binding != "" {
		t.Fatal("wrong workspace received design tools")
	}
	b, end = start()
	if b == nil || opens != 2 {
		t.Fatal("native session did not refresh when design became available")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, b.Config.Command, "-test.run=^TestDesignStdioFixture$")
	cmd.Env = append(os.Environ(), "MYADE_TEST_DESIGN_STDIO=yes")
	for k, v := range b.Config.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = in.Close()
		if err := cmd.Wait(); err != nil {
			t.Errorf("stdio exit: %v", err)
		}
	}()
	enc, dec := json.NewEncoder(in), json.NewDecoder(out)
	id := 0
	request := func(method string, params string, want string) string {
		t.Helper()
		id++
		if err := enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": json.RawMessage(params)}); err != nil {
			t.Fatal(err)
		}
		var resp struct {
			ID            int
			Result, Error json.RawMessage
		}
		if err := dec.Decode(&resp); err != nil {
			t.Fatal(err)
		}
		raw := string(resp.Result) + string(resp.Error)
		if resp.ID != id || !strings.Contains(raw, want) {
			t.Fatalf("request %d, wanted %q, got %s", id, want, raw)
		}
		return raw
	}
	request("initialize", `{"protocolVersion":"2025-11-25"}`, "MYade")
	list := request("tools/list", "{}", "renderer restore")
	if !strings.Contains(list, "vetd_status") || strings.Contains(list, "ask_agent") || strings.Contains(list, "vetd_install") || strings.Contains(list, "bound-project") {
		t.Fatal(list)
	}
	for _, params := range []string{
		`{"name":"ask_agent","arguments":{"agent":"codex","task":"forbidden"}}`,
		`{"name":"vetd_install","arguments":{}}`,
		`{"name":"vetd_restore","arguments":{}}`,
		`{"name":"vetd_restore","arguments":{"version":1}}`,
		`{"name":"vetd_status","arguments":{"cwd":"other"}}`,
	} {
		request("tools/call", params, "-32602")
	}
	const status = `{"name":"vetd_status"}`
	const restore = `{"name":"vetd_restore","arguments":{"version":"v3"}}`
	request("tools/call", status, "image/png")
	request("tools/call", restore, "拒绝")
	request("tools/call", restore, "restored-v3")
	end()
	request("tools/call", status, `"isError":true`) // idle native connection
	next, end := start()
	if next != b || opens != 2 {
		t.Fatal("unnecessary reconnect")
	}
	request("tools/call", restore, "切换")
	request("tools/call", status, `"isError":true`)
	end()
	if d.calls.Load() != 2 || len(choices) != 0 {
		t.Fatal("unauthorized dispatch")
	}
	next, end = start()
	if next == b || opens != 3 {
		t.Fatal("stale selection reused")
	}
	end()
	h.SetDesignMCP(nil)
	next, end = start()
	if next != nil || opens != 4 {
		t.Fatal("design revocation missed")
	}
	end()
}

func TestDesignAndConsultRevocation(t *testing.T) {
	for _, disable := range []string{"design", "ask_agent"} {
		t.Run(disable, func(t *testing.T) {
			h := NewHost()
			defer h.Close()
			d := &designFixture{cwd: t.TempDir()}
			d.binding.Store("bound-project")
			h.SetDesignMCP(d)
			h.SetMYadeMCP(true)
			events := make(chan agent.Event, 4)
			selection, tools := h.designSnapshot(d.cwd)
			e := &entry{cwd: d.cwd, providerID: agent.Pi}
			b, err := h.newBridge(e, agent.Pi, true, selection, tools)
			if err != nil {
				t.Fatal(err)
			}
			e.bridge, h.entries["s"] = b, e
			end := h.beginConsult(t.Context(), e, b, func(ev agent.Event) { events <- ev })
			defer end()
			if disable == "ask_agent" {
				h.SetMYadeMCP(false)
				if _, err := h.callDesign(t.Context(), e, b, myademcp.DesignCall{Name: "vetd_status", Arguments: json.RawMessage("{}")}); err != nil {
					t.Fatalf("ask_agent disable broke design: %v", err)
				}
				if _, err := h.ask(t.Context(), e, b, myademcp.Request{Agent: agent.Codex, Task: "question"}); err == nil {
					t.Fatal("ask still active")
				}
				return
			}
			done := make(chan error, 1)
			go func() {
				_, err := h.callDesign(t.Context(), e, b, myademcp.DesignCall{Name: "vetd_restore", Arguments: json.RawMessage(`{"version":"v3"}`)})
				done <- err
			}()
			wait := func() agent.Event {
				select {
				case ev := <-events:
					return ev
				case <-time.After(2 * time.Second):
					t.Fatal("missing approval event")
					return agent.Event{}
				}
			}
			id := wait().Approval.ID
			h.SetDesignMCP(nil)
			if wait().WithdrawnApproval != id || h.Respond("s", id, "allow") == nil || <-done == nil || d.calls.Load() != 0 {
				t.Fatal("stale design permission applied")
			}
			go func() {
				_, err := h.ask(t.Context(), e, b, myademcp.Request{Agent: agent.Codex, Task: "question"})
				done <- err
			}()
			id = wait().Approval.ID
			if strings.HasPrefix(id, designPrefix) || h.Respond("s", id, "deny") != nil || <-done == nil {
				t.Fatal("design disable broke ask_agent")
			}
		})
	}
}

type createFixture struct{ *designFixture }

func (d createFixture) DesignTools(cwd string) []myademcp.DesignTool {
	return append(d.designFixture.DesignTools(cwd), myademcp.DesignTool{
		Name: "vetd_create", Description: "new design", InputSchema: json.RawMessage(`{"type":"object"}`),
	})
}
func (d createFixture) CallDesignTool(ctx context.Context, cwd, name string, args json.RawMessage) (json.RawMessage, error) {
	if name == "vetd_create" && myademcp.DesignBinding(ctx) == "old-project" {
		d.binding.Store("bound-project")
		myademcp.SetCreatedDesignBinding(ctx, "bound-project")
		return json.RawMessage(`{"content":[{"type":"text","text":"created"}]}`), nil
	}
	return d.designFixture.CallDesignTool(ctx, cwd, name, args)
}

func TestCreatedDesignDoesNotInheritOtherGrants(t *testing.T) {
	d := createFixture{&designFixture{cwd: t.TempDir()}}
	d.binding.Store("old-project")
	h := NewHost()
	defer h.Close()
	h.SetDesignMCP(d)
	selection, tools := h.designSnapshot(d.cwd)
	start := func(id string, sink agent.Sink) (*entry, func()) {
		e := &entry{cwd: d.cwd, providerID: agent.Pi, selection: selection}
		b, err := h.newBridge(e, agent.Pi, false, selection, tools)
		if err != nil {
			t.Fatal(err)
		}
		e.bridge, h.entries[id] = b, e
		return e, h.beginConsult(t.Context(), e, b, sink)
	}
	approvals := make(chan string, 1)
	other, endOther := start("waiting", func(ev agent.Event) {
		if ev.Approval != nil {
			approvals <- ev.Approval.ID
		}
	})
	defer endOther()
	creator, endCreator := start("creator", func(ev agent.Event) {
		if err := h.Respond("creator", ev.Approval.ID, "allow"); err != nil {
			t.Error(err)
		}
	})
	defer endCreator()
	call := func(e *entry, name, args string) error {
		_, err := h.callDesign(t.Context(), e, e.bridge, myademcp.DesignCall{Name: name, Arguments: json.RawMessage(args)})
		return err
	}
	pending := make(chan error, 1)
	go func() { pending <- call(other, "vetd_restore", `{"version":"v3"}`) }()
	var id string
	select {
	case id = <-approvals:
	case <-time.After(time.Second):
		t.Fatal("restore did not request approval")
	}
	if err := call(creator, "vetd_create", "{}"); err != nil {
		t.Fatal(err)
	}
	if err := call(creator, "vetd_status", "{}"); err != nil {
		t.Fatal("creator could not continue", err)
	}
	if h.Respond("waiting", id, "allow") != nil || <-pending == nil || d.calls.Load() != 1 {
		t.Fatal("another conversation's restore grant followed the new design")
	}
}
