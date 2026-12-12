package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"myade/internal/agent"
	"myade/internal/agenthost"
	"myade/internal/data"
	"myade/internal/icons"
)

type modelProbeState struct {
	loading bool
	problem string
	catalog *agent.Catalog
}

func (a *App) bindHost(h conversationHost) {
	a.host = h
	a.inspectLocalAgent = h.Inspect
	a.providers = make(map[string]agenthost.ProviderInfo)
	var agents []data.Agent
	for _, p := range h.Providers() {
		a.providers[p.ID] = p
		ag := data.Agent{ID: p.ID, ShortName: p.Name, Icon: icons.AgentCustom, Color: "#64748b"}
		if known := a.agent(p.ID); known != nil {
			ag = *known
		}
		ag.Name, ag.Protocol, ag.Enabled = p.Name, data.Protocol(p.Protocol), true
		agents = append(agents, ag)
	}
	a.agents = agents
	if len(agents) > 0 {
		a.draftAgent.Set(agents[0].ID)
	}
}

func (a *App) modelProbe() modelProbeState {
	a.convRev.Get()
	return a.probes[a.currentComposerConfig().agent]
}

func (a *App) probeModels(refresh bool) {
	id := a.currentComposerConfig().agent
	probe := a.probes[id]
	if a.host == nil || !a.providers[id].Catalog || (!refresh && probe.catalog != nil) || probe.loading || a.closed {
		return
	}
	host := a.host
	a.probes[id] = modelProbeState{loading: true}
	a.bump(a.convRev)
	post := a.post
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		cat, err := host.ReadCatalog(ctx, id)
		post(func() {
			if a.closed {
				return
			}
			a.applyCatalog(id, cat, err)
		})
	}()
}

func (a *App) applyCatalog(id string, cat agent.Catalog, err error) {
	state := modelProbeState{}
	switch {
	case err != nil:
		state.problem = err.Error()
	case len(cat.Models) == 0:
		state.problem = "Agent 未返回模型"
	}
	if state.problem == "" {
		state.catalog = &cat
	}
	a.probes[id] = state
	if a.draftAgent.Peek() == id {
		selected := a.draftModel.Peek()
		if selected != "default" && !slices.ContainsFunc(cat.Models, func(m agent.Model) bool { return m.ID == selected }) {
			a.draftModel.Set("default")
			a.draftEffort.Set("default")
		}
		if selected == "default" {
			selected = cat.Current.Model
		}
		effort := a.draftEffort.Peek()
		if effort != "default" && !slices.ContainsFunc(cat.Models, func(m agent.Model) bool {
			return m.ID == selected && slices.ContainsFunc(m.Efforts, func(e agent.Effort) bool { return e.ID == effort })
		}) {
			a.draftEffort.Set("default")
		}
	}
	a.bump(a.convRev)
}

func (a *App) liveCatalog() *agent.Catalog {
	a.convRev.Get()
	if c := a.catalogs[a.activeConv.Get()]; c != nil {
		return c
	}
	return a.modelProbe().catalog
}

type conversationHost interface {
	Providers() []agenthost.ProviderInfo
	Inspect(context.Context, string) agent.Installation
	ReadCatalog(context.Context, string) (agent.Catalog, error)
	StartWithSettings(id, provider, cwd, text string, settings agent.Settings, sink agent.Sink, finish func(error)) error
	Respond(id, request, option string) error
	PrepareSteer(id, text string) func() error
	Cancel(id string)
	Close()
}

func (a *App) historyOnly(c *data.Conversation) bool {
	return a.host != nil && c != nil && len(c.Messages) > 0 && !a.liveIDs[c.ID]
}

func (a *App) liveModelChoices() []choice {
	options := []choice{{"default", "Agent 默认"}}
	if cat := a.liveCatalog(); cat != nil {
		for _, m := range cat.Models {
			if m.ID == "default" {
				continue
			}
			options = append(options, choice{m.ID, m.Label})
		}
	}
	return options
}

func (a *App) liveEffortChoices() []choice {
	options := []choice{{"default", "默认"}}
	if cat := a.liveCatalog(); cat != nil {
		model := a.currentComposerConfig().model
		if model == "default" {
			model = cat.Current.Model
		}
		for _, m := range cat.Models {
			if m.ID == model {
				for _, e := range m.Efforts {
					options = append(options, choice{e.ID, e.Label})
				}
				break
			}
		}
	}
	return options
}

// Start before committing the draft. Host callbacks post to the window, so the
// accepted user row is mounted before any event can be applied to it.
func (a *App) startLive(c *data.Conversation, m *data.Message, cwd string) bool {
	if a.host == nil {
		return true
	}
	if a.historyOnly(c) || len(m.Attachments) > 0 || m.Content == "" {
		return false
	}
	id, messageID, started := c.ID, m.ID, time.Now()
	post := a.post
	var mu sync.Mutex
	var events []agent.Event
	// Merge adjacent deltas while a UI delivery is already queued. An approval
	// always breaks the text stream, as in Paseo's stream coalescer.
	sink := func(ev agent.Event) {
		mu.Lock()
		schedule := len(events) == 0
		if n := len(events); n > 0 && ev.Text != "" && events[n-1].Text != "" {
			events[n-1].Text += ev.Text
		} else {
			events = append(events, ev)
		}
		mu.Unlock()
		if schedule {
			post(func() {
				mu.Lock()
				batch := events
				events = nil
				mu.Unlock()
				_, row := a.liveMessage(id, messageID)
				if row == nil || row.Turn.State != data.TurnRunning {
					return
				}
				turn := *row.Turn
				turn.Entries = slices.Clone(turn.Entries)
				for _, e := range batch {
					if e.Status != "" || e.Text != "" || e.Activity != nil || e.Approval != nil || e.Notice != "" {
						turn.Status = e.Status
					}
					switch {
					case e.EditorText != nil:
						if a.activeConv.Peek() == id && a.draft.Peek() == "" {
							a.draft.Set(*e.EditorText)
						} else if *e.EditorText != "" {
							turn.Entries = append(turn.Entries, data.TimelineEntry{ID: a.uid("suggestion"), Kind: data.EntryNotice, Title: "扩展建议输入 · " + *e.EditorText})
						}
					case e.Usage != nil:
						a.usage[id] = *e.Usage
					case e.Notice != "":
						turn.Entries = append(turn.Entries, data.TimelineEntry{ID: a.uid("notice"), Kind: data.EntryNotice, Title: e.Notice})
					case e.Catalog != nil:
						if len(e.Catalog.Models) > 0 {
							a.catalogs[id] = e.Catalog
						}
					case e.Activity != nil:
						work := e.Activity
						id := "activity:" + work.ID
						i := slices.IndexFunc(turn.Entries, func(e data.TimelineEntry) bool { return e.ID == id })
						if i < 0 {
							i = len(turn.Entries)
							turn.Entries = append(turn.Entries, data.TimelineEntry{ID: id, Kind: data.EntryActivity})
						}
						entry := &turn.Entries[i]
						if work.Kind != "" {
							entry.Activity = data.ActivityKind(work.Kind)
						}
						if work.Title != "" {
							entry.Title = work.Title
						}
						if work.Detail != "" || work.Status == "completed" {
							entry.Text = work.Detail
						}
						if work.Status != "" {
							entry.ActivityStatus = work.Status
						}
					case e.WithdrawnApproval != "":
						for i, entry := range turn.Entries {
							if (entry.Kind == data.EntryApproval || entry.Kind == data.EntryQuestion) && entry.ID == e.WithdrawnApproval {
								turn.Entries[i].Request = data.RequestExpired
							}
						}
					case e.Approval != nil:
						req := e.Approval
						entry := data.TimelineEntry{ID: req.ID, Kind: data.EntryApproval, Title: req.Title, Text: req.Detail, Request: data.RequestPending, FollowUp: req.FollowUp, FreeText: req.Input != nil}
						if req.Question {
							entry.Kind = data.EntryQuestion
							entry.MultiSelect = req.MultiSelect
							entry.NonBlocking = req.NonBlocking || req.FollowUp != ""
						}
						if req.Input != nil {
							entry.Secret = req.Input.Secret
							entry.Placeholder, entry.Prefill, entry.Multiline = req.Input.Placeholder, req.Input.Prefill, req.Input.Multiline
						}
						for _, o := range req.Options {
							entry.Choices = append(entry.Choices, data.TimelineChoice{ID: o.ID, Label: o.Label})
						}
						turn.Entries = append(turn.Entries, entry)
					case e.Text != "":
						n := len(turn.Entries)
						if n > 0 && turn.Entries[n-1].Kind == data.EntryText {
							turn.Entries[n-1].Text += e.Text
						} else {
							turn.Entries = append(turn.Entries, data.TimelineEntry{ID: a.uid("text"), Kind: data.EntryText, Text: e.Text})
						}
					}
				}
				row.Turn = &turn
				a.bump(a.convRev)
				// Persist outstanding approval cards promptly; streamed text is flushed
				// on completion/close instead of rewriting history for every delta.
				if slices.ContainsFunc(batch, func(e agent.Event) bool { return e.Approval != nil }) {
					a.saveLocal()
				}
			})
		}
	}
	finish := func(err error) {
		post(func() {
			_, row := a.liveMessage(id, messageID)
			if row == nil || row.Turn.State != data.TurnRunning {
				return
			}
			t := settledTurn(row.Turn, err == nil)
			t.ElapsedSeconds = int(time.Since(started).Seconds())
			t.State = data.TurnDone
			if errors.Is(err, context.Canceled) {
				t.State = data.TurnStopped
			} else if err != nil {
				t.State = data.TurnFailed
				t.Entries = append(t.Entries, data.TimelineEntry{ID: a.uid("error"), Kind: data.EntryNotice, Title: err.Error()})
			}
			row.Turn = t
			a.bump(a.convRev)
			a.saveLocal()
		})
	}
	cfg := agent.Settings{Model: c.Model, Effort: c.Effort}
	if len(a.providers[c.AgentID].Permissions) > 0 {
		cfg.Permission = permissionValue(c.PermissionMode)
	}
	if cfg.Model == "default" {
		cfg.Model = ""
	}
	if cfg.Effort == "default" {
		cfg.Effort = ""
	}
	m.Turn = &data.Turn{State: data.TurnRunning}
	a.liveIDs[id] = true
	if err := a.host.StartWithSettings(id, c.AgentID, cwd, m.Content, cfg, sink, finish); err != nil {
		finish(err)
	}
	return true
}

func settledTurn(old *data.Turn, keepFollowUps bool) *data.Turn {
	t := *old
	t.Status = ""
	t.Entries = slices.Clone(old.Entries)
	t.State = data.TurnStopped
	for i := range t.Entries {
		entry := &t.Entries[i]
		if entry.Kind == data.EntryActivity {
			switch entry.ActivityStatus {
			case "inProgress", "running", "in_progress", "pending":
				entry.ActivityStatus = "incomplete"
			}
		}
		if keepFollowUps && entry.FollowUp != "" {
			continue
		}
		if entry.Request == data.RequestPending || entry.Request == data.RequestSending {
			entry.Request = data.RequestExpired
		}
	}
	return &t
}

func (a *App) liveMessage(id, message string) (*data.Conversation, *data.Message) {
	if a.closed {
		return nil, nil
	}
	c := a.convByID(id)
	m := lastMessage(c)
	if m == nil || m.ID != message || m.Turn == nil {
		return c, nil
	}
	return c, m
}

func (a *App) stopTurn() {
	if a.host == nil {
		a.stopPreview()
		return
	}
	if a.runningTurn() != nil {
		a.host.Cancel(a.activeConv.Peek())
	}
}

// A follow-up group produces one conversational reply once every card is answered.
func (a *App) prepareFollowUp(c *data.Conversation, m *data.Message, index int, answer string, dismiss bool) string {
	t := *m.Turn
	t.Entries = slices.Clone(t.Entries)
	e := &t.Entries[index]
	e.Request, e.Answer = data.RequestAnswered, answer
	var pairs []string
	for i := range t.Entries {
		q := &t.Entries[i]
		if q.FollowUp != e.FollowUp {
			continue
		}
		if dismiss {
			q.Request, q.Answer = data.RequestAnswered, "已取消"
		}
		if q.Request == data.RequestAnswered {
			pairs = append(pairs, q.Title+"\n"+q.Answer)
		} else {
			pairs = nil
			break
		}
	}
	text := ""
	if !dismiss && len(pairs) > 0 {
		text = "以下是对提问的回答：\n\n" + strings.Join(pairs, "\n\n")
	}
	m.Turn = &t
	if text != "" && a.runningTurn() != nil {
		return text
	}
	if text != "" {
		reply := data.Message{ID: a.uid("message"), Role: "user", Content: text, Timestamp: nowTime()}
		if !a.startLive(c, &reply, a.projectByID(c.ProjectID).Path) {
			e.Request, e.Answer = data.RequestPending, ""
			return ""
		}
		c.Messages = append(c.Messages, reply)
		c.UpdatedAt = reply.Timestamp
	}
	a.bump(a.convRev)
	a.saveLocal()
	return ""
}

func (a *App) respondTurn(message, request, option string) {
	if a.host == nil {
		a.respondPreview(message, request, option)
		return
	}
	id := a.activeConv.Peek()
	c := a.convByID(id)
	if c == nil || c.Archived || a.historyOnly(c) {
		return
	}
	mi := slices.IndexFunc(c.Messages, func(m data.Message) bool { return m.ID == message })
	if mi < 0 {
		return
	}
	m := &c.Messages[mi]
	if m.Turn == nil {
		return
	}
	index := slices.IndexFunc(m.Turn.Entries, func(e data.TimelineEntry) bool { return e.ID == request && e.Request == data.RequestPending })
	if index < 0 {
		return
	}
	entry := m.Turn.Entries[index]
	oi := slices.IndexFunc(entry.Choices, func(o data.TimelineChoice) bool { return o.ID == option })
	var label string
	if oi >= 0 {
		label = entry.Choices[oi].Label
	} else if entry.Kind == data.EntryQuestion && entry.FreeText {
		label = "已提交"
		if option == "cancel" {
			label = "已取消"
		}
	} else {
		return
	}
	h := a.host
	send := func() error { return h.Respond(id, request, option) }
	if entry.FollowUp != "" {
		if value, ok := strings.CutPrefix(option, "value:"); ok {
			if strings.TrimSpace(value) == "" {
				return
			}
			label = value
		}
		text := a.prepareFollowUp(c, m, index, label, option == "cancel")
		if text == "" {
			return
		}
		send = h.PrepareSteer(id, text)
	} else if m.Turn.State != data.TurnRunning {
		return
	}
	set := func(m *data.Message, state data.RequestState, answer string) {
		t := *m.Turn
		t.Entries = slices.Clone(t.Entries)
		t.Entries[index].Request = state
		t.Entries[index].Answer = answer
		m.Turn = &t
		a.bump(a.convRev)
	}
	set(m, data.RequestSending, "")
	post := a.post
	go func() {
		err := send()
		post(func() {
			// A fast provider can finish (or the user can send again) before this acknowledgement arrives.
			if a.closed {
				return
			}
			c := a.convByID(id)
			if c == nil {
				return
			}
			mi := slices.IndexFunc(c.Messages, func(m data.Message) bool { return m.ID == message })
			if mi < 0 {
				return
			}
			row := &c.Messages[mi]
			if row.Turn == nil || index >= len(row.Turn.Entries) || row.Turn.Entries[index].ID != request {
				return
			}
			if err != nil {
				if row.Turn.Entries[index].Request == data.RequestSending && (row.Turn.State == data.TurnRunning || entry.FollowUp != "") {
					set(row, data.RequestPending, "")
				}
				a.pushToast(err.Error(), "warn")
				return
			}
			set(row, data.RequestAnswered, label)
			a.saveLocal()
		})
	}()
}
