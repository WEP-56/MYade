package app

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/transfer"
	"myade/internal/agent"
	"myade/internal/data"
)

func TestForkCompletedReply(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	first := v.send(t, "请给我两个方案")
	first.sink(agent.Event{NativeID: "original", NativeTurnID: "t1", Text: "方案甲和方案乙"})
	first.finish(nil)
	v.Frame()
	const action = "从此分支：请给我两个方案"
	v.checkDisabled(t, false, action)
	point := a.activeConversation().Messages[0].ID
	second := v.send(t, "选择甲")
	v.checkDisabled(t, true, action)
	a.forkConversation(first.id, point)
	if len(a.convs) != 1 {
		t.Fatal("branched while running")
	}
	second.sink(agent.Event{Text: "细化甲"})
	second.finish(nil)
	v.Frame()
	v.checkDisabled(t, false, action)
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("保留这份草稿")
	v.Frame()
	v.capture(t, "conversation-fork-action")
	v.clickReplyAction(t, action)
	c := a.activeConversation()
	if c == nil || c.ID == first.id || c.ProjectID != a.convByID(first.id).ProjectID || c.Title != "分支 · 请给我两个方案" ||
		len(c.Messages) != 1 || c.Messages[0].ID != point || len(v.host.starts) != 2 || a.draft.Peek() != "" {
		t.Fatalf("unexpected fork: %#v", c)
	}
	a.forkConversation(first.id, point)
	if len(a.convs) != 2 {
		t.Fatal("stale click created another fork")
	}
	if next := a.forkTitle(c.ProjectID, "请给我两个方案"); next != "分支 2 · 请给我两个方案" {
		t.Fatal(next)
	}
	v.capture(t, "conversation-fork")
	third := v.send(t, "选择乙")
	if !third.request.Branch || third.request.Native.ID != "" || third.id != c.ID || third.provider != first.provider || third.request.History == nil || third.request.From != "" || len(third.request.Attachments) > 0 {
		t.Fatalf("wrong fork start: %#v", third)
	}
	prefix := third.request.History()
	if !strings.Contains(prefix, "<branch-context>") || strings.Contains(prefix, "chat-history-summary") || !strings.Contains(prefix, "请给我两个方案") || !strings.Contains(prefix, "方案甲和方案乙") ||
		strings.Contains(prefix, "选择甲") || strings.Contains(prefix, "细化甲") || strings.Contains(prefix, "选择乙") || strings.Contains(prefix, "保留这份草稿") {
		t.Fatal(prefix)
	}
	third.request.Opened()
	third.sink(agent.Event{NativeID: "copy"})
	third.finish(nil)
	v.Frame()
	v.click(t, "会话：请给我两个方案")
	if a.activeConv.Peek() != first.id || a.draft.Peek() != "保留这份草稿" || lastMessage(a.activeConversation()).Content != "选择甲" {
		t.Fatal("source or its parked draft changed")
	}
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := newLiveTestUI(t, v.root)
	reopened.click(t, "会话：分支 · 请给我两个方案")
	b := reopened.app
	if len(b.convs) != 2 || b.activeConversation().Native.ID != "copy" || b.activeConversation().BranchPending || b.convByID(first.id).Native.ID != "original" || b.activeConv.Peek() != third.id || lastMessage(b.activeConversation()).Content != "选择乙" || lastMessage(b.convByID(first.id)).Content != "选择甲" {
		t.Fatal("branch history failed to persist independently")
	}
}

func TestForkClipboardLifetime(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	paste(t, v, transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, testPicture(t)))))
	run := v.send(t, "分析图片")
	run.finish(nil)
	v.Frame()
	path := v.app.activeConversation().Messages[0].Attachments[0].Path
	v.clickReplyAction(t, "从此分支：分析图片")
	if v.app.activeConversation().Messages[0].Attachments[0].Path != path || len(v.app.attachments) > 0 {
		t.Fatal("picture missing or attached again to draft")
	}
	for i, title := range []string{"分析图片", "分支 · 分析图片"} {
		if err := v.RightClick("会话：" + title); err != nil {
			t.Fatal(err)
		}
		v.Frame()
		v.click(t, "删除会话")
		v.click(t, "确认删除会话")
		if _, err := os.Stat(path); (i == 0 && err != nil) || (i == 1 && !os.IsNotExist(err)) {
			t.Fatalf("wrong picture lifetime after deleting %q: %v", title, err)
		}
	}
}

func TestForkSnapshotIsolation(t *testing.T) {
	entry := data.TimelineEntry{
		ID: "q", Kind: data.EntryQuestion, Request: data.RequestPending, Secret: true, Prefill: "secret",
		Answer: "secret", FollowUp: "group", Choices: []data.TimelineChoice{{Label: "ok"}},
		Card: &data.CardDetail{Items: []data.CardItem{{Label: "item"}}},
	}
	m := data.Message{ID: "one", Role: "user", AgentID: "codex", Content: "start", Attachments: []data.Attachment{{Label: "file"}},
		Turn: &data.Turn{State: data.TurnDone, Entries: []data.TimelineEntry{entry}}}
	source := data.Conversation{
		ID: "old", AgentID: "claude-code", Model: "other", PermissionMode: data.PermissionAuto, Pinned: true,
		Messages: []data.Message{m, {Content: "later"}}, RpcLog: []data.RpcPacket{{}}, Diffs: []data.DiffFile{{}},
		CanvasItems:   []data.CanvasItem{{Title: "canvas", Swatches: []string{"red"}}},
		CanvasStrokes: []data.CanvasStroke{{Points: []data.StrokePoint{{X: 1}}}},
	}
	c := forkSnapshot(&source, 0)
	e := &c.Messages[0].Turn.Entries[0]
	if c.ID != "" || c.Pinned || len(c.Diffs)+len(c.RpcLog) > 0 || c.AgentID != "codex" || c.Model != "default" || c.PermissionMode != data.PermissionSupervised ||
		e.Request != data.RequestExpired || e.FollowUp != "" || e.Prefill != "" || e.Answer == "secret" {
		t.Fatalf("leaked source state: %#v, %#v", c, e)
	}
	if prefix := historyPrefix(c, c.AgentID, "/project"); strings.Contains(prefix, "secret") || strings.Contains(prefix, "canvas") || strings.Contains(prefix, "later") {
		t.Fatal(prefix)
	}
	e.Choices[0].Label, e.Card.Items[0].Label = "changed", "changed"
	c.Messages[0].Attachments[0].Label = "changed"
	c.CanvasItems[0].Swatches[0] = "blue"
	c.CanvasStrokes[0].Points[0].X = 2
	if m.Turn.Entries[0].Request != data.RequestPending || entry.Choices[0].Label != "ok" || entry.Card.Items[0].Label != "item" ||
		m.Attachments[0].Label != "file" || source.CanvasItems[0].Swatches[0] != "red" || source.CanvasStrokes[0].Points[0].X != 1 {
		t.Fatal("shared mutable source state")
	}
}

func TestForkRejectsInvalidSource(t *testing.T) {
	a := New()
	a.projects = []data.Project{{ID: "workspace"}}
	a.convs = []data.Conversation{{ID: "source", ProjectID: "workspace", Archived: true,
		Messages: []data.Message{{ID: "point", Role: "user", Turn: &data.Turn{State: data.TurnDone}}}}}
	a.activeConv.Set("source")
	a.forkConversation("source", "point")
	a.convs[0].Archived = false
	a.projects[0].Hidden = true
	a.forkConversation("source", "point")
	a.projects[0].Hidden = false
	a.forkConversation("source", "missing")
	a.convs[0].Messages[0].Turn.State = data.TurnFailed
	a.forkConversation("source", "point")
	if len(a.convs) != 1 || a.activeConv.Peek() != "source" {
		t.Fatal("an unavailable source was copied")
	}
}
