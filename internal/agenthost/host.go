package agenthost

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"

	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/workspace"
)

var (
	ErrNoNative     = errors.New("此会话没有可恢复的原生 ID，请从已完成的回复创建分支，或新建会话")
	ErrNativeResume = errors.New("未能恢复原生会话，消息未发送")
	ErrNativeScope  = errors.New("原生会话与当前 Agent 或工作区不匹配，消息未发送")
)

func nativeHandle(s agent.Session) string {
	if native, ok := s.(agent.NativeSession); ok {
		return native.NativeID()
	}
	return ""
}

type Host struct {
	mcpSettings
	captures   map[*turnCapture]bool // active captures; false after overlapping work
	mu         sync.Mutex
	entries    map[string]*entry
	disabled   map[string]bool
	closed     bool
	open       func(context.Context, agent.Provider, string) (agent.Session, error)
	openWorker func(context.Context, string, string) (agent.Session, error)
}
type entry struct {
	generation        uint64
	turnNumber        uint64
	responding        int
	bridge            *desktopBridge
	consult           *consultation
	design            *consultation
	uiTurn            *uiTurn
	selection         designSelection
	providerID, cwd   string
	nativeID          string // retained if a closed writer cannot be reopened
	session           agent.Session
	revision          agent.ConfigRevision
	cancel            context.CancelFunc
	stopping, opening bool
}

func NewHost() *Host { return &Host{entries: map[string]*entry{}} }

// Start runs one turn at a time per conversation. It owns the connection;
// only opaque resume handles reach the UI. Callbacks run off the UI thread.
func (h *Host) Start(id, providerID, cwd, text string, sink agent.Sink, finish func(error)) error {
	return h.StartWithSettings(id, providerID, cwd, text, agent.Settings{}, sink, finish)
}

func (h *Host) StartWithSettings(id, providerID, cwd, text string, settings agent.Settings, sink agent.Sink, finish func(error)) error {
	return h.StartTurn(TurnRequest{ID: id, Provider: providerID, Cwd: cwd, Text: text, Settings: settings}, sink, finish)
}

// From explicitly authorizes a handoff from the expected source. History is
// evaluated only on an explicit provider switch or local branch.
type TurnRequest struct {
	ID, Provider, From, Cwd, Text string
	Native                        data.NativeBinding
	HasHistory                    bool
	Branch                        bool // intentional local fork or edit, never an automatic fallback
	Settings                      agent.Settings
	Attachments                   []agent.Attachment
	History                       func() string
	Opened                        func()
	Prompting                     func()                    // immediately before prompt dispatch, after preflight
	Diff                          func(*workspace.TurnDiff) // delivered by the prompt worker before finish
}

func (h *Host) openSession(ctx context.Context, p agent.Provider, cwd, nativeID string, b *desktopBridge) (agent.Session, error) {
	if h.open != nil {
		return h.open(ctx, p, cwd)
	}
	cfg, err := agent.ConfigFromEnv(p.ID, cwd)
	if err != nil {
		return nil, err
	}
	cfg.NativeID = nativeID
	if err := h.appendManaged(p.ID, &cfg); err != nil {
		return nil, err
	}
	if b != nil {
		for _, server := range cfg.MCP {
			if strings.EqualFold(server.Name, "myade") {
				return nil, errors.New("已启用内置 MYade MCP，请先重命名同名外部服务")
			}
		}
		cfg.MCP = append(cfg.MCP, b.Config)
	}
	return p.Driver.Open(ctx, cfg)
}

func (h *Host) StartTurn(r TurnRequest, sink agent.Sink, finish func(error)) error {
	p, ok := agent.Lookup(r.Provider)
	if !ok {
		return fmt.Errorf("未注册的 agent：%s", r.Provider)
	}
	if r.Settings.Permission != "" && !slices.Contains(p.Permissions, r.Settings.Permission) {
		return errors.New("该 Agent 不支持所选权限模式")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return errors.New("Agent 宿主已关闭")
	}
	if h.disabled[r.Provider] {
		return errAgentDisabled
	}
	source := r.From
	if source == "" {
		source = r.Provider
	}
	e := h.entries[r.ID]
	if r.Native != (data.NativeBinding{}) && (r.Native.Provider != source || r.Native.Cwd != r.Cwd || strings.TrimSpace(r.Native.ID) == "" || r.Branch) {
		return ErrNativeScope
	}
	if e == nil {
		if r.HasHistory && r.Native.ID == "" && source == r.Provider && !r.Branch {
			return ErrNoNative
		}
		e = &entry{providerID: source, cwd: r.Cwd, nativeID: r.Native.ID}
		h.entries[r.ID] = e
	}
	if e.responding > 0 {
		return errors.New("上轮回应仍在提交，请稍后重试")
	}
	if e.cancel != nil {
		return errors.New("此对话已有正在运行的回合")
	}
	if e.providerID != source || e.cwd != r.Cwd {
		return errors.New("此对话的 Agent 或工作目录已改变，请重新选择")
	}
	if (r.Native.ID != "" && e.nativeID != r.Native.ID) || (r.Branch && (e.session != nil || e.nativeID != "")) {
		return ErrNativeScope
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.turnNumber++
	e.cancel, e.stopping = cancel, false
	// Reserve the entry while the worker checks whether the connection
	// is still suitable. A slow disk must never stall the composer.
	e.opening = true
	go func() {
		err := h.run(ctx, r, e, p, sink)
		h.mu.Lock()
		e.cancel = nil
		s := h.releaseDisabled(r.ID, e)
		h.mu.Unlock()
		cancel()
		if s != nil {
			s.Close()
		}
		if finish != nil {
			finish(err)
		}
	}()
	return nil
}

func (h *Host) run(ctx context.Context, r TurnRequest, e *entry, p agent.Provider, sink agent.Sink) error {
	revision := h.InspectConfig(p.ID, r.Cwd)
	selection, tools, err := h.turnDesign(ctx, r.Cwd)
	if err != nil {
		return err
	}
	h.mu.Lock()
	if h.entries[r.ID] != e || h.closed || ctx.Err() != nil {
		h.mu.Unlock()
		return context.Canceled
	}
	s, text, settings := e.session, r.Text, r.Settings
	changed := (e.revision != (agent.ConfigRevision{}) && revision != e.revision) || e.generation != h.generation || e.selection != selection
	e.opening = e.providerID != r.Provider || s == nil || !s.Alive() || changed
	open := e.opening
	enabled, uiEnabled, generation := h.builtIn, h.intelligentUI, h.generation
	guard := h.checkBuiltIn
	bridge := e.bridge
	switching := e.providerID != p.ID
	resume := ""
	if open && !switching && !r.Branch {
		resume = e.nativeID
		if resume == "" && r.HasHistory {
			h.mu.Unlock()
			return ErrNoNative
		}
	}
	h.mu.Unlock()
	if open {
		var next *desktopBridge
		if enabled || uiEnabled || len(tools) > 0 {
			if guard != nil {
				if err := guard(p.ID, r.Cwd); err != nil {
					return err
				}
			}
			var err error
			next, err = h.newBridge(e, p.ID, enabled, uiEnabled, selection, tools)
			if err != nil {
				return err
			}
		}
		// A native thread may allow just one writer, even when idle. Release
		// it before reacquiring the same handle (as Paseo does on reload).
		// Preserve the old connection on a failed cross-provider handoff.
		if resume != "" && s != nil {
			h.mu.Lock()
			if h.entries[r.ID] != e || h.closed || ctx.Err() != nil {
				h.mu.Unlock()
				next.close()
				return context.Canceled
			}
			e.session, e.bridge = nil, nil
			h.mu.Unlock()
			bridge.close()
			s.Close()
			s, bridge = nil, nil
		}
		candidate, err := h.openSession(ctx, p, r.Cwd, resume, next)
		if err != nil {
			next.close()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if resume != "" {
				return fmt.Errorf("%w：%w", ErrNativeResume, err)
			}
			return err
		}
		nativeID := nativeHandle(candidate)
		if resume != "" && nativeID != resume {
			next.close()
			candidate.Close()
			return ErrNativeScope
		}
		if uiEnabled && p.ID == agent.Codex {
			if verifier, ok := candidate.(interface {
				VerifyDesignTools(context.Context, []string) error
			}); ok {
				if err := verifier.VerifyDesignTools(ctx, []string{"render_ui", "get_ui_catalog"}); err != nil && sink != nil {
					sink(agent.Event{Notice: "Codex 尚未确认 Intelligent UI 工具，本轮仍可使用普通聊天。"})
				}
			}
		}
		if err := h.verifyDesign(ctx, p.ID, r.Cwd, candidate, next, selection, tools); err != nil {
			next.close()
			candidate.Close()
			return err
		}
		if (switching || r.Branch) && r.History != nil {
			text = r.History() + text
		}
		h.mu.Lock()
		if h.entries[r.ID] != e || h.closed || ctx.Err() != nil {
			h.mu.Unlock()
			next.close()
			candidate.Close()
			return context.Canceled
		}
		if selection.binding != "" && (selection.generation != h.designGeneration || generation != h.generation) {
			h.mu.Unlock()
			next.close()
			candidate.Close()
			return errDesignChanged
		}
		// Commit only after Open succeeds. A prompt error belongs to the new session.
		e.session, e.providerID, e.opening, e.nativeID = candidate, p.ID, false, nativeID
		if generation != h.generation {
			next.close()
			next = nil
		}
		e.bridge = next
		e.generation = generation
		e.selection = selection
		// Record the pre-open snapshot: an edit during the handshake must
		// still cause a reload on the following turn.
		e.revision = revision
		h.mu.Unlock()
		bridge.close()
		bridge = next
		if r.Opened != nil {
			r.Opened()
		}
		if nativeID != "" && (switching || nativeID != r.Native.ID) && sink != nil {
			sink(agent.Event{NativeID: nativeID})
		}
		if s != nil {
			s.Close()
		}
		s = candidate
	} else if err := h.verifyDesign(ctx, p.ID, r.Cwd, s, bridge, selection, tools); err != nil {
		// A stale provider inventory cannot become valid by retrying a
		// model call. Resume the same handle on the next send.
		s.Close()
		bridge.close()
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Some providers learn their handle during the first prompt. Their
	// binding event is persisted by the UI; retain it here for hot reloads.
	defer func() {
		if id := nativeHandle(s); id != "" {
			h.mu.Lock()
			e.nativeID = id
			h.mu.Unlock()
		}
	}()
	canUseDesktop := bridge != nil && sink != nil // A diff observer alone is not a human approval channel.
	if r.Diff != nil {
		var complete func()
		sink, complete = h.observeChanges(ctx, r, sink)
		defer complete()
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if !h.designCurrent(r.Cwd, selection) {
		return errDesignChanged
	}
	if canUseDesktop {
		defer h.beginConsult(ctx, e, bridge, sink)()
		if open && p.ID == agent.Codex && len(tools) > 0 {
			sink(designNotice(len(tools)))
		}
	}
	if len(r.Attachments) != 0 {
		media, ok := s.(agent.ImageSession)
		native := ok && media.SupportsImages()
		resolved, images, err := resolveTurnFiles(ctx, r.Cwd, text, r.Attachments, native)
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(images) > 0 {
			if r.Prompting != nil {
				r.Prompting()
			}
			return media.PromptWithImages(ctx, resolved, settings, images, sink)
		}
		if !native && slices.ContainsFunc(r.Attachments, func(f agent.Attachment) bool { return f.Image }) && sink != nil {
			sink(agent.Event{Notice: "当前 Agent 未提供图片输入，已改用本地路径引用"})
		}
		text = resolved
	}
	if configurable, ok := s.(agent.ConfigurableSession); ok {
		if r.Prompting != nil {
			r.Prompting()
		}
		return configurable.PromptWithSettings(ctx, text, settings, sink)
	}
	if settings != (agent.Settings{}) {
		return errors.New("该 Agent 不支持修改模型或推理强度")
	}
	if r.Prompting != nil {
		r.Prompting()
	}
	return s.Prompt(ctx, text, sink)
}
func (h *Host) Respond(id, approval, option string) error {
	return h.PrepareResponse(id, approval, option)()
}

// Bind before scheduling the blocking write. A provider may reuse a request
// ID on a later turn, even on the same connection.
func (h *Host) PrepareResponse(id, approval, option string) func() error {
	h.mu.Lock()
	owner := h.entries[id]
	var turn uint64
	if owner != nil {
		turn = owner.turnNumber
	}
	h.mu.Unlock()
	return func() error {
		h.mu.Lock()
		e := h.entries[id]
		if e == nil || e != owner || e.turnNumber != turn || e.stopping || e.opening {
			h.mu.Unlock()
			return errors.New("本次请求已失效")
		}
		if strings.HasPrefix(approval, approvalPrefix) {
			defer h.mu.Unlock()
			return h.decide(e, approval, option)
		}
		if e.cancel == nil {
			h.mu.Unlock()
			return errors.New("本次请求已失效")
		}
		// Pin only this connection until the write returns. Neither UI nor
		// provider callbacks are blocked on a host mutex during I/O.
		s := e.session
		e.responding++
		h.mu.Unlock()
		defer func() { h.mu.Lock(); e.responding--; h.mu.Unlock() }()
		if s == nil {
			return errors.New("找不到正在审批的会话")
		}
		return s.Respond(approval, option)
	}
}

// Never send an @ reference as bytes or outside the workspace. Both initial
// prompts and steers re-check it on the worker after connection negotiation.
func resolveTurnFiles(ctx context.Context, cwd, text string, files []agent.Attachment, native bool) (string, []agent.PromptImage, error) {
	for _, f := range files {
		if f.WorkspaceOnly {
			if f.Image {
				return "", nil, errors.New("工作区引用仅支持路径")
			}
			if _, err := workspace.ReferenceInfo(cwd, f.Path); err != nil {
				return "", nil, err
			}
		}
	}
	return agent.ResolveAttachments(ctx, text, files, native)
}

// Bind a steer to this exact turn before opening any files. The second return
// value tells the UI when an image can only be sent as a local reference.
func (h *Host) PrepareSteerAttachments(id, text string, files []agent.Attachment) (func() error, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	e := h.entries[id]
	unavailable := func() error { return errors.New("当前回合无法接收附件，补充消息未发送") }
	if e == nil || h.closed || e.cancel == nil || e.stopping || e.opening || h.disabled[e.providerID] {
		return unavailable, false
	}
	session, ok := e.session.(agent.SteerInputSession)
	if !ok {
		return unavailable, false
	}
	send := session.CaptureSteer()
	media, ok := e.session.(agent.ImageSession)
	native := ok && media.SupportsImages()
	refs := !native && slices.ContainsFunc(files, func(f agent.Attachment) bool { return f.Image })
	files = slices.Clone(files)
	turn, cwd := e.turnNumber, e.cwd
	return func() error {
		resolved, images, err := resolveTurnFiles(context.Background(), cwd, text, files, native)
		if err != nil {
			return err
		}
		h.mu.Lock()
		valid := !h.closed && h.entries[id] == e && e.turnNumber == turn && e.cancel != nil && !e.opening && !e.stopping && !h.disabled[e.providerID]
		h.mu.Unlock()
		if !valid {
			return unavailable()
		}
		return send(resolved, images)
	}, refs
}

func (h *Host) PrepareSteer(id, text string) func() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	var session agent.SteerableSession
	if e := h.entries[id]; e != nil && e.cancel != nil && !e.stopping && !e.opening {
		if !h.disabled[e.providerID] {
			session, _ = e.session.(agent.SteerableSession)
		}
	}
	if session == nil {
		return func() error { return errors.New("当前回合无法接收补充消息，请稍后重试") }
	}
	return session.PrepareSteer(text)
}

func (h *Host) Cancel(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if e := h.entries[id]; e != nil && e.cancel != nil {
		e.stopping = true
		e.cancel()
	}
}
func (h *Host) Drop(id string) {
	h.mu.Lock()
	e := h.entries[id]
	delete(h.entries, id)
	var s agent.Session
	if e != nil {
		e.bridge.close()
		if e.cancel != nil {
			e.cancel()
		}
		s = e.session
	}
	h.mu.Unlock()
	if s != nil {
		s.Close()
	}
}
func (h *Host) Close() {
	h.mu.Lock()
	h.closed = true
	var closing []agent.Session
	for id, e := range h.entries {
		e.bridge.close()
		if e.cancel != nil {
			e.cancel()
		}
		if e.session != nil {
			closing = append(closing, e.session)
		}
		delete(h.entries, id)
	}
	h.mu.Unlock()
	for _, s := range closing {
		s.Close()
	}
}

// InspectConfig only stats the provider's known configuration paths.
func (h *Host) InspectConfig(id, cwd string) agent.ConfigRevision {
	if h.unavailable(id) {
		return agent.ConfigRevision{}
	}
	return h.mcpRevision(agent.InspectConfig(id, cwd))
}

// ReadSessionCommands only consults an existing idle session. An ACP
// adapter can receive notifications between prompts, with no active sink.
// Release the host lock before waiting, and never open a connection here.
func (h *Host) ReadSessionCommands(ctx context.Context, id string) []agent.Command {
	h.mu.Lock()
	e := h.entries[id]
	if e == nil || h.disabled[e.providerID] || e.opening || e.cancel != nil || e.session == nil || !e.session.Alive() {
		h.mu.Unlock()
		return nil
	}
	source, ok := e.session.(interface {
		ReadCommands(context.Context) []agent.Command
	})
	h.mu.Unlock()
	if !ok {
		return nil
	}
	return source.ReadCommands(ctx)
}

// ReadCatalog is a short-lived metadata request, independent of chat sessions.
func (h *Host) ReadCatalog(ctx context.Context, id string) (agent.Catalog, error) {
	if h.unavailable(id) {
		return agent.Catalog{}, errAgentDisabled
	}
	p, ok := agent.Lookup(id)
	if !ok {
		return agent.Catalog{}, errors.New("未注册的 Agent")
	}
	driver, ok := p.Driver.(agent.CatalogDriver)
	if !ok {
		return agent.Catalog{}, errors.New("该 Agent 不提供模型列表")
	}
	exe, err := agent.Resolve(id)
	if err != nil {
		return agent.Catalog{}, err
	}
	// Read from a neutral location, never execute metadata discovery in a selected project.
	cwd, err := os.UserHomeDir()
	if err != nil {
		return agent.Catalog{}, err
	}
	return driver.ReadCatalog(ctx, agent.Config{Executable: exe, Cwd: cwd})
}

type ProviderInfo struct {
	ID, Name, Protocol, DocsURL string
	Setup                       string
	Catalog                     bool
	Permissions                 []agent.Permission
}

func (h *Host) Providers() []ProviderInfo {
	out := []ProviderInfo{}
	for _, p := range agent.Providers() {
		_, catalog := p.Driver.(agent.CatalogDriver)
		info := ProviderInfo{ID: p.ID, Name: p.Name, Protocol: p.Protocol, DocsURL: p.DocsURL, Setup: p.Setup, Catalog: catalog, Permissions: slices.Clone(p.Permissions)}
		if p.Default {
			out = slices.Insert(out, 0, info)
		} else {
			out = append(out, info)
		}
	}
	return out
}
func (h *Host) Resolve(id string) (string, error) { return agent.Resolve(id) }

func (h *Host) Inspect(ctx context.Context, id string) agent.Installation {
	if h.unavailable(id) {
		return agent.Installation{Problem: errAgentDisabled.Error()}
	}
	return agent.Inspect(ctx, id)
}
