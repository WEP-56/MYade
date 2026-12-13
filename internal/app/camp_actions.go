package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
)

// As in Kettu's Overview inbox, key by source session and request, not
// visual position. The board never borrows the selected chat's composer.
type campTarget struct{ id, project, path, provider string }
type campRequest struct {
	campTarget
	message, request string
	index            int
}

func (a *App) campTargetFor(id string) campTarget {
	c := a.convByID(id)
	if a.closed || c == nil || c.Archived {
		return campTarget{}
	}
	p := a.projectByID(c.ProjectID)
	if p.ID == "" || p.Path == "" || c.Native.ID != "" && (c.Native.Provider != c.AgentID || c.Native.Cwd != p.Path) {
		return campTarget{}
	}
	return campTarget{c.ID, p.ID, p.Path, c.AgentID}
}

func pendingCampEntry(e *data.TimelineEntry) bool {
	return (e.Kind == data.EntryQuestion || e.Kind == data.EntryApproval) && (e.Request == data.RequestPending || e.Request == data.RequestSending)
}

// Only the current turn can accept responses while it runs. Once idle,
// grouped follow-ups from earlier turns are still valid; never steer them
// into an unrelated running task. Stop on the first match for group counts.
func walkCampRequests(c *data.Conversation, visit func(string, string, int)) bool {
	if c == nil || c.Archived {
		return false
	}
	start := 0
	if runningTurnFor(c) != nil {
		start = len(c.Messages) - 1
	}
	found := false
	for i := start; i < len(c.Messages); i++ {
		m := &c.Messages[i]
		if m.Turn == nil || m.Unsent || m.AgentID != "" && m.AgentID != c.AgentID {
			continue
		}
		for j := range m.Turn.Entries {
			e := &m.Turn.Entries[j]
			if !pendingCampEntry(e) || m.Turn.State != data.TurnRunning && e.FollowUp == "" {
				continue
			}
			if visit == nil {
				return true
			}
			found = true
			visit(m.ID, e.ID, j)
		}
	}
	return found
}

func campNeedsYou(c *data.Conversation) bool { return walkCampRequests(c, nil) }

func (a *App) campRequests(id string) []campRequest {
	target := a.campTargetFor(id)
	if target.id == "" {
		return nil
	}
	var out []campRequest
	walkCampRequests(a.convByID(id), func(message, request string, index int) {
		out = append(out, campRequest{target, message, request, index})
	})
	return out
}

// Request IDs are opaque, scoped to a native turn and sometimes reused.
func (a *App) campEntry(key campRequest) data.TimelineEntry {
	if key.id != "" && a.campTargetFor(key.id) == key.campTarget {
		c := a.convByID(key.id)
		for i := len(c.Messages) - 1; i >= 0; i-- {
			m := &c.Messages[i]
			if m.ID != key.message || m.Unsent || m.AgentID != "" && m.AgentID != key.provider || m.Turn == nil || key.index < 0 || key.index >= len(m.Turn.Entries) {
				continue
			}
			e := m.Turn.Entries[key.index]
			if e.ID == key.request && pendingCampEntry(&e) {
				return e
			}
		}
	}
	return data.TimelineEntry{Request: data.RequestExpired}
}

func (a *App) campRequestCard(t design.Tokens, key campRequest) {
	entry := func() data.TimelineEntry { return a.campEntry(key) }
	first := ui.Untrack(entry)
	switching := func() bool { a.convRev.Get(); _, ok := a.handoffs[key.id]; return ok }
	paused := func() bool {
		if a.host == nil || entry().Request != data.RequestPending || a.edits[key.id] != nil || switching() {
			return true
		}
		c := a.convByID(key.id)
		turn := runningTurnFor(c)
		if turn != nil && (turn.Stopping || lastMessage(c).ID != key.message) {
			return true
		}
		if first.FollowUp != "" {
			return first.Secret || !a.agentEnabled(key.provider) || a.readingNativeHistory(key.id)
		}
		return turn == nil
	}
	active := true
	ui.OnCleanup(func() { active = false })
	respond := func(value string) {
		if active && !paused() {
			a.respondIn(key.id, key.message, key.request, value)
		}
	}
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Padding(10, 12), s.Gap(7), s.Background(t.Sunken), s.Radius(9)).Children(func() {
		// Always show literal request details. No Markdown, hidden links or truncation.
		ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
			glyph := icons.ShieldCheck
			if first.Kind == data.EntryQuestion {
				glyph = icons.HelpCircle
			}
			treeIcon(glyph, 14)
			ui.Text(first.Title).Selectable().Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary))
		})
		if first.Text != "" {
			ui.Text(first.Text).Selectable().Style(s.Width(s.Fill), s.MinWidth(0), s.FontSize(12), s.TextColor(t.TextSecondary))
		}
		a.requestControls(t, first, entry, respond, paused, switching)
	})
}

func (a *App) campSendReason(target campTarget) string {
	if a.host == nil || target.id == "" || target != a.campTargetFor(target.id) {
		return "会话不可用"
	}
	c := a.convByID(target.id)
	if runningTurnFor(c) != nil {
		return "任务完成后可发送"
	}
	if !a.agentEnabled(target.provider) {
		return "请先启用此 Agent"
	}
	if _, ok := a.handoffs[target.id]; ok {
		return "请先处理会话交接"
	}
	if a.edits[target.id] != nil || a.queued[target.id] != nil {
		return "请先处理会话中的重编或待发消息"
	}
	if a.readingNativeHistory(target.id) {
		return "正在同步会话"
	}
	if c.Native.ID != "" && a.historyBusy[target.id] == c.Native {
		return "请先在会话中刷新外部进度"
	}
	if campNeedsYou(c) {
		return "请先处理上方的请求"
	}
	return ""
}

func (a *App) campText(text string) bool {
	if strings.TrimSpace(text) == "" {
		return false
	}
	if _, _, command := agent.ParseCommand(text); command || text == "/" {
		a.pushToast("请在会话中使用斜杠命令", "neutral")
		return false
	}
	return true
}

func (a *App) campContinue(target campTarget, text string) bool {
	text = strings.TrimSpace(text)
	if a.campSendReason(target) != "" || !a.campText(text) {
		return false
	}
	c := a.convByID(target.id)
	m := data.Message{ID: a.uid("message"), Role: "user", Content: text, Timestamp: nowTime()}
	if !a.dispatchLive(c, &m, target.path, true) {
		return false
	}
	c.Messages = append(c.Messages, m)
	c.UpdatedAt = m.Timestamp
	a.bump(a.convRev)
	a.saveLocal()
	return true
}

func (a *App) clearCampDrafts(id string) {
	for target := range a.campDrafts {
		if target.id == id {
			delete(a.campDrafts, target)
		}
	}
}

func (a *App) campActions(t design.Tokens, id string) {
	ui.For(func() []campRequest { return a.campRequests(id) }, func(key campRequest) campRequest { return key }, func(key campRequest) { a.campRequestCard(t, key) })
	ui.DynamicOn(func() campTarget {
		if campNeedsYou(a.convByID(id)) {
			return campTarget{}
		}
		return a.campTargetFor(id)
	}, func(target campTarget) {
		if target.id == "" {
			return
		}
		if a.campDrafts == nil {
			a.campDrafts = map[campTarget]*ui.Signal[string]{}
		}
		draft := a.campDrafts[target]
		if draft == nil {
			draft = ui.NewSignal("")
			a.campDrafts[target] = draft
		}
		active := true
		ui.OnCleanup(func() { active = false })
		reason := func() string { return a.campSendReason(target) }
		send := func() {
			if active && a.campContinue(target, draft.Peek()) {
				draft.Set("")
			}
		}
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(4), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(7), s.Align(s.Center)).Children(func() {
				ui.TextInput(draft).Placeholder("继续这段会话…").OnSubmit(send).Label("继续会话："+id).Style(formInput(t), s.Grow(1), s.Width(0), s.MinWidth(0))
				button(t, BtnPrimary, BtnIcon, send, func() { treeIcon(icons.ArrowUp, 15) }).Label("发送追问："+id).Tooltip("发送到这段会话").Disabled(func() bool { return reason() != "" || strings.TrimSpace(draft.Get()) == "" }).Style(s.NoShrink(true), s.Radius(999), s.Disabled(s.Opacity(.4)))
			})
			ui.Text(func() string {
				if why := reason(); why != "" {
					return why
				}
				c := a.convByID(id)
				return a.agentName(target.provider) + " · " + permissionOptions[permissionValue(c.PermissionMode)].name
			}).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.MinWidth(0))
		})
	})
}
