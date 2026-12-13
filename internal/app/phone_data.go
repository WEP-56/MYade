package app

import (
	"crypto/sha256"
	"encoding/base64"
	"myade/internal/data"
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
	Messages []mobileMessage `json:"messages"`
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
			add("assistant", finalReply(m.Turn))
			add("user", m.Content)
		case "agent", "assistant":
			if text := finalReply(m.Turn); text != "" {
				add("assistant", text)
			} else if m.Turn == nil {
				add("assistant", m.Content)
			}
		}
	}
	slices.Reverse(messages)
	return mobileDetail{messages}
}

func (a *App) mobileRead(id string) (any, bool) {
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
	if id == "" {
		for _, task := range a.campTasks(campIdle{}) {
			tasks[task.id] = task
		}
	}
	for i := range a.convList() {
		c := &a.convs[i]
		project, visible := projects[c.ProjectID]
		if !visible || c.Archived || c.ID == "" || !enabled[c.AgentID] {
			continue
		}
		cid := mobileID("chat", c.ID)
		if id != "" && cid == id {
			return mobileMessages(c), true
		}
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
	return out, id == ""
}
