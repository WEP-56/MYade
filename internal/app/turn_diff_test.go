package app

import (
	"strings"
	"testing"
	"time"

	"myade/internal/agent"
	"myade/internal/workspace"
)

func TestTurnDiffCardAndReview(t *testing.T) {
	root := t.TempDir()
	v := newLiveTestUI(t, root)
	run := v.send(t, "调整工作区主题")
	run.sink(agent.Event{Text: "已经完成，调整了两个文件。"})
	v.Frame()
	v.visible(t, "查看变更", false)
	run.request.Diff(&workspace.TurnDiff{Files: []workspace.TurnFile{
		{Path: "src/theme.go", Added: 1, Deleted: 1, Code: "@@ -1 +1 @@\n-oldTheme\n+newTheme\n"},
		{Path: "notes.md", Added: 2, Code: "@@ -0,0 +1,2 @@\n+first\n+second\n"},
	}})
	run.finish(nil)
	v.Frame()
	v.visible(t, "已更改 2 个文件", true)
	v.visible(t, "+3", true)
	v.visible(t, "−1", true)
	check := func(v liveTestUI) {
		v.click(t, "查看变更")
		v.Advance(350 * time.Millisecond)
		v.visible(t, "本轮变更 · 只读快照", true)
		v.visible(t, "+newTheme", true)
		v.visible(t, "+first", false)
		v.visible(t, "提交暂存内容", false)
		v.capture(t, "turn-diff-review")
		v.click(t, "展开本轮差异 notes.md")
		v.visible(t, "+first", true)
		v.click(t, "收起本轮差异 src/theme.go")
		v.visible(t, "+newTheme", false)
		v.click(t, "查看本轮差异 notes.md")
		v.visible(t, "+first", true)
		v.visible(t, "+newTheme", false)
		v.click(t, "查看变更")
		v.visible(t, "+newTheme", true)
		v.visible(t, "+first", false)
		v.click(t, "工作区变更")
		v.visible(t, "本轮变更 · 只读快照", false)
		v.visible(t, "提交暂存内容", true)
		if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
			t.Fatal(v.Untracked(), v.StaticEffects())
		}
	}
	check(v)
	if err := v.app.Close(); err != nil {
		t.Fatal(err)
	}
	restored := newLiveTestUI(t, root)
	restored.click(t, "会话：调整工作区主题")
	check(restored)
	next := restored.send(t, "下一轮")
	if next.request.History != nil || strings.Contains(next.text, "newTheme") {
		t.Fatal("local diff leaked into handoff")
	}
	next.finish(nil)
	restored.Frame()
	if len(lastMessage(restored.app.activeConversation()).Turn.Entries) != 0 {
		t.Fatal("no-change turn got a card")
	}
}

func TestTurnDiffOverflowAndSessionScope(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	run := v.send(t, "新增四个文件")
	run.request.Diff(&workspace.TurnDiff{Files: []workspace.TurnFile{
		{Path: "first.go", Added: 1, Code: "+one"},
		{Path: "second.go", Added: 1, Code: "+two"},
		{Path: "third.go", Added: 1, Code: "+three"},
		{Path: "fourth.go", Added: 1, Code: "+four"},
	}})
	run.finish(nil)
	v.Frame()
	v.visible(t, "另有 1 个文件", true)
	v.visible(t, "fourth.go", false)
	v.click(t, "查看全部本轮差异")
	v.Advance(350 * time.Millisecond)
	v.visible(t, "fourth.go", true)
	v.click(t, "展开本轮差异 fourth.go")
	v.visible(t, "+four", true)
	v.app.activeConv.Set("")
	v.Frame()
	v.visible(t, "本轮变更 · 只读快照", false)
	v.visible(t, "+four", false)
}
