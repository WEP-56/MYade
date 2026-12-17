package agent

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const Claude = "claude-code"

//go:generate npm --prefix claude-bridge run build
//go:embed claude-bridge/dist
var claudeFiles embed.FS

const bridgePath = "claude-bridge/dist/bridge.mjs"

type claudeDriver struct{}
type claudeSession struct {
	meter claudeMeter
	media mediaBatch
	session
	steerID  string
	nativeID string
	catalog  Catalog
}

func init() {
	register(Provider{ID: Claude, Name: "Claude Code", Protocol: "Claude Agent SDK",
		ResolveCLI: claudeCLI, CheckRuntime: checkClaudeRuntime, Driver: claudeDriver{},
		Permissions: []Permission{PermissionAsk, PermissionPlan}, DocsURL: "https://code.claude.com/docs/en/setup"})
}

func claudeNode() (string, error) {
	if _, err := claudeFiles.Open(bridgePath); err != nil {
		return "", errors.New("当前构建缺少 Claude SDK，请先构建 claude-bridge")
	}
	node, err := findExecutable("node")
	if err != nil {
		return "", errors.New("Claude SDK 需要本机 Node.js 20 或更高版本")
	}
	return node, nil
}

func checkClaudeRuntime(ctx context.Context) error {
	node, err := claudeNode()
	if err != nil {
		return err
	}
	v, err := version(ctx, node)
	if err != nil {
		return fmt.Errorf("Node.js 版本检查失败：%w", err)
	}
	var major int
	if _, err := fmt.Sscanf(v, "v%d.", &major); err != nil || major < 20 {
		return errors.New("Claude SDK 需要 Node.js 20 或更高版本")
	}
	return nil
}

func (claudeDriver) Open(ctx context.Context, c Config) (Session, error) {
	return openClaude(ctx, c, false)
}

func (claudeDriver) ReadCatalog(ctx context.Context, c Config) (Catalog, error) {
	s, err := openClaude(ctx, c, true)
	if err != nil {
		return Catalog{}, err
	}
	defer s.Close()
	return s.catalog, nil
}

// Removing the temporary embedded script before Node loads it races startup.
// Hold it until the initial RPC reply, including for read-only SDK lookups.
func startClaudeBridge(ctx context.Context, c Config, method string, opts any, reply any) (*claudeSession, error) {
	node, err := claudeNode()
	if err != nil {
		return nil, err
	}
	// Node loads only the embedded bundle. Never resolve JavaScript in the workspace.
	bundle, err := claudeFiles.ReadFile(bridgePath)
	if err != nil {
		return nil, err
	}
	file, err := os.CreateTemp("", "myade-claude-*.mjs")
	if err != nil {
		return nil, err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(bundle)
	closeErr := file.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	p, err := spawn(Config{Executable: node, Cwd: c.Cwd, env: c.env}, file.Name())
	if err != nil {
		return nil, err
	}
	s := &claudeSession{session: session{rpc: newPeer(p, "2.0")}}
	s.rpc.start(s.handle)
	if err := s.rpc.call(ctx, method, opts, reply); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// ReadClaudeHistory runs only the SDK transcript reader, never a Query or CLI.
func ReadClaudeHistory(ctx context.Context, c Config, lastTurnID string) ([]NativeTurn, error) {
	invalid := errors.New("无法安全对齐 Claude Code 历史，已保留本地对话")
	if ctx.Err() != nil || c.consult || !localConfigPath(c.Cwd) || c.NativeID == "" || lastTurnID == "" {
		return nil, invalid
	}
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	var rows []NativeTurn
	s, err := startClaudeBridge(ctx, c, "history", map[string]any{"cwd": c.Cwd, "resume": c.NativeID, "anchor": lastTurnID, "limit": maxHistoryTurns}, &rows)
	if err != nil {
		return nil, invalid
	}
	s.Close()
	if len(rows) == 0 || len(rows) > maxHistoryTurns || rows[0].ID != lastTurnID {
		return nil, invalid
	}
	return rows, ctx.Err()
}

func openClaude(ctx context.Context, c Config, catalogOnly bool) (*claudeSession, error) {
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	var reply struct {
		Commands []Command
		Models   []struct {
			ID, Label string
			Efforts   []string
		}
	}
	opts := map[string]any{"cli": c.Executable, "cwd": c.Cwd, "servers": c.MCP, "catalog": catalogOnly}
	opts["imageLimits"] = map[string]int{"count": MaxAttachments, "base64Chars": base64.StdEncoding.EncodedLen(MaxOutputImageBytes)}
	if c.NativeID != "" && !catalogOnly && !c.consult {
		opts["resume"] = c.NativeID
	}
	if c.consult {
		opts["consult"] = true
	}
	s, err := startClaudeBridge(ctx, c, "open", opts, &reply)
	if err != nil {
		return nil, fmt.Errorf("Claude SDK 启动失败：%w", err)
	}
	if id, ok := opts["resume"].(string); ok {
		s.mu.Lock()
		s.nativeID = id
		s.mu.Unlock()
	}
	s.catalog.Commands = commands(reply.Commands)
	for _, row := range reply.Models {
		if row.ID == "" {
			continue
		}
		model := Model{ID: row.ID, Label: row.Label}
		if row.ID == "default" {
			s.catalog.Current.Model = row.ID
			model.Label = "Agent 默认"
		}
		for _, level := range row.Efforts {
			model.Efforts = append(model.Efforts, Effort{ID: level, Label: level})
		}
		s.catalog.Models = append(s.catalog.Models, model)
	}
	return s, nil
}

func (s *claudeSession) NativeID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nativeID
}

func (s *claudeSession) PrepareSteer(text string) func() error {
	send := s.CaptureSteer()
	return func() error { return send(text, nil) }
}

func (s *claudeSession) CaptureSteer() func(string, []PromptImage) error {
	s.mu.Lock()
	id := s.steerID
	s.mu.Unlock()
	if id == "" {
		return noSteerInput
	}
	return func(text string, images []PromptImage) error {
		ctx, cancel := context.WithTimeout(context.Background(), handshakeTimeout)
		defer cancel()
		body := map[string]any{"turn": id, "text": text}
		if len(images) > 0 {
			body["images"] = images
		}
		return s.rpc.call(ctx, "steer", body, nil)
	}
}

func (s *claudeSession) Prompt(ctx context.Context, text string, f Sink) error {
	return s.PromptWithSettings(ctx, text, Settings{}, f)
}

func (s *claudeSession) PromptWithSettings(ctx context.Context, text string, cfg Settings, f Sink) error {
	return s.PromptWithImages(ctx, text, cfg, nil, f)
}
func (s *claudeSession) SupportsImages() bool { return true }

func (s *claudeSession) PromptWithImages(ctx context.Context, text string, cfg Settings, images []PromptImage, f Sink) error {
	s.serial.Lock()
	defer s.serial.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	s.setSink(f)
	defer s.setSink(nil)
	defer func() { s.mu.Lock(); s.steerID = ""; s.mu.Unlock() }()
	s.emit(Event{Catalog: s.catalog.snapshot(), NativeID: s.NativeID()})
	if _, err := s.catalog.command(text); err != nil {
		return err
	}
	mode := "default"
	switch cfg.Permission {
	case "", PermissionAsk:
	case PermissionPlan:
		mode = "plan"
	default:
		return errors.New("不支持的 Claude Code 权限选项")
	}
	id := cfg.Model
	if id == "" {
		id = s.catalog.Current.Model
	}
	model, ok := s.catalog.model(id)
	if cfg.Model != "" && !ok {
		return errModel
	}
	var effort *string
	if cfg.Effort != "" {
		if !model.supports(cfg.Effort) {
			return errEffort
		}
		effort = &cfg.Effort
	}
	body := map[string]any{"text": text, "model": cfg.Model, "effort": effort, "mode": mode}
	if len(images) > 0 {
		body["images"] = images
	}
	ch, cleanup, err := s.rpc.request("prompt", body)
	if err != nil {
		return err
	}
	defer cleanup()
	select {
	case <-s.rpc.done:
		// The SDK can send its last diagnostic and close stdout in the same read.
		select {
		case msg := <-ch:
			return claudeResult(msg)
		default:
		}
		return s.rpc.err
	case msg := <-ch:
		return claudeResult(msg)
	case <-ctx.Done():
		if err := s.rpc.notify("interrupt", nil); err != nil {
			s.Close()
			return ctx.Err()
		}
		// An interrupt receipt alone does not end a turn. Wait for the SDK result.
		select {
		case msg := <-ch:
			if msg.Error != nil {
				s.Close()
			}
		case <-s.rpc.done:
		case <-time.After(stopTimeout):
			s.Close()
		}
		return ctx.Err()
	}
}

func claudeResult(msg wire) error {
	var result struct {
		Cancelled bool
		Failure   string
	}
	if err := decode(msg, &result); err != nil {
		return err
	}
	if result.Cancelled {
		return context.Canceled
	}
	if result.Failure != "" {
		return errors.New(diagnostic(result.Failure))
	}
	return nil
}

func (s *claudeSession) handle(m wire) {
	var p struct {
		Usage
		PromptID                     string
		MIME, Data, Output           string
		Index                        int
		ModelUsage                   ModelTokens
		Recorded                     TurnTokens
		Text, ID, Name, Status, Tool string
		Plan, Title, Description     string
		Args                         json.RawMessage
	}
	if json.Unmarshal(m.Params, &p) != nil {
		s.rpc.unsupported(m)
		return
	}
	switch m.Method {
	case "nativeTurn":
		if id := s.NativeID(); id != "" {
			s.emit(Event{NativeID: id, NativeTurnID: p.ID})
		}
	case "nativeSession":
		s.mu.Lock()
		s.nativeID = p.ID
		s.mu.Unlock()
		s.emit(Event{NativeID: p.ID})
	case "steerReady":
		// The bridge starts each prompt with this notification on the same
		// ordered reader. Steers within a prompt share its output budget.
		s.media = mediaBatch{}
		s.mu.Lock()
		s.steerID = p.ID
		s.mu.Unlock()
		s.emit(Event{SteerReady: true})
	case "usage":
		count, models := s.meter.read(p.PromptID, p.ModelUsage, p.Recorded)
		s.emit(Event{Usage: &p.Usage, Recorded: count, ByModel: models, Method: m.Method})
	case "status":
		s.emit(Event{Status: diagnostic(p.Text), Method: m.Method})
	case "notice":
		s.emit(Event{Notice: diagnostic(p.Text), Method: m.Method})
	case "text":
		s.emit(Event{Text: p.Text})
	case "tool":
		kind := ""
		switch p.Name {
		case "Bash", "PowerShell":
			kind = "command"
		case "Read":
			kind = "read"
		case "Edit", "Write", "NotebookEdit":
			kind = "edit"
		case "Grep", "Glob", "WebSearch":
			kind = "search"
		case "":
		default:
			kind = "tool"
		}
		s.emit(Event{Activity: &Activity{ID: p.ID, Title: p.Name, Kind: kind, Status: p.Status, Input: toolArgumentPreview(p.Args), Output: ToolPreview(p.Output)}})
	case "toolImage":
		s.mu.Lock()
		active := p.PromptID != "" && p.PromptID == s.steerID
		s.mu.Unlock()
		if active && mediaKind(p.MIME) == "image" {
			s.media.emitToolMedia(s.emit, Claude, p.ID, p.Index, "image", p.MIME, p.Data)
		}
	case "approve":
		if len(m.ID) == 0 {
			return
		}
		choices := []Option{{ID: "allow", Label: "允许一次", Allow: true}, {ID: "decline", Label: "拒绝"}}
		title, detail := p.Tool, string(p.Args)
		if p.Title != "" {
			title = p.Title
		}
		if p.Description != "" {
			detail = p.Description + "\n" + detail
		}
		switch p.Tool {
		case "AskUserQuestion":
			var args struct{ Questions []inputQuestion }
			if json.Unmarshal(p.Args, &args) == nil {
				for i := range args.Questions {
					q := &args.Questions[i]
					q.ID, q.IsOther = q.Question, true
				}
				if s.askQuestions(m.ID, args.Questions, false, func(answers map[string]string) any {
					if answers == nil {
						return false
					}
					return map[string]any{"answers": answers}
				}) {
					return
				}
			}
			s.emit(Event{Notice: "Claude Code 提问格式无效，已取消"})
			_ = s.rpc.reply(m.ID, false)
			return
		case "ExitPlanMode":
			detail = p.Plan
			var args struct{ Plan string }
			if json.Unmarshal(p.Args, &args) == nil && args.Plan != "" {
				detail = args.Plan
			}
			if detail == "" {
				detail = "Claude Code 未提供计划正文，请先确认会话中的计划。"
			}
			title = "Claude Code 请求退出规划并开始执行"
			choices[0].Label = "同意，按默认权限执行"
			choices[1].Label = "继续规划"
		}
		if !s.ask(m.ID, title, detail, choices, map[string]any{"allow": true, "decline": false}) {
			_ = s.rpc.reply(m.ID, false)
		}
	case "withdraw":
		s.withdraw(raw(p.ID))
	default:
		s.rpc.unsupported(m)
	}
}

// Windows npm shims point at the native CLI shipped by the user's installation.
func claudeCLI() (string, error) {
	for _, key := range []string{"MYADE_CLAUDE_CLI_PATH", "CLAUDE_CODE_EXECUTABLE"} {
		if path := strings.TrimSpace(os.Getenv(key)); path != "" {
			return checkClaudeCLI(path)
		}
	}
	if p, err := findExecutable("claude"); err == nil {
		if runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(p), ".cmd") {
			p = filepath.Join(filepath.Dir(p), "node_modules", "@anthropic-ai", "claude-code", "bin", "claude.exe")
		}
		if exe, err := checkClaudeCLI(p); err == nil {
			return exe, nil
		}
	}
	return "", errors.New("找不到本机 Claude Code；请将 MYADE_CLAUDE_CLI_PATH 设为实际 Claude 可执行文件的绝对路径")
}
func checkClaudeCLI(path string) (string, error) {
	if runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(path), ".exe") {
		return "", errors.New("Claude SDK 需要原生 claude.exe，不能将 .cmd 或 .ps1 传给 SDK")
	}
	return checkExecutable(path)
}
