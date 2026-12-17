package agent

import (
	"encoding/json"
	"fmt"
	"strings"
)

type piEvent struct {
	Type, ID, Command, Error             string
	Success, Aborted, WillRetry, IsError bool
	Data, Message                        json.RawMessage
	Messages                             []piMessage
	AssistantMessageEvent                struct {
		Type, Delta, Content, ToolName string
		ContentIndex                   int
		Error                          piMessage
	}
	ToolCallID, ToolName  string
	Args                  json.RawMessage
	PartialResult, Result struct {
		Content                            []piBlock
		TokensBefore, EstimatedTokensAfter int64
	}
	Level, ErrorMessage, FinalError, Reason, Name         string
	Attempt, MaxAttempts, DelayMs                         int
	Steering, FollowUp                                    []json.RawMessage
	Method, Title, Placeholder, Prefill, Text, NotifyType string
	StatusKey, StatusText, WidgetKey                      string
	WidgetLines, Options                                  []string
	Timeout                                               int64
}

type piBlock struct {
	Type, Text, MIMEType string
	Data                 json.RawMessage // extension-defined non-image blocks can hold arbitrary JSON
}
type piMessage struct {
	Model, Provider string
	Usage           struct {
		Input, Output                      *int64
		CacheRead, CacheWrite, TotalTokens int64
	}
	Role, StopReason, ErrorMessage string
	Display                        bool
	Content                        json.RawMessage
}
type piTurn struct {
	media                      mediaBatch
	models                     ModelTokens
	s                          *piSession
	settled, aborted, stopping bool
	promptID                   string
	failure                    string
	streamed                   map[int]*strings.Builder
}

func (t *piTurn) handle(e piEvent) {
	emit := t.s.emit
	switch e.Type {
	case "response":
		if e.Command == "prompt" && e.ID == t.promptID {
			var ack struct{ Disposition string }
			if !e.Success || json.Unmarshal(e.Data, &ack) == nil && ack.Disposition == "handled" {
				t.settled = true
			}
		}
	case "agent_start", "turn_start":
		emit(Event{Status: "等待模型响应…"})
	case "message_start":
		t.streamed = nil
	case "message_update":
		d := e.AssistantMessageEvent
		switch d.Type {
		case "text_delta", "text_end":
			if t.streamed == nil {
				t.streamed = map[int]*strings.Builder{}
			}
			b := t.streamed[d.ContentIndex]
			if b == nil {
				b = &strings.Builder{}
				t.streamed[d.ContentIndex] = b
			}
			delta := d.Delta
			if d.Type == "text_end" {
				delta = piSuffix(b.String(), d.Content)
			}
			if delta != "" {
				b.WriteString(delta)
				emit(Event{Text: delta})
			}
		case "thinking_start":
			emit(Event{Status: "思考中…"})
		case "toolcall_start":
			emit(Event{Status: "准备调用 " + d.ToolName})
		case "error":
			t.outcome(d.Error)
		}
	case "message_end", "turn_end":
		var m piMessage
		if json.Unmarshal(e.Message, &m) != nil {
			return
		}
		if m.Role == "assistant" {
			t.outcome(m)
			if e.Type == "message_end" {
				// turn_end repeats the same assistant message. Record here so
				// a later abort or failed get_session_stats cannot lose a call.
				u := m.Usage
				count := tokenReading(u.TotalTokens, u.Input, u.Output)
				if count.Split {
					count.Input += u.CacheRead + u.CacheWrite
					if count.Total == 0 {
						count.Total = count.Input + count.Output
					}
				}
				if count.Total > 0 {
					model := modelName(m.Model)
					if model != "" && m.Provider != "" {
						model = m.Provider + "/" + model
					}
					t.models = t.models.appendCall(model, count)
					emit(Event{Recorded: t.models.sum(), ByModel: t.models})
				}
				var blocks []piBlock
				_ = json.Unmarshal(m.Content, &blocks)
				for i, b := range blocks {
					if b.Type != "text" {
						continue
					}
					text := b.Text
					if sent := t.streamed[i]; sent != nil {
						text = piSuffix(sent.String(), text)
					}
					if text != "" {
						emit(Event{Text: text})
					}
				}
			}
		} else if m.Role == "custom" && m.Display && e.Type == "message_end" {
			var text string
			if json.Unmarshal(m.Content, &text) != nil {
				var blocks []piBlock
				_ = json.Unmarshal(m.Content, &blocks)
				text = piText(blocks)
			}
			if text != "" {
				emit(Event{Notice: diagnostic(text)})
			}
		}
	case "agent_end":
		for i := len(e.Messages) - 1; i >= 0; i-- {
			if m := e.Messages[i]; m.Role == "assistant" {
				t.outcome(m)
				break
			}
		}
	case "agent_settled":
		t.settled = true
		t.aborted = e.Aborted || t.aborted
	case "tool_execution_start", "tool_execution_update", "tool_execution_end":
		emit(Event{Activity: e.activity()})
		// Pi 1.9.1 repeats the tool result in message_end and agent_end.
		// Only the completed execution is authoritative, never partials or
		// details/structuredContent (which can mirror the image).
		if e.Type == "tool_execution_end" && !e.IsError && !t.stopping && !t.settled && t.promptID != "" {
			for i, block := range e.Result.Content {
				if t.media.full {
					break
				}
				if block.Type == "image" && mediaKind(block.MIMEType) == "image" {
					var data string
					_ = json.Unmarshal(block.Data, &data)
					t.media.emitToolMedia(emit, Pi, e.ToolCallID, i, "image", block.MIMEType, data)
				}
			}
		}
	case "auto_retry_start", "summarization_retry_scheduled":
		label := "模型请求"
		if e.Type == "summarization_retry_scheduled" {
			label = "摘要生成"
		}
		emit(Event{Status: fmt.Sprintf("%s将在 %.1f 秒后重试（%d/%d） · %s", label, float64(e.DelayMs)/1000, e.Attempt, e.MaxAttempts, diagnostic(e.ErrorMessage))})
	case "auto_retry_end":
		if e.Success {
			t.failure = ""
		} else if e.FinalError != "" {
			t.failure = diagnostic(e.FinalError)
		}
	case "summarization_retry_attempt_start":
		emit(Event{Status: "正在重试生成摘要…"})
	case "summarization_retry_finished":
		emit(Event{Status: "正在整理上下文…"})
	case "compaction_start", "auto_compaction_start":
		emit(Event{Status: "正在压缩上下文…"})
	case "compaction_end", "auto_compaction_end":
		switch {
		case e.Aborted:
			emit(Event{Notice: "上下文压缩已取消"})
		case e.ErrorMessage != "":
			msg := "上下文压缩失败 · " + diagnostic(e.ErrorMessage)
			if e.Reason == "overflow" {
				t.failure = msg
			}
			emit(Event{Notice: msg})
		default:
			msg := "上下文已压缩"
			if e.Result.EstimatedTokensAfter > 0 {
				msg += fmt.Sprintf(" · %d → %d tokens", e.Result.TokensBefore, e.Result.EstimatedTokensAfter)
			}
			emit(Event{Notice: msg})
			if e.WillRetry {
				emit(Event{Status: "压缩完成，正在重试…"})
			}
		}
	case "queue_update":
		if n := len(e.Steering) + len(e.FollowUp); n > 0 {
			emit(Event{Status: fmt.Sprintf("还有 %d 条消息排队中", n)})
		}
	case "thinking_level_changed":
		t.s.catalog.Current.Effort = e.Level
		emit(Event{Catalog: t.s.catalog.snapshot()})
	case "extension_ui_request":
		t.extension(e)
	case "extension_error":
		emit(Event{Notice: "Pi 扩展错误 · " + diagnostic(e.Error)})
	case "session_info_changed":
		if e.Name != "" {
			emit(Event{Notice: "Pi 会话 · " + diagnostic(e.Name)})
		}
	}
}

func piSuffix(sent, final string) string {
	if rest, ok := strings.CutPrefix(final, sent); ok {
		return rest
	}
	return ""
}

func (t *piTurn) outcome(m piMessage) {
	switch m.StopReason {
	case "error":
		t.failure = diagnostic(m.ErrorMessage)
		if t.failure == "" {
			t.failure = "Pi 模型请求失败"
		}
	case "aborted":
		t.aborted = true
	case "length":
		t.failure = "Pi 已达到输出长度上限"
	case "stop", "toolUse":
		t.failure = ""
		t.aborted = false
	}
}

func piText(blocks []piBlock) string {
	var lines []string
	for _, b := range blocks {
		if b.Type == "text" {
			lines = append(lines, b.Text)
		}
	}
	return strings.Join(lines, "\n")
}

func (e piEvent) activity() *Activity {
	a := &Activity{ID: e.ToolCallID, Kind: "tool", Status: "running", Title: e.ToolName}
	// Extension tools may use structured fields with the same names.
	var args struct{ Path, Command, Pattern, Query string }
	_ = json.Unmarshal(e.Args, &args)
	arg := args.Path
	switch e.ToolName {
	case "read", "ls":
		a.Kind = "read"
	case "find", "grep", "search":
		a.Kind = "search"
		arg = strings.TrimSpace(args.Pattern + " " + args.Query + " " + arg)
	case "write", "edit":
		a.Kind = "edit"
		if args.Path != "" {
			a.EditPaths = []string{args.Path}
		}
	case "bash":
		a.Kind = "command"
		arg = args.Command
	}
	if arg != "" {
		a.Input = arg
		a.Title += " · " + diagnostic(arg)
	}
	if e.Type == "tool_execution_update" {
		a.Output = piText(e.PartialResult.Content)
	}
	if e.Type == "tool_execution_end" {
		a.Status = "completed"
		if e.IsError {
			a.Status = "failed"
		}
		a.Output = piText(e.Result.Content)
	}
	return a
}
