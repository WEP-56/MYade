package app

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
)

func waitCodexRead(t *testing.T, v liveTestUI) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for v.app.historyRead != nil {
		v.Frame()
		if time.Now().After(deadline) {
			t.Fatal("readback did not finish")
		}
		runtime.Gosched()
	}
	v.Frame()
}

func seedCodexThread(t *testing.T, v liveTestUI) data.NativeBinding {
	t.Helper()
	run := v.send(t, "生成图片")
	run.sink(agent.Event{NativeID: "native-thread"})
	run.sink(agent.Event{NativeTurnID: "local"})
	run.sink(agent.Event{Text: "本地回复"})
	run.finish(nil)
	v.Frame()
	c := v.app.activeConversation()
	if c.Native != (data.NativeBinding{Provider: agent.Codex, Cwd: v.root, ID: "native-thread", TurnID: "local"}) {
		t.Fatal("native binding not captured", c.Native)
	}
	return c.Native
}

func TestCodexHistoryReopenRefreshAndViewer(t *testing.T) {
	root := t.TempDir()
	first := newLiveTestUI(t, root)
	binding := seedCodexThread(t, first)
	id := first.app.activeConv.Peek()
	const draft = "保留未发草稿"
	first.app.draft.Set(draft)
	if err := first.app.Close(); err != nil {
		t.Fatal(err)
	}
	first.Close()

	v := newLiveTestUI(t, root)
	defer v.Close()
	a := v.app
	png := testPicture(t)
	calls := make(chan data.NativeBinding, 3)
	a.readNativeHistory = func(_ context.Context, b data.NativeBinding) ([]agent.NativeTurn, error) {
		calls <- b
		turns := []agent.NativeTurn{{ID: b.TurnID, Status: "completed", UserText: "生成图片", AssistantText: "本地回复"}}
		if b.TurnID == "local" {
			turns = append(turns, agent.NativeTurn{ID: "external", Status: "completed", UserText: "生成图片", AssistantText: "桌面端回复", Media: []*agent.Media{{ID: "img", Kind: "image", Data: png}}})
		}
		return turns, nil
	}
	v.click(t, "会话：生成图片")
	waitCodexRead(t, v)
	if len(calls) != 1 || <-calls != binding {
		t.Fatal("wrong native read")
	}
	c := a.activeConversation()
	if c.ID != id || len(c.Messages) != 2 || c.Native.TurnID != "external" || len(v.host.starts) != 0 || a.draft.Peek() != draft {
		t.Fatalf("readback replaced the chat or draft: %+v", c)
	}
	if c.Messages[0].ID == c.Messages[1].ID || finalReply(c.Messages[0].Turn) != "本地回复" || c.Messages[1].Turn.Entries[0].Text != "桌面端回复" {
		t.Fatal("local row lost or external row not appended")
	}
	img := *c.Messages[1].Turn.Entries[1].Media
	v.click(t, "预览图片 "+img.Label)
	awaitViewer(t, v, "图片画布")
	v.Key(0, ui.KeyEscape)
	v.Advance(300 * time.Millisecond)
	v.click(t, "同步 Codex 历史")
	waitCodexRead(t, v)
	if len(calls) != 1 || <-calls != c.Native || len(c.Messages) != 2 || len(v.host.starts) != 0 || a.draft.Peek() != draft {
		t.Fatal("refresh duplicated rows or sent a prompt")
	}
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if len(v.host.starts) != 1 {
		t.Fatal("missing continuation")
	}
	send := v.host.starts[0]
	if send.request.Native != c.Native || send.request.History != nil || send.request.Branch || send.text != draft {
		t.Fatal("continuation did not use native cursor", send.request)
	}
	send.sink(agent.Event{NativeTurnID: "next"})
	send.sink(agent.Event{Text: "继续完成"})
	send.finish(nil)
	v.Frame()
	if c.Native.ID != binding.ID || c.Native.TurnID != "next" {
		t.Fatal("continuation changed thread or lost cursor")
	}
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := New()
	if err := reopened.attachLocal(filepath.Join(root, "sessions.json")); err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	saved := reopened.convByID(id)
	if saved == nil || len(saved.Messages) != 3 || saved.Native != c.Native {
		t.Fatal("lost cursor or rows after restart")
	}
	if raw, err := reopened.readCachedMedia(*saved.Messages[1].Turn.Entries[1].Media); err != nil || !bytes.Equal(raw, png) {
		t.Fatalf("image not durable: %v", err)
	}
}

func TestCodexHistoryMissingAnchorAndPartialTurns(t *testing.T) {
	anchor := agent.NativeTurn{ID: "anchor", Status: "completed"}
	external := agent.NativeTurn{ID: "outside", Status: "completed", UserText: "hello", AssistantText: "approval requested", Media: []*agent.Media{{ID: "raw", Kind: "image", Path: "/other/home/private.png"}}}
	ctx := context.Background()
	for _, turns := range [][]agent.NativeTurn{nil, {external}, {anchor, external, external}, {anchor, {ID: "other", Status: "new-status"}}} {
		out := projectNativeHistory(ctx, data.NativeBinding{Provider: agent.Codex, TurnID: "anchor"}, turns, nil)
		if out.warning == "" || len(out.rows) != 0 || out.cursor != "" {
			t.Fatalf("invalid cursor advanced: %+v", out)
		}
	}
	out := projectNativeHistory(ctx, data.NativeBinding{Provider: agent.Codex, TurnID: "anchor"}, []agent.NativeTurn{anchor, external, {ID: "busy", Status: "inProgress"}}, nil)
	if out.warning == "" || len(out.rows) != 1 || out.cursor != "outside" || out.rows[0].Turn.State != data.TurnDone {
		t.Fatalf("wrong settled prefix: %+v", out)
	}
	entries := out.rows[0].Turn.Entries
	if len(entries) != 2 || entries[0].Kind != data.EntryText || entries[1].Kind != data.EntryNotice || entries[1].Title == "" {
		t.Fatal(entries)
	}
	for _, e := range entries {
		if e.Request != "" || e.Media != nil || len(e.Choices) != 0 || strings.Contains(e.Title, "private.png") {
			t.Fatalf("replayed unsafe content: %+v", e)
		}
	}
}

func TestCodexHistoryStaleSelectionAndFailure(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	a := v.app
	binding := seedCodexThread(t, v)
	c := a.activeConversation()
	id := c.ID
	cancelled := make(chan struct{})
	a.readNativeHistory = func(ctx context.Context, _ data.NativeBinding) ([]agent.NativeTurn, error) {
		<-ctx.Done()
		close(cancelled)
		return []agent.NativeTurn{{ID: "local"}, {ID: "late", Status: "completed"}}, nil
	}
	a.bump(a.convRev)
	v.Frame()
	v.click(t, "同步 Codex 历史")
	if !a.readingNativeHistory(id) {
		t.Fatal("not reading")
	}
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("不要提前发送")
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if len(v.host.starts) != 1 || a.draft.Peek() != "不要提前发送" {
		t.Fatal("draft was sent or lost during read")
	}
	a.startNewSession(c.ProjectID)
	select {
	case <-cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("switch did not cancel read")
	}
	a.readNativeHistory = func(context.Context, data.NativeBinding) ([]agent.NativeTurn, error) {
		return nil, errors.New("PRIVATE ERROR")
	}
	v.click(t, "会话：生成图片")
	waitCodexRead(t, v)
	if a.activeConversation().Native != binding || len(a.activeConversation().Messages) != 1 || len(v.host.starts) != 1 {
		t.Fatal("stale result changed history")
	}
	if len(a.toasts) == 0 || strings.Contains(a.toasts[len(a.toasts)-1].Text, "PRIVATE ERROR") || a.toasts[len(a.toasts)-1].Tone != "warn" {
		t.Fatal(a.toasts)
	}
	c.Native.TurnID = ""
	if a.nativeHistoryTarget() != nil {
		t.Fatal("missing anchor")
	}
	c.Native = binding
	c.Native.Cwd = filepath.Join(v.root, "elsewhere")
	if a.nativeHistoryTarget() != nil {
		t.Fatal("different workspace")
	}
	c.Native = binding
	a.edits[id] = &messageEdit{tail: c.Messages}
	if a.nativeHistoryTarget() != nil {
		t.Fatal("pending edit")
	}
	delete(a.edits, id)
}

type codexDropSpy struct {
	*liveTestHost
	drops []string
}

func (h *codexDropSpy) Drop(id string) { h.drops = append(h.drops, id) }

func TestCodexHistoryReleasesOnlyIdleWriter(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	a := v.app
	seedCodexThread(t, v)
	spy := &codexDropSpy{liveTestHost: v.host}
	a.host = spy
	c := a.activeConversation()
	copyChat := *c
	copyChat.Messages = []data.Message{{Turn: &data.Turn{State: data.TurnRunning}}}
	a.releaseIdleCodex(&copyChat)
	copyChat.Messages[0].Turn = &data.Turn{State: data.TurnDone, Entries: []data.TimelineEntry{{Request: data.RequestPending}}}
	a.releaseIdleCodex(&copyChat)
	a.queued[c.ID] = &queuedPrompt{}
	a.releaseIdleCodex(c)
	delete(a.queued, c.ID)
	a.edits[c.ID] = &messageEdit{}
	a.releaseIdleCodex(c)
	delete(a.edits, c.ID)
	a.handoffs[c.ID] = composerConfig{agent: agent.Pi}
	a.releaseIdleCodex(c)
	delete(a.handoffs, c.ID)
	if len(spy.drops) > 0 {
		t.Fatal("dropped while pending", spy.drops)
	}
	a.draft.Set("draft")
	a.startNewSession(c.ProjectID)
	if len(spy.drops) != 1 || spy.drops[0] != c.ID || a.drafts[c.ID] != "draft" {
		t.Fatal("idle writer retained or draft lost", spy.drops, a.drafts)
	}
}
