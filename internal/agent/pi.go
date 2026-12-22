package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const Pi = "pi"

type piDriver struct{}

func init() {
	register(Provider{
		ID: Pi, Name: "Pi", Protocol: "Pi RPC", Command: "pi", PathEnv: "MYADE_PI_PATH", Driver: piDriver{},
		DocsURL: "https://pi.dev/docs/latest/quickstart",
		Setup:   "运行 pi 后用 /login 登录，/model 选模型。pi list 查看扩展，pi update 更新。Pi 工具沿用本机权限，请只在可信项目使用。",
	})
}

type piSession struct {
	steerInbox
	session
	meter         tokenMeter
	incoming      chan piEvent
	catalog       Catalog
	dialogs       map[string]*piDialog
	id            string
	cwd, agentDir string
}

func (s *piSession) NativeID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.id
}

// Pi 1.10 creates UUIDv7 handles. Use the exact UUID with --session, not a
// filename or --session-id (which silently creates a session when missing).
var piUUID = regexp.MustCompile("^[0-9a-fA-F]{8}-([0-9a-fA-F]{4}-){3}[0-9a-fA-F]{12}$")

func (piDriver) Open(ctx context.Context, c Config) (Session, error) {
	return startPi(ctx, c, false)
}

func (piDriver) ReadCatalog(ctx context.Context, c Config) (Catalog, error) {
	s, err := startPi(ctx, c, true)
	if err != nil {
		return Catalog{}, err
	}
	defer s.Close()
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	t := piTurn{s: s}
	err = t.readCatalog(ctx)
	return s.catalog, err
}

func startPi(ctx context.Context, c Config, probe bool) (*piSession, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	args := []string{"--mode", "rpc"}
	if probe {
		args = append(args, "--no-session")
	} else if c.NativeID != "" {
		if !piUUID.MatchString(c.NativeID) {
			return nil, errors.New("Pi 原会话 ID 无效")
		}
		args = append(args, "--session", c.NativeID)
	}
	var extension string
	if probe {
		args = append(args, "--no-approve", "--no-mcp", "--no-context-files", "--no-themes")
	} else if len(c.MCP) > 0 {
		for _, m := range c.MCP {
			if m.Type == "sse" {
				return nil, unsupportedMCP(m.Name, "Pi", "SSE")
			}
		}
		// Only the extension code goes to disk. Pi takes server configuration from
		// the child environment and registers it for this process only.
		f, err := os.CreateTemp("", "myade-pi-*.js")
		if err != nil {
			return nil, err
		}
		extension = f.Name()
		_, err = f.WriteString(piMCP)
		closeErr := f.Close()
		if err := errors.Join(err, closeErr); err != nil {
			os.Remove(extension)
			return nil, err
		}
		if c.env == nil {
			c.env = map[string]string{}
		}
		c.env["MYADE_MCP_SERVERS"] = string(raw(c.MCP))
		args = append(args, "--extension", filepath.ToSlash(extension))
	}
	child, err := spawn(c, args...)
	if err != nil {
		if extension != "" {
			os.Remove(extension)
		}
		return nil, err
	}
	s := &piSession{cwd: c.Cwd, agentDir: piAgentDir(c), session: session{rpc: newPeer(child, "")}, incoming: make(chan piEvent, 64), dialogs: map[string]*piDialog{}}
	if extension != "" {
		go func() { <-s.rpc.done; os.Remove(extension) }()
	}
	s.rpc.readLines(func(line []byte) error {
		var e piEvent
		if json.Unmarshal(line, &e) != nil || e.Type == "" {
			return errors.New("Pi 返回了无效的 RPC 事件")
		}
		select {
		case s.incoming <- e:
		case <-s.rpc.done:
		}
		return nil
	})
	if !probe && c.NativeID != "" {
		setup, cancel := context.WithTimeout(ctx, handshakeTimeout)
		defer cancel()
		var state piState
		t := piTurn{s: s}
		if err := t.call(setup, "get_state", nil, &state); err != nil || state.SessionID != c.NativeID || state.SessionFile == "" || state.MessageCount <= 0 {
			s.Close()
			return nil, errors.New("无法恢复当前工作区的 Pi 原会话，请检查本机会话记录")
		}
		s.id = state.SessionID
	}
	return s, nil
}

const piMCP = `export default function (pi) {
 const servers = JSON.parse(process.env.MYADE_MCP_SERVERS)
 delete process.env.MYADE_MCP_SERVERS
 for (const {name, type, url, headers, command, args, env, directTools} of servers) {
   const config = type === "http" ? {url, headers} : {command, args, env}
   if (name === "myade" && directTools) config.exposure = "direct"
   pi.registerMcpServer(name, config)
 }
}`

type piModel struct {
	ID, Provider, Name string
	Reasoning          bool
	ThinkingLevelMap   map[string]*string
}

func (m piModel) key() string {
	if m.ID == "" {
		return ""
	}
	return m.Provider + "/" + m.ID
}

// Match Paseo's catalog for inactive models. Pi itself reports the active
// model's exact levels, including restrictions imposed by provider extensions.
func (m piModel) model(levels []string) Model {
	label := m.Name
	if label == "" {
		label = m.ID
	}
	out := Model{ID: m.key(), Label: label + " · " + m.Provider}
	if !m.Reasoning {
		return out
	}
	if levels == nil {
		for _, id := range []string{"off", "minimal", "low", "medium", "high", "xhigh", "max"} {
			v, ok := m.ThinkingLevelMap[id]
			if (ok && v == nil) || (!ok && (id == "xhigh" || id == "max")) {
				continue
			}
			levels = append(levels, id)
		}
	}
	for _, v := range levels {
		out.Efforts = append(out.Efforts, Effort{ID: v, Label: v})
	}
	return out
}

type piState struct {
	Model                  piModel
	ThinkingLevel          string
	SessionID, SessionFile string
	MessageCount           int
}

func (t *piTurn) readCatalog(ctx context.Context) error {
	var state piState
	if err := t.call(ctx, "get_state", nil, &state); err != nil {
		return err
	}
	id := t.s.NativeID()
	if id != "" && (state.SessionID != id || state.SessionFile == "") {
		return errors.New("Pi 返回的会话与原会话不符")
	}
	if state.SessionFile != "" && piUUID.MatchString(state.SessionID) && id == "" {
		t.s.mu.Lock()
		t.s.id = state.SessionID
		t.s.mu.Unlock()
		t.s.emit(Event{NativeID: state.SessionID})
	}
	var list struct{ Models []piModel }
	if err := t.call(ctx, "get_available_models", nil, &list); err != nil {
		return err
	}
	var active struct{ Levels []string }
	if state.Model.Reasoning {
		if err := t.call(ctx, "get_available_thinking_levels", nil, &active); err != nil {
			return err
		}
	}
	cat := Catalog{Current: Settings{Model: state.Model.key(), Effort: state.ThinkingLevel}}
	for _, m := range list.Models {
		var levels []string
		if m.key() == cat.Current.Model {
			levels = active.Levels
		}
		cat.Models = append(cat.Models, m.model(levels))
	}
	cat.Commands = t.commands(ctx)
	t.s.catalog = cat
	t.s.emit(Event{Catalog: cat.snapshot()})
	return nil
}

func (t *piTurn) configure(ctx context.Context, cfg Settings) error {
	if cfg.Permission != "" {
		return errors.New("Pi 不支持权限模式切换")
	}
	s := t.s
	if err := t.readCatalog(ctx); err != nil {
		return err
	}
	if cfg.Model != "" && cfg.Model != s.catalog.Current.Model {
		if _, ok := s.catalog.model(cfg.Model); !ok {
			return errModel
		}
		provider, id, _ := strings.Cut(cfg.Model, "/")
		if err := t.call(ctx, "set_model", map[string]any{"provider": provider, "modelId": id}, nil); err != nil {
			return err
		}
		if err := t.readCatalog(ctx); err != nil {
			return err
		}
	}
	if cfg.Effort != "" && cfg.Effort != s.catalog.Current.Effort {
		m, ok := s.catalog.model(s.catalog.Current.Model)
		if !ok || !m.supports(cfg.Effort) {
			return errEffort
		}
		if err := t.call(ctx, "set_thinking_level", map[string]any{"level": cfg.Effort}, nil); err != nil {
			return err
		}
	}
	return nil
}

func (s *piSession) Prompt(ctx context.Context, text string, sink Sink) error {
	return s.PromptWithSettings(ctx, text, Settings{}, sink)
}

func (s *piSession) PromptWithSettings(ctx context.Context, text string, cfg Settings, sink Sink) error {
	return s.PromptWithImages(ctx, text, cfg, nil, sink)
}
func (s *piSession) SupportsImages() bool { return true }

func (s *piSession) PromptWithImages(ctx context.Context, text string, cfg Settings, images []PromptImage, sink Sink) error {
	s.serial.Lock()
	defer s.serial.Unlock()
	s.setSink(sink)
	defer s.setSink(nil)
	defer s.clearDialogs()
	t := piTurn{s: s}
	// Pi can ask an extension question before acknowledging even the first prompt.
	setup, cancel := context.WithTimeout(ctx, handshakeTimeout)
	err := t.configure(setup, cfg)
	cancel()
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) {
			s.Close()
		}
		return err
	}
	if _, err := s.catalog.command(text); err != nil {
		return err
	}
	var reply struct{ Disposition string }
	body := map[string]any{"message": text}
	if len(images) > 0 {
		body["images"] = imageBlocks(images)
	}
	s.meter.begin()
	err = t.call(ctx, "prompt", body, &reply)
	if err == nil {
		switch reply.Disposition {
		case "handled":
		case "started", "queued":
			err = t.run(ctx)
		default:
			s.Close()
			return errors.New("Pi 未返回可识别的 prompt 状态，请更新 Pi")
		}
	}
	if ctx.Err() != nil {
		t.stop()
		return ctx.Err()
	}
	if err != nil {
		return err
	}
	if t.aborted {
		return context.Canceled
	}
	statsCtx, done := context.WithTimeout(ctx, 2*time.Second)
	defer done()
	var stats struct {
		SessionID, SessionFile string
		UserMessages           int
		Tokens                 struct {
			Total                 int64
			Input, Output         *int64
			CacheRead, CacheWrite int64
		}
		ContextUsage struct{ Tokens, ContextWindow int64 }
	}
	if err := t.call(statsCtx, "get_session_stats", nil, &stats); err == nil {
		if t.failure == "" && reply.Disposition != "handled" && stats.SessionID == s.NativeID() {
			t.captureCursor(statsCtx, stats.SessionID, stats.SessionFile, stats.UserMessages)
		}
		v := stats.Tokens
		count := tokenReading(v.Total, v.Input, v.Output)
		if count.Split {
			count.Input += v.CacheRead + v.CacheWrite
		}
		fallback := s.meter.read(count)
		if len(t.models) > 0 {
			// Keep the rolling baseline but never add both sources.
			fallback = TurnTokens{}
		}
		s.emit(Event{Recorded: fallback, ByModel: oneModel(s.catalog.Current.Model, fallback), Usage: &Usage{ContextUsed: stats.ContextUsage.Tokens, ContextWindow: stats.ContextUsage.ContextWindow, Total: stats.Tokens.Total}})
	}
	if t.failure != "" {
		return errors.New(t.failure)
	}
	return nil
}

func (t *piTurn) run(ctx context.Context) error {
	if t.settled {
		return nil
	}
	s := t.s
	turn := s.begin()
	defer s.end()
	s.emit(Event{SteerReady: true})
	for !t.settled {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.rpc.done:
			return s.rpc.err
		case event := <-s.incoming:
			t.handle(event)
		case req := <-turn.requests:
			if t.settled || ctx.Err() != nil {
				req.result <- steerUnavailable()
				continue
			}
			ack, cancel := context.WithTimeout(ctx, handshakeTimeout)
			body := map[string]any{"message": req.text}
			if len(req.images) > 0 {
				body["images"] = imageBlocks(req.images)
			}
			err := t.call(ack, "steer", body, nil)
			cancel()
			req.result <- err
		}
	}
	return nil
}

func (t *piTurn) stop() {
	ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	t.stopping = true
	t.s.cancelDialogs()
	for _, cmd := range []string{"clear_queue", "abort_retry", "abort"} {
		if err := t.call(ctx, cmd, nil, nil); err != nil {
			t.s.Close()
			return
		}
	}
	for !t.settled {
		if _, err := t.next(ctx); err != nil {
			t.s.Close()
			return
		}
	}
}

// RPC responses and events share one ordered stream. Process dialogs and
// progress even while waiting for a command's acknowledgement.
func (t *piTurn) call(ctx context.Context, cmd string, args map[string]any, out any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s := t.s
	id := fmt.Sprint(s.rpc.seq.Add(1))
	if cmd == "prompt" {
		t.promptID = id
	}
	if args == nil {
		args = map[string]any{}
	}
	args["type"], args["id"] = cmd, id
	if err := s.rpc.sendJSON(args); err != nil {
		return err
	}
	for {
		e, err := t.next(ctx)
		if err != nil {
			return err
		}
		if e.Type != "response" || e.ID != id || e.Command != cmd {
			continue
		}
		if !e.Success {
			return fmt.Errorf("Pi %s：%s", cmd, diagnostic(e.Error))
		}
		if out != nil {
			return json.Unmarshal(e.Data, out)
		}
		return nil
	}
}

func (t *piTurn) next(ctx context.Context) (piEvent, error) {
	select {
	case <-ctx.Done():
		return piEvent{}, ctx.Err()
	case <-t.s.rpc.done:
		return piEvent{}, t.s.rpc.err
	case e := <-t.s.incoming:
		t.handle(e)
		return e, nil
	}
}
