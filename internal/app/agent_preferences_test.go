package app

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/agenthost"
	"myade/internal/data"
)

func TestAgentPreferencesRestartAndRecovery(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "ui-state.json"), []byte(`{"Version":1,"Agent":"codex","Model":"previous"}`), 0600); err != nil {
		t.Fatal(err)
	}
	v := newLiveTestUI(t, root)
	defer v.Close()
	a := v.app
	if len(a.enabledAgents()) != len(a.agents) || a.draftModel.Peek() != "previous" {
		t.Fatal("legacy opt-in changed")
	}
	staged := a.enabledAgentSet()
	clear(staged)
	if !a.agentEnabled(agent.Codex) {
		t.Fatal("staged switch applied too early")
	}
	a.draft.Set("未发送正文")
	a.permission.Set(data.PermissionAuto)
	a.setEnabledAgents(staged)
	v.Frame()
	v.visible(t, "管理 Agent", true)
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if a.canCreateSession() || len(v.host.starts) != 0 || a.draft.Peek() != "未发送正文" || a.permission.Peek() != data.PermissionSupervised || a.draftAgent.Peek() != "" {
		t.Fatal("unsafe empty selection")
	}
	if err := a.FlushPreferences(); err != nil {
		t.Fatal(err)
	}
	state := readPersonal(t, root)
	if len(state.DisabledAgents) != len(a.agents) {
		t.Fatal(state.DisabledAgents)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	restored := newLiveTestUI(t, root)
	defer restored.Close()
	a = restored.app
	if len(a.enabledAgents()) != 0 || a.draftAgent.Peek() != "" || a.draft.Peek() != "未发送正文" {
		t.Fatal("zero-enabled settings lost")
	}
	restored.click(t, "管理 Agent")
	restored.checkDisabled(t, true, "检查 Codex")
	restored.click(t, "启用 Codex")
	restored.checkDisabled(t, false, "检查 Codex")
	restored.click(t, "关闭设置")
	if !maps.Equal(a.enabledAgentSet(), map[string]bool{agent.Codex: true}) || a.draftAgent.Peek() != agent.Codex || a.draftModel.Peek() != "default" {
		t.Fatal(a.enabledAgentSet())
	}
	restored.click(t, "选择 Agent、模型与思考强度")
	waitProbe(t, restored)
	restored.visible(t, "Claude", false)
	restored.visible(t, "Codex", true)
	if len(restored.Untracked()) != 0 || len(restored.StaticEffects()) != 0 {
		t.Fatal(restored.Untracked(), restored.StaticEffects())
	}
}

func TestAgentDisableInFlightAndHandoff(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	a := v.app
	run := v.send(t, "运行中的会话")
	run.sink(agent.Event{NativeID: "native", NativeTurnID: "turn", Text: "保留原文"})
	v.Frame()
	a.draft.Set("待发内容")
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Key(0, ui.KeyEnter)
	v.Frame()
	a.toggleQueue(a.pendingPrompt())
	a.setEnabledAgents(map[string]bool{agent.Pi: true})
	v.Frame()
	if a.runningTurn() == nil || len(v.host.cancels) != 0 || a.pendingPrompt() == nil || a.pendingPrompt().after {
		t.Fatal("interrupted running turn or lost queued content")
	}
	run.finish(nil)
	v.Frame()
	if len(v.host.starts) != 1 || a.runningTurn() != nil || a.pendingPrompt() == nil || a.pendingPrompt().Text != "待发内容" {
		t.Fatal("queue auto-dispatched after disable")
	}
	c := a.activeConversation()
	if c.AgentID != agent.Codex || finalReply(lastMessage(c).Turn) != "保留原文" {
		t.Fatal("lost disabled history")
	}
	a.readNativeHistory = func(context.Context, data.NativeBinding) ([]agent.NativeTurn, error) {
		t.Error("disabled history probe")
		return nil, nil
	}
	a.inspectLocalAgent = func(context.Context, string) agent.Installation {
		t.Error("disabled inspection")
		return agent.Installation{}
	}
	a.inspectAgent(agent.Codex)
	a.syncNativeHistory(true)
	a.probeModels()
	a.chooseAgent(agent.Claude)
	a.draft.Set("手动切换")
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if len(v.host.starts) != 1 || a.draft.Peek() != "手动切换" || a.handoffPending() || a.readingNativeHistory(run.id) || a.modelProbe().loading {
		t.Fatal("disabled operation accepted")
	}
	a.chooseAgent(agent.Pi)
	waitProbe(t, v)
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if len(v.host.starts) != 2 || v.host.starts[1].provider != agent.Pi || v.host.starts[1].request.From != agent.Codex {
		t.Fatal("explicit handoff was blocked")
	}
	v.host.starts[1].finish(errors.New("fixture"))
	v.Frame()
}

func TestAgentStartupSelection(t *testing.T) {
	for _, zero := range []bool{true, false} {
		a := New()
		var checked, catalogs atomic.Int32
		host := &liveTestHost{Host: agenthost.NewHost(), catalogRead: func(ctx context.Context, id string) (agent.Catalog, error) {
			if id != agent.Pi || zero {
				t.Errorf("unexpected catalog: %s", id)
			}
			catalogs.Add(1)
			return agent.Catalog{Models: []agent.Model{{ID: "model"}}}, nil
		}}
		a.bindHost(host)
		a.setEnabledAgents(map[string]bool{agent.Pi: !zero})
		a.inspectLocalAgent = func(ctx context.Context, id string) agent.Installation {
			if id != agent.Pi || zero {
				t.Errorf("unexpected inspect: %s", id)
			}
			checked.Add(1)
			return agent.Installation{}
		}
		a.starting.Set(true)
		tt := ui.NewTester(a.View, 1100, 720)
		for until := time.Now().Add(3 * time.Second); a.starting.Peek() && time.Now().Before(until); {
			runtime.Gosched()
			tt.Frame()
		}
		want := int32(1)
		if zero {
			want = 0
		}
		if a.starting.Peek() || checked.Load() != want || catalogs.Load() != want || len(tt.Untracked()) != 0 {
			t.Fatal("unexpected sync", zero, checked.Load(), catalogs.Load(), tt.Untracked())
		}
		tt.Close()
		_ = a.Close()
	}
}

func TestAgentDisableCancelsProbe(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	ready, done := make(chan struct{}), make(chan struct{})
	v.host.catalogRead = func(ctx context.Context, _ string) (agent.Catalog, error) {
		close(ready)
		<-ctx.Done()
		close(done)
		return agent.Catalog{}, ctx.Err()
	}
	a := v.app
	a.probeModels()
	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		t.Fatal("did not start")
	}
	a.setEnabledAgents(nil)
	a.setEnabledAgents(map[string]bool{agent.Codex: true})
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("stale probe did not stop")
	}
	v.Frame()
	if p := a.modelProbe(); p.loading || p.problem != "" {
		t.Fatal("old callback applied")
	}
}
