package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

const Claude = "claude-code"

type acpDriver struct{}
type acpSession struct {
	session
	id string
}

func (acpDriver) Open(ctx context.Context, c Config) (Session, error) {
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	cli, err := claudeCLI()
	if err != nil {
		return nil, err
	}
	c.env = map[string]string{"CLAUDE_CODE_EXECUTABLE": cli}
	child, err := spawn(c)
	if err != nil {
		return nil, err
	}
	s := &acpSession{session: session{rpc: newPeer(child, "2.0")}}
	success := false
	defer func() {
		if !success {
			s.Close()
		}
	}()
	s.rpc.start(s.handle)
	var hello struct{ ProtocolVersion int }
	if err = s.rpc.call(ctx, "initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{}, "clientInfo": map[string]any{"name": "myade", "version": "0.1.0"}}, &hello); err != nil {
		return nil, fmt.Errorf("ACP initialize: %w", err)
	}
	if hello.ProtocolVersion != 1 {
		return nil, fmt.Errorf("不支持的 ACP 版本 %d", hello.ProtocolVersion)
	}
	servers := make([]map[string]any, 0, len(c.MCP))
	for _, m := range c.MCP {
		keys := make([]string, 0, len(m.Env))
		for k := range m.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		env := make([]map[string]string, 0, len(keys))
		for _, k := range keys {
			env = append(env, map[string]string{"name": k, "value": m.Env[k]})
		}
		args := append([]string{}, m.Args...)
		servers = append(servers, map[string]any{"name": m.Name, "command": m.Command, "args": args, "env": env})
	}
	var opened struct {
		SessionID string `json:"sessionId"`
	}
	if err = s.rpc.call(ctx, "session/new", map[string]any{"cwd": c.Cwd, "mcpServers": servers}, &opened); err != nil {
		return nil, fmt.Errorf("ACP session/new（请先确认本机 Claude Code 已登录）: %w", err)
	}
	if opened.SessionID == "" {
		return nil, errors.New("ACP 未返回会话 ID")
	}
	s.mu.Lock()
	s.id = opened.SessionID
	s.mu.Unlock()
	success = true
	return s, nil
}

func (s *acpSession) Prompt(ctx context.Context, text string, f Sink) error {
	s.serial.Lock()
	defer s.serial.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	s.setSink(f)
	defer s.setSink(nil)
	args := map[string]any{"sessionId": s.id, "prompt": []map[string]string{{"type": "text", "text": text}}}
	c, cleanup, err := s.rpc.request("session/prompt", args)
	if err != nil {
		return err
	}
	defer cleanup()
	var result struct{ StopReason string }
	select {
	case <-s.rpc.done:
		return s.rpc.err
	case msg := <-c:
		if err := decode(msg, &result); err != nil {
			return err
		}
		if result.StopReason == "cancelled" {
			return context.Canceled
		}
		return nil
	case <-ctx.Done():
		stop, cancel := context.WithTimeout(context.Background(), stopTimeout)
		defer cancel()
		if s.rpc.notify("session/cancel", map[string]string{"sessionId": s.id}) != nil {
			s.Close()
			return ctx.Err()
		}
		select {
		case <-c:
		case <-s.rpc.done:
		case <-stop.Done():
			s.Close()
		}
		return ctx.Err()
	}
}

func (s *acpSession) handle(m wire) {
	var p struct {
		SessionID string `json:"sessionId"`
		Update    struct {
			SessionUpdate                   string
			ToolCallID, Title, Kind, Status string
			Content                         struct{ Type, Text string }
		}
		ToolCall struct {
			Title    string
			RawInput json.RawMessage
		}
		Options []struct {
			OptionID   string `json:"optionId"`
			Name, Kind string
		}
	}
	if json.Unmarshal(m.Params, &p) != nil {
		s.rpc.unsupported(m)
		return
	}
	s.mu.Lock()
	id := s.id
	s.mu.Unlock()
	if id == "" || p.SessionID != id {
		s.rpc.unsupported(m)
		return
	}
	switch m.Method {
	case "session/update":
		if p.Update.SessionUpdate == "agent_message_chunk" && p.Update.Content.Type == "text" {
			s.emit(Event{Text: p.Update.Content.Text, Method: m.Method})
		} else if u := p.Update; u.ToolCallID != "" && (u.SessionUpdate == "tool_call" || u.SessionUpdate == "tool_call_update") {
			kind := ""
			switch u.Kind {
			case "execute":
				kind = "command"
			case "read", "edit", "search":
				kind = u.Kind
			case "":
			default:
				kind = "tool"
			}
			s.emit(Event{Activity: &Activity{ID: u.ToolCallID, Kind: kind, Title: u.Title, Status: u.Status}})
		}
	case "session/request_permission":
		if len(m.ID) == 0 {
			return
		}
		options := []Option{}
		mappings := map[string]any{}
		for _, opt := range p.Options {
			if opt.OptionID == "" {
				continue
			}
			switch opt.Kind {
			case "allow_once", "allow_always", "reject_once", "reject_always":
			default:
				continue
			}
			options = append(options, Option{ID: opt.OptionID, Label: opt.Name, Allow: opt.Kind == "allow_once" || opt.Kind == "allow_always"})
			mappings[opt.OptionID] = map[string]any{"outcome": map[string]string{"outcome": "selected", "optionId": opt.OptionID}}
		}
		key := "myade:cancel"
		for mappings[key] != nil {
			key += ":"
		}
		stopped := map[string]any{"outcome": map[string]string{"outcome": "cancelled"}}
		mappings[key] = stopped
		options = append(options, Option{ID: key, Label: "取消审批"})
		if !s.ask(m.ID, p.ToolCall.Title, string(p.ToolCall.RawInput), options, mappings) {
			_ = s.rpc.reply(m.ID, stopped)
		}
	default:
		s.rpc.unsupported(m)
	}
}

func init() {
	register(Provider{ID: Claude, Name: "Claude Code", Protocol: "ACP", Command: "claude-agent-acp", PathEnv: "MYADE_CLAUDE_ACP_PATH", Driver: acpDriver{}, LocalCLI: claudeCLI, DocsURL: "https://code.claude.com/docs/en/setup", BridgeURL: "https://github.com/agentclientprotocol/claude-agent-acp"})
}

// The external ACP bridge must target the user's Claude CLI, not the SDK's
// bundled default. On Windows, the official npm shim points to this native exe.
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
		return "", errors.New("Claude ACP 需要原生 claude.exe，不能将 .cmd 或 .ps1 传给 SDK")
	}
	return checkExecutable(path)
}
