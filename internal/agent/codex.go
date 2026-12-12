package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"
)

const Codex = "codex"

type codexDriver struct{}
type codexSession struct {
	session
	thread  string
	catalog Catalog
	turnMu  sync.Mutex
	turn    *codexTurn
}
type turnState struct {
	ID, Status string
	Error      *struct{ Message string }
}
type codexTurn struct {
	id       string
	done     chan turnState
	streamed map[string]bool
}

func connectCodex(ctx context.Context, c Config) (*codexSession, error) {
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	child, err := spawn(c, "app-server", "--listen", "stdio://")
	if err != nil {
		return nil, err
	}
	s := &codexSession{session: session{rpc: newPeer(child, "")}}
	ok := false
	defer func() {
		if !ok {
			s.Close()
		}
	}()
	s.rpc.start(s.handle)
	if err = s.rpc.call(ctx, "initialize", map[string]any{"clientInfo": map[string]string{"name": "myade", "title": "MYade", "version": "0.1.0"}}, nil); err != nil {
		return nil, fmt.Errorf("Codex initialize: %w", err)
	}
	if err = s.rpc.notify("initialized", nil); err != nil {
		return nil, err
	}
	ok = true
	return s, nil
}

func (codexDriver) ReadCatalog(ctx context.Context, c Config) (Catalog, error) {
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	s, err := connectCodex(ctx, c)
	if err != nil {
		return Catalog{}, err
	}
	defer s.Close()
	return s.readCatalog(ctx)
}

func (codexDriver) Open(ctx context.Context, c Config) (Session, error) {
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	s, err := connectCodex(ctx, c)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			s.Close()
		}
	}()
	// Workspace writes are bounded by the provider's sandbox. Escalations
	// requested by Codex still require an explicit user decision.
	args := map[string]any{"cwd": c.Cwd, "approvalPolicy": "on-request", "sandbox": "workspace-write"}
	if len(c.MCP) > 0 {
		overrides := map[string]any{}
		for _, m := range c.MCP {
			entry := map[string]any{"command": m.Command, "args": append([]string{}, m.Args...)}
			if len(m.Env) > 0 {
				entry["env"] = m.Env
			}
			overrides["mcp_servers."+m.Name] = entry
		}
		args["config"] = overrides
	}
	var opened struct{ Thread struct{ ID string } }
	if err = s.rpc.call(ctx, "thread/start", args, &opened); err != nil {
		return nil, fmt.Errorf("Codex thread/start: %w", err)
	}
	if opened.Thread.ID == "" {
		return nil, errors.New("Codex 未返回线程 ID")
	}
	s.turnMu.Lock()
	s.thread = opened.Thread.ID
	s.turnMu.Unlock()
	s.catalog, _ = s.readCatalog(ctx)
	ok = true
	return s, nil
}

// The model/list and turn/start mapping follows Paseo's Codex adapter.
func (s *codexSession) readCatalog(ctx context.Context) (Catalog, error) {
	var catalog Catalog
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	seen := map[string]bool{}
	for cursor := ""; ; {
		var response struct {
			NextCursor string
			Data       []struct {
				ID, Model, DisplayName, DefaultReasoningEffort string
				IsDefault, Hidden                              bool
				SupportedReasoningEfforts                      []struct{ ReasoningEffort string }
			}
		}
		args := map[string]any{}
		if cursor != "" {
			args["cursor"] = cursor
		}
		if err := s.rpc.call(ctx, "model/list", args, &response); err != nil {
			return Catalog{}, err
		}
		for _, native := range response.Data {
			if native.ID == "" || native.Hidden {
				continue
			}
			label := native.DisplayName
			if label == "" {
				label = native.ID
			}
			model := Model{ID: native.ID, Label: label, DefaultEffort: native.DefaultReasoningEffort}
			for _, value := range native.SupportedReasoningEfforts {
				if value.ReasoningEffort != "" {
					model.Efforts = append(model.Efforts, Effort{ID: value.ReasoningEffort, Label: value.ReasoningEffort})
				}
			}
			if native.IsDefault {
				catalog.Current = Settings{Model: model.ID, Effort: model.DefaultEffort}
			}
			catalog.Models = append(catalog.Models, model)
		}
		cursor = response.NextCursor
		if cursor == "" {
			return catalog, nil
		}
		if seen[cursor] {
			return Catalog{}, errors.New("Codex 模型分页返回重复游标")
		}
		seen[cursor] = true
	}
}

// Adapted from Paseo's Codex mode presets. Each turn sends an explicit
// reset as well as upgrades; the app-server can carry settings forward.
func codexPermissionArgs(args map[string]any, mode Permission) error {
	policy, reviewer, sandbox := "on-request", "user", map[string]any{"type": "workspaceWrite", "networkAccess": false, "writableRoots": []string{}}
	switch mode {
	case "", PermissionAsk:
	case PermissionReview:
		reviewer = "auto_review"
	case PermissionFull:
		policy = "never"
		sandbox = map[string]any{"type": "dangerFullAccess"}
	default:
		return errors.New("不支持的 Codex 权限选项")
	}
	args["approvalPolicy"], args["approvalsReviewer"], args["sandboxPolicy"] = policy, reviewer, sandbox
	return nil
}

func (s *codexSession) Prompt(ctx context.Context, text string, f Sink) error {
	return s.PromptWithSettings(ctx, text, Settings{}, f)
}

func (s *codexSession) PromptWithSettings(ctx context.Context, text string, settings Settings, f Sink) error {
	s.serial.Lock()
	defer s.serial.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	s.setSink(f)
	defer s.setSink(nil)
	s.emit(Event{Catalog: s.catalog.snapshot()})
	modelID := settings.Model
	if modelID == "" {
		modelID = s.catalog.Current.Model
	}
	model, ok := s.catalog.model(modelID)
	if settings.Model != "" && !ok {
		return errModel
	}
	if settings.Effort != "" && (!ok || !model.supports(settings.Effort)) {
		return errEffort
	}
	t := &codexTurn{done: make(chan turnState, 1), streamed: map[string]bool{}}
	s.turnMu.Lock()
	s.turn = t
	s.turnMu.Unlock()
	defer func() { s.turnMu.Lock(); s.turn = nil; s.turnMu.Unlock() }()
	init, initCancel := context.WithTimeout(ctx, handshakeTimeout)
	defer initCancel()
	var started struct{ Turn turnState }
	args := map[string]any{"threadId": s.thread, "input": []map[string]string{{"type": "text", "text": text}}}
	if err := codexPermissionArgs(args, settings.Permission); err != nil {
		return err
	}
	if settings.Model != "" {
		args["model"] = settings.Model
	}
	if settings.Effort != "" {
		args["effort"] = settings.Effort
	}
	if err := s.rpc.call(init, "turn/start", args, &started); err != nil {
		// A timed out start can have reached the server, but without a turn ID
		// we cannot safely reuse this session.
		if init.Err() != nil {
			s.Close()
		}
		return err
	}
	if started.Turn.ID == "" {
		s.Close()
		return errors.New("Codex 未返回回合 ID")
	}
	s.turnMu.Lock()
	t.id = started.Turn.ID
	s.turnMu.Unlock()
	for {
		select {
		case <-s.rpc.done:
			return s.rpc.err
		case done := <-t.done:
			if done.ID != started.Turn.ID {
				continue
			}
			switch done.Status {
			case "interrupted":
				return context.Canceled
			case "failed":
				if done.Error != nil {
					return errors.New(done.Error.Message)
				}
				return errors.New("Codex 回合失败")
			default:
				return nil
			}
		case <-ctx.Done():
			stop, cancel := context.WithTimeout(context.Background(), stopTimeout)
			defer cancel()
			if err := s.rpc.call(stop, "turn/interrupt", map[string]string{"threadId": s.thread, "turnId": started.Turn.ID}, nil); err != nil {
				s.Close()
				return ctx.Err()
			}
			for {
				select {
				case done := <-t.done:
					if done.ID == started.Turn.ID {
						return ctx.Err()
					}
				case <-s.rpc.done:
					return ctx.Err()
				case <-stop.Done():
					s.Close()
					return ctx.Err()
				}
			}
		}
	}
}

func (s *codexSession) handle(m wire) {
	var p struct {
		ThreadID, TurnID, ItemID, Delta, Command, Reason string
		Turn                                             turnState
		Item                                             struct{ ID, Type, Text, Command, Status, Query string }
		AvailableDecisions                               []json.RawMessage
	}
	if json.Unmarshal(m.Params, &p) != nil {
		s.rpc.unsupported(m)
		return
	}
	s.turnMu.Lock()
	t := s.turn
	if t == nil || p.ThreadID == "" || p.ThreadID != s.thread || (p.TurnID != "" && t.id != "" && t.id != p.TurnID) {
		s.turnMu.Unlock()
		s.rpc.unsupported(m)
		return
	}
	switch m.Method {
	case "turn/started":
		if t.id == "" {
			t.id = p.Turn.ID
		}
	case "turn/completed":
		if t.id == "" || t.id == p.Turn.ID {
			select {
			case t.done <- p.Turn:
			default:
			}
		}
	case "item/agentMessage/delta":
		t.streamed[p.ItemID] = true
		s.turnMu.Unlock()
		s.emit(Event{Text: p.Delta, Method: m.Method})
		return
	case "item/started", "item/completed":
		if m.Method == "item/completed" && p.Item.Type == "agentMessage" && !t.streamed[p.Item.ID] {
			s.turnMu.Unlock()
			s.emit(Event{Text: p.Item.Text, Method: m.Method})
			return
		}
		kind, title := "", ""
		switch p.Item.Type {
		case "commandExecution":
			kind, title = "command", p.Item.Command
		case "fileChange":
			kind, title = "edit", "文件修改"
		case "webSearch":
			kind, title = "search", p.Item.Query
		case "mcpToolCall", "dynamicToolCall":
			kind, title = "tool", "调用工具"
		}
		if kind != "" && p.Item.ID != "" {
			status := p.Item.Status
			if status == "" {
				if m.Method == "item/started" {
					status = "running"
				} else {
					status = "completed"
				}
			}
			s.turnMu.Unlock()
			s.emit(Event{Activity: &Activity{ID: p.Item.ID, Kind: kind, Title: title, Status: status}})
			return
		}
	case "item/commandExecution/requestApproval", "item/fileChange/requestApproval":
		s.turnMu.Unlock()
		if len(m.ID) == 0 {
			return
		}
		title := "Codex 请求执行命令"
		if m.Method == "item/fileChange/requestApproval" {
			title = "Codex 请求修改文件"
		}
		all := []Option{{"accept", "仅允许这次", true}, {"decline", "拒绝", false}, {"cancel", "取消操作", false}}
		options := []Option{}
		replies := map[string]any{}
		fallback := "cancel"
		for _, o := range all {
			allowed := p.AvailableDecisions == nil
			for _, d := range p.AvailableDecisions {
				var choice string
				if json.Unmarshal(d, &choice) == nil && choice == o.ID {
					allowed = true
				}
			}
			if allowed {
				options = append(options, o)
				replies[o.ID] = map[string]string{"decision": o.ID}
				if !o.Allow {
					fallback = o.ID
				}
			}
		}
		if replies[fallback] == nil {
			s.rpc.unsupported(m)
			return
		}
		if !s.ask(m.ID, title, p.Command+"\n"+p.Reason, options, replies) {
			_ = s.rpc.reply(m.ID, replies[fallback])
		}
		return
	default:
		if len(m.ID) != 0 {
			s.turnMu.Unlock()
			s.rpc.unsupported(m)
			return
		}
	}
	s.turnMu.Unlock()
}

func init() {
	register(Provider{ID: Codex, Name: "Codex", Protocol: "JSON-RPC 2.0", Command: "codex", PathEnv: "MYADE_CODEX_PATH", Driver: codexDriver{}, DocsURL: "https://developers.openai.com/codex/cli"})
}
