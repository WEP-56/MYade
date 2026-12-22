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
	"myade/internal/intelligentui"
	"myade/internal/mediastore"
	"myade/internal/workspace"
)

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

func (a *App) waitingForModels() bool {
	state := a.modelProbe()
	return state.loading && a.liveCatalog() == nil
}

func (a *App) probeModels() { a.probeCatalog(false) }

func (a *App) probeCatalog(forCommands bool) {
	a.probeFor(a.currentComposerConfig().agent, a.activeProject(), forCommands, true)
}

func (a *App) probeFor(id string, project data.Project, forCommands, reconcileDraft bool) {
	probe := a.probes[id]
	if a.host == nil || !a.agentEnabled(id) || !a.providers[id].Catalog || probe.loading || a.closed {
		return
	}
	host := a.host
	var cached agent.ConfigRevision
	// A model-only ACP reply is not a negative command cache. Retry once
	// on the next explicit slash opening, never while filtering its rows.
	if probe.catalog != nil && (reconcileDraft || probe.catalogProject == project.ID) && probe.problem == "" && !(forCommands && id == agent.Antigravity && probe.catalog.Commands == nil) {
		cached = probe.revision(project.ID)
	}
	probeCtx, stopProbe := context.WithCancel(context.Background())
	probe.cancel = stopProbe
	probe.loading, probe.problem = true, ""
	a.probes[id] = probe
	a.bump(a.convRev)
	post := a.post
	go func() {
		timeout := 8 * time.Second
		if id == agent.Codex {
			// Allow the full Codex handshake on demand, without increasing
			// the desktop's initial startup wait or other agents' budgets.
			timeout = 20 * time.Second
		}
		ctx, cancel := context.WithTimeout(probeCtx, timeout)
		defer cancel()
		result := checkCatalog(ctx, host, id, project.Path, cached)
		post(func() {
			defer stopProbe()
			if a.closed || probeCtx.Err() != nil {
				return
			}
			a.publishCatalog(id, project.ID, result, reconcileDraft)
		})
	}()
}

func (a *App) applyCatalog(id, project string, result catalogResult) {
	a.publishCatalog(id, project, result, true)
}
func (a *App) publishCatalog(id, project string, result catalogResult, reconcileDraft bool) {
	if !a.agentEnabled(id) {
		return
	}
	state := a.probes[id]
	state.cancel = nil
	state.loading, state.problem = false, ""
	defer a.bump(a.convRev)
	cat := result.catalog
	if result.err != nil || (cat != nil && len(cat.Models) == 0) {
		// A failed refresh must never reset the last working selection.
		state.problem = "未能读取模型，请重新打开列表重试"
		if id == agent.Codex {
			// Do not display raw CLI/RPC errors: they can echo private config.
			switch {
			case errors.Is(result.err, context.DeadlineExceeded):
				state.problem = "读取超时，请检查网络后重试"
			case result.err == nil:
				state.problem = "Codex 未返回可见模型，请检查 CLI 配置"
			default:
				state.problem = "读取失败，请检查 Codex CLI 登录和配置"
			}
		} else if result.err != nil && state.catalog == nil {
			state.problem = result.err.Error()
		}
		a.probes[id] = state
		return
	}
	old := state.revision(project)
	if state.projects == nil {
		state.projects = make(map[string][32]byte)
	}
	state.user, state.projects[project] = result.revision.User, result.revision.Project
	if cat == nil {
		a.probes[id] = state
		return
	}
	if configChanged(old, result.revision) {
		// Don't let idle session metadata mask a fresh catalog. Running
		// sessions retain their own capabilities until the turn settles.
		global := old.User != result.revision.User
		for i := range a.convs {
			c := &a.convs[i]
			if c.AgentID == id && (global || c.ProjectID == project) && runningTurnFor(c) == nil {
				delete(a.catalogs, c.ID)
			}
		}
	}
	state.catalog, state.catalogProject = cat, project
	a.probes[id] = state
	if reconcileDraft && a.draftAgent.Peek() == id {
		if cat.Permissions != nil && !slices.Contains(cat.Permissions, permissionValue(a.permission.Peek())) {
			a.permission.Set(data.PermissionSupervised)
		}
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
}

// A conversation can lose a model or a level while the picker is open.
// A nil Efforts list on an inactive model is still unknown until selected.
func reconcileCatalog(c *data.Conversation, cat *agent.Catalog) {
	if cat.Permissions != nil && !slices.Contains(cat.Permissions, permissionValue(c.PermissionMode)) {
		c.PermissionMode = data.PermissionSupervised
	}
	if cat.Models == nil {
		return
	}
	model := c.Model
	if model == "default" {
		model = cat.Current.Model
	}
	for _, m := range cat.Models {
		if m.ID != model {
			continue
		}
		if (m.Efforts != nil || model == cat.Current.Model) && !slices.ContainsFunc(m.Efforts, func(e agent.Effort) bool { return e.ID == c.Effort }) {
			c.Effort = "default"
		}
		return
	}
	if model != "" {
		c.Model, c.Effort = "default", "default"
	}
}

func (a *App) liveCatalog() *agent.Catalog {
	if a.composerUnavailable() {
		return nil
	}
	a.convRev.Get()
	if c := a.catalogs[a.activeConv.Get()]; c != nil && !a.handoffPending() {
		// The session's skills/list can succeed independently of model/list.
		// Preserve workspace commands without masking a successful model probe.
		if len(c.Models) == 0 && a.currentComposerConfig().agent == agent.Codex {
			if models := a.modelProbe().catalog; models != nil {
				merged := *c
				merged.Current, merged.Models = models.Current, models.Models
				return &merged
			}
		}
		return c
	}
	return a.modelProbe().catalog
}

type conversationHost interface {
	Providers() []agenthost.ProviderInfo
	SetDisabledAgents(map[string]bool)
	Inspect(context.Context, string) agent.Installation
	InspectConfig(string, string) agent.ConfigRevision
	ReadCatalog(context.Context, string) (agent.Catalog, error)
	ReadSessionCommands(context.Context, string) []agent.Command
	StartTurn(request agenthost.TurnRequest, sink agent.Sink, finish func(error)) error
	PrepareResponse(id, request, option string) func() error
	PrepareSteer(id, text string) func() error
	PrepareSteerAttachments(id, text string, files []agent.Attachment) (func() error, bool)
	Cancel(id string)
	Drop(id string)
	Close()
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
			if m.ID != model {
				continue
			}
			// Some agents only publish levels for the selected model. Never
			// override an active model's explicit lack of levels with probe data.
			levels := m.Efforts
			if levels == nil && model != cat.Current.Model {
				if probe := a.modelProbe().catalog; probe != nil {
					for _, known := range probe.Models {
						if known.ID == model {
							levels = known.Efforts
							break
						}
					}
				}
			}
			for _, e := range levels {
				options = append(options, choice{e.ID, e.Label})
			}
			break
		}
	}
	return options
}

// Start before committing the draft. Host callbacks post to the window, so the
// accepted user row is mounted before any event can be applied to it.
func (a *App) startLive(c *data.Conversation, m *data.Message, cwd string) bool {
	return a.dispatchLive(c, m, cwd, false)
}

// Inline composers keep their text and do not insert a failed row when
// the host refuses the request synchronously. Once accepted, both surfaces
// share the same stream, persistence, retry and completion path.
func (a *App) dispatchLive(c *data.Conversation, m *data.Message, cwd string, keepOnRefusal bool) bool {
	if a.host == nil {
		return true
	}
	id := c.ID
	next, switching := a.handoffs[id]
	if !switching {
		next = composerConfig{c.AgentID, c.Model, c.Effort, c.PermissionMode}
	}
	if !a.agentEnabled(next.agent) {
		a.pushToast("请先在设置的 Agent 管理中启用该 Agent", "warn")
		return false
	}
	if a.readingNativeHistory(c.ID) {
		a.pushToast("正在同步 "+a.agentName(c.AgentID)+" 历史，请稍后再发送", "neutral")
		return false
	}
	if c.ProjectID != "" && a.designs.creating.Peek() == c.ProjectID {
		a.pushToast("设计工程正在创建，请稍后发送", "neutral")
		return false
	}
	if c.Archived || runningTurnFor(c) != nil || (len(m.Attachments) == 0 && m.Content == "") {
		return false
	}
	_, _, command := agent.ParseCommand(m.Content)
	if command && len(m.Attachments) != 0 {
		a.pushToast("命令不支持附件，请先移除附件或改为普通消息", "warn")
		return false
	}
	files, ok := a.prepareAttachments(cwd, m.Attachments)
	if !ok {
		return false
	}
	messageID, started := m.ID, time.Now()
	if !switching && a.edits[id] == nil && c.Native.ID != "" && c.Native == a.historyBusy[id] {
		a.pushToast("请等外部任务结束，刷新历史后再发送", "warn")
		return false
	}
	m.AgentID, m.Unsent = next.agent, switching
	post := a.post
	var mu sync.Mutex
	type delivery struct {
		agent.Event
		media *data.Attachment
	}
	outputs := mediastore.Turn{Store: a.media, Provider: next.agent, Cwd: cwd}
	var events []delivery
	var recorded agent.TurnTokens
	var models agent.ModelTokens
	// Merge adjacent deltas while a UI delivery is already queued. An approval
	// always breaks the text stream, as in Paseo's stream coalescer.
	sink := func(ev agent.Event) {
		// Materialize only a typed output, on the host worker, before queuing
		// anything to the window. Never retain transport bytes in the batch.
		var output *data.Attachment
		if ev.Media != nil {
			output, ev.Notice = outputs.Receive(ev.Media)
			if output == nil && ev.Notice == "" {
				return
			}
			ev.Media = nil
		}
		mu.Lock()
		schedule := len(events) == 0
		if n := len(events); n > 0 && ev.Text != "" && ev.NativeID == "" && ev.NativeTurnID == "" && events[n-1].Text != "" {
			events[n-1].Text += ev.Text
		} else {
			events = append(events, delivery{Event: ev, media: output})
		}
		mu.Unlock()
		if schedule {
			post(func() {
				mu.Lock()
				batch := events
				events = nil
				mu.Unlock()
				conv, row := a.liveMessage(id, messageID)
				if row == nil || row.Turn.State != data.TurnRunning {
					return
				}
				turn := *row.Turn
				turn.Entries = slices.Clone(turn.Entries)
				before := conv.Native
				for _, e := range batch {
					if conv.AgentID == next.agent {
						if e.NativeID != "" && e.NativeID != conv.Native.ID {
							conv.Native = data.NativeBinding{Provider: next.agent, Cwd: cwd, ID: e.NativeID}
						}
						if e.NativeTurnID != "" && conv.Native.ID != "" {
							conv.Native.TurnID = e.NativeTurnID
						}
					}
					if e.Recorded.Total > 0 {
						recorded, models = e.Recorded, e.ByModel
					}
					if e.media != nil || e.Status != "" || e.Text != "" || e.Activity != nil || e.Approval != nil || e.Notice != "" {
						turn.Status = e.Status
					}
					switch {
					case e.IntelligentUI != nil:
						if turn.Stopping {
							continue
						}
						incoming := *e.IntelligentUI
						fields, err := intelligentui.Validate(incoming.Spec)
						if err != nil {
							continue
						}
						entryID := "ui:" + incoming.ID
						i := slices.IndexFunc(turn.Entries, func(e data.TimelineEntry) bool { return e.ID == entryID && e.Kind == data.EntryIntelligentUI })
						var old map[string]any
						if i >= 0 {
							if turn.Entries[i].IntelligentUI == nil || turn.Entries[i].IntelligentUI.Revision >= incoming.Revision {
								continue
							}
							old = turn.Entries[i].IntelligentUI.State
						}
						incoming.State = intelligentui.Initial(fields, old)
						entry := data.TimelineEntry{ID: entryID, Kind: data.EntryIntelligentUI, Title: incoming.Spec.Title, IntelligentUI: &incoming}
						if i >= 0 {
							turn.Entries[i] = entry
						} else {
							turn.Entries = append(turn.Entries, entry)
						}
					case e.media != nil:
						turn.Entries = append(turn.Entries, data.TimelineEntry{ID: a.uid("media"), Kind: data.EntryMedia, Media: e.media})
					case e.SteerReady:
						turn.SteerReady = !turn.Stopping
					case e.EditorText != nil:
						if a.activeConv.Peek() == id && a.draft.Peek() == "" {
							a.draft.Set(*e.EditorText)
						} else if *e.EditorText != "" {
							turn.Entries = append(turn.Entries, data.TimelineEntry{ID: a.uid("suggestion"), Kind: data.EntryNotice, Title: "扩展建议输入 · " + *e.EditorText})
						}
					case e.Usage != nil:
						a.usage[id] = *e.Usage
						turn.TotalTokens = e.Usage.Total
						turn.ContextUsed, turn.ContextWindow = e.Usage.ContextUsed, e.Usage.ContextWindow
					case e.Notice != "":
						turn.Entries = append(turn.Entries, data.TimelineEntry{ID: a.uid("notice"), Kind: data.EntryNotice, Title: e.Notice})
					case e.Catalog != nil:
						if len(e.Catalog.Models) > 0 || e.Catalog.Permissions != nil || e.Catalog.Commands != nil {
							a.catalogs[id] = e.Catalog
							reconcileCatalog(conv, e.Catalog)
						}
					case e.Activity != nil:
						work := e.Activity
						id := "activity:" + work.ID
						i := slices.IndexFunc(turn.Entries, func(e data.TimelineEntry) bool { return e.ID == id })
						if i < 0 {
							i = len(turn.Entries)
							turn.Entries = append(turn.Entries, data.TimelineEntry{ID: id, Kind: data.EntryActivity, StartedAt: time.Now()})
						}
						entry := &turn.Entries[i]
						if work.Kind != "" {
							entry.Activity = data.ActivityKind(work.Kind)
						}
						if work.Title != "" {
							entry.Title = work.Title
							if entry.Activity != data.ActivityPlan && entry.Activity != data.ActivityThought {
								entry.Title = strings.Join(strings.Fields(agent.ToolPreview(work.Title)), " ")
								if title := []rune(entry.Title); len(title) > 180 {
									entry.Title = string(title[:180]) + "…"
								}
							}
						}
						if work.Detail != "" {
							entry.Text = work.Detail
							if entry.Activity != data.ActivityPlan && entry.Activity != data.ActivityThought {
								entry.Text = agent.ToolPreview(work.Detail)
							}
						}
						if work.Input != "" {
							entry.ToolInput = agent.ToolPreview(work.Input)
						}
						if work.Output != "" {
							entry.ToolOutput = agent.ToolPreview(work.Output)
						}
						if work.Status != "" {
							entry.ActivityStatus = work.Status
							if workRunning(work.Status) && entry.StartedAt.IsZero() {
								entry.StartedAt, entry.DurationMS = time.Now(), 0
							} else if !workRunning(work.Status) && !entry.StartedAt.IsZero() {
								entry.DurationMS = time.Since(entry.StartedAt).Milliseconds()
								entry.StartedAt = time.Time{}
							}
						}
					case e.WithdrawnApproval != "":
						for i, entry := range turn.Entries {
							if (entry.Kind == data.EntryApproval || entry.Kind == data.EntryQuestion) && entry.ID == e.WithdrawnApproval {
								turn.Entries[i].Request = data.RequestExpired
							}
						}
					case e.Approval != nil:
						if turn.Stopping {
							continue
						}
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
							entry.Choices = append(entry.Choices, data.TimelineChoice{ID: o.ID, Label: o.Label, Allow: o.Allow})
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
				// Persist media and outstanding approval cards promptly; streamed text is flushed
				// on completion/close instead of rewriting history for every delta.
				if before != conv.Native || slices.ContainsFunc(batch, func(e delivery) bool { return e.Approval != nil || e.media != nil || e.IntelligentUI != nil }) {
					a.saveLocal()
				}
			})
		}
	}
	project := c.ProjectID
	revision := a.probes[next.agent].revision(project)
	var diff *workspace.TurnDiff
	var designEnd func()
	finish := func(err error) {
		post(func() {
			if designEnd != nil {
				designEnd()
				designEnd = nil
			}
			conv, row := a.liveMessage(id, messageID)
			if row == nil || row.Turn.State != data.TurnRunning {
				return
			}
			if row.Unsent {
				delete(a.handoffs, id)
			}
			t := settledTurn(row.Turn, err == nil && !row.Turn.Stopping)
			if row.Unsent {
				t.Entries = append(t.Entries, data.TimelineEntry{ID: a.uid("handoff"), Kind: data.EntryNotice, Title: "交接未完成，消息未发送，已保留原 Agent"})
			}
			// A failed resume never reached the provider. Preserve manual
			// retry, but exclude this row from a later branch or handoff.
			if errors.Is(err, agenthost.ErrNativeResume) || errors.Is(err, agenthost.ErrNativeScope) || errors.Is(err, agenthost.ErrNoNative) {
				row.Unsent = true
			}
			t.ElapsedSeconds = int(time.Since(started).Seconds())
			t.State = data.TurnDone
			if errors.Is(err, context.Canceled) || (row.Turn.Stopping && err == nil) {
				t.State = data.TurnStopped
			} else if err != nil {
				t.State = data.TurnFailed
				t.Entries = append(t.Entries, data.TimelineEntry{ID: a.uid("error"), Kind: data.EntryNotice, Title: err.Error(), Card: &data.CardDetail{Kind: "error"}})
			}
			if !row.Unsent && diff != nil && len(diff.Files) > 0 {
				t.Entries = append(t.Entries, data.TimelineEntry{ID: a.uid("changes"), Kind: data.EntryCard, Card: &data.CardDetail{Kind: "diff", Diff: diff}})
			}
			row.Turn = t
			if !row.Unsent {
				if t.State == data.TurnDone {
					a.unread.Add(id)
				}
				a.recordUsage(conv, next.agent, started, recorded, models)
			}
			if !row.Unsent && configChanged(revision, a.probes[next.agent].revision(project)) {
				delete(a.catalogs, id)
			}
			if !a.agentEnabled(conv.AgentID) {
				delete(a.catalogs, id)
			}
			a.settleQueue(conv, row)
			if a.activeConv.Peek() != conv.ID {
				a.releaseIdleCodex(conv)
			}
			a.bump(a.convRev)
			a.saveLocal()
		})
	}
	cfg := agent.Settings{Model: next.model, Effort: next.effort}
	if len(a.providers[next.agent].Permissions) > 0 {
		cfg.Permission = permissionValue(next.permission)
	}
	if cfg.Model == "default" {
		cfg.Model = ""
	}
	if cfg.Effort == "default" {
		cfg.Effort = ""
	}
	m.Turn = &data.Turn{State: data.TurnRunning, StartedAt: started}
	req := agenthost.TurnRequest{ID: id, Provider: next.agent, Cwd: cwd, Text: m.Content, Attachments: files, Settings: cfg}
	req.Diff = func(snapshot *workspace.TurnDiff) { diff = snapshot }
	editing := a.edits[id] != nil
	req.Native = c.Native
	req.HasHistory = len(c.Messages) > 0
	req.Branch = editing || c.BranchPending
	if req.Branch {
		req.Native = data.NativeBinding{}
	}
	// Invalidate the old cursor only once the provider is actually being
	// prompted. A failed preflight must not prevent later history refresh.
	if !switching && !req.Branch && next.agent != agent.Codex && req.Native.TurnID != "" {
		req.Prompting = func() {
			post(func() {
				owner, row := a.liveMessage(id, messageID)
				if row != nil && row.Turn.State == data.TurnRunning && owner.Native == req.Native {
					owner.Native.TurnID = ""
					a.saveLocal()
				}
			})
		}
	}
	// Normal sends and retries never build or replay a handoff snapshot.
	// A branch is a deliberate local copy, not a resume of the parent thread.
	projectHistory := req.HasHistory && (switching || req.Branch)
	skippedHistory := command && projectHistory
	if projectHistory && !command {
		snapshot := *c
		snapshot.Messages = slices.Clone(c.Messages)
		req.History = func() string { return historyPrefix(snapshot, next.agent, cwd) }
	}
	if switching {
		req.From = c.AgentID
		m.Turn.Status = "正在连接 " + a.agentName(next.agent) + "…"
	}
	req.Opened = func() {
		post(func() {
			conv, row := a.liveMessage(id, messageID)
			if row == nil || row.Turn.State != data.TurnRunning {
				return
			}
			delete(a.catalogs, id)
			delete(a.usage, id)
			if req.Branch {
				conv.BranchPending = false
				if !switching {
					a.saveLocal()
				}
			}
			if skippedHistory {
				a.pushToast("新连接中的命令不会附带历史对话", "neutral")
			}
			if switching {
				conv.Native = data.NativeBinding{}
				row.HandoffFrom, row.Unsent = conv.AgentID, false
				conv.AgentID, conv.Model, conv.Effort, conv.PermissionMode = next.agent, next.model, next.effort, next.permission
				delete(a.handoffs, id)
				expireFollowUps(conv)
				t := *row.Turn
				t.Status = ""
				row.Turn = &t
				a.saveLocal()
			}
			a.bump(a.convRev)
		})
	}
	// A revised turn must use the cut history, not a runtime which still
	// remembers the removed reply. Keep that runtime intact until resend.
	if editing {
		a.host.Drop(id)
	}
	if err := a.host.StartTurn(req, sink, finish); err != nil {
		if keepOnRefusal || editing || errors.Is(err, agenthost.ErrNoNative) || errors.Is(err, agenthost.ErrNativeScope) || a.queued[id] != nil && a.queued[id].after {
			a.pushToast("未能发送："+err.Error(), "warn")
			return false
		}
		finish(err)
	} else {
		if editing {
			// Commit the cut only once accepted. Undo/rejected edits keep the
			// original native handle; an accepted edit can never mutate it.
			c.Native, c.BranchPending = data.NativeBinding{}, true
		}
		designEnd = a.designs.beginTurn(cwd)
	}
	return true
}

func settledTurn(old *data.Turn, keepFollowUps bool) *data.Turn {
	t := *old
	t.Status = ""
	t.Stopping = false
	t.SteerReady, t.SendingSteer = false, ""
	t.Entries = slices.Clone(old.Entries)
	t.State = data.TurnStopped
	for i := range t.Entries {
		entry := &t.Entries[i]
		if entry.Kind == data.EntryActivity {
			if workRunning(entry.ActivityStatus) {
				entry.ActivityStatus = "incomplete"
				if !entry.StartedAt.IsZero() {
					entry.DurationMS = time.Since(entry.StartedAt).Milliseconds()
					entry.StartedAt = time.Time{}
				}
			}
		}
		// Preserve an in-flight acknowledgement across a fast successful finish,
		// but never re-open a request that was explicitly withdrawn.
		if keepFollowUps && (entry.FollowUp != "" || entry.Request == data.RequestSending && (entry.Kind == data.EntryQuestion || entry.Kind == data.EntryApproval)) {
			continue
		}
		if entry.Request == data.RequestPending || entry.Request == data.RequestSending {
			entry.Request = data.RequestExpired
			if entry.Kind == data.EntrySteer {
				entry.Title = "补充消息未确认"
			}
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
	if turn := a.runningTurn(); turn != nil && !turn.Stopping {
		next := settledTurn(turn, false)
		next.State, next.Stopping = data.TurnRunning, true
		lastMessage(a.activeConversation()).Turn = next
		a.bump(a.convRev)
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
	if text != "" && runningTurnFor(c) != nil {
		return text
	}
	if text != "" {
		reply := data.Message{ID: a.uid("message"), Role: "user", Content: text, Timestamp: nowTime()}
		if !a.dispatchLive(c, &reply, a.projectByID(c.ProjectID).Path, true) {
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
	if a.editMessage.Peek() != "" {
		a.pushToast("请先放回原处或完成重编", "neutral")
		return
	}
	if a.host == nil {
		a.respondPreview(message, request, option)
		return
	}
	a.respondIn(a.activeConv.Peek(), message, request, option)
}

// Shared by chat and the overview. Never borrow focus or drafts to address
// another session's approval, question, or conversational follow-up.
func (a *App) respondIn(id, message, request, option string) {
	c := a.convByID(id)
	if a.closed || a.host == nil || c == nil || c.Archived || a.edits[id] != nil || a.projectByID(c.ProjectID).ID == "" {
		return
	}
	if turn := runningTurnFor(c); turn != nil && turn.Stopping {
		return
	}
	mi := slices.IndexFunc(c.Messages, func(m data.Message) bool { return m.ID == message })
	if mi < 0 {
		return
	}
	m := &c.Messages[mi]
	if m.Turn == nil || m.Unsent || m.AgentID != "" && m.AgentID != c.AgentID {
		return
	}
	index := -1
	for i := range m.Turn.Entries {
		e := &m.Turn.Entries[i]
		if e.ID != request || e.Request != data.RequestPending && e.Request != data.RequestSending {
			continue
		}
		// Ambiguous provider request IDs cannot safely be disambiguated by UI index.
		if index >= 0 || e.Request == data.RequestSending {
			return
		}
		index = i
	}
	if index < 0 {
		return
	}
	entry := m.Turn.Entries[index]
	if entry.Kind != data.EntryQuestion && entry.Kind != data.EntryApproval {
		return
	}
	if (entry.FollowUp == "" || runningTurnFor(c) != nil) && m != lastMessage(c) {
		return
	}
	if entry.FollowUp != "" && entry.Secret {
		return
	} // never write a private value into conversational history
	oi := slices.IndexFunc(entry.Choices, func(o data.TimelineChoice) bool { return o.ID == option })
	var label string
	if oi >= 0 {
		label = entry.Choices[oi].Label
	} else if entry.Kind == data.EntryQuestion && (entry.FreeText || entry.MultiSelect || option == "cancel") {
		label = "已提交"
		if option == "cancel" {
			label = "已取消"
		}
	} else {
		return
	}
	h := a.host
	var send func() error
	if entry.FollowUp != "" {
		if !a.agentEnabled(c.AgentID) {
			a.pushToast("请先启用此 Agent", "warn")
			return
		}
		if _, switching := a.handoffs[id]; switching {
			a.pushToast("请先取消交接，再回答原 Agent", "warn")
			return
		}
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
	} else {
		send = h.PrepareResponse(id, request, option)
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
			if row.Turn.Entries[index].Request != data.RequestSending {
				return
			}
			if err != nil {
				if row.Turn.State == data.TurnRunning || entry.FollowUp != "" {
					set(row, data.RequestPending, "")
				} else {
					set(row, data.RequestExpired, "")
				}
				a.pushToast(err.Error(), "warn")
				return
			}
			set(row, data.RequestAnswered, label)
			a.saveLocal()
		})
	}()
}

// Keep the entry at the insertion point even when more output arrives before
// the acknowledgement. Never take a draft from a different conversation.
func (a *App) steerLive(c *data.Conversation, q *queuedPrompt) {
	if !a.agentEnabled(c.AgentID) {
		return
	}
	draft := q.Text
	text := strings.TrimSpace(draft)
	m := lastMessage(c)
	id, message, entry := c.ID, m.ID, a.uid("steer")
	var send func() error
	var pathOnly bool
	if len(q.Files) == 0 {
		send = a.host.PrepareSteer(id, text)
	} else {
		// Disarm an earlier "send after" choice even when validation fails.
		if q.after {
			copy := *q
			copy.after = false
			q = &copy
			a.queued[id] = q
			a.bump(a.convRev)
		}
		if _, _, command := agent.ParseCommand(text); command {
			a.pushToast("命令不支持附件，请先移除附件或改为普通消息", "warn")
			return
		}
		files, ok := a.prepareAttachments(a.projectByID(c.ProjectID).Path, q.Files)
		if !ok {
			return
		}
		send, pathOnly = a.host.PrepareSteerAttachments(id, text, files)
	}
	pending := &queuedPrompt{localDraft: q.localDraft, turn: message, sending: true}
	a.queued[id] = pending
	t := *m.Turn
	t.SendingSteer = entry
	index := len(t.Entries)
	t.Entries = append(slices.Clone(t.Entries), data.TimelineEntry{ID: entry, Kind: data.EntrySteer, Timestamp: nowTime(), Text: text, Attachments: slices.Clone(q.Files), Title: "正在发送补充消息…", Request: data.RequestSending})
	m.Turn = &t
	a.bump(a.convRev)
	post := a.post
	go func() {
		err := send()
		post(func() {
			if a.closed {
				return
			}
			if a.queued[id] == pending {
				delete(a.queued, id)
				a.savePreferences()
			}
			conv := a.convByID(id)
			if conv == nil {
				return
			}
			i := slices.IndexFunc(conv.Messages, func(row data.Message) bool { return row.ID == message })
			if i < 0 {
				return
			}
			row := &conv.Messages[i]
			if row.Turn == nil || index >= len(row.Turn.Entries) || row.Turn.Entries[index].ID != entry {
				return
			}
			next := *row.Turn
			if next.SendingSteer == entry {
				next.SendingSteer = ""
			}
			next.Entries = slices.Clone(next.Entries)
			e := &next.Entries[index]
			if err == nil {
				e.Request, e.Title = data.RequestAnswered, ""
				if pathOnly {
					a.pushToast("当前 Agent 未提供图片输入，已改用本地路径引用", "neutral")
				}
			} else {
				e.Request, e.Title = data.RequestExpired, "补充消息发送失败 · "+err.Error()
				if _, switching := a.handoffs[id]; lastMessage(conv) == row && !switching {
					if a.activeConv.Peek() == id && a.draft.Peek() == "" && len(a.attachments) == 0 {
						a.draft.Set(draft)
						a.attachments = slices.Clone(q.Files)
						a.bump(a.attachRev)
					} else if a.activeConv.Peek() != id && a.drafts[id] == "" && len(a.attachmentDrafts[id]) == 0 {
						a.drafts[id] = draft
						if len(q.Files) != 0 {
							if a.attachmentDrafts == nil {
								a.attachmentDrafts = map[string][]data.Attachment{}
							}
							a.attachmentDrafts[id] = slices.Clone(q.Files)
						}
					} else if a.queued[id] == nil {
						a.queued[id] = &queuedPrompt{localDraft: q.localDraft, turn: message}
					}
					a.savePreferences()
				}
			}
			row.Turn = &next
			a.bump(a.convRev)
			a.saveLocal()
		})
	}()
}
