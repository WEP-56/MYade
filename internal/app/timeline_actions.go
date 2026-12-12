package app

import (
	"slices"
	"strings"

	"myade/internal/data"
)

func lastMessage(c *data.Conversation) *data.Message {
	if c == nil || len(c.Messages) == 0 {
		return nil
	}
	return &c.Messages[len(c.Messages)-1]
}

func canEditLastMessage(c *data.Conversation, id string) bool {
	m := lastMessage(c)
	return m != nil && !c.Archived && m.ID == id && m.Role == "user" && (m.Turn == nil || m.Turn.State != data.TurnRunning)
}

func (a *App) canRetry(id string) bool {
	c := a.activeConversation()
	m := lastMessage(c)
	return a.host != nil && m != nil && m.ID == id && m.Role == "user" && !c.Archived &&
		!a.handoffPending() && !m.Unsent && m.AgentID == c.AgentID && (m.Content != "" || len(m.Attachments) > 0) && m.Turn != nil && m.Turn.State == data.TurnFailed
}

func (a *App) retryFailed(id string) {
	if !a.canRetry(id) {
		return
	}
	c := a.activeConversation()
	m := lastMessage(c)
	// Each attempt owns its callbacks. Exclude the failed attempts from
	// the reconnect prefix and keep their original entries visible.
	attempt := data.Message{ID: a.uid("retry"), Role: "user", AgentID: m.AgentID, Timestamp: nowTime(), Content: m.Content, Attachments: slices.Clone(m.Attachments), RetryOf: id}
	history := *c
	for previous := id; previous != "" && lastMessage(&history) != nil && lastMessage(&history).ID == previous; {
		previous = lastMessage(&history).RetryOf
		history.Messages = history.Messages[:len(history.Messages)-1]
	}
	if a.startLive(&history, &attempt, a.projectByID(c.ProjectID).Path) {
		c.Messages = append(c.Messages, attempt)
		c.UpdatedAt = attempt.Timestamp
		a.bump(a.convRev)
		a.saveLocal()
	}
}

func (a *App) beginMessageEdit(id string) {
	c := a.activeConversation()
	if !canEditLastMessage(c, id) || a.editMessage.Peek() == id {
		return
	}
	if strings.TrimSpace(a.draft.Peek()) != "" || len(a.attachments) != 0 {
		a.pushToast("请先处理输入框中未发送的草稿", "neutral")
		return
	}
	m := lastMessage(c)
	a.draft.Set(m.Content)
	a.attachments = slices.Clone(m.Attachments)
	a.bump(a.attachRev)
	a.editMessage.Set(id)
	a.composerInput.Focus()
}

func (a *App) runningTurn() *data.Turn {
	return runningTurnFor(a.activeConversation())
}

func runningTurnFor(c *data.Conversation) *data.Turn {
	if m := lastMessage(c); m != nil && !c.Archived && m.Turn != nil && m.Turn.State == data.TurnRunning {
		return m.Turn
	}
	return nil
}

// NewTimelinePreview uses the same view with an isolated, in-memory script.
// It neither opens the user's session file nor starts a provider.
func NewTimelinePreview() *App {
	a := New()
	a.timelinePreview = true
	p := data.Project{ID: "timeline-preview", Name: "交互演练", Expanded: true}
	a.projects = []data.Project{p}
	a.convs = []data.Conversation{{ID: "preview-chat", ProjectID: p.ID, Title: "统一 Agent 时间线", AgentID: "codex", Model: "default", Effort: "default", PermissionMode: data.PermissionSupervised, Messages: []data.Message{{ID: "preview-opening", Role: "user", Content: "检查项目并整理界面调整建议。", Timestamp: "10:24", Turn: &data.Turn{State: data.TurnDone, ElapsedSeconds: 84, Entries: []data.TimelineEntry{
		{ID: "scan", Kind: data.EntryActivity, Activity: data.ActivityRead, Title: "读取界面结构", Text: "查看布局、主题和现有组件的组织方式。"},
		{ID: "check", Kind: data.EntryActivity, Activity: data.ActivityCommand, Title: "检查现有测试", Text: "演练记录：未运行本地命令。"},
		{ID: "progress", Kind: data.EntryText, Text: "我先检查了现有布局。工具栏应在所有宽度下保持一行，窄栏只保留核心操作。"},
		{ID: "update", Kind: data.EntryActivity, Activity: data.ActivityEdit, Title: "整理调整方案", Text: "将低频操作折叠，保留正文和需确认的事项。"},
		{ID: "compact", Kind: data.EntryNotice, Title: "上下文已压缩"},
		{ID: "result", Kind: data.EntryCard, Title: "界面检查结果", Text: "检查完成。建议先验证窄栏布局和键盘操作。", JumpTo: "scan"},
		{ID: "end", Kind: data.EntryText, Text: "下一步可以演练审批、询问和工作途中调整方向。"},
	}}}}}}
	a.activeConv.Set("preview-chat")
	return a
}

func (a *App) previewTurn() *data.Turn {
	return &data.Turn{State: data.TurnRunning, Entries: []data.TimelineEntry{
		{ID: a.uid("read"), Kind: data.EntryActivity, Activity: data.ActivityRead, Title: "检查示例界面"},
		{ID: a.uid("search"), Kind: data.EntryActivity, Activity: data.ActivitySearch, Title: "对照交互说明"},
		{ID: a.uid("text"), Kind: data.EntryText, Text: "方案已经整理好了。我需要先确认是否继续演练验证步骤。"},
		{ID: a.uid("approve"), Kind: data.EntryApproval, Title: "允许演练验证步骤？", Text: "只更新演练状态，不运行命令，也不修改项目文件。", Request: data.RequestPending, Choices: []data.TimelineChoice{{ID: "allow", Label: "允许本次", Allow: true}, {ID: "deny", Label: "拒绝"}}},
	}}
}

// Only this scripted driver can mutate the offline run. Real requests will
// be answered by the host with conversation, run and request identity checks.
func (a *App) changePreviewTurn(messageID string, change func(*data.Turn) bool) bool {
	if !a.timelinePreview {
		return false
	}
	c := a.activeConversation()
	m := lastMessage(c)
	if m == nil || m.ID != messageID || c.Archived || m.Turn == nil || m.Turn.State != data.TurnRunning {
		return false
	}
	next := *m.Turn
	next.Entries = slices.Clone(next.Entries)
	if !change(&next) {
		return false
	}
	m.Turn = &next
	a.bump(a.convRev)
	return true
}

func (a *App) respondPreview(messageID, requestID, answer string) {
	a.changePreviewTurn(messageID, func(turn *data.Turn) bool {
		i := slices.IndexFunc(turn.Entries, func(e data.TimelineEntry) bool { return e.ID == requestID })
		if i < 0 {
			return false
		}
		e := &turn.Entries[i]
		if e.Request != data.RequestPending || (e.Kind != data.EntryApproval && e.Kind != data.EntryQuestion) {
			return false
		}
		if len(e.Choices) != 0 {
			opt := slices.IndexFunc(e.Choices, func(opt data.TimelineChoice) bool { return opt.ID == answer })
			if opt < 0 {
				return false
			}
			e.Answer = e.Choices[opt].Label
		} else {
			e.Answer = strings.TrimSpace(answer)
			if e.Answer == "" {
				return false
			}
		}
		e.Request = data.RequestAnswered
		if e.Kind == data.EntryApproval && answer == "allow" {
			turn.Entries = append(turn.Entries, data.TimelineEntry{ID: a.uid("question"), Kind: data.EntryQuestion, Title: "优先验证哪一项？", Text: "可以填写一个场景，例如：窄栏和键盘操作。", Request: data.RequestPending})
			return true
		}
		result := "已拒绝验证，本轮没有执行任何操作。"
		if e.Kind == data.EntryQuestion {
			result = "已记录你的优先级。本轮离线演练结束。"
		}
		turn.Entries = append(turn.Entries, data.TimelineEntry{ID: a.uid("result"), Kind: data.EntryCard, Title: "演练结果", Text: result})
		turn.State = data.TurnDone
		return true
	})
}

func (a *App) steerPreview(text string) {
	if len(a.attachments) != 0 {
		a.pushToast("调整方向只支持文字，附件仍在草稿中", "neutral")
		return
	}
	if m := lastMessage(a.activeConversation()); m != nil && text != "" {
		if a.changePreviewTurn(m.ID, func(turn *data.Turn) bool {
			turn.Entries = append(turn.Entries, data.TimelineEntry{ID: a.uid("steer"), Kind: data.EntrySteer, Timestamp: nowTime(), Text: text, Request: data.RequestAnswered})
			return true
		}) {
			a.clearDraft()
		}
	}
}

func (a *App) stopPreview() {
	if m := lastMessage(a.activeConversation()); m != nil {
		a.changePreviewTurn(m.ID, func(turn *data.Turn) bool {
			turn.State = data.TurnStopped
			for i := range turn.Entries {
				if turn.Entries[i].Request == data.RequestPending {
					turn.Entries[i].Request = data.RequestExpired
				}
			}
			return true
		})
	}
}
