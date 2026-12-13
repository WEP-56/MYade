package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
	"myade/internal/mediastore"
)

type nativeHistoryRead struct {
	id     string
	cancel context.CancelFunc
}

func (a *App) readingNativeHistory(id string) bool {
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

// Unbound legacy sessions are never guessed or linked by transcript text.
func (a *App) historySource() *data.Conversation {
	c := a.activeConversation()
	if a.closed || a.host == nil || a.readNativeHistory == nil || c == nil || c.Archived || !a.agentEnabled(c.AgentID) || c.BranchPending ||
		c.Native.Provider != c.AgentID || c.Native.ID == "" || c.Native.Cwd == "" ||
		a.projectByID(c.ProjectID).Path != c.Native.Cwd || a.edits[c.ID] != nil ||
		a.handoffPending() || runningTurnFor(c) != nil || lastMessage(c) == nil {
		return nil
	}
	if turn := lastMessage(c).Turn; turn != nil {
		for _, entry := range turn.Entries {
			if entry.Request == data.RequestPending || entry.Request == data.RequestSending {
				return nil
			}
		}
	}
	return c
}

func (a *App) nativeHistoryTarget() *data.Conversation {
	c := a.historySource()
	if c == nil || c.Native.TurnID == "" || agent.HistoryReader(c.AgentID) == nil {
		return nil
	}
	return c
}

// Unsupported clients and pre-cursor histories explain themselves only
// when requested. Opening such a chat neither starts a process nor toasts.
func (a *App) nativeHistoryButton(t design.Tokens) {
	ui.DynamicOn(func() string {
		if c := a.historySource(); c != nil {
			if a.readingNativeHistory(c.ID) {
				return "loading"
			}
			if c.Native.TurnID == "" || agent.HistoryReader(c.AgentID) == nil {
				return "info:" + c.AgentID
			}
			return c.AgentID
		}
		return ""
	}, func(state string) {
		switch state {
		case "":
			return
		case "loading":
			workDots(t)
		default:
			provider, info := strings.CutPrefix(state, "info:")
			name := a.agentName(provider)
			if info {
				note := "缺少回合 ID。在 MYade 续聊并取得 ID 后，可同步之后的消息"
				if agent.HistoryReader(provider) == nil {
					note = name + " 续聊需 CLI 支持，暂不支持只读同步外部消息"
				}
				iconButton(t, BtnGhost, BtnIconSM, icons.Info, 14, name+" 历史同步说明", note, func() { a.pushToast(note, "neutral") })
				return
			}
			iconButton(t, BtnGhost, BtnIconSM, icons.RefreshCw, 14, "同步 "+name+" 历史", "从 "+name+" 读取新消息，不会发送请求给模型", func() { a.syncNativeHistory(true) })
		}
	})
}

func (a *App) syncNativeHistory(explicit bool) {
	c := a.nativeHistoryTarget()
	if c == nil || a.historyRead != nil {
		return
	}
	binding, last, project := c.Native, lastMessage(c).ID, c.ProjectID
	name, settings := a.agentName(c.AgentID), a.currentComposerConfig()
	revision := a.probes[c.AgentID].revision(project)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	r := &nativeHistoryRead{id: c.ID, cancel: cancel}
	a.historyRead = r
	a.bump(a.convRev)
	post, read, store := a.post, a.readNativeHistory, a.media
	go func() {
		defer cancel()
		turns, err := read(ctx, binding)
		result := nativeHistory{warning: "未能同步 " + name + " 历史，保留本地记录。可点击标题栏刷新重试"}
		if err == nil && ctx.Err() == nil {
			result = projectNativeHistory(ctx, binding, turns, store)
		}
		post(func() {
			// Switching away and back creates a new read, even if the same
			// conversation ID and native cursor still happen to be selected.
			if !a.closed && a.historyRead == r {
				a.cancelHistoryRead()
				if current := a.nativeHistoryTarget(); current != nil && current.ID == r.id &&
					current.ProjectID == project && current.Native == binding && lastMessage(current).ID == last &&
					a.currentComposerConfig() == settings && !configChanged(revision, a.probes[binding.Provider].revision(project)) {
					a.applyNativeHistory(current, result, explicit)
					return
				}
			}
			// Never publish staged files after selection, edit, delete or close.
			go result.discard(store)
		})
	}()
}

type nativeHistory struct {
	rows            []data.Message
	cursor, warning string
	busy, partial   bool
}

func (h nativeHistory) discard(store *mediastore.Store) {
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
func projectNativeHistory(ctx context.Context, binding data.NativeBinding, turns []agent.NativeTurn, store *mediastore.Store) nativeHistory {
	provider, ok := agent.Lookup(binding.Provider)
	name, cursor := provider.Name, binding.TurnID
	invalid := nativeHistory{warning: "无法对齐 " + name + " 历史，已保留本地记录"}
	if !ok || cursor == "" || len(turns) == 0 || turns[0].ID != cursor {
		return invalid
	}
	var out nativeHistory
	seen := make(map[string]bool, len(turns))
	for i, t := range turns {
		if t.ID == "" || seen[t.ID] || ctx.Err() != nil {
			out.discard(store)
			return invalid
		}
		seen[t.ID] = true
		if t.Status == "incomplete" {
			out.partial = true
			out.warning = name + " 末轮记录不完整，暂未导入。请核对后刷新"
			break
		}
		if t.Status == "inProgress" {
			out.busy = binding.Provider != agent.Codex
			out.warning = name + " 中仍有任务运行，结束后请刷新"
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
		outputs := mediastore.Turn{Store: store, Provider: binding.Provider}
		for _, media := range t.Media {
			if media == nil || media.Path != "" || media.Error != "" {
				turn.Entries = append(turn.Entries, data.TimelineEntry{Kind: data.EntryNotice, Title: "请在 " + name + " 中查看原始媒体"})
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
		stamp := "来自 " + name
		if !t.StartedAt.IsZero() {
			stamp += " · " + t.StartedAt.Local().Format("15:04")
		}
		out.rows = append(out.rows, data.Message{Role: "user", AgentID: binding.Provider, Content: t.UserText, Timestamp: stamp, Turn: turn})
		out.cursor = t.ID
	}
	return out
}

func (a *App) applyNativeHistory(c *data.Conversation, h nativeHistory, explicit bool) {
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
	// A failed refresh is not proof the other writer has stopped. Scope
	// this transient guard to one exact binding, never to the entire app.
	if h.busy {
		if a.historyBusy == nil {
			a.historyBusy = make(map[string]data.NativeBinding)
		}
		a.historyBusy[c.ID] = c.Native
	} else if h.warning == "" {
		delete(a.historyBusy, c.ID)
	}
	switch {
	case h.warning != "":
		// Opening a chat with an unavailable CLI should not repeatedly
		// interrupt the user. Explicit refresh always explains the result.
		if explicit || c.AgentID == agent.Codex || h.busy || h.partial {
			a.pushToast(h.warning, "warn")
		}
	case len(h.rows) > 0:
		a.pushToast(fmt.Sprintf("已同步 %s 的 %d 轮对话", a.agentName(c.AgentID), len(h.rows)), "success")
	case explicit:
		a.pushToast("已是最新记录", "neutral")
	}
}
