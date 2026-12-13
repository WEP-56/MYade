package app

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/phone"
)

type mobileChoice struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}
type mobilePending struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind"`
	Title     string         `json:"title"`
	Details   string         `json:"details"`
	Choices   []mobileChoice `json:"choices"`
	FreeText  bool           `json:"freeText"`
	Multi     bool           `json:"multi"`
	Supported bool           `json:"supported"`
}
type mobileRequest struct {
	mobilePending
	key         campRequest
	allow, deny string
	choices     []string
}

func mobileOpaque(kind string, v ...any) string {
	b, _ := json.Marshal(v)
	return mobileID(kind, string(b))
}

// Same visibility limits as the list. Never route to the currently selected
// conversation, to an archived chat, or to a project removed from the sidebar.
func (a *App) mobileTarget(id string) *data.Conversation {
	if id == "" || a.closed {
		return nil
	}
	projects := map[string]bool{}
	for i, p := range a.projectList() {
		if i >= 200 {
			break
		}
		projects[p.ID] = true
	}
	count := 0
	for i := range a.convList() {
		c := &a.convs[i]
		if c.Archived || c.ID == "" || !projects[c.ProjectID] || !a.agentEnabled(c.AgentID) {
			continue
		}
		if mobileChatID(c) == id {
			return c
		}
		count++
		if count >= 200 {
			break
		}
	}
	return nil
}

func mobileChatID(c *data.Conversation) string {
	return mobileOpaque("chat", c.ProjectID, c.ID, c.AgentID)
}

// Only providers advertising a supervised or planning mode can accept
// phone text. Do not silently switch, upgrade, or inherit the foreground
// conversation’s settings. A session may narrow its provider's modes.
func (a *App) mobileSendAllowed(c *data.Conversation) bool {
	mode := permissionValue(c.PermissionMode)
	switch mode {
	case agent.PermissionAsk, agent.PermissionPlan, agent.PermissionPlanFirst:
	default:
		return false
	}
	if !slices.Contains(a.providers[c.AgentID].Permissions, mode) {
		return false
	}
	if cat := a.catalogs[c.ID]; cat != nil && cat.Permissions != nil && !slices.Contains(cat.Permissions, mode) {
		return false
	}
	return true
}

func (a *App) mobileReady(c *data.Conversation) bool {
	if c == nil || !a.mobileSendAllowed(c) || len(c.Messages) == 0 || c.BranchPending || a.designs.creating.Peek() == c.ProjectID {
		return false
	}
	return a.campSendReason(a.campTargetFor(c.ID)) == ""
}

// Only the explicit one-off allow and decline choices defined by each adapter
// are eligible. Never infer permissions from a translated label or Allow alone.
func mobileOnce(provider string, choices []data.TimelineChoice) (string, string) {
	var yes, no string
	switch provider {
	case agent.Codex:
		yes, no = "accept", "decline"
	case agent.Claude, agent.Antigravity:
		yes, no = "allow", "decline"
	case agent.OpenCode:
		yes, no = "once", "reject"
	default:
		return "", ""
	}
	accepted, rejected := false, false
	for _, ch := range choices {
		switch ch.ID {
		case yes:
			if accepted || !ch.Allow {
				return "", ""
			}
			accepted = true
		case no:
			if rejected || ch.Allow {
				return "", ""
			}
			rejected = true
		default:
			// Antigravity distinguishes multiple once options with suffixes.
			if strings.HasPrefix(ch.ID, yes+"-") || strings.HasPrefix(ch.ID, no+"-") {
				return "", ""
			}
		}
	}
	if !accepted || !rejected {
		return "", ""
	}
	return yes, no
}

func mobileLiteral(text string) bool {
	return utf8.ValidString(text) && !strings.Contains(text, "[已隐藏]") && !strings.HasSuffix(strings.TrimSpace(text), "…") && agent.MobileLiteral(text) && strings.IndexFunc(text, func(r rune) bool {
		return unicode.Is(unicode.Cf, r) || unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r'
	}) < 0
}

func (a *App) mobileRequests(c *data.Conversation) []mobileRequest {
	var out []mobileRequest
	keys := a.campRequests(c.ID)
	if len(keys) > 8 {
		keys = keys[:8]
	}
	for _, key := range keys {
		e := a.campEntry(key)
		if e.Request != data.RequestPending {
			continue
		}
		// Provider request IDs can repeat in different turns. Include owner,
		// turn, index and the complete request shape, not a visual list offset.
		id := mobileOpaque("action", key.id, key.project, key.path, key.provider, c.Native.ID, key.message, key.request, key.index, e.Title, e.Text, e.Choices, e.Secret, e.FreeText, e.MultiSelect, e.FollowUp)
		r := mobileRequest{key: key, mobilePending: mobilePending{ID: id, Kind: string(e.Kind), Title: "请在电脑端处理", Choices: []mobileChoice{}}}
		out = append(out, r)
		_, switching := a.handoffs[c.ID]
		turn := runningTurnFor(c)
		if a.host == nil || switching || a.edits[c.ID] != nil || a.readingNativeHistory(c.ID) || turn == nil || turn.Stopping || lastMessage(c).ID != key.message || key.request == "" || e.Secret || e.FollowUp != "" || e.Prefill != "" || len(e.Choices) > 32 || strings.TrimSpace(e.Title) == "" || len(e.Title)+len(e.Text) > 8192 || !mobileLiteral(e.Title) || !mobileLiteral(e.Text) {
			continue
		}
		matches := 0
		for _, other := range turn.Entries {
			if other.ID == key.request && (other.Request == data.RequestPending || other.Request == data.RequestSending) {
				matches++
			}
		}
		if matches != 1 {
			continue
		}
		switch e.Kind {
		case data.EntryApproval:
			if e.FreeText || e.MultiSelect || strings.TrimSpace(e.Text) == "" {
				continue
			}
			r.allow, r.deny = mobileOnce(c.AgentID, e.Choices)
			if r.allow == "" {
				continue
			}
		case data.EntryQuestion:
			r.Multi, r.FreeText = e.MultiSelect, e.FreeText
			seen := map[string]bool{}
			labels := 0
			valid := true
			for _, ch := range e.Choices {
				// RPC answers are existing choice IDs, never 'cancel', and never a
				// client-supplied provider option, policy, or command.
				if ch.ID == "cancel" {
					continue
				}
				labels += len(ch.Label)
				if ch.Allow || seen[ch.ID] || ch.ID == "" || strings.TrimSpace(ch.Label) == "" || labels > 4096 || !mobileLiteral(ch.Label) {
					valid = false
					break
				}
				if _, err := strconv.ParseUint(ch.ID, 10, 32); err != nil {
					switch ch.ID {
					case "true", "false", "yes", "no", "skip":
					default:
						valid = false
					}
				}
				seen[ch.ID] = true
				r.choices = append(r.choices, ch.ID)
				r.Choices = append(r.Choices, mobileChoice{mobileOpaque("choice", id, ch.ID), ch.Label})
			}
			if !valid || len(r.choices) == 0 && !r.FreeText {
				continue
			}
		default:
			continue
		}
		r.Title, r.Details, r.Supported = e.Title, e.Text, true
		out[len(out)-1] = r
	}
	return out
}

func (r mobileRequest) option(cmd phone.Action) (string, bool) {
	if !r.Supported {
		return "", false
	}
	if r.Kind == "approval" && cmd.Answers == nil {
		switch cmd.Decision {
		case "allow":
			return r.allow, r.allow != ""
		case "deny":
			return r.deny, r.deny != ""
		}
	}
	if r.Kind != "question" || cmd.Decision != "answer" || cmd.Answers == nil {
		return "", false
	}
	ans := cmd.Answers
	value := strings.TrimSpace(ans.Text)
	if value != "" && !r.FreeText {
		return "", false
	}
	if len(ans.Choices) == 0 && value == "" {
		return "", false
	}
	selected := map[string]bool{}
	for _, id := range ans.Choices {
		if selected[id] {
			return "", false
		}
		selected[id] = true
	}
	var ids []string
	for i, ch := range r.Choices {
		if selected[ch.ID] {
			ids = append(ids, r.choices[i])
		}
	}
	if len(ids) != len(selected) {
		return "", false
	}
	if r.Multi {
		return agent.MultiAnswer(ids, value), true
	}
	if len(ids) == 1 && value == "" {
		return ids[0], true
	}
	if len(ids) == 0 && value != "" {
		return "value:" + value, true
	}
	return "", false
}

// Called only on the UI thread after the device's current grant has been
// checked. No direct shell, unrestricted agent dispatch, bulk response,
// hidden follow-up prompts, steering, or implicit approval of a future turn.
func (a *App) mobileApply(cmd phone.Action) int {
	if a.closed || a.starting.Peek() || a.onboarding.Peek() != nil || a.host == nil {
		return 503
	}
	c := a.mobileTarget(cmd.ID)
	if c == nil || a.campTargetFor(c.ID).id == "" {
		return 404
	}
	if cmd.ActionID == "" {
		text := strings.TrimSpace(cmd.Text)
		if text == "" || strings.HasPrefix(text, "/") || cmd.Decision != "" || cmd.Answers != nil {
			return 400
		}
		if !a.mobileSendAllowed(c) {
			return 403
		}
		if !a.mobileReady(c) {
			return 409
		}
		if !a.campContinue(a.campTargetFor(c.ID), text) {
			return 503
		}
		return 200
	}
	for _, r := range a.mobileRequests(c) {
		if r.ID != cmd.ActionID {
			continue
		}
		if !r.Supported {
			return 409
		}
		option, ok := r.option(cmd)
		if !ok {
			return 400
		}
		a.respondIn(c.ID, r.key.message, r.key.request, option)
		// respondIn marks the exact entry Sending synchronously only when it
		// accepted dispatch. Provider settlement remains asynchronous.
		if a.campEntry(r.key).Request != data.RequestSending {
			return 409
		}
		return 200
	}
	return 409
}
