package app

import (
	"fmt"
	"maps"
	"slices"
	"time"

	"myade/internal/data"
)

func forkPoint(m data.Message) bool {
	return m.ID != "" && m.Role == "user" && !m.Unsent && m.Turn != nil && m.Turn.State == data.TurnDone
}

func forkLabel(m data.Message) string {
	if m.Content == "" && len(m.Attachments) > 0 {
		return shortTitle(m.Attachments[0].Label)
	}
	return shortTitle(m.Content)
}

func (a *App) forkTitle(projectID, label string) string {
	taken := make(map[string]bool)
	for i := range a.convs {
		if c := &a.convs[i]; c.ProjectID == projectID {
			taken[c.Title] = true
		}
	}
	title := "分支 · " + label
	for n := 2; taken[title]; n++ {
		title = fmt.Sprintf("分支 %d · %s", n, label)
	}
	return title
}

func (a *App) forkSource(id string) *data.Conversation {
	if a.activeConv.Get() != id {
		return nil
	}
	return a.forkableConversation(id)
}

func (a *App) forkableConversation(id string) *data.Conversation {
	c := a.convByID(id)
	if c == nil || c.Archived || runningTurnFor(c) != nil || a.projectByID(c.ProjectID).ID == "" {
		return nil
	}
	return c
}

func (a *App) forkConversation(sourceID, messageID string) {
	// Revalidate both IDs: a delayed click must not branch a different session
	// that happens to share this message in its own history.
	source := a.forkSource(sourceID)
	if source == nil {
		return
	}
	i := slices.IndexFunc(source.Messages, func(m data.Message) bool { return m.ID == messageID })
	if i < 0 || !forkPoint(source.Messages[i]) {
		return
	}
	a.createFork(source, i)
}

// Sidebar actions target the row under the pointer, not the selected chat.
// Do not switch to the source first: that would disturb its parked draft.
func (a *App) latestForkPoint(id string) (*data.Conversation, int) {
	if c := a.forkableConversation(id); c != nil {
		for i := len(c.Messages) - 1; i >= 0; i-- {
			if forkPoint(c.Messages[i]) {
				return c, i
			}
		}
	}
	return nil, -1
}

func (a *App) createFork(source *data.Conversation, i int) {
	fork := forkSnapshot(source, i)
	fork.Title = a.forkTitle(fork.ProjectID, forkLabel(source.Messages[i]))
	fork.ID, fork.UpdatedAt = a.uid("session"), nowTime()
	a.convs = append([]data.Conversation{fork}, a.convs...)
	a.bump(a.convRev)
	a.setProjectExpanded(fork.ProjectID, true)
	a.selectConversation(fork.ID)
	a.saveLocal()
	a.composerInput.Focus()
	a.pushToast("已创建独立分支，首次发送将附上分支前的对话记录", "success")
}

// A branch is local display history, not a provider session. startLive opens
// a fresh session and projects the usual bounded history on the first send.
func forkSnapshot(source *data.Conversation, index int) data.Conversation {
	anchor := source.Messages[index]
	c := data.Conversation{
		BranchPending: true,
		ProjectID:     source.ProjectID,
		AgentID:       source.AgentID, Model: source.Model, Effort: source.Effort,
		PermissionMode: data.PermissionSupervised,
		Messages:       slices.Clone(source.Messages[:index+1]),
		// The standalone canvas is not versioned per turn. Copy its current
		// contents independently; they are never part of the history prefix.
		CanvasItems: copyCanvasItems(source.CanvasItems), CanvasStrokes: copyCanvasStrokes(source.CanvasStrokes),
	}
	if anchor.AgentID != "" && anchor.AgentID != c.AgentID {
		c.AgentID, c.Model, c.Effort = anchor.AgentID, "default", "default"
	} else if source.PermissionMode == data.PermissionPlan || source.PermissionMode == data.PermissionPlanFirst {
		c.PermissionMode = source.PermissionMode
	}
	for i := range c.CanvasItems {
		c.CanvasItems[i].Swatches = slices.Clone(c.CanvasItems[i].Swatches)
	}
	for i := range c.CanvasStrokes {
		c.CanvasStrokes[i].Points = slices.Clone(c.CanvasStrokes[i].Points)
	}
	for i := range c.Messages {
		m := &c.Messages[i]
		// Paths refer to immutable clipboard files. sweepPictures marks every
		// stored conversation, including archived ones, before collecting them.
		m.Attachments = slices.Clone(m.Attachments)
		m.ToolSteps = slices.Clone(m.ToolSteps)
		if m.CanvasBadge != nil {
			badge := *m.CanvasBadge
			m.CanvasBadge = &badge
		}
		if m.Permission != nil {
			p := *m.Permission
			if p.Status == "pending" {
				p.Status = "expired"
			}
			m.Permission = &p
		}
		if m.Turn != nil {
			m.Turn = forkTurn(m.Turn)
		}
	}
	return c
}

func forkTurn(source *data.Turn) *data.Turn {
	turn := settledTurn(source, false)
	if source.State != data.TurnRunning {
		turn.State = source.State
	}
	turn.StartedAt = time.Time{}
	for i := range turn.Entries {
		e := &turn.Entries[i]
		e.Choices = slices.Clone(e.Choices)
		if e.Media != nil {
			media := *e.Media
			e.Media = &media
		}
		if e.IntelligentUI != nil {
			copy := *e.IntelligentUI
			copy.State = maps.Clone(copy.State)
			e.IntelligentUI = &copy
		}
		if e.Card != nil {
			card := *e.Card
			card.Items = slices.Clone(card.Items)
			e.Card = &card
		}
		e.StartedAt = time.Time{}
		e.FollowUp, e.Prefill, e.Placeholder = "", "", ""
		if e.Secret && e.Answer != "" {
			e.Answer = "••••"
		}
		e.Secret, e.FreeText, e.Multiline, e.MultiSelect, e.NonBlocking = false, false, false, false, false
	}
	return turn
}
