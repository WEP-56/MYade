package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
)

func historyUI(t *testing.T, root, provider, cursor string) liveTestUI {
	t.Helper()
	v := newLiveTestUI(t, root)
	a := v.app
	a.draftAgent.Set(provider)
	first := v.send(t, "同一问题")
	first.sink(agent.Event{NativeID: "session", NativeTurnID: cursor, Text: "原回答"})
	first.finish(nil)
	v.Frame()
	if a.activeConversation().Native.TurnID != cursor {
		t.Fatal("did not capture local cursor")
	}
	return v
}

func TestNativeHistoryRefreshCrossProviderRestart(t *testing.T) {
	for _, provider := range []string{agent.Claude, agent.Pi, agent.OpenCode} {
		t.Run(provider, func(t *testing.T) {
			root := t.TempDir()
			first := historyUI(t, root, provider, "local")
			id := first.app.activeConv.Peek()
			first.app.draft.Set("待发草稿")
			if err := first.app.Close(); err != nil {
				t.Fatal(err)
			}
			first.Close()
			name := first.app.agentName(provider)
			read := func(ctx context.Context, b data.NativeBinding) ([]agent.NativeTurn, error) {
				if b.Provider != provider || b.ID != "session" || b.Cwd != root {
					return nil, errors.New("wrong binding")
				}
				rows := []agent.NativeTurn{{ID: b.TurnID, Status: "completed"}}
				if b.TurnID == "local" {
					rows = append(rows, agent.NativeTurn{ID: "external", Status: "completed", UserText: "同一问题", AssistantText: "外部回答"})
				}
				return rows, nil
			}
			for i := range 2 {
				v := newLiveTestUI(t, root)
				a := v.app
				a.readNativeHistory = read
				v.click(t, "会话：同一问题")
				waitCodexRead(t, v)
				v.click(t, "同步 "+name+" 历史")
				waitCodexRead(t, v)
				c := a.activeConversation()
				if c.ID != id || c.Native.TurnID != "external" || len(c.Messages) != 2 || len(v.host.starts) != 0 || a.draft.Peek() != "待发草稿" {
					t.Fatal("bad refresh/restart", i, c.Native, len(c.Messages))
				}
				m := lastMessage(c)
				if m.AgentID != provider || m.Timestamp != "来自 "+name || m.Content != "同一问题" || finalReply(m.Turn) != "外部回答" || m.Turn.Entries[0].Request != "" {
					t.Fatal("incorrect external row", m)
				}
				if i == 1 {
					if err := v.Focus("会话内容"); err != nil {
						t.Fatal(err)
					}
					v.Key(0, ui.KeyEnter)
					v.Frame()
					if len(v.host.starts) != 1 {
						t.Fatal("not sent")
					}
					send := v.host.starts[0]
					if send.request.Native != c.Native || send.request.History != nil || send.request.Prompting == nil || send.text != "待发草稿" {
						t.Fatal("not a native continuation")
					}
					send.request.Prompting()
					v.Frame()
					if c.Native.TurnID != "" {
						t.Fatal("stale cursor left armed")
					}
					send.sink(agent.Event{NativeTurnID: "new", Text: "已继续"})
					send.finish(nil)
					v.Frame()
					if c.Native.TurnID != "new" {
						t.Fatal("missing next anchor")
					}
				}
				if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
					t.Fatal(v.Untracked(), v.StaticEffects())
				}
				if err := a.Close(); err != nil {
					t.Fatal(err)
				}
				v.Close()
			}
		})
	}
}

func TestNativeHistoryNoCursorAndUnsupportedArePassive(t *testing.T) {
	for _, provider := range []string{agent.Claude, agent.Pi, agent.OpenCode, agent.Antigravity} {
		t.Run(provider, func(t *testing.T) {
			v := historyUI(t, t.TempDir(), provider, "")
			defer v.Close()
			a := v.app
			if provider == agent.Antigravity {
				a.activeConversation().Native.TurnID = "untrusted"
			}
			a.readNativeHistory = func(context.Context, data.NativeBinding) ([]agent.NativeTurn, error) {
				t.Error("reader started without a safe cursor")
				return nil, nil
			}
			a.bump(a.convRev)
			v.Frame()
			n := len(a.toasts)
			v.click(t, "会话：同一问题")
			if a.historyRead != nil || len(a.toasts) != n {
				t.Fatal("unexpected automatic action")
			}
			v.click(t, a.agentName(provider)+" 历史同步说明")
			if len(a.toasts) <= n || len(v.host.starts) != 1 {
				t.Fatal("missing explanation or started a session")
			}
			if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
				t.Fatal(v.Untracked(), v.StaticEffects())
			}
		})
	}
}

func TestNativeHistoryBusyFailedRetryAndSettled(t *testing.T) {
	v := historyUI(t, t.TempDir(), agent.OpenCode, "local")
	defer v.Close()
	a := v.app
	c := a.activeConversation()
	refresh := func(status string) {
		a.readNativeHistory = func(_ context.Context, b data.NativeBinding) ([]agent.NativeTurn, error) {
			if status == "error" {
				return nil, errors.New("private payload")
			}
			return []agent.NativeTurn{{ID: b.TurnID, Status: "completed"}, {ID: "outside", Status: status, UserText: "外部", AssistantText: "完成"}}, nil
		}
		a.bump(a.convRev)
		v.Frame()
		v.click(t, "同步 OpenCode 历史")
		waitCodexRead(t, v)
	}
	refresh("incomplete")
	if len(c.Messages) != 1 || c.Native.TurnID != "local" || a.historyBusy[c.ID].ID != "" {
		t.Fatal("incomplete turn became live or advanced cursor")
	}
	refresh("inProgress")
	refresh("error")
	if len(c.Messages) != 1 || c.Native.TurnID != "local" || a.historyBusy[c.ID] != c.Native {
		t.Fatal("lost busy guard")
	}
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("不要丢草稿")
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if a.draft.Peek() != "不要丢草稿" || len(v.host.starts) != 1 {
		t.Fatal("sent while busy")
	}
	refresh("completed")
	if len(c.Messages) != 2 || c.Native.TurnID != "outside" || a.historyBusy[c.ID].ID != "" {
		t.Fatal("did not settle")
	}
}

func TestNativeHistoryRejectsStaleConfig(t *testing.T) {
	v := historyUI(t, t.TempDir(), agent.Pi, "local")
	defer v.Close()
	a := v.app
	c := a.activeConversation()
	release := make(chan struct{})
	a.readNativeHistory = func(ctx context.Context, b data.NativeBinding) ([]agent.NativeTurn, error) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
		}
		return []agent.NativeTurn{{ID: "local"}, {ID: "late", Status: "completed"}}, nil
	}
	a.bump(a.convRev)
	v.Frame()
	v.click(t, "同步 Pi 历史")
	c.Model = "new-model"
	a.bump(a.convRev)
	close(release)
	waitCodexRead(t, v)
	if len(c.Messages) != 1 || c.Native.TurnID != "local" || c.Model != "new-model" {
		t.Fatal("stale snapshot applied")
	}
}

// Exercise the actual host reader and disk format through the sidebar, not
// just the UI's injected projection seam. Both paths are disposable fixtures.
func TestNativeHistoryPiHostSelection(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PI_CODING_AGENT_DIR", dir)
	t.Setenv("MYADE_PI_PATH", filepath.Join(dir, "must-not-resolve"))
	const stamp = "2026-12-13T12-03-00-743Z"
	const sid = "568477db-827f-7ca3-b470-a8234fd39c50"
	safe := strings.NewReplacer("/", "-", ":", "-", "\\", "-").Replace(strings.TrimPrefix(filepath.ToSlash(root), "/"))
	file := filepath.Join(dir, "sessions", "--"+safe+"--", stamp+"_"+sid+".jsonl")
	sum := sha256.Sum256([]byte(file))
	prefix := fmt.Sprintf("%s.%x.", stamp, sum[:16])
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"type":"session","version":3,"id":"%s","cwd":%q}
{"type":"message","id":"00000001","parentId":null,"message":{"role":"user","content":"本地问题"}}
{"type":"message","id":"00000002","parentId":"00000001","message":{"role":"assistant","content":"本地回复","stopReason":"stop"}}
{"type":"message","id":"00000003","parentId":"00000002","message":{"role":"user","content":"外部问题"}}
{"type":"message","id":"00000004","parentId":"00000003","message":{"role":"assistant","content":"外部回复","stopReason":"stop"}}
`, sid, root)
	if err := os.WriteFile(file, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	v := newLiveTestUI(t, root)
	defer v.Close()
	a := v.app
	a.draftAgent.Set(agent.Pi)
	run := v.send(t, "本地问题")
	run.sink(agent.Event{NativeID: sid, NativeTurnID: prefix + "00000001", Text: "本地回复"})
	run.finish(nil)
	v.Frame()
	a.readNativeHistory = v.host.ReadNativeHistory
	a.startNewSession(a.activeConversation().ProjectID)
	v.Frame()
	v.click(t, "会话：本地问题")
	waitCodexRead(t, v)
	v.click(t, "同步 Pi 历史")
	waitCodexRead(t, v)
	c := a.activeConversation()
	if c.Native.TurnID != prefix+"00000003" || len(c.Messages) != 2 || lastMessage(c).Content != "外部问题" || finalReply(lastMessage(c).Turn) != "外部回复" || len(v.host.starts) != 1 {
		t.Fatal(c.Native, a.toasts)
	}
	if saved, err := os.ReadFile(file); err != nil || string(saved) != body {
		t.Fatal("provider file mutated", err)
	}
}

func TestNativeHistoryGuardedHeaderAndQuietFailure(t *testing.T) {
	v := historyUI(t, t.TempDir(), agent.Pi, "local")
	defer v.Close()
	a := v.app
	c := a.activeConversation()
	a.readNativeHistory = func(context.Context, data.NativeBinding) ([]agent.NativeTurn, error) {
		return nil, errors.New("offline")
	}
	checkHidden := func() {
		t.Helper()
		a.bump(a.convRev)
		v.Frame()
		for _, label := range []string{"同步 Pi 历史", "Pi 历史同步说明"} {
			if _, ok := v.Find(label); ok {
				t.Fatalf("unexpected button %s", label)
			}
		}
	}
	c.Native.Cwd = filepath.Join(v.root, "other")
	checkHidden()
	c.Native.Cwd = v.root
	old := lastMessage(c).Turn
	lastMessage(c).Turn = &data.Turn{State: data.TurnRunning}
	checkHidden()
	lastMessage(c).Turn = old
	a.bump(a.convRev)
	v.Frame()
	n := len(a.toasts)
	a.syncNativeHistory(false)
	waitCodexRead(t, v)
	if len(a.toasts) != n {
		t.Fatal("automatic failure interrupted the user")
	}
	v.click(t, "同步 Pi 历史")
	waitCodexRead(t, v)
	if len(a.toasts) <= n || a.toasts[len(a.toasts)-1].Tone != "warn" {
		t.Fatal("manual failure was hidden")
	}
}
