package app

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
)

type editTestHost struct {
	*liveTestHost
	drops []string
}

func (h *editTestHost) Drop(id string) { h.drops = append(h.drops, id); h.Host.Drop(id) }

func editPicture(t *testing.T, v liveTestUI) data.Attachment {
	t.Helper()
	paste(t, v, transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, testPicture(t)))))
	return v.app.attachments[len(v.app.attachments)-1]
}

func TestEditLastTurnUndoAndReplace(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	host := &editTestHost{liveTestHost: v.host}
	a.host = host
	first := v.send(t, "保留的前文")
	first.sink(agent.Event{NativeID: "original"})
	first.sink(agent.Event{Text: "保留的回答"})
	first.finish(nil)
	v.Frame()
	original := editPicture(t, v)
	second := v.send(t, "重新排版")
	v.visible(t, "撤回并编辑消息", false)
	second.sink(agent.Event{Text: "将被取代的回复"})
	second.finish(nil)
	v.Frame()
	v.Advance(350 * time.Millisecond)
	v.visible(t, "将被取代的回复", true)
	prev := lastMessage(a.activeConversation()).ID

	draft := editPicture(t, v)
	v.Type("下一步草稿")
	v.Frame()
	v.click(t, "撤回并编辑消息")
	if !v.Focused("取消重新编辑") {
		t.Fatal("confirmation did not default to cancel")
	}
	v.visible(t, "不会回滚本地文件", true)
	v.capture(t, "edit-confirm")
	v.Key(0, ui.KeyEscape)
	v.Frame()
	if a.draft.Peek() != "下一步草稿" || a.attachments[0] != draft || len(a.activeConversation().Messages) != 2 {
		t.Fatal("cancel lost draft or turn")
	}

	v.click(t, "撤回并编辑消息")
	v.click(t, "确认重新编辑")
	v.visible(t, "将被取代的回复", false)
	v.visible(t, "已回退 1 轮", true)
	v.visible(t, "撤回并编辑消息", false)
	if !v.Focused("会话内容") || a.draft.Peek() != "重新排版" || len(a.attachments) != 1 || a.attachments[0] != original || len(a.activeConversation().Messages) != 1 {
		t.Fatal("rewind did not restore input, focus and attachment")
	}
	v.capture(t, "edit-draft")
	v.click(t, "移除附件："+original.Label)
	for _, f := range []data.Attachment{original, draft} {
		if _, err := os.Stat(f.Path); err != nil {
			t.Fatal("undo lost an image", err)
		}
	}
	v.Key(ui.Ctrl, ui.KeyN)
	v.Frame()
	v.click(t, "会话：保留的前文")
	v.click(t, "放回原处")
	if a.activeConversation().Native.ID != "original" || lastMessage(a.activeConversation()).ID != prev || a.draft.Peek() != "下一步草稿" || len(a.attachments) != 1 || a.attachments[0] != draft || len(host.drops) != 0 || len(host.starts) != 2 {
		t.Fatal("undo did not restore the old draft and transcript without sending")
	}
	v.visible(t, "将被取代的回复", true)

	v.click(t, "撤回并编辑消息")
	v.click(t, "确认重新编辑")
	v.Key(ui.Cmd, ui.KeyA)
	v.Type("重做排版")
	v.Frame()
	v.click(t, "重发消息")
	if len(host.drops) != 1 || host.drops[0] != first.id || len(host.starts) != 3 {
		t.Fatal("resend reused a stale host or opened more than one turn")
	}
	replacement := host.starts[2]
	if a.activeConversation().Native.ID != "" || !replacement.request.Branch || replacement.request.Native.ID != "" || replacement.id != first.id || replacement.text != "重做排版" || len(replacement.request.Attachments) != 1 || replacement.request.Attachments[0].Path != original.Path {
		t.Fatal("wrong replacement turn")
	}
	history := replacement.request.History()
	if !strings.Contains(history, "保留的前文") || !strings.Contains(history, "保留的回答") || strings.Contains(history, "重新排版") || strings.Contains(history, "将被取代的回复") {
		t.Fatal("wrong history", history)
	}
	if len(a.activeConversation().Messages) != 2 || a.draft.Peek() != "下一步草稿" || a.attachments[0] != draft || len(a.edits) != 0 {
		t.Fatal("resend lost draft or retained undo")
	}
	replacement.finish(nil)
	v.Frame()
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
}

func TestEditArchiveAndRestartRestoresCommittedTurn(t *testing.T) {
	root := t.TempDir()
	v := newLiveTestUI(t, root)
	file := editPicture(t, v)
	run := v.send(t, "归档中的原文")
	run.sink(agent.Event{Text: "归档中的回复"})
	run.finish(nil)
	v.Frame()
	v.click(t, "撤回并编辑消息")
	v.click(t, "确认重新编辑")
	v.click(t, "移除附件："+file.Label)
	v.Key(ui.Ctrl|ui.Shift, ui.KeyA)
	v.Frame()
	v.Key(ui.Ctrl, ui.KeyComma)
	v.Frame()
	v.click(t, "归档")
	v.click(t, "查看归档会话：归档中的原文")
	v.visible(t, "归档中的回复", true)
	v.visible(t, "撤回并编辑消息", false)
	v.click(t, "恢复当前会话")
	v.visible(t, "放回原处", true)
	if err := v.app.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file.Path); err != nil {
		t.Fatal("close swept committed image", err)
	}
	reopened := newLiveTestUI(t, root)
	reopened.click(t, "会话：归档中的原文")
	reopened.visible(t, "归档中的回复", true)
	if len(reopened.app.activeConversation().Messages) != 1 || len(reopened.host.starts) != 0 || reopened.app.draft.Peek() != "" {
		t.Fatal("restart lost committed transcript or sent edit")
	}
}

func TestEditRetryAndDelete(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	picture := editPicture(t, v)
	run := v.send(t, "原始请求")
	run.finish(errors.New("失败"))
	v.Frame()
	v.click(t, "重试本轮")
	v.host.starts[1].finish(nil)
	v.Frame()
	v.click(t, "撤回并编辑消息")
	v.visible(t, "重试记录", true)
	v.click(t, "确认重新编辑")
	if len(v.app.activeConversation().Messages) != 0 {
		t.Fatal("failed attempts would leak into reconnect history")
	}
	v.click(t, "放回原处")
	if len(v.app.activeConversation().Messages) != 2 {
		t.Fatal("undo lost retry chain")
	}
	parked := editPicture(t, v)
	v.click(t, "撤回并编辑消息")
	v.click(t, "确认重新编辑")
	v.click(t, "移除附件："+picture.Label)
	if err := v.RightClick("会话：原始请求"); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	v.click(t, "删除会话")
	v.click(t, "确认删除会话")
	if len(v.app.edits) != 0 || v.app.editMessage.Peek() != "" {
		t.Fatal("delete retained pending edit")
	}
	for _, file := range []data.Attachment{picture, parked} {
		if _, err := os.Stat(file.Path); !os.IsNotExist(err) {
			t.Fatal("delete left an unused clipboard image", err)
		}
	}
}
