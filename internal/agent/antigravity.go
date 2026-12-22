package agent

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

const Antigravity = "antigravity"

type agyDriver struct{}

func init() {
	register(Provider{ID: Antigravity, Name: "Antigravity", Protocol: "ACP", Command: "agy", PathEnv: "MYADE_AGY_PATH", Driver: agyDriver{},
		Permissions: []Permission{PermissionAsk, PermissionAcceptEdits, PermissionPlanFirst},
		DocsURL:     "https://antigravity.google/docs/install?tab=cli",
		Setup:       "按官方指南安装 Antigravity CLI，运行 agy login 登录，agy update 更新。先规划仍可执行工具，实际审批遵循本机设置。"})
}

type agySession struct {
	steerInbox
	session
	retryLog      string
	acceptsImages bool
	// The reader may deliver configuration updates between any two calls.
	id            string
	config        []agyOption
	catalog       Catalog
	usage         Usage
	active        bool
	outputs       *agyOutputs
	turnModel     string
	failure       error
	warning       string
	early         map[string][]agyUpdate
	commandsReady chan struct{}
}
type agyOption struct {
	ID, Category, CurrentValue string
	Options                    []struct{ Value, Name string }
}
type agyConfig struct {
	SessionID     string
	ConfigOptions []agyOption
}

var agyModes = map[Permission]string{PermissionAsk: "default", PermissionPlanFirst: "plan", PermissionAcceptEdits: "accept-edits"}

func (s *agySession) NativeID() string { return s.id }

func (agyDriver) Open(ctx context.Context, c Config) (Session, error) { return openAgy(ctx, c, false) }

func (agyDriver) ReadCatalog(ctx context.Context, c Config) (Catalog, error) {
	s, err := openAgy(ctx, c, true)
	if err != nil {
		return Catalog{}, err
	}
	defer s.Close()
	first := s.current()
	// agy only advertises levels for the selected model. Inspect the others in
	// the disposable discovery session, never by modifying the conversation.
	for i, m := range first.Models {
		if m.ID == first.Current.Model {
			continue
		}
		if err := s.configure(ctx, "model", m.ID); err != nil {
			if ctx.Err() != nil || !s.Alive() {
				break
			}
			continue
		}
		if model, ok := s.current().model(m.ID); ok {
			first.Models[i] = model
		}
	}
	first.Commands = s.ReadCommands(ctx)
	return *first, nil
}

func openAgy(ctx context.Context, c Config, probe bool) (*agySession, error) {
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	args := []string{"acp", "--stdio"}
	if probe {
		args = append(args, "--include-default-customizations=false")
		c.MCP = nil
	}
	started := time.Now()
	child, err := spawn(c, args...)
	if err != nil {
		return nil, err
	}
	s := &agySession{commandsReady: make(chan struct{})}
	s.rpc = newPeer(child, "2.0")
	s.rpc.start(s.handle)
	var init struct {
		ProtocolVersion   int
		AgentCapabilities struct {
			PromptCapabilities  struct{ Image bool }
			LoadSession         bool
			SessionCapabilities struct{ Resume *struct{} }
			MCP                 struct{ HTTP, SSE bool } `json:"mcpCapabilities"`
		}
	}
	err = s.rpc.call(ctx, "initialize", map[string]any{"protocolVersion": 1, "clientInfo": map[string]string{"name": "myade", "version": "1"}, "clientCapabilities": map[string]any{"elicitation": map[string]any{"form": struct{}{}}}}, &init)
	if err != nil || init.ProtocolVersion != 1 {
		s.Close()
		if err == nil {
			err = errors.New("不支持的 ACP 版本")
		}
		return nil, fmt.Errorf("Antigravity 握手失败，请检查 agy update：%w", err)
	}
	s.acceptsImages = init.AgentCapabilities.PromptCapabilities.Image
	servers := make([]any, 0, len(c.MCP))
	for _, server := range c.MCP {
		if (server.Type == "http" && !init.AgentCapabilities.MCP.HTTP) || (server.Type == "sse" && !init.AgentCapabilities.MCP.SSE) {
			s.Close()
			return nil, unsupportedMCP(server.Name, "Antigravity", server.Type)
		}
		servers = append(servers, acpMCPEntry(server))
	}
	var opened agyConfig
	method := "session/new"
	params := map[string]any{"cwd": c.Cwd, "mcpServers": servers}
	for _, server := range c.MCP {
		if server.Name == "myade" && server.DirectTools {
			params["_meta"] = map[string]any{"antigravity": map[string]any{"eagerMcpServers": []string{"myade"}}}
		}
	}
	if !probe && c.NativeID != "" {
		// As in Paseo, load keeps the original ID. Only use the alternative
		// resume method if advertised. Never retry a failed load as new.
		switch {
		case init.AgentCapabilities.LoadSession:
			method = "session/load"
		case init.AgentCapabilities.SessionCapabilities.Resume != nil:
			method = "session/resume"
		default:
			s.Close()
			return nil, errors.New("当前 Antigravity 未声明 ACP 会话恢复能力，请检查 agy 版本")
		}
		params["sessionId"] = c.NativeID
	}
	if err := s.rpc.call(ctx, method, params, &opened); err != nil {
		s.Close()
		if method != "session/new" {
			return nil, errors.New("无法恢复 Antigravity 原会话，请检查 agy 版本和本机会话记录")
		}
		var rpc *rpcError
		if errors.As(err, &rpc) && rpc.Code == -32000 {
			return nil, fmt.Errorf("请先运行 agy login 登录：%w", err)
		}
		return nil, err
	}
	if method != "session/new" {
		// ACP LoadSessionResponse needn't echo the ID. Replay traffic was
		// received with no active sink, so no old messages/approvals are emitted.
		if opened.SessionID != "" && opened.SessionID != c.NativeID {
			s.Close()
			return nil, errors.New("Antigravity 返回的会话与原会话不符")
		}
		opened.SessionID = c.NativeID
	}
	if opened.SessionID == "" {
		s.Close()
		return nil, errors.New("Antigravity 未返回会话 ID")
	}
	if !probe {
		s.retryLog = agyProcessLog(c, child.pid, started)
	}
	s.mu.Lock()
	s.id = opened.SessionID
	s.applyConfig(opened.ConfigOptions)
	for _, update := range s.early[s.id] {
		s.applyMetadata(update)
	}
	s.early = nil
	s.mu.Unlock()
	return s, nil
}

// Caller holds mu. Keep known levels of other models when the active model changes.
func (s *agySession) applyConfig(options []agyOption) {
	cat := Catalog{
		Permissions: []Permission{}, Commands: s.catalog.Commands,
		PermissionHint: "审批遵循本机策略，工作区内写入可能免审批。先规划仍可执行工具。",
	}
	levels := []Effort{}
	for _, o := range options {
		switch o.Category {
		case "model":
			cat.Current.Model = o.CurrentValue
			for _, v := range o.Options {
				if v.Value == "" {
					continue
				}
				m, _ := s.catalog.model(v.Value)
				m.ID, m.Label = v.Value, v.Name
				if m.Label == "" {
					m.Label = m.ID
				}
				cat.Models = append(cat.Models, m)
			}
		case "thought_level":
			cat.Current.Effort = o.CurrentValue
			for _, v := range o.Options {
				if v.Value != "" {
					label := v.Name
					if label == "" {
						label = v.Value
					}
					levels = append(levels, Effort{ID: v.Value, Label: label})
				}
			}
		case "mode":
			for _, v := range o.Options {
				for permission, id := range agyModes {
					if v.Value == id {
						cat.Permissions = append(cat.Permissions, permission)
						if o.CurrentValue == id {
							cat.Current.Permission = permission
						}
					}
				}
			}
		}
	}
	for i, m := range cat.Models {
		if m.ID == cat.Current.Model {
			cat.Models[i].Efforts = levels
			cat.Models[i].DefaultEffort = cat.Current.Effort
		}
	}
	if s.active && s.turnModel != cat.Current.Model {
		s.turnModel = ""
	}
	s.config, s.catalog = options, cat
}

// ACP v1 advertises slash commands independently AFTER session/new. Like
// Paseo's waitForInitialCommands, bound the wait: some versions send no
// notification at all. A published empty list is distinct from no reply.
// No prompt, command or RPC is sent by this read.
func (s *agySession) ReadCommands(ctx context.Context) []Command {
	s.mu.Lock()
	ready := s.commandsReady
	s.mu.Unlock()
	if ready != nil {
		select {
		case <-ready:
		case <-ctx.Done():
		case <-s.rpc.done:
		case <-time.After(1500 * time.Millisecond):
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.catalog.Commands)
}

func (s *agySession) current() *Catalog {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.catalog.snapshot()
}
func (s *agySession) configure(ctx context.Context, category, value string) error {
	s.mu.Lock()
	options := slices.Clone(s.config)
	s.mu.Unlock()
	for _, o := range options {
		if o.Category != category {
			continue
		}
		if !slices.ContainsFunc(o.Options, func(v struct{ Value, Name string }) bool { return v.Value == value }) {
			break
		}
		if o.CurrentValue == value {
			return nil
		}
		var changed agyConfig
		err := s.rpc.call(ctx, "session/set_config_option", map[string]string{"sessionId": s.id, "configId": o.ID, "value": value}, &changed)
		if err != nil {
			if ctx.Err() != nil {
				s.Close()
			}
			return err
		}
		if changed.ConfigOptions != nil {
			s.mu.Lock()
			s.applyConfig(slices.Clone(changed.ConfigOptions))
			s.mu.Unlock()
		}
		for _, updated := range changed.ConfigOptions {
			if updated.ID == o.ID && updated.CurrentValue == value {
				return nil
			}
		}
		return errors.New("Antigravity 未确认配置切换")
	}
	switch category {
	case "model":
		return errModel
	case "thought_level":
		return errEffort
	}
	return errors.New("Antigravity 未提供所选权限模式")
}

func (s *agySession) Prompt(ctx context.Context, text string, f Sink) error {
	return s.PromptWithSettings(ctx, text, Settings{}, f)
}
func (s *agySession) PromptWithSettings(ctx context.Context, text string, cfg Settings, f Sink) error {
	return s.PromptWithImages(ctx, text, cfg, nil, f)
}
func (s *agySession) SupportsImages() bool { return s.acceptsImages }

func (s *agySession) PromptWithImages(ctx context.Context, text string, cfg Settings, images []PromptImage, f Sink) error {
	s.serial.Lock()
	defer s.serial.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	init, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	if cfg.Permission == "" {
		cfg.Permission = PermissionAsk
	}
	mode, ok := agyModes[cfg.Permission]
	if !ok {
		return errors.New("不支持的 Antigravity 权限模式")
	}
	s.setSink(f)
	defer s.setSink(nil)
	for _, setting := range []struct{ category, value string }{{"model", cfg.Model}, {"thought_level", cfg.Effort}, {"mode", mode}} {
		if setting.value != "" {
			if err := s.configure(init, setting.category, setting.value); err != nil {
				s.emit(Event{Catalog: s.current()})
				return err
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// A first command chosen in the neutral probe still needs validation in
	// the real workspace session. Normal text never waits on slash metadata.
	if _, _, command := ParseCommand(text); command {
		s.ReadCommands(init)
		if err := init.Err(); err != nil {
			return err
		}
	}
	s.mu.Lock()
	s.active, s.failure, s.warning = true, nil, ""
	s.outputs = &agyOutputs{emit: f}
	s.turnModel = s.catalog.Current.Model
	usage := s.usage
	s.mu.Unlock()
	defer s.stopRequests()
	cat := s.current()
	s.emit(Event{Catalog: cat})
	if _, err := cat.command(text); err != nil {
		return err
	}
	if usage.ContextWindow > 0 {
		s.emit(Event{Usage: &usage})
	}
	s.emit(Event{Status: "等待模型响应…"})
	if err := ctx.Err(); err != nil {
		return err
	}
	retries := watchAgyRetries(s.retryLog)
	defer retries.close()
	prompt := func(text string, pictures []PromptImage) (chan wire, func(), error) {
		return s.rpc.request("session/prompt", map[string]any{"sessionId": s.id, "prompt": append([]map[string]string{{"type": "text", "text": text}}, imageBlocks(pictures)...)})
	}
	ch, cleanup, err := prompt(text, images)
	if err != nil {
		return err
	}
	defer func() { cleanup() }()
	inbox := s.begin()
	defer s.end()
	s.emit(Event{SteerReady: true})
	for {
		select {
		case req := <-inbox.requests:
			if ctx.Err() != nil {
				req.result <- steerUnavailable()
				continue
			}
			// agy acknowledges a mid-run prompt by completing the previous
			// request. Its replacement now owns the rest of the same stream.
			select {
			case m := <-ch:
				req.result <- steerUnavailable()
				return s.finish(m)
			default:
			}
			next, release, err := prompt(req.text, req.images)
			if err != nil {
				req.result <- err
				return err
			}
			select {
			case <-ch:
				cleanup()
				ch, cleanup = next, release
				req.result <- nil
			case m := <-next:
				release()
				if m.Error != nil {
					req.result <- m.Error
					continue
				}
				req.result <- nil
				// Very short replies can reach the reader before this select runs.
				select {
				case <-ch:
					return s.finish(m)
				default:
				}
			case <-s.rpc.done:
				release()
				req.result <- s.rpc.err
				return s.rpc.err
			case <-ctx.Done():
				cleanup()
				ch, cleanup = next, release
				req.result <- ctx.Err()
			case <-time.After(handshakeTimeout):
				release()
				req.result <- errors.New("Antigravity 未确认补充消息")
			}
		case <-retries.tick:
			if status := retries.next(); status != "" && ctx.Err() == nil {
				s.emit(Event{Status: status})
			}
		case <-ctx.Done():
			s.mu.Lock()
			s.stopping = true
			s.mu.Unlock()
			if s.rpc.notify("session/cancel", map[string]string{"sessionId": s.id}) != nil {
				s.Close()
				return ctx.Err()
			}
			s.stopRequests()
			select {
			case m := <-ch:
				if err := s.finish(m); err != nil && !errors.Is(err, context.Canceled) {
					s.Close()
				}
			case <-s.rpc.done:
			case <-time.After(stopTimeout):
				s.Close()
			}
			return ctx.Err()
		case <-s.rpc.done:
			return s.rpc.err
		case m := <-ch:
			err := s.finish(m)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
	}
}

func (s *agySession) finish(m wire) error {
	s.message("", true)
	var r struct {
		StopReason string
		Usage      struct{ TotalTokens int64 }
	}
	if err := decode(m, &r); err != nil {
		return err
	}
	s.mu.Lock()
	failure := s.failure
	s.usage.Total += r.Usage.TotalTokens
	usage, model := s.usage, s.turnModel
	s.mu.Unlock()
	if r.Usage.TotalTokens > 0 {
		count := TurnTokens{Total: r.Usage.TotalTokens}
		s.emit(Event{Usage: &usage, Recorded: count, ByModel: oneModel(model, count)})
	}
	if failure != nil {
		return failure
	}
	switch r.StopReason {
	case "end_turn":
		return nil
	case "cancelled":
		return context.Canceled
	case "max_tokens":
		return errors.New("Antigravity 已达到输出长度上限")
	case "max_turn_requests":
		return errors.New("Antigravity 已达到回合请求上限")
	case "refusal":
		return errors.New("Antigravity 拒绝了本次请求")
	default:
		return fmt.Errorf("Antigravity 异常结束：%s", diagnostic(r.StopReason))
	}
}
