package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/design"
)

// The text and attachments are a parked draft. Only this process can
// associate it with a running message and explicitly arm its completion.
type queuedPrompt struct {
	localDraft
	turn  string
	after bool
}

func (a *App) pendingPrompt() *queuedPrompt {
	a.convRev.Get()
	return a.queued[a.activeConv.Get()]
}

func (a *App) queueDraft(c *data.Conversation) {
	t := runningTurnFor(c)
	if t == nil || !a.agentEnabled(c.AgentID) || t.Stopping || t.SendingSteer != "" || (strings.TrimSpace(a.draft.Peek()) == "" && len(a.attachments) == 0) {
		return
	}
	if a.queued[c.ID] != nil {
		a.pushToast("请先处理待发消息，草稿已保留", "neutral")
		return
	}
	a.queued[c.ID] = &queuedPrompt{localDraft: localDraft{a.draft.Peek(), a.attachments}, turn: lastMessage(c).ID}
	a.clearDraft()
	a.bump(a.convRev)
	a.savePreferences()
}

// No text concatenation: a newer draft (possibly a slash command or a
// different set of files) is parked in place of the withdrawn prompt.
func (a *App) withdrawPrompt(q *queuedPrompt) {
	c := a.activeConversation()
	if c == nil || c.Archived || a.edits[c.ID] != nil || q == nil || a.queued[c.ID] != q {
		return
	}
	delete(a.queued, c.ID)
	if a.draft.Peek() != "" || len(a.attachments) > 0 {
		a.queued[c.ID] = &queuedPrompt{localDraft: localDraft{a.draft.Peek(), a.attachments}}
		a.pushToast("已换回待发消息，原草稿暂存上方", "neutral")
	}
	a.draft.Set(q.Text)
	a.attachments = q.Files
	a.bump(a.attachRev)
	a.bump(a.convRev)
	a.savePreferences()
	a.composerInput.Focus()
}

func (a *App) queueTurn(q *queuedPrompt) *data.Turn {
	c := a.activeConversation()
	t := runningTurnFor(c)
	if t == nil || !a.agentEnabled(c.AgentID) || t.Stopping || q == nil || a.queued[c.ID] != q || lastMessage(c).ID != q.turn {
		return nil
	}
	return t
}

func (a *App) queueSteerReason(q *queuedPrompt) string {
	t := a.queueTurn(q)
	switch {
	case t == nil:
		return "本轮已结束"
	case len(q.Files) != 0:
		return "含附件，只能下一轮发送"
	case t.SendingSteer != "" || a.handoffPending() || (a.host != nil && !t.SteerReady):
		return "当前 Agent 暂不能插话"
	}
	return ""
}

func (a *App) steerQueued(q *queuedPrompt) {
	if a.queueSteerReason(q) != "" {
		return
	}
	c := a.activeConversation()
	delete(a.queued, c.ID) // Never fall back to a new turn on a failed steer.
	if a.host == nil {
		a.steerPreview(strings.TrimSpace(q.Text))
	} else {
		a.steerLive(c, q.Text)
	}
	a.savePreferences()
}

func (a *App) toggleQueue(q *queuedPrompt) {
	if a.queueTurn(q) == nil {
		return
	}
	next := *q
	next.after = !next.after
	a.queued[a.activeConv.Peek()] = &next
	a.bump(a.convRev)
}

// Called only at the end of the originating turn on the UI thread. Neither
// the active composer nor a new session gets to supply content or paths.
func (a *App) settleQueue(c *data.Conversation, row *data.Message) {
	q := a.queued[c.ID]
	if q == nil || !q.after || q.turn != row.ID || row != lastMessage(c) {
		return
	}
	// A failed, stopped or rejected follow-up stays parked for manual review.
	defer func() {
		if a.queued[c.ID] == q {
			a.queued[c.ID] = &queuedPrompt{localDraft: q.localDraft}
		}
	}()
	if row.Turn.State != data.TurnDone || !a.agentEnabled(c.AgentID) || row.Unsent || a.closed || c.Archived || a.edits[c.ID] != nil {
		return
	}
	if _, switching := a.handoffs[c.ID]; switching {
		return
	}
	project := a.projectByID(c.ProjectID)
	if project.ID == "" || project.Hidden {
		return
	}
	m := data.Message{ID: a.uid("message"), Role: "user", Content: strings.TrimSpace(q.Text), Attachments: q.Files, Timestamp: nowTime()}
	if a.timelinePreview {
		m.Turn = a.previewTurn()
	}
	if !a.startLive(c, &m, project.Path) {
		return
	}
	c.Messages = append(c.Messages, m)
	c.UpdatedAt = m.Timestamp
	delete(a.queued, c.ID)
	a.savePreferences()
}

func (a *App) queueBar(t design.Tokens) {
	pending := ui.NewMemo(a.pendingPrompt)
	ui.Dynamic(func() {
		q := pending.Get()
		if q == nil {
			return
		}
		preview := strings.Join(strings.Fields(q.Text), " ")
		if len(q.Files) > 0 {
			if preview == "" {
				preview = q.Files[0].Label
			}
			preview = fmt.Sprintf("%d 个附件  %s", len(q.Files), preview)
		}
		row := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(4), s.Padding(4, 6), s.Background(t.Sunken), s.Radius(8))
		size := row.Size()
		narrow := func() bool { return size.Get().Width < 430 }
		row.Style(s.Align(s.Center), s.When(narrow, s.Direction(s.Vertical), s.Align(s.Stretch))).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
				ui.Text(func() string {
					if a.queueTurn(q) == nil {
						return "未发送 · 请放回输入框确认"
					}
					if q.after {
						return "本轮成功后自动发送"
					}
					if why := a.queueSteerReason(q); why != "" {
						return "待发 · " + why
					}
					return "待发 · 请选择发送时机"
				}).Style(s.FontSize(11), s.TextColor(t.Accent), s.SingleLine(true), s.MinWidth(0))
				ui.Text(preview).Tooltip(preview).Style(s.FontSize(12), s.TextColor(t.TextPrimary), s.SingleLine(true), s.MinWidth(0))
			})
			ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.NoShrink(true), s.Gap(2)).Children(func() {
				ui.Show(func() bool { return a.queueTurn(q) != nil }, func() {
					button(t, BtnGhost, BtnXS, func() { a.steerQueued(q) }, func() {
						ui.Text("立即插话")
					}).Label("立即插话").Disabled(func() bool { return a.queueSteerReason(q) != "" }).Tooltip(func() string {
						if why := a.queueSteerReason(q); why != "" {
							return why
						}
						return "补充到当前回合，不停止任务"
					}).Style(s.Padding(0, 5), s.Disabled(s.Opacity(.45)))
					label := "本轮结束后发"
					if q.after {
						label = "取消自动发送"
					}
					button(t, BtnSoft, BtnXS, func() { a.toggleQueue(q) }, func() {
						ui.Text(label)
					}).Label(label).Tooltip("仅在本轮成功后继续；停止或失败时保留待发消息").Style(s.Padding(0, 5))
				})
				button(t, BtnGhost, BtnXS, func() { a.withdrawPrompt(q) }, func() {
					ui.Text(func() string {
						if a.draft.Get() != "" || len(a.attachmentList()) > 0 {
							return "交换草稿"
						}
						return "撤回"
					})
				}).Label("撤回到输入框").Tooltip("放回输入框；若已有草稿，两者交换，不合并").Disabled(func() bool {
					return a.editMessage.Get() != ""
				}).Style(s.Padding(0, 5), s.Disabled(s.Opacity(.45)))
			})
		})
	})
}
