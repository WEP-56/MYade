package app

import (
	"crypto/sha256"
	"encoding/base64"
	"myade/internal/data"
	"myade/internal/phone"
	"slices"
	"strings"
)

// Mobile receives a projection, never a marshaled Project/Conversation. IDs
// can originate from provider metadata: hash them before they leave the app.
func mobileID(kind, id string) string {
	sum := sha256.Sum256([]byte(kind + "\x00" + id))
	return base64.RawURLEncoding.EncodeToString(sum[:16])
}
func mobileText(text string, limit int) string {
	n := 0
	for pos := range text {
		if n == limit {
			return text[:pos] + "…"
		}
		n++
	}
	return text
}

type mobileEntry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type mobileChat struct {
	ID      string `json:"id"`
	Project string `json:"project"`
	Agent   string `json:"agent"`
	Title   string `json:"title"`
	State   string `json:"state"`
	Stamp   string `json:"stamp"`
	Badge   string `json:"badge"`
}
type mobileIndex struct {
	Agents   []mobileEntry `json:"agents"`
	Projects []mobileEntry `json:"projects"`
	Chats    []mobileChat  `json:"chats"`
}
type mobileMessage struct {
	Role string `json:"role"`
	Text string `json:"text"`
}
type mobileDetail struct {
	SendReason string          `json:"sendReason,omitempty"`
	SendReady  bool            `json:"sendReady"`
	Pending    []mobilePending `json:"pending"`
	Messages   []mobileMessage `json:"messages"`
}

// Read only original visible bubbles and the final settled response. Never
// include system handoff prompts, drafts, unsent text, tool entries or files.
func mobileMessages(c *data.Conversation) mobileDetail {
	messages := []mobileMessage{}
	add := func(role, text string) {
		if len(messages) < 30 && strings.TrimSpace(text) != "" {
			messages = append(messages, mobileMessage{role, mobileText(text, 2000)})
		}
	}
	for _, m := range slices.Backward(c.Messages) {
		if len(messages) >= 30 {
			break
		}
		if m.Unsent {
			continue
		}
		switch m.Role {
		case "user":
			add("assistant", mobileUIReply(m.Turn))
			add("user", m.Content)
		case "agent", "assistant":
			if text := mobileUIReply(m.Turn); text != "" {
				add("assistant", text)
			} else if m.Turn == nil {
				add("assistant", m.Content)
			}
		}
	}
	slices.Reverse(messages)
	return mobileDetail{Messages: messages, Pending: []mobilePending{}}
}

func mobileUIReply(turn *data.Turn) string {
	text := finalReply(turn)
	if turn == nil || turn.State != data.TurnDone {
		return text
	}
	for _, e := range turn.Entries {
		if e.Kind != data.EntryIntelligentUI || e.IntelligentUI == nil {
			continue
		}
		if text != "" {
			text += "\n\n"
		}
		text += "[Intelligent UI: " + mobileText(e.IntelligentUI.Spec.Title, 100) + " · 请在桌面端查看交互界面]"
	}
	return text
}

func (a *App) mobileRead(id string) (any, bool) { return a.mobileReadWith(id, phone.Access{}) }
func (a *App) mobileReadWith(id string, scope phone.Access) (any, bool) {
	if id != "" {
		c := a.mobileTarget(id)
		if c == nil {
			return nil, false
		}
		detail := mobileMessages(c)
		detail.SendReady = scope.SendEnabled && a.mobileReady(c)
		if scope.SendEnabled && !detail.SendReady {
			if !a.mobileSendAllowed(c) {
				detail.SendReason = "当前会话权限仅支持在电脑端发送"
			} else {
				detail.SendReason = a.campSendReason(a.campTargetFor(c.ID))
				if detail.SendReason == "" {
					detail.SendReason = "请先在电脑端继续此会话"
				}
			}
		}
		if scope.ResolveEnabled {
			for _, r := range a.mobileRequests(c) {
				detail.Pending = append(detail.Pending, r.mobilePending)
			}
		}
		return detail, true
	}

	out := mobileIndex{[]mobileEntry{}, []mobileEntry{}, []mobileChat{}}
	projects := map[string]string{}
	for _, p := range a.projectList() {
		if len(out.Projects) >= 200 {
			break
		}
		pid := mobileID("project", p.ID)
		projects[p.ID] = pid
		out.Projects = append(out.Projects, mobileEntry{pid, mobileText(p.Name, 120)})
	}
	enabled := map[string]bool{}
	for _, ag := range a.enabledAgents() {
		enabled[ag.ID] = true
		out.Agents = append(out.Agents, mobileEntry{ag.ID, ag.Name})
	}
	tasks := map[string]campTask{}
	for _, task := range a.campTasks(campIdle{}) {
		tasks[task.id] = task
	}
	for i := range a.convList() {
		c := &a.convs[i]
		project, visible := projects[c.ProjectID]
		if !visible || c.Archived || c.ID == "" || !enabled[c.AgentID] {
			continue
		}
		cid := mobileChatID(c)
		row := mobileChat{ID: cid, Project: project, Agent: c.AgentID, Title: mobileText(c.Title, 120), State: "idle"}
		if row.Title == "" {
			row.Title = "未命名会话"
		}
		if task, ok := tasks[c.ID]; ok {
			row.State = []string{"need", "working", "done"}[task.group]
			row.Stamp = mobileText(task.stamp, 32)
			row.Badge = task.badge
		}
		out.Chats = append(out.Chats, row)
		if len(out.Chats) >= 200 {
			break
		}
	}
	return out, true
}
