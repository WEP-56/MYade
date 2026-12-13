package app

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
)

// A rewind is a preview until the replacement is submitted. The visible
// transcript is already cut; local snapshots still contain the saved tail.
type messageEdit struct {
	tail  []data.Message
	draft string
	files []data.Attachment
}

// Pending edits are drafts, not committed history. This copy is used by
// the local store and the read-only archive while the composer is hidden.
func (a *App) committedMessages(c *data.Conversation) []data.Message {
	messages := slices.Clone(c.Messages)
	if edit := a.edits[c.ID]; edit != nil {
		messages = append(messages, edit.tail...)
	}
	return messages
}

type editTarget struct {
	conversation, message string
	hasDraft, retries     bool
}

func (a *App) canBeginEdit(id string) bool {
	return a.editMessage.Get() == "" && !a.handoffPending() && !a.readingNativeHistory(a.activeConv.Get()) && canEditLastMessage(a.activeConversation(), id)
}

func (a *App) requestMessageEdit(id string) {
	if !a.canBeginEdit(id) {
		return
	}
	c := a.activeConversation()
	a.editTarget.Set(editTarget{conversation: c.ID, message: id, hasDraft: a.draft.Peek() != "" || len(a.attachments) > 0, retries: lastMessage(c).RetryOf != ""})
}

func (a *App) editDialog(t design.Tokens) {
	ui.DialogFor(a.editTarget, func(target editTarget, panel ui.Element) {
		panel.Style(s.Width(432), s.MaxWidth(s.Fill), s.Padding(18), s.Gap(12), s.Radius(design.RadiusPane), s.Background(t.Surface), s.Shadow(t.ShadowFloat))
		ui.Text("从这里重新编辑？").Style(s.FontSize(16), s.FontWeight(s.Semibold))
		note := "这一轮消息和回复会从对话中移除，原文和附件会回到输入框。"
		if target.retries {
			note = "这一轮消息、回复和重试记录会从对话中移除，原文和附件会回到输入框。"
		}
		ui.Text(note+"重发前可以放回原处。重发将用此前的记录开启独立会话。").Style(s.FontSize(13), s.MinWidth(0))
		if target.hasDraft {
			ui.Text("当前草稿会暂存，放回或重发后恢复。").Style(s.FontSize(12), s.TextColor(t.TextSecondary), s.MinWidth(0))
		}
		ui.Text("不会回滚本地文件，也不会撤销已执行的命令。").Style(s.FontSize(12), s.TextColor(t.TextSecondary), s.MinWidth(0))
		closeDialog := func() { a.editTarget.Set(editTarget{}) }
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			button(t, BtnGhost, BtnSM, closeDialog, func() { ui.Text("取消") }).Label("取消重新编辑").AutoFocus()
			button(t, BtnPrimary, BtnSM, func() {
				closeDialog()
				if a.activeConv.Peek() == target.conversation {
					a.beginMessageEdit(target.message)
				}
			}, func() { ui.Text("重新编辑") }).Label("确认重新编辑")
		})
	})
}

// Failed attempts preceding a successful retry are one logical prompt.
// Cut the same suffix on edit and on retry so reconnect never replays it.
func beforeAttempt(c *data.Conversation) int {
	at := len(c.Messages) - 1
	for at > 0 && c.Messages[at].RetryOf != "" && c.Messages[at-1].ID == c.Messages[at].RetryOf {
		at--
	}
	return at
}

func (a *App) beginMessageEdit(id string) {
	if !a.canBeginEdit(id) {
		return
	}
	c := a.activeConversation()
	m := lastMessage(c)
	start := beforeAttempt(c)
	a.edits[c.ID] = &messageEdit{tail: c.Messages[start:], draft: a.draft.Peek(), files: a.attachments}
	// Restrict the capacity, so later appends cannot overwrite undo data.
	c.Messages = c.Messages[:start:start]
	a.editMessage.Set(id)
	a.draft.Set(m.Content)
	a.attachments = slices.Clone(m.Attachments)
	a.bump(a.attachRev)
	a.bump(a.convRev)
	a.composerInput.Focus()
}

func (a *App) undoMessageEdit() {
	c := a.activeConversation()
	if c == nil || c.Archived || a.runningTurn() != nil {
		return
	}
	edit := a.edits[c.ID]
	if edit == nil {
		return
	}
	c.Messages = append(c.Messages, edit.tail...)
	delete(a.edits, c.ID)
	a.bump(a.convRev)
	a.restoreBeforeEdit(edit)
}

func (a *App) restoreBeforeEdit(edit *messageEdit) {
	a.editMessage.Set("")
	a.draft.Set(edit.draft)
	a.attachments = edit.files
	a.bump(a.attachRev)
	a.sweepPictures()
	a.composerInput.Focus()
}

func (a *App) editBanner(t design.Tokens) {
	ui.Show(func() bool { return a.editMessage.Get() != "" }, func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(0, 4), s.TextColor(t.TextMuted)).Children(func() {
			treeIcon(icons.Undo2, 13)
			ui.Text("已回退 1 轮").Style(s.FontSize(11.5), s.Grow(1), s.MinWidth(0))
			button(t, BtnGhost, BtnXS, a.undoMessageEdit, func() { ui.Text("放回原处") }).Label("放回原处").Tooltip("撤销编辑，恢复原来的对话和草稿")
		})
	})
}
