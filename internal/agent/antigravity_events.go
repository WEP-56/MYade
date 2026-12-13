package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

type agyTool struct {
	ToolCallID, Title, Name, Kind, Status string
	RawInput                              json.RawMessage
	Locations                             []struct{ Path string }
	Content                               json.RawMessage
}
type agyUpdate struct {
	agyTool
	SessionUpdate, CurrentModeID, MessageID string
	ConfigOptions                           []agyOption
	Used, Size                              int64
	Entries                                 []struct{ Content, Status string }
	AvailableCommands                       []struct {
		Name, Description string
		Input             struct{ Hint string }
	}
}

// session/new may be followed immediately by notifications, before the
// goroutine awaiting its result has installed the session ID.
func (s *agySession) metadata(id string, u agyUpdate) {
	s.mu.Lock()
	if id == "" || (s.id != "" && id != s.id) {
		s.mu.Unlock()
		return
	}
	if s.id == "" {
		if s.early == nil {
			s.early = make(map[string][]agyUpdate)
		}
		s.early[id] = append(s.early[id], u)
		s.mu.Unlock()
		return
	}
	s.applyMetadata(u)
	active, usage := s.active, s.usage
	s.mu.Unlock()
	if active {
		if u.SessionUpdate == "usage_update" {
			s.emit(Event{Usage: &usage})
		} else {
			s.emit(Event{Catalog: s.current()})
		}
	}
}

// Caller holds mu. Replay early updates in wire order after session/new.
func (s *agySession) applyMetadata(u agyUpdate) {
	switch u.SessionUpdate {
	case "usage_update":
		s.usage.ContextUsed, s.usage.ContextWindow = u.Used, u.Size
	case "config_option_update":
		if u.ConfigOptions != nil {
			s.applyConfig(u.ConfigOptions)
		}
	case "current_mode_update":
		if u.CurrentModeID != "" {
			for i, o := range s.config {
				if o.Category == "mode" {
					s.config[i].CurrentValue = u.CurrentModeID
				}
			}
			s.applyConfig(s.config)
		}
	case "available_commands_update":
		var rows []Command
		for _, item := range u.AvailableCommands {
			rows = append(rows, Command{Name: item.Name, Description: item.Description, Hint: item.Input.Hint})
		}
		s.catalog.Commands = commands(rows)
		if s.commandsReady != nil {
			close(s.commandsReady)
			s.commandsReady = nil
		}
	}
}

func (s *agySession) handle(m wire) {
	var p struct {
		SessionID string
		Update    agyUpdate
		ToolCall  agyTool
		Options   []struct{ OptionID, Name, Kind string }
		agyForm
	}
	if json.Unmarshal(m.Params, &p) != nil {
		s.rpc.unsupported(m)
		return
	}
	if m.Method == "session/update" {
		switch p.Update.SessionUpdate {
		case "available_commands_update", "usage_update", "config_option_update", "current_mode_update":
			s.metadata(p.SessionID, p.Update)
			return
		}
	}
	s.mu.Lock()
	matches := s.id != "" && p.SessionID == s.id
	active, outputs := s.active, s.outputs
	if s.stopping {
		outputs = nil
	}
	s.mu.Unlock()
	if !matches {
		s.rpc.unsupported(m)
		return
	}
	switch m.Method {
	case "session/update":
		if active {
			s.update(p.Update, outputs)
		}
	case "session/request_permission":
		if len(m.ID) == 0 {
			return
		}
		var choices []Option
		results := map[string]any{}
		for _, o := range p.Options {
			if o.OptionID == "" {
				continue
			}
			var choice Option
			switch o.Kind {
			case "allow_once":
				choice = Option{ID: "allow", Label: "允许一次", Allow: true}
			case "reject_once":
				choice = Option{ID: "decline", Label: "拒绝"}
			case "allow_always":
				choice = Option{ID: "always", Label: "始终允许 · " + o.Name, Allow: true}
			case "reject_always":
				choice = Option{ID: "never", Label: "始终拒绝 · " + o.Name}
			default:
				continue
			}
			if results[choice.ID] != nil {
				choice.ID = fmt.Sprintf("%s-%d", choice.ID, len(choices))
				if o.Kind == "allow_once" || o.Kind == "reject_once" {
					choice.Label += " · " + o.Name
				}
			}
			choice.Label = diagnostic(choice.Label)
			choices = append(choices, choice)
			results[choice.ID] = map[string]any{"outcome": map[string]string{"outcome": "selected", "optionId": o.OptionID}}
		}
		tool := p.ToolCall
		a := &Approval{Title: diagnostic(tool.Title), Detail: tool.detail(), Options: choices}
		if a.Title == "" {
			a.Title = "Antigravity 请求执行工具 · " + diagnostic(tool.Name)
		}
		if !active || len(choices) == 0 || !s.present(pendingApproval{id: m.ID, tool: tool.ToolCallID, options: results}, a) {
			_ = s.rpc.reply(m.ID, agyCancelled())
		}
	case "elicitation/create":
		if len(m.ID) == 0 {
			return
		}
		if !active || !s.askAgyForm(m.ID, p.agyForm) {
			if active {
				s.emit(Event{Notice: "无法展示该 Antigravity 提问，已取消"})
			}
			_ = s.rpc.reply(m.ID, map[string]string{"action": "cancel"})
		}
	default:
		s.rpc.unsupported(m)
	}
}
func agyCancelled() any { return map[string]any{"outcome": map[string]string{"outcome": "cancelled"}} }

// Put the exact command and its working directory before secondary arguments.
// Never rely on the model's tool summary as the description of what will run.
func (t agyTool) detail() string {
	var args map[string]json.RawMessage
	if len(t.RawInput) != 0 && json.Unmarshal(t.RawInput, &args) != nil {
		return diagnostic(string(t.RawInput))
	}
	var lines []string
	add := func(key, label string) {
		v, ok := args[key]
		if !ok {
			return
		}
		delete(args, key)
		var value string
		if credential.MatchString(key + "=value") {
			value = "[已隐藏]"
		} else if json.Unmarshal(v, &value) != nil {
			value = string(v)
		}
		if value != "" {
			lines = append(lines, label+" · "+value)
		}
	}
	add("CommandLine", "命令")
	add("Cwd", "工作目录")
	add("TargetFile", "目标文件")
	add("Path", "路径")
	add("Content", "内容")
	add("ServerName", "MCP 服务")
	add("ToolName", "工具")
	add("Arguments", "参数")
	add("WaitMsBeforeAsync", "转入后台前等待（毫秒）")
	add("toolSummary", "说明")
	for _, key := range slices.Sorted(maps.Keys(args)) {
		add(key, key)
	}
	if len(lines) == 0 {
		for _, l := range t.Locations {
			lines = append(lines, l.Path)
		}
	}
	return diagnostic(strings.Join(lines, "\n"))
}

func (s *agySession) stopRequests() {
	s.mu.Lock()
	s.active = false
	s.outputs = nil
	s.stopping = true
	s.mu.Unlock()
	s.cancelRequests("")
}

// A terminal tool update invalidates any remaining card for that tool.
// On session/cancel ACP also expects replies to all outstanding requests.
func (s *agySession) cancelRequests(tool string) {
	s.mu.Lock()
	pending := map[string]pendingApproval{}
	for key, p := range s.approvals {
		if tool == "" || p.tool == tool {
			pending[key] = p
			delete(s.approvals, key)
		}
	}
	s.mu.Unlock()
	for key, p := range pending {
		s.emit(Event{WithdrawnApproval: key})
		result := agyCancelled()
		if p.questions != nil {
			result = map[string]string{"action": "cancel"}
		}
		_ = s.rpc.reply(p.id, result)
	}
}

func (s *agySession) update(u agyUpdate, outputs *agyOutputs) {
	switch u.SessionUpdate {
	case "agent_message_chunk":
		var c agyContent
		if json.Unmarshal(u.Content, &c) != nil {
			return
		}
		if c.Type == "text" && c.Text != "" {
			s.message(c.Text, false)
		} else {
			outputs.media(c, "", u.MessageID, 0)
		}
	case "agent_thought_chunk":
		s.emit(Event{Status: "思考中…"})
	case "plan":
		var lines []string
		done := 0
		for _, e := range u.Entries {
			marker := "○ "
			switch e.Status {
			case "completed":
				marker = "✓ "
				done++
			case "in_progress":
				marker = "→ "
			}
			lines = append(lines, marker+e.Content)
		}
		status := "running"
		if done == len(lines) {
			status = "completed"
		}
		s.emit(Event{Activity: &Activity{ID: "plan", Kind: "plan", Status: status, Title: fmt.Sprintf("执行计划 %d/%d", done, len(lines)), Detail: diagnostic(strings.Join(lines, "\n"))}})
	case "tool_call", "tool_call_update":
		if u.ToolCallID == "" {
			return
		}
		if u.Status == "completed" || u.Status == "failed" || u.Status == "cancelled" {
			s.cancelRequests(u.ToolCallID)
		}
		a := &Activity{ID: "tool:" + u.ToolCallID, Title: diagnostic(u.Title), Status: u.Status}
		if a.Title == "" {
			a.Title = diagnostic(u.Name)
		}
		switch u.Kind {
		case "execute":
			a.Kind = "command"
		case "edit", "delete", "move":
			a.Kind = "edit"
			for _, loc := range u.Locations {
				a.EditPaths = append(a.EditPaths, loc.Path)
			}
		case "read":
			a.Kind = "read"
		case "search", "fetch":
			a.Kind = "search"
		case "think":
			a.Kind = "thought"
		case "":
		default:
			a.Kind = "tool"
		}
		var blocks []struct {
			Type, Path, OldText, NewText string
			Content                      agyContent
		}
		var lines []string
		valid := json.Unmarshal(u.Content, &blocks) == nil
		if valid {
			for _, b := range blocks {
				switch b.Type {
				case "content":
					if b.Content.Type == "text" {
						lines = append(lines, b.Content.Text)
					}
				case "diff":
					a.EditPaths = append(a.EditPaths, b.Path)
					lines = append(lines, fmt.Sprintf("%s · %d → %d 行", b.Path, agyLines(b.OldText), agyLines(b.NewText)))
				}
			}
		}
		a.Detail = diagnostic(strings.Join(lines, "\n"))
		if a.Detail == "" && (a.Kind == "command" || len(u.Locations) > 0) {
			a.Detail = u.agyTool.detail()
		}
		s.emit(Event{Activity: a})
		if valid && u.Status == "completed" && u.Kind != "think" {
			for i, b := range blocks {
				if b.Type == "content" {
					outputs.media(b.Content, u.ToolCallID, "", i)
				}
			}
		}
	}
}

// agy 1.5.x can send an executor failure as a warning followed by end_turn.
// Hold only potential error frames, including split prefixes and credentials.
func (s *agySession) message(chunk string, final bool) {
	s.mu.Lock()
	text := s.warning + chunk
	s.warning = ""
	if strings.HasPrefix(strings.TrimSpace(text), "⚠") {
		reason := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(text), "⚠️"))
		for _, prefix := range []string{"agent executor error:", "failed to construct executor:", "API key group platform", "request failed (code ", "Error 429,", "Error 503,", "Model unavailable"} {
			if strings.HasPrefix(reason, prefix) {
				if final {
					s.failure = errors.New(diagnostic(reason))
				} else {
					s.warning = text
				}
				s.mu.Unlock()
				return
			}
			if !final && strings.HasPrefix(prefix, reason) {
				s.warning = text
				s.mu.Unlock()
				return
			}
		}
	}
	s.mu.Unlock()
	if text != "" {
		s.emit(Event{Text: text})
	}
}
func agyLines(text string) int {
	if text == "" {
		return 0
	}
	return 1 + strings.Count(strings.TrimSuffix(text, "\n"), "\n")
}
