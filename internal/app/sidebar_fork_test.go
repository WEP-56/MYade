package app

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
)

func TestSidebarForkTargetsClickedSession(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	const fork = "从最近完成的回复分支"
	right := func() {
		t.Helper()
		if err := v.RightClick("会话：分析目标"); err != nil {
			t.Fatal(err)
		}
		v.Frame()
	}
	first := v.send(t, "分析目标")
	first.sink(agent.Event{Text: "已完成的内容"})
	first.finish(nil)
	v.Frame()
	failed := v.send(t, "不应带入的失败回合")
	right()
	v.checkDisabled(t, true, fork)
	v.Key(0, ui.KeyEscape)
	v.Frame()
	failed.finish(errors.New("发送失败"))
	v.Frame()
	v.Key(ui.Ctrl, ui.KeyN)
	v.Frame()
	other := v.send(t, "另一个会话")
	other.finish(nil)
	v.Frame()
	a.draft.Set("保留的输入")
	v.Frame()
	right()
	v.checkDisabled(t, false, fork)
	v.capture(t, "sidebar-fork")
	v.click(t, fork)
	branch := a.activeConversation()
	if len(a.convs) != 3 || len(v.host.starts) != 3 || branch == nil || branch.Title != "分支 · 分析目标" ||
		len(branch.Messages) != 1 || branch.Messages[0].Content != "分析目标" || len(a.convByID(first.id).Messages) != 2 ||
		a.draft.Peek() != "" || a.drafts[other.id] != "保留的输入" {
		t.Fatalf("wrong branch or draft: %#v", branch)
	}
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := newLiveTestUI(t, v.root)
	if c := reopened.app.convByID(branch.ID); c == nil || len(c.Messages) != 1 || c.Messages[0].Content != "分析目标" {
		t.Fatal("branch did not persist")
	}
}
