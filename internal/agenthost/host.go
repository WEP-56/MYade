package agenthost

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"

	"myade/internal/agent"
)

type Host struct {
	mu      sync.Mutex
	entries map[string]*entry
	closed  bool
}
type entry struct {
	providerID, cwd string
	session         agent.Session
	cancel          context.CancelFunc
	stopping        bool
}

func NewHost() *Host { return &Host{entries: map[string]*entry{}} }

// Start runs one turn at a time per conversation. It owns the connection;
// the UI does not see native IDs or RPC, and callbacks run off the UI thread.
func (h *Host) Start(id, providerID, cwd, text string, sink agent.Sink, finish func(error)) error {
	return h.StartWithSettings(id, providerID, cwd, text, agent.Settings{}, sink, finish)
}

// StartWithSettings applies the selection in the existing session before sending text.
func (h *Host) StartWithSettings(id, providerID, cwd, text string, settings agent.Settings, sink agent.Sink, finish func(error)) error {
	p, ok := agent.Lookup(providerID)
	if !ok {
		return fmt.Errorf("未注册的 agent：%s", providerID)
	}
	if settings.Permission != "" && !slices.Contains(p.Permissions, settings.Permission) {
		return errors.New("该 Agent 不支持所选权限模式")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return errors.New("Agent 宿主已关闭")
	}
	e := h.entries[id]
	if e == nil {
		e = &entry{providerID: providerID, cwd: cwd}
		h.entries[id] = e
	}
	if e.providerID != providerID || e.cwd != cwd {
		return errors.New("此对话的 Agent 或工作目录已改变，请新建对话")
	}
	if e.cancel != nil {
		return errors.New("此对话已有正在运行的回合")
	}
	if e.session != nil && !e.session.Alive() {
		return errors.New("Agent 连接已断开，请新建对话")
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.cancel = cancel
	e.stopping = false
	existing := e.session
	go func() {
		err := h.run(ctx, id, e, p.Driver, existing, text, settings, sink)
		h.mu.Lock()
		e.cancel = nil
		h.mu.Unlock()
		cancel()
		if finish != nil {
			finish(err)
		}
	}()
	return nil
}
func (h *Host) run(ctx context.Context, id string, e *entry, driver agent.Driver, s agent.Session, text string, settings agent.Settings, sink agent.Sink) error {
	if s == nil {
		cfg, err := agent.ConfigFromEnv(e.providerID, e.cwd)
		if err != nil {
			return err
		}
		s, err = driver.Open(ctx, cfg)
		if err != nil {
			return err
		}
		h.mu.Lock()
		if h.entries[id] != e || h.closed {
			h.mu.Unlock()
			s.Close()
			return context.Canceled
		}
		e.session = s
		h.mu.Unlock()
	}
	if configurable, ok := s.(agent.ConfigurableSession); ok {
		return configurable.PromptWithSettings(ctx, text, settings, sink)
	}
	if settings != (agent.Settings{}) {
		return errors.New("该 Agent 不支持修改模型或推理强度")
	}
	return s.Prompt(ctx, text, sink)
}
func (h *Host) Respond(id, approval, option string) error {
	h.mu.Lock()
	var s agent.Session
	if e := h.entries[id]; e != nil && e.cancel != nil && !e.stopping {
		s = e.session
	}
	h.mu.Unlock()
	if s == nil {
		return errors.New("找不到正在审批的会话")
	}
	return s.Respond(approval, option)
}
func (h *Host) PrepareSteer(id, text string) func() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	var session agent.SteerableSession
	if e := h.entries[id]; e != nil && e.cancel != nil && !e.stopping {
		session, _ = e.session.(agent.SteerableSession)
	}
	if session == nil {
		return func() error { return errors.New("当前回合无法接收回答，请稍后重试") }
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

// ReadCatalog is a short-lived metadata request, independent of chat sessions.
func (h *Host) ReadCatalog(ctx context.Context, id string) (agent.Catalog, error) {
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
	return agent.Inspect(ctx, id)
}
