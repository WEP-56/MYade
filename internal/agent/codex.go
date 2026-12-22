package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

const Codex = "codex"

// The server can spend five seconds refreshing an uncached model catalog
// before it returns even the first page. Keep a single budget across pages,
// inside the caller's end-to-end deadline (including process startup).
const codexModelListTimeout = 10 * time.Second

type codexDriver struct{}
type codexSession struct {
	session
	consult     bool
	thread      string
	threadModel string
	catalog     Catalog
	turnMu      sync.Mutex
	meter       tokenMeter
	turn        *codexTurn
	warnings    map[string]bool
}
type turnState struct {
	ID, Status string
	Error      *codexError
	detail     string
}
type codexError struct {
	Message, AdditionalDetails string
	CodexErrorInfo             json.RawMessage
}

func (e *codexError) description() string {
	if e == nil {
		return ""
	}
	var parts []string
	var variants map[string]struct{ HTTPStatusCode int }
	if json.Unmarshal(e.CodexErrorInfo, &variants) == nil {
		for _, v := range variants {
			if v.HTTPStatusCode > 0 {
				parts = append(parts, fmt.Sprintf("HTTP %d", v.HTTPStatusCode))
			}
		}
	}
	for _, v := range []string{e.Message, e.AdditionalDetails} {
		if v != "" && !strings.Contains(strings.Join(parts, " · "), v) {
			parts = append(parts, v)
		}
	}
	return diagnostic(strings.Join(parts, " · "))
}

type codexTurn struct {
	media      mediaBatch
	model      string
	reported   TurnTokens
	asyncItems map[string]bool
	id         string
	lastError  string
	done       chan turnState
	streamed   map[string]bool
}

func connectCodex(ctx context.Context, c Config) (*codexSession, error) {
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	args := []string{"app-server", "--listen", "stdio://"}
	if c.consult {
		args = append(args, "-c", "mcp_servers={}", "-c", "web_search=\"disabled\"", "-c", "notify=[]")
		for _, feature := range []string{"shell_tool", "multi_agent", "multi_agent_v2", "apps", "plugins", "hooks", "memories"} {
			args = append(args, "-c", "features."+feature+"=false")
		}
	}
	child, err := spawn(c, args...)
	if err != nil {
		return nil, err
	}
	s := &codexSession{session: session{rpc: newPeer(child, "")}, consult: c.consult}
	ok := false
	defer func() {
		if !ok {
			s.Close()
		}
	}()
	s.rpc.start(s.handle)
	init := map[string]any{"clientInfo": map[string]string{"name": "myade", "title": "MYade", "version": "0.2.1"}}
	if c.consult {
		init["capabilities"] = map[string]bool{"experimentalApi": true} // empty environment selection
	}
	if err = s.rpc.call(ctx, "initialize", init, nil); err != nil {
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
	cat, err := s.readCatalog(ctx)
	if err == nil {
		cat.Commands = s.skills(ctx, c.Cwd)
	}
	return cat, err
}

func (codexDriver) Open(ctx context.Context, c Config) (Session, error) {
	if c.consult && c.NativeID != "" {
		return nil, errCodexMismatch
	}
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
	if c.consult {
		args["ephemeral"], args["sandbox"], args["approvalPolicy"] = true, "read-only", "never"
		args["environments"] = []any{}
	}
	if len(c.MCP) > 0 {
		overrides := map[string]any{}
		for _, m := range c.MCP {
			if m.Type == "sse" {
				return nil, unsupportedMCP(m.Name, "Codex", "SSE")
			}
			overrides["mcp_servers."+m.Name] = codexMCPEntry(m)
		}
		args["config"] = overrides
	}
	var opened struct {
		Thread            codexThreadInfo
		ApprovalPolicy    json.RawMessage
		ApprovalsReviewer string
		Sandbox           struct {
			Type          string
			NetworkAccess *bool
		}
		Model string
	}
	if c.NativeID != "" {
		// As in Paseo, resume by ID only. Never pass a rollout path or replay
		// history as input, and never replace a failed resume with thread/start.
		if _, err = s.threadMetadata(ctx, c, true); err != nil {
			return nil, err
		}
		args["threadId"], args["excludeTurns"] = c.NativeID, true
		args["approvalsReviewer"] = "user"
		// Restored usage can arrive before the resume response. Without
		// a baseline, don't charge a whole thread to the next local turn.
		s.turnMu.Lock()
		s.thread, s.meter.missing = c.NativeID, true
		s.turnMu.Unlock()
		if err = s.rpc.call(ctx, "thread/resume", args, &opened); err != nil {
			return nil, codexThreadError(err)
		}
		if err = opened.Thread.verify(c, true); err != nil {
			return nil, err
		}
		if string(opened.ApprovalPolicy) != `"on-request"` || opened.ApprovalsReviewer != "user" ||
			opened.Sandbox.Type != "workspaceWrite" || opened.Sandbox.NetworkAccess == nil || *opened.Sandbox.NetworkAccess {
			return nil, errors.New("Codex 未确认恢复会话的工作区权限和请求审批模式，消息尚未发送")
		}
	} else if err = s.rpc.call(ctx, "thread/start", args, &opened); err != nil {
		return nil, fmt.Errorf("Codex thread/start: %w", err)
	}
	if opened.Thread.ID == "" {
		return nil, errors.New("Codex 未返回线程 ID")
	}
	if c.consult {
		if !opened.Thread.Ephemeral || string(opened.ApprovalPolicy) != "\"never\"" || opened.Sandbox.Type != "readOnly" || opened.Sandbox.NetworkAccess == nil || *opened.Sandbox.NetworkAccess {
			return nil, errors.New("Codex 未确认临时只读模式")
		}
		var servers struct {
			Data       []json.RawMessage
			NextCursor *string
		}
		if err = s.rpc.call(ctx, "mcpServerStatus/list", map[string]string{"threadId": opened.Thread.ID}, &servers); err != nil || servers.Data == nil || len(servers.Data) != 0 || servers.NextCursor != nil {
			return nil, errors.New("无法确认 Codex 子会话未启用 MCP")
		}
	}
	s.turnMu.Lock()
	s.thread, s.threadModel = opened.Thread.ID, opened.Model
	s.turnMu.Unlock()
	if !c.consult {
		s.catalog, _ = s.readCatalog(ctx)
		s.catalog.Commands = s.skills(ctx, c.Cwd)
	}
	ok = true
	return s, nil
}

// The model/list and turn/start mapping follows Paseo's Codex adapter.
func (s *codexSession) readCatalog(ctx context.Context) (Catalog, error) {
	var catalog Catalog
	ctx, cancel := context.WithTimeout(ctx, codexModelListTimeout)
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
	return s.PromptWithImages(ctx, text, settings, nil, f)
}
func (s *codexSession) SupportsImages() bool { return true }

func (s *codexSession) PromptWithImages(ctx context.Context, text string, settings Settings, images []PromptImage, f Sink) error {
	s.serial.Lock()
	defer s.serial.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	s.setSink(f)
	defer s.setSink(nil)
	// A thread can open successfully while its optional model/list times out.
	// Validate explicit overrides against the live server, not a neutral
	// picker's cached catalog. Never retry turn/start or replace the selection.
	if len(s.catalog.Models) == 0 && (settings.Model != "" || settings.Effort != "") {
		cat, err := s.readCatalog(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return errors.New("无法向 Codex 确认所选模型，请检查 CLI 登录和配置后重试")
		}
		s.catalog.Current, s.catalog.Models = cat.Current, cat.Models
	}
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
	t.model = settings.Model
	if t.model == "" {
		t.model = s.threadModel
	}
	s.meter.begin()
	s.turnMu.Unlock()
	defer func() { s.turnMu.Lock(); s.turn = nil; s.turnMu.Unlock() }()
	init, initCancel := context.WithTimeout(ctx, handshakeTimeout)
	defer initCancel()
	var started struct{ Turn turnState }
	input, err := s.commandInput(text)
	if err != nil {
		return err
	}
	for _, img := range images {
		input = append(input, map[string]string{"type": "image", "url": img.dataURI()})
	}
	args := map[string]any{"threadId": s.thread, "input": input}
	if err := codexPermissionArgs(args, settings.Permission); err != nil {
		return err
	}
	if s.consult {
		args["approvalPolicy"] = "never"
		args["sandboxPolicy"] = map[string]any{"type": "readOnly", "networkAccess": false}
		args["environments"] = []any{}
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
	// A turn override can persist. Do not assume model/list’s default.
	if settings.Model != "" {
		s.threadModel = settings.Model
	}
	s.turnMu.Unlock()
	s.emit(Event{SteerReady: true, NativeTurnID: started.Turn.ID})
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
				if done.detail != "" {
					return errors.New(done.detail)
				}
				return errors.New("Codex 回合失败")
			case "completed":
				return nil
			default:
				return fmt.Errorf("Codex 返回未知回合状态 %q", done.Status)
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
		ToModel    string
		RequestID  json.RawMessage
		Plan       []struct{ Step, Status string }
		TokenUsage struct {
			Last, Total struct {
				TotalTokens               int64
				InputTokens, OutputTokens *int64
			}
			ModelContextWindow int64
		}
		ThreadID, TurnID, ItemID, Delta, Command, Reason string
		Message                                          string
		WillRetry                                        bool
		Error                                            *codexError
		Turn                                             turnState
		Item                                             struct {
			codexOutput
			Delivery                                             string
			Questions                                            []codexAsyncQuestion
			ID, Type, Text, Command, Status, Query, Server, Tool string
			AggregatedOutput                                     string
			Arguments                                            json.RawMessage
			ExitCode                                             *int
			Changes                                              []struct{ Path string }
			Error                                                *struct{ Message string }
		}
		AvailableDecisions []json.RawMessage
	}
	if json.Unmarshal(m.Params, &p) != nil {
		s.rpc.unsupported(m)
		return
	}
	s.turnMu.Lock()
	t := s.turn
	if t == nil && m.Method == "thread/tokenUsage/updated" && p.ThreadID != "" && p.ThreadID == s.thread {
		u := p.TokenUsage.Total
		s.meter.read(tokenReading(u.TotalTokens, u.InputTokens, u.OutputTokens))
		s.turnMu.Unlock()
		return
	}
	if t == nil || p.ThreadID == "" || p.ThreadID != s.thread || (p.TurnID != "" && t.id != "" && t.id != p.TurnID) {
		s.turnMu.Unlock()
		s.rpc.unsupported(m)
		return
	}
	switch m.Method {
	case "mcpServer/elicitation/request":
		s.turnMu.Unlock()
		s.requestMCPApproval(m)
		return
	case "item/tool/requestUserInput":
		s.turnMu.Unlock()
		s.requestInput(m)
		return
	case "model/rerouted":
		previous := t.reported
		if previous.Total > 0 {
			t.model = ""
		} else {
			t.model = p.ToModel
		}
		s.turnMu.Unlock()
		if previous.Total > 0 {
			// A reroute can be the last notification. Replace any previous
			// attribution even if no more token snapshots arrive.
			s.emit(Event{Recorded: previous, ByModel: oneModel("", previous)})
		}
		return
	case "thread/tokenUsage/updated":
		u := p.TokenUsage
		report := s.meter.read(tokenReading(u.Total.TotalTokens, u.Total.InputTokens, u.Total.OutputTokens))
		model := t.model
		if report.Total > 0 {
			t.reported = report
		}
		s.turnMu.Unlock()
		s.emit(Event{Recorded: report, ByModel: oneModel(model, report), Usage: &Usage{ContextUsed: u.Last.TotalTokens, ContextWindow: u.ModelContextWindow, Total: u.Total.TotalTokens}, Method: m.Method})
		return
	case "serverRequest/resolved":
		s.turnMu.Unlock()
		s.withdraw(p.RequestID)
		return
	case "turn/plan/updated":
		s.turnMu.Unlock()
		var steps []string
		done := 0
		for _, step := range p.Plan {
			mark := "待办"
			switch step.Status {
			case "completed":
				mark = "已完成"
				done++
			case "inProgress":
				mark = "进行中"
			}
			steps = append(steps, mark+" · "+step.Step)
		}
		status := "running"
		if done == len(steps) {
			status = "completed"
		}
		s.emit(Event{Activity: &Activity{ID: "plan:" + p.TurnID, Kind: "plan", Title: fmt.Sprintf("执行计划 %d/%d", done, len(steps)), Detail: strings.Join(steps, "\n"), Status: status}, Method: m.Method})
		return
	case "item/mcpToolCall/progress":
		s.turnMu.Unlock()
		s.emit(Event{Activity: &Activity{ID: p.ItemID, Kind: "tool", Detail: diagnostic(p.Message), Status: "running"}, Method: m.Method})
		return
	case "error":
		detail := p.Error.description()
		t.lastError = detail
		s.turnMu.Unlock()
		if p.WillRetry {
			detail = "正在重试 · " + detail
		}
		s.emit(Event{Status: detail, Method: m.Method})
		return
	case "warning":
		message := diagnostic(p.Message)
		if message == "" || s.warnings[message] {
			break
		}
		if s.warnings == nil {
			s.warnings = make(map[string]bool)
		}
		s.warnings[message] = true
		s.turnMu.Unlock()
		s.emit(Event{Notice: message, Method: m.Method})
		return
	case "turn/started":
		if t.id == "" {
			t.id = p.Turn.ID
		}
	case "turn/completed":
		if t.id == "" || t.id == p.Turn.ID {
			if p.Turn.Status == "failed" {
				detail := p.Turn.Error.description()
				if strings.Contains(t.lastError, detail) {
					detail = t.lastError
				} else if t.lastError != "" && !strings.Contains(detail, t.lastError) {
					detail += " · " + t.lastError
				}
				p.Turn.detail = detail
			}
			select {
			case t.done <- p.Turn:
			default:
			}
		}
	case "item/agentMessage/delta", "item/plan/delta":
		t.lastError = ""
		t.streamed[p.ItemID] = true
		s.turnMu.Unlock()
		s.emit(Event{Text: p.Delta, Method: m.Method})
		return
	case "item/started", "item/completed":
		if p.Item.Type == "agentMessage" && p.Item.Delivery == "async" && p.Item.ID != "" && validAsyncQuestions(p.Item.Questions) {
			if m.Method != "item/completed" || t.asyncItems[p.Item.ID] {
				break
			}
			if t.asyncItems == nil {
				t.asyncItems = map[string]bool{}
			}
			t.asyncItems[p.Item.ID] = true
			s.turnMu.Unlock()
			group := "question:" + p.Item.ID
			for i, q := range p.Item.Questions {
				a := &Approval{ID: fmt.Sprintf("%s:%d", group, i), Title: strings.TrimSpace(q.Title), Question: true, FollowUp: group, Input: &Input{Placeholder: "其他回答…"}}
				for j, label := range q.Options {
					a.Options = append(a.Options, Option{ID: fmt.Sprint(j), Label: label})
				}
				s.emit(Event{Approval: a, Method: m.Method})
			}
			return
		}
		if m.Method == "item/started" {
			var status string
			switch p.Item.Type {
			case "reasoning":
				status = "思考中"
			case "plan":
				status = "正在规划"
			case "contextCompaction":
				status = "正在压缩上下文"
			case "agentMessage":
				status = "正在生成回复"
			}
			if status != "" {
				s.turnMu.Unlock()
				s.emit(Event{Status: status, Method: m.Method})
				return
			}
		} else if p.Item.Type == "contextCompaction" {
			s.turnMu.Unlock()
			s.emit(Event{Notice: "上下文已压缩", Method: m.Method})
			return
		}
		if m.Method == "item/completed" && (p.Item.Type == "agentMessage" || p.Item.Type == "plan") && !t.streamed[p.Item.ID] {
			s.turnMu.Unlock()
			s.emit(Event{Text: p.Item.Text, Method: m.Method})
			return
		}
		kind, title, detail, input, output := "", "", "", "", ""
		var paths []string
		switch p.Item.Type {
		case "commandExecution":
			kind, title = "command", p.Item.Command
			input, output = p.Item.Command, p.Item.AggregatedOutput
			if p.Item.ExitCode != nil && *p.Item.ExitCode != 0 {
				detail = fmt.Sprintf("退出码 %d", *p.Item.ExitCode)
			}
		case "fileChange":
			kind, title = "edit", "文件修改"
			for _, change := range p.Item.Changes {
				paths = append(paths, change.Path)
			}
			detail = strings.Join(paths, "\n")
		case "webSearch":
			kind, title = "search", p.Item.Query
		case "mcpToolCall", "dynamicToolCall":
			kind, title = "tool", p.Item.Tool
			input = toolArgumentPreview(p.Item.Arguments)
			output = p.Item.codexOutput.toolText(p.Item.Type)
			if title == "" {
				title = "调用工具"
			}
			if p.Item.Server != "" {
				title = p.Item.Server + " · " + title
			}
			if p.Item.Error != nil {
				detail = diagnostic(p.Item.Error.Message)
			}
		case "imageView":
			kind, title = "image", "查看图片"
		case "imageGeneration":
			kind, title = "imageGeneration", "生成图片"
		case "collabAgentToolCall":
			kind, title = "tool", "子 Agent · "+p.Item.Tool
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
			s.emit(Event{Activity: &Activity{ID: p.Item.ID, Kind: kind, Title: title, Status: status, Detail: detail, EditPaths: paths, Input: input, Output: output}, Method: m.Method})
			// The JSONL reader dispatches notifications serially. Do not hold
			// turnMu across media decoding, file imports or a UI callback.
			if m.Method == "item/completed" && p.TurnID != "" && !s.consult && p.Item.Error == nil {
				p.Item.outputs(&t.media, p.ThreadID, p.Item.Type, p.Item.ID, status, s.emit)
			}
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
	register(Provider{ID: Codex, Name: "Codex", Protocol: "JSON-RPC 2.0", Command: "codex", PathEnv: "MYADE_CODEX_PATH", Driver: codexDriver{}, DocsURL: "https://developers.openai.com/codex/cli",
		Default: true, Permissions: []Permission{PermissionAsk, PermissionReview, PermissionFull}})
}
