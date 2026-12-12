package app

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"myade/internal/agent"
	"myade/internal/data"
)

type modelProbeState struct {
	loading bool
	problem string
}

func (a *App) probeModels(refresh bool) {
	if a.host == nil || a.currentComposerConfig().agent != agent.Codex || (!refresh && a.catalogs[agent.Codex] != nil) || a.modelProbe.Peek().loading || a.closed {
		return
	}
	host := a.host
	a.modelProbe.Set(modelProbeState{loading: true})
	post := a.post
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		cat, err := host.ReadCatalog(ctx, agent.Codex)
		post(func() {
			if a.closed {
				return
			}
			a.applyCodexCatalog(cat, err)
		})
	}()
}

func (a *App) applyCodexCatalog(cat agent.Catalog, err error) {
	state := modelProbeState{}
	switch {
	case err != nil:
		state.problem = err.Error()
	case len(cat.Models) == 0:
		state.problem = "Codex 未返回模型"
	}
	if state.problem == "" {
		a.catalogs[agent.Codex] = &cat
	} else {
		delete(a.catalogs, agent.Codex)
	}
	if a.draftAgent.Peek() == agent.Codex {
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
	a.modelProbe.Set(state)
}

func (a *App) liveCatalog() *agent.Catalog {
	a.convRev.Get()
	if c := a.catalogs[a.activeConv.Get()]; c != nil {
		return c
	}
	if a.currentComposerConfig().agent == agent.Codex && !a.modelProbe.Get().loading {
		return a.catalogs[agent.Codex]
	}
	return nil
}

type conversationHost interface {
	ReadCatalog(context.Context, string) (agent.Catalog, error)
	StartWithSettings(id, provider, cwd, text string, settings agent.Settings, sink agent.Sink, finish func(error)) error
	Respond(id, request, option string) error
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
					switch {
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
						if work.Status != "" {
							entry.ActivityStatus = work.Status
						}
					case e.Approval != nil:
						req := e.Approval
						entry := data.TimelineEntry{ID: req.ID, Kind: data.EntryApproval, Title: req.Title, Text: req.Detail, Request: data.RequestPending}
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
			t := settledTurn(row.Turn)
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
	if c.AgentID == agent.Codex {
		switch c.PermissionMode {
		case data.PermissionReview:
			cfg.Permission = agent.PermissionReview
		case data.PermissionAuto:
			cfg.Permission = agent.PermissionFull
		default:
			cfg.Permission = agent.PermissionAsk
		}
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

func settledTurn(old *data.Turn) *data.Turn {
	t := *old
	t.Entries = slices.Clone(old.Entries)
	t.State = data.TurnStopped
	for i := range t.Entries {
		if t.Entries[i].Request == data.RequestPending || t.Entries[i].Request == data.RequestSending {
			t.Entries[i].Request = data.RequestExpired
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

func (a *App) respondTurn(message, request, option string) {
	if a.host == nil {
		a.respondPreview(message, request, option)
		return
	}
	id := a.activeConv.Peek()
	_, m := a.liveMessage(id, message)
	if m == nil || m.Turn.State != data.TurnRunning {
		return
	}
	index := slices.IndexFunc(m.Turn.Entries, func(e data.TimelineEntry) bool { return e.ID == request && e.Request == data.RequestPending })
	if index < 0 {
		return
	}
	entry := m.Turn.Entries[index]
	oi := slices.IndexFunc(entry.Choices, func(o data.TimelineChoice) bool { return o.ID == option })
	if oi < 0 {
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
	post, h := a.post, a.host
	go func() {
		err := h.Respond(id, request, option)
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
				if row.Turn.State == data.TurnRunning {
					set(row, data.RequestPending, "")
				}
				a.pushToast(err.Error(), "warn")
				return
			}
			set(row, data.RequestAnswered, entry.Choices[oi].Label)
			a.saveLocal()
		})
	}()
}
