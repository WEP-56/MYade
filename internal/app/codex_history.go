package app

import (
	"context"
	"fmt"
	"time"

	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/mediastore"
)

// As in Paseo's history-only resume, reading the selected conversation
// doesn't take ownership of the native thread or send a model request.
func readCodexHistory(ctx context.Context, binding data.NativeBinding) ([]agent.NativeTurn, error) {
	cfg, err := agent.ConfigFromEnv(agent.Codex, binding.Cwd)
	if err != nil {
		return nil, err
	}
	cfg.NativeID = binding.ID
	cfg.MCP = nil
	return agent.ReadCodexHistory(ctx, cfg, binding.TurnID)
}

type codexHistoryRead struct {
	id     string
	cancel context.CancelFunc
}

func (a *App) readingCodexHistory(id string) bool {
	a.convRev.Get()
	return a.historyRead != nil && a.historyRead.id == id
}

func (a *App) cancelHistoryRead() {
	if r := a.historyRead; r != nil {
		r.cancel()
		a.historyRead = nil
		a.bump(a.convRev)
	}
}

// A retained Codex app-server can hold the thread's writer lock even while
// idle. Drop only our own settled connection, synchronously before any later
// resume. Do not disturb a pending choice, queued prompt, handoff or edit.
func (a *App) releaseIdleCodex(c *data.Conversation) {
	if a.host == nil || c == nil || c.AgentID != agent.Codex || c.Native.Provider != c.AgentID ||
		c.Native.ID == "" || c.BranchPending || c.Archived || a.queued[c.ID] != nil || a.edits[c.ID] != nil {
		return
	}
	if _, switching := a.handoffs[c.ID]; switching {
		return
	}
	last := lastMessage(c)
	if last == nil || last.Turn == nil || last.Turn.State == data.TurnRunning {
		return
	}
	for _, e := range last.Turn.Entries {
		if e.Request == data.RequestPending || e.Request == data.RequestSending {
			return
		}
	}
	a.host.Drop(c.ID)
}

func (a *App) codexHistoryTarget() *data.Conversation {
	c := a.activeConversation()
	if a.closed || a.host == nil || a.readCodexHistory == nil || c == nil || c.Archived || c.BranchPending ||
		c.AgentID != agent.Codex || c.Native.Provider != c.AgentID || c.Native.ID == "" || c.Native.TurnID == "" ||
		c.Native.Cwd == "" || a.projectByID(c.ProjectID).Path != c.Native.Cwd || a.edits[c.ID] != nil ||
		a.handoffPending() || runningTurnFor(c) != nil || lastMessage(c) == nil {
		return nil
	}
	return c
}

func (a *App) syncCodexHistory(explicit bool) {
	c := a.codexHistoryTarget()
	if c == nil || a.historyRead != nil {
		return
	}
	binding, last := c.Native, lastMessage(c).ID
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	r := &codexHistoryRead{id: c.ID, cancel: cancel}
	a.historyRead = r
	a.bump(a.convRev)
	post, read, store := a.post, a.readCodexHistory, a.media
	go func() {
		defer cancel()
		turns, err := read(ctx, binding)
		result := codexHistory{warning: "未能同步 Codex 历史，保留本地记录。可点击标题栏刷新重试"}
		if err == nil && ctx.Err() == nil {
			result = projectCodexHistory(ctx, binding.TurnID, turns, store)
		}
		post(func() {
			// Switching away and back creates a new read, even if the same
			// conversation ID and native cursor still happen to be selected.
			if !a.closed && a.historyRead == r {
				a.cancelHistoryRead()
				if current := a.codexHistoryTarget(); current != nil && current.ID == r.id &&
					current.Native == binding && lastMessage(current).ID == last {
					a.applyCodexHistory(current, result, explicit)
					return
				}
			}
			// Never publish staged files after selection, edit, delete or close.
			go result.discard(store)
		})
	}()
}

type codexHistory struct {
	rows            []data.Message
	cursor, warning string
}

func (h codexHistory) discard(store *mediastore.Store) {
	for _, row := range h.rows {
		for _, e := range row.Turn.Entries {
			if e.Media != nil {
				store.Discard(*e.Media)
			}
		}
	}
}

// An exact cursor is required. Never match by title, prompt, count or time:
// all can legitimately repeat, and a rollback can invalidate an old anchor.
func projectCodexHistory(ctx context.Context, cursor string, turns []agent.NativeTurn, store *mediastore.Store) codexHistory {
	invalid := codexHistory{warning: "无法对齐 Codex 历史，已保留本地记录"}
	if cursor == "" || len(turns) == 0 || turns[0].ID != cursor {
		return invalid
	}
	var out codexHistory
	seen := make(map[string]bool, len(turns))
	for i, t := range turns {
		if t.ID == "" || seen[t.ID] || ctx.Err() != nil {
			out.discard(store)
			return invalid
		}
		seen[t.ID] = true
		if t.Status == "inProgress" {
			out.warning = "Codex 中仍有任务运行，结束后请刷新"
			break
		}
		if i == 0 {
			continue
		}
		turn := &data.Turn{TotalTokens: t.Usage.Total, ContextUsed: t.Usage.ContextUsed, ContextWindow: t.Usage.ContextWindow}
		switch t.Status {
		case "completed":
			turn.State = data.TurnDone
		case "interrupted":
			turn.State = data.TurnStopped
		case "failed":
			turn.State = data.TurnFailed
		default:
			out.discard(store)
			return invalid
		}
		// Replay only public text and already inline media. Never project
		// commands, approvals, tool payloads or file paths as live events.
		if t.AssistantText != "" {
			turn.Entries = append(turn.Entries, data.TimelineEntry{Kind: data.EntryText, Text: t.AssistantText})
		}
		outputs := mediastore.Turn{Store: store, Provider: agent.Codex}
		for _, media := range t.Media {
			if media == nil || media.Path != "" || media.Error != "" {
				turn.Entries = append(turn.Entries, data.TimelineEntry{Kind: data.EntryNotice, Title: "请在 Codex 中查看原始媒体"})
				continue
			}
			att, problem := outputs.Receive(media)
			if att != nil {
				turn.Entries = append(turn.Entries, data.TimelineEntry{Kind: data.EntryMedia, Media: att})
			} else if problem != "" {
				turn.Entries = append(turn.Entries, data.TimelineEntry{Kind: data.EntryNotice, Title: problem})
			}
		}
		if len(turn.Entries) == 0 {
			turn.Entries = append(turn.Entries, data.TimelineEntry{Kind: data.EntryNotice, Title: "此轮没有可显示的回复"})
		}
		stamp := "来自 Codex"
		if !t.StartedAt.IsZero() {
			stamp += " · " + t.StartedAt.Local().Format("15:04")
		}
		out.rows = append(out.rows, data.Message{Role: "user", AgentID: agent.Codex, Content: t.UserText, Timestamp: stamp, Turn: turn})
		out.cursor = t.ID
	}
	return out
}

func (a *App) applyCodexHistory(c *data.Conversation, h codexHistory, explicit bool) {
	if len(h.rows) > 0 {
		// A still-idle provider may have an older in-memory view. Resume the
		// same native thread on the next send rather than reusing that view.
		a.host.Drop(c.ID)
		delete(a.catalogs, c.ID)
		delete(a.usage, c.ID)
		expireFollowUps(c)
		for i := range h.rows {
			m := &h.rows[i]
			m.ID = a.uid("message")
			for j := range m.Turn.Entries {
				m.Turn.Entries[j].ID = a.uid("entry")
			}
		}
		c.Messages = append(c.Messages, h.rows...)
		c.Native.TurnID = h.cursor
		a.bump(a.convRev)
		a.saveLocal()
	}
	switch {
	case h.warning != "":
		a.pushToast(h.warning, "warn")
	case len(h.rows) > 0:
		a.pushToast(fmt.Sprintf("已同步 Codex 的 %d 轮对话", len(h.rows)), "success")
	case explicit:
		a.pushToast("已是最新记录", "neutral")
	}
}
