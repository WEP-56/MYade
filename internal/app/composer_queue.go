package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
)

// The text and attachments are a parked draft. Only this process can
// associate it with a running message and explicitly arm its completion.
type queuedPrompt struct {
	localDraft
	turn    string
	after   bool
	sending bool // keep the parked files until acknowledgement; never auto-send while in flight
}

func (a *App) pendingPrompt() *queuedPrompt {
	a.convRev.Get()
	q := a.queued[a.activeConv.Get()]
	if q != nil && q.sending {
		return nil
	}
	return q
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
	if c == nil || c.Archived || a.edits[c.ID] != nil || q == nil || q.sending || a.queued[c.ID] != q {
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
	if t == nil || !a.agentEnabled(c.AgentID) || t.Stopping || q == nil || q.sending || a.queued[c.ID] != q || lastMessage(c).ID != q.turn {
		return nil
	}
	return t
}

func (a *App) queueSteerReason(q *queuedPrompt) string {
	t := a.queueTurn(q)
	switch {
	case t == nil:
		return "本轮已结束"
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
	if a.host == nil {
		delete(a.queued, c.ID)
		a.steerPreview(strings.TrimSpace(q.Text), q.Files)
	} else {
		a.steerLive(c, q)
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

// Float above the editor on its own surface, not inside the voice plate. Its
// one row stays in layout so wrapped drafts, IME and popovers still fit.
func (a *App) queueBar(t design.Tokens, motion voiceMotion) {
	pending := ui.NewMemo(func() *queuedPrompt {
		if c := a.activeConversation(); c == nil || c.Archived {
			return nil
		}
		return a.pendingPrompt()
	})
	ui.Dynamic(func() {
		q := pending.Get()
		if q == nil {
			return
		}
		preview := strings.Join(strings.Fields(q.Text), " ")
		if len(q.Files) != 0 && preview == "" {
			preview = q.Files[0].Label
		}
		active := func() bool { return a.queueTurn(q) != nil }
		row := ui.Row().Label("待发消息").Disabled(a.voice.held).DimDisabled(false).
			OnShortcut(0, ui.KeyEscape, func() { a.composerInput.Focus() }).
			Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Height(38), s.MarginBottom(7),
				s.Align(s.Center), s.Gap(5), s.Padding(0, 5, 0, 12), s.Radius(design.RadiusPane),
				s.Background(t.Surface), s.BorderWidth(1), s.BorderColor(t.TextMuted.Alpha(.16)),
				s.Shadow(t.ShadowCard), s.Opacity(motion.content))
		size := row.Size()
		compact := func() bool { return size.Get().Width < 325 }
		row.Children(func() {
			ui.Row().Style(s.MinWidth(0), s.Grow(1), s.Overflow(s.Clip), s.Align(s.Center), s.Gap(5), s.TextColor(t.TextSecondary)).Children(func() {
				if len(q.Files) > 0 {
					treeIcon(icons.Paperclip, 13)
					ui.Text(fmt.Sprint(len(q.Files))).Style(s.FontSize(11), s.NoShrink(true))
				}
				ui.Show(func() bool { return !active() }, func() {
					ui.Text("未发送").Style(s.FontSize(11), s.TextColor(t.TextMuted), s.NoShrink(true))
				})
				ui.Text(preview).Tooltip(preview).Style(s.FontSize(12.5), s.SingleLine(true), s.MinWidth(0), s.Grow(1))
			})
			ui.Show(active, func() {
				button(t, BtnGhost, BtnXS, func() {
					a.steerQueued(q)
					a.composerInput.Focus()
				}, func() {
					ui.Show(func() bool { return !compact() }, func() { treeIcon(icons.ArrowUpRight, 13) })
					ui.Text("插话")
				}).Label("立即插话").Disabled(func() bool { return a.queueSteerReason(q) != "" }).Tooltip(func() string {
					if why := a.queueSteerReason(q); why != "" {
						return why
					}
					return "补充到当前回合，不停止任务"
				}).Style(s.Padding(0, 6), s.Gap(3), s.NoShrink(true), s.TextColor(t.Accent), s.Disabled(s.Opacity(.45)))
				label, caption, tip, variant := "本轮结束后发", "结束后发", "仅在本轮成功后继续，停止或失败时保留", BtnGhost
				if q.after {
					label, caption, tip, variant = "取消自动发送", "取消排队", "取消本轮结束后的自动发送，保留待发内容", BtnSoft
				}
				button(t, variant, BtnXS, func() {
					a.toggleQueue(q)
					a.composerInput.Focus()
				}, func() {
					if q.after {
						ui.Show(func() bool { return !compact() }, func() { treeIcon(icons.Check, 13) })
					}
					ui.Text(caption)
				}).Label(label).Tooltip(tip).Style(s.Padding(0, 6), s.Gap(3), s.NoShrink(true))
			})
			button(t, BtnGhost, BtnIconSM, func() { a.withdrawPrompt(q) }, func() {
				treeIcon(icons.Undo2, 14)
			}).Label("撤回到输入框").Tooltip(func() string {
				if a.draft.Get() != "" || len(a.attachmentList()) > 0 {
					return "与输入框中的草稿交换"
				}
				return "撤回到输入框"
			}).Disabled(func() bool { return a.editMessage.Get() != "" }).Style(s.NoShrink(true), s.Disabled(s.Opacity(.45)))
		})
	})
}
