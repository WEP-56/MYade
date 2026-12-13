package agent

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

// An isolated stdio app-server fixture. No account, rollout files or model.
func resumeFixture(mode string) int {
	cwd, _ := os.Getwd()
	enc := json.NewEncoder(os.Stdout)
	scan := bufio.NewScanner(os.Stdin)
	type obj = map[string]any
	thread := obj{"id": "thread", "cwd": cwd, "status": obj{"type": "notLoaded"}, "historyMode": "legacy"}
	switch mode {
	case "busy":
		thread["status"] = obj{"type": "active"}
	case "foreign":
		thread["cwd"] = cwd + "-foreign"
	case "paged", "cycle", "wrongTurn":
		thread["historyMode"] = "paginated"
	}
	items := []obj{
		{"type": "userMessage", "id": "u", "content": []obj{{"type": "text", "text": "external prompt"}, {"type": "localImage", "path": "private"}}},
		{"type": "reasoning", "id": "r", "text": "private"},
		{"type": "agentMessage", "id": "a", "text": "first"},
		{"type": "agentMessage", "id": "a", "text": "duplicate"},
		{"type": "agentMessage", "id": "b", "text": "last"},
		{"type": "imageGeneration", "id": "g", "status": "completed", "savedPath": "private", "result": ""},
		{"type": "imageGeneration", "id": "h", "status": "completed", "result": fixtureImage},
	}
	before := obj{"id": "before", "status": "completed"}
	after := obj{"id": "after", "status": "completed", "startedAt": 123}
	usage := func(turn string, total int) {
		_ = enc.Encode(wire{Method: "thread/tokenUsage/updated", Params: raw(obj{"threadId": "thread", "turnId": turn, "tokenUsage": obj{"total": obj{"totalTokens": total}}})})
	}
	checked := false
	for scan.Scan() {
		var m wire
		if json.Unmarshal(scan.Bytes(), &m) != nil {
			return 2
		}
		var p obj
		_ = json.Unmarshal(m.Params, &p)
		r := wire{ID: m.ID, Result: raw(obj{})}
		if strings.HasPrefix(m.Method, "thread/") && p["threadId"] != "thread" {
			return 3
		}
		switch m.Method {
		case "initialize":
		case "initialized":
			continue
		case "thread/read":
			if mode == "missing" {
				r = wire{ID: m.ID, Error: &rpcError{-32600, "thread not loaded: thread"}}
				break
			}
			if p["includeTurns"] == true {
				if !checked || thread["historyMode"] != "legacy" {
					return 4
				}
				after["items"] = items
				thread["turns"] = []obj{before, after}
			}
			checked = true
			r.Result = raw(obj{"thread": thread})
		case "thread/turns/list":
			if !checked || p["sortDirection"] != "desc" || p["itemsView"] != "notLoaded" {
				return 5
			}
			if p["cursor"] == nil {
				r.Result = raw(obj{"data": []obj{after}, "nextCursor": "page2"})
			} else {
				r.Result = raw(obj{"data": []obj{before}})
			}
		case "thread/items/list":
			if p["sortDirection"] != "asc" || p["turnId"] != "after" {
				return 6
			}
			id := "after"
			if mode == "wrongTurn" {
				id = "other"
			}
			var data []obj
			next := "more"
			page := items[:2]
			if p["cursor"] != nil {
				page = items[2:]
				if mode != "cycle" {
					next = ""
				}
			}
			for _, item := range page {
				data = append(data, obj{"turnId": id, "item": item})
			}
			r.Result = raw(obj{"data": data, "nextCursor": next})
		case "thread/resume":
			if mode == "locked" {
				r = wire{ID: m.ID, Error: &rpcError{-32600, "thread thread already has an active writer"}}
				break
			}
			if !checked || p["excludeTurns"] != true || p["approvalPolicy"] != "on-request" || p["approvalsReviewer"] != "user" || p["sandbox"] != "workspace-write" || p["cwd"] != cwd || p["path"] != nil || p["history"] != nil || !strings.Contains(string(m.Params), "mcp_servers.myade") {
				return 7
			}
			if mode == "wrongID" {
				thread["id"] = "foreign"
			}
			if mode == "resume" {
				usage("before", 150)
			}
			r.Result = raw(obj{"thread": thread, "model": "offline", "approvalPolicy": "on-request", "approvalsReviewer": "user", "sandbox": obj{"type": "workspaceWrite", "networkAccess": mode == "unsafe"}})
		case "model/list", "skills/list":
			r.Result = raw(obj{"data": []obj{}})
		case "turn/start":
			if p["threadId"] != "thread" || p["approvalPolicy"] != "on-request" || !strings.Contains(string(m.Params), `"text":"new"`) {
				return 8
			}
			_ = enc.Encode(wire{ID: m.ID, Result: raw(obj{"turn": obj{"id": "new-turn"}})})
			usage("new-turn", 175)
			_ = enc.Encode(wire{Method: "turn/completed", Params: raw(obj{"threadId": "thread", "turn": obj{"id": "new-turn", "status": "completed"}})})
			continue
		default:
			return 9 // includes any accidental thread/start or mutating RPC
		}
		_ = enc.Encode(r)
	}
	return 0
}

func resumeFixtureConfig(t *testing.T, mode string) Config {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return Config{Executable: exe, Cwd: t.TempDir(), NativeID: "thread", MCP: []MCPServer{{Name: "myade", Command: exe}}, env: map[string]string{"MYADE_TEST_PROVIDER": Codex, "MYADE_CODEX_RESUME_FIXTURE": mode}}
}

func TestCodexResumeSameThread(t *testing.T) {
	for _, mode := range []string{"resume", "noUsage"} {
		t.Run(mode, func(t *testing.T) {
			s, err := (codexDriver{}).Open(t.Context(), resumeFixtureConfig(t, mode))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if s.(NativeSession).NativeID() != "thread" {
				t.Fatal("lost native thread ID")
			}
			var turn string
			var delta int64
			err = s.Prompt(t.Context(), "new", func(e Event) {
				if e.NativeTurnID != "" {
					turn = e.NativeTurnID
				}
				if e.Usage != nil {
					delta = e.Recorded.Total
				}
			})
			if err != nil || turn != "new-turn" || mode == "resume" && delta != 25 || mode == "noUsage" && delta != 0 {
				t.Fatalf("turn %q recorded %d: %v", turn, delta, err)
			}
		})
	}
}

func TestCodexResumeFailures(t *testing.T) {
	for mode, want := range map[string]error{"busy": errCodexBusy, "locked": errCodexBusy, "missing": errCodexMissing, "foreign": errCodexMismatch, "wrongID": errCodexMismatch, "unsafe": nil} {
		t.Run(mode, func(t *testing.T) {
			s, err := (codexDriver{}).Open(t.Context(), resumeFixtureConfig(t, mode))
			if s != nil {
				s.Close()
				t.Fatal("unexpected session")
			}
			if err == nil || want != nil && !errors.Is(err, want) || want == nil && !strings.Contains(err.Error(), "权限") {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestCodexReadHistory(t *testing.T) {
	for _, mode := range []string{"legacy", "busy", "paged", "cycle", "wrongTurn", "foreign", "missing", "absent"} {
		t.Run(mode, func(t *testing.T) {
			anchor := "before"
			if mode == "absent" {
				anchor = "not-there"
			}
			rows, err := ReadCodexHistory(t.Context(), resumeFixtureConfig(t, mode), anchor)
			switch mode {
			case "cycle", "wrongTurn", "foreign", "missing", "absent":
				if err == nil || rows != nil {
					t.Fatal("accepted unaligned history")
				}
				return
			}
			if err != nil || len(rows) != 2 || rows[0].ID != anchor {
				t.Fatalf("bad rows: %d, %v", len(rows), err)
			}
			x := rows[1]
			if x.UserText != "external prompt" || x.AssistantText != "first\n\nlast" || x.Status != "completed" || x.StartedAt.Unix() != 123 || x.Usage.Total != 0 || len(x.Media) != 2 || x.Media[0].Error == "" || x.Media[0].Path != "" || len(x.Media[1].Data) == 0 {
				t.Fatal("incorrect public turn projection")
			}
		})
	}
}
