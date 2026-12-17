package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"
)

// Only decode the public failure fields. A response body or headers can
// contain the request itself and must not enter a status or saved transcript.
type ocError struct {
	Type, Message string
	Status        int
}

func (e ocError) detail() string {
	// Paseo #13228: prefer a real HTTP error, otherwise retain the provider
	// discriminator even when there is also a human-readable message.
	code, message := strings.TrimSpace(e.Type), strings.TrimSpace(e.Message)
	if e.Status >= 400 && e.Status <= 599 {
		if message == "" {
			message = code
		}
		code = fmt.Sprintf("HTTP %d", e.Status)
	}
	if code == "" || code == message {
		return diagnostic(message)
	}
	if message == "" {
		return diagnostic(code)
	}
	return diagnostic(code + " · " + message)
}

type ocTokens struct {
	Input, Output, Reasoning int64
	Cache                    struct{ Read, Write int64 }
}

func (t ocTokens) total() int64 {
	return t.Input + t.Output + t.Cache.Read + t.Cache.Write + t.Reasoning
}

type ocEvent struct {
	ID   string
	Type string
	Data struct {
		SessionID, ID, RequestID, AssistantMessageID, Name string
		InboxID                                            string
		Item                                               struct{ Type string }
		Action, Message, Text, Reason, Finish              string
		Delta                                              json.RawMessage
		Resources                                          []string
		Error                                              ocError
		Attempt, Ordinal                                   int
		At                                                 int64
		Input, Metadata, Model                             json.RawMessage
		Content                                            []struct{ Type, Text, URI, MIME string }
		Tokens                                             *ocTokens
		Form                                               ocForm
	}
}

type ocFrame struct {
	event ocEvent
	err   error
}

func readOCStream(ctx context.Context, sessionID string, body io.ReadCloser, frames chan<- ocFrame) {
	defer body.Close()
	defer close(frames)
	scan := bufio.NewScanner(body)
	// A 32 MiB inline file is ~43 MiB on the wire. Limit both a single
	// line and an entire multiline SSE event, not just each data: row.
	const maxFrame = 48 << 20
	scan.Buffer(make([]byte, 64<<10), maxFrame)
	var data []byte
	send := func(f ocFrame) bool {
		select {
		case frames <- f:
			return true
		case <-ctx.Done():
			return false
		}
	}
	for scan.Scan() {
		line := scan.Bytes()
		if v, ok := bytes.CutPrefix(line, []byte("data:")); ok {
			if len(data)+len(v)+1 > maxFrame {
				send(ocFrame{err: errors.New("OpenCode 事件超过大小上限")})
				return
			}
			data = append(data, v...)
			data = append(data, '\n')
		}
		if len(line) != 0 || len(data) == 0 {
			continue
		}
		payload := data
		data = nil
		var header struct {
			Type string
			Data struct {
				SessionID string
				Form      struct{ SessionID string }
			}
		}
		if err := json.Unmarshal(payload, &header); err != nil {
			send(ocFrame{err: fmt.Errorf("OpenCode 事件无效：%w", err)})
			return
		}
		if header.Type == "form.created" {
			header.Data.SessionID = header.Data.Form.SessionID
		}
		if header.Data.SessionID != sessionID || header.Type == "session.step.streamed" {
			continue
		}
		var event ocEvent
		if err := json.Unmarshal(payload, &event); err != nil {
			send(ocFrame{err: fmt.Errorf("OpenCode 事件解析失败：%w", err)})
			return
		}
		if !send(ocFrame{event: event}) {
			return
		}
	}
	if err := scan.Err(); err != nil {
		send(ocFrame{err: err})
	}
}

func (s *ocSession) Prompt(ctx context.Context, text string, sink Sink) error {
	return s.PromptWithSettings(ctx, text, Settings{}, sink)
}

func (s *ocSession) PromptWithSettings(ctx context.Context, text string, cfg Settings, sink Sink) error {
	return s.PromptWithImages(ctx, text, cfg, nil, sink)
}

func (*ocSession) SupportsImages() bool { return true }

func addOCImages(body map[string]any, images []PromptImage) {
	if len(images) > 0 {
		// OpenCode 2.5 PromptInput.FileAttachment accepts inline data: URIs.
		files := make([]map[string]string, 0, len(images))
		for _, img := range images {
			files = append(files, map[string]string{"uri": img.dataURI()})
		}
		body["files"] = files
	}
}

func (s *ocSession) PromptWithImages(ctx context.Context, text string, cfg Settings, images []PromptImage, sink Sink) error {
	s.serial.Lock()
	defer s.serial.Unlock()
	if err := s.configure(ctx, cfg); err != nil {
		return err
	}
	sink(Event{Catalog: s.catalog.snapshot(), NativeID: s.id})
	cmd, err := s.catalog.command(text)
	if err != nil {
		return err
	}
	// Keep reading after caller cancellation until the server confirms termination.
	stream, closeStream := context.WithCancel(context.Background())
	defer closeStream()
	r, err := s.request(stream, "GET", "/event", nil)
	if err != nil {
		return err
	}
	frames := make(chan ocFrame, 64)
	go readOCStream(stream, s.id, r.Body, frames)
	defer func() { s.mu.Lock(); clear(s.pending); s.mu.Unlock() }()
	if err := ctx.Err(); err != nil {
		return err
	}
	path := s.path + "/prompt"
	body := map[string]any{"text": text}
	if cmd.Name != "" {
		// OpenCode 2.5.1 has a separate command endpoint. Do not retry
		// as /prompt on unsupported versions or server errors.
		_, args, _ := ParseCommand(text)
		path = s.path + "/command"
		body["name"], body["text"] = cmd.Name, args
	}
	addOCImages(body, images)
	anchor, err := s.submitOpenCode(ctx, path, body)
	if err != nil {
		if ctx.Err() != nil {
			s.Close()
			return ctx.Err()
		}
		var transport *url.Error
		if errors.As(err, &transport) {
			s.Close()
		}
		return err
	}
	turn := ocTurn{s: s, sink: sink, tools: map[string]string{}, blocks: map[ocBlock]*strings.Builder{}}
	inbox := s.begin()
	defer s.end()
	sink(Event{SteerReady: true, NativeTurnID: anchor})
	cancel := ctx.Done()
	var deadline <-chan struct{}
	for {
		select {
		case req := <-inbox.requests:
			if ctx.Err() != nil {
				req.result <- steerUnavailable()
				continue
			}
			body := map[string]any{"text": req.text, "delivery": "steer"}
			addOCImages(body, req.images)
			_, err := s.submitOpenCode(ctx, s.path+"/prompt", body)
			req.result <- err
		case <-cancel:
			cancel = nil
			stopCtx, done := context.WithTimeout(context.Background(), stopTimeout)
			defer done()
			deadline = stopCtx.Done()
			if err := s.call(stopCtx, "POST", s.path+"/interrupt", nil, nil); err != nil {
				s.Close()
				return ctx.Err()
			}
		case <-deadline:
			s.Close()
			return ctx.Err()
		case frame, ok := <-frames:
			if !ok || frame.err != nil {
				s.Close()
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if frame.err != nil {
					return frame.err
				}
				return errors.New("OpenCode 事件流已断开，回合状态未知")
			}
			// /command is 204. Bind only a typed user inbox record of this
			// session, never an assistant, stream event ID or a later steer.
			if cmd.Name != "" && anchor == "" && frame.event.Type == "session.inbox.enqueued" {
				d := frame.event.Data
				if d.Item.Type == "user" && ocID.MatchString(d.InboxID) {
					anchor = d.InboxID
					sink(Event{NativeTurnID: anchor})
				}
			}
			if finished, err := turn.handle(frame.event); finished {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return err
			}
		}
	}
}

// A successful /prompt returns the durable inbox ID, which is also
// the eventual user message ID. Never resend an already accepted prompt
// if an older provider omitted that receipt.
func (s *ocSession) submitOpenCode(ctx context.Context, path string, body any) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	r, err := s.request(ctx, "POST", path, body)
	if err != nil {
		return "", err
	}
	defer r.Body.Close()
	var ack struct {
		Data struct{ ID, SessionID, Type string }
	}
	if json.NewDecoder(io.LimitReader(r.Body, 48<<20)).Decode(&ack) == nil && ack.Data.SessionID == s.id && ack.Data.Type == "user" && ocID.MatchString(ack.Data.ID) {
		return ack.Data.ID, nil
	}
	return "", nil
}

type ocBlock struct {
	message string
	ordinal int
}
type ocTurn struct {
	media      mediaBatch
	s          *ocSession
	sink       Sink
	tools      map[string]string
	blocks     map[ocBlock]*strings.Builder
	lastError  string
	usage      Usage
	models     ModelTokens
	stepModels map[string]string
	steps      map[string]bool
}

func (t *ocTurn) handle(e ocEvent) (bool, error) {
	d := e.Data
	s, emit := t.s, t.sink
	switch e.Type {
	case "session.step.started":
		var ref ocModel
		if json.Unmarshal(d.Model, &ref) == nil && modelName(ref.ID) != "" {
			if t.stepModels == nil {
				t.stepModels = make(map[string]string)
			}
			if ref.ProviderID != "" {
				ref.ID = ref.key()
			}
			t.stepModels[d.AssistantMessageID] = ref.ID
		}
		fallthrough
	case "session.execution.started":
		emit(Event{Status: "等待模型响应…"})
	case "session.reasoning.started":
		emit(Event{Status: "思考中…"})
	case "session.text.delta", "session.text.ended":
		key := ocBlock{d.AssistantMessageID, d.Ordinal}
		b := t.blocks[key]
		if b == nil {
			b = &strings.Builder{}
			t.blocks[key] = b
		}
		var delta string
		if e.Type == "session.text.ended" {
			delete(t.blocks, key)
			if rest, ok := strings.CutPrefix(d.Text, b.String()); ok {
				delta = rest
			}
		} else {
			if err := json.Unmarshal(d.Delta, &delta); err != nil {
				return true, fmt.Errorf("OpenCode 文本增量无效：%w", err)
			}
			b.WriteString(delta)
		}
		if delta != "" {
			emit(Event{Text: delta})
		}
	case "session.retry.scheduled":
		t.lastError = d.Error.detail()
		wait := time.Until(time.UnixMilli(d.At)).Seconds()
		emit(Event{Status: fmt.Sprintf("第 %d 次重试 · %.1f 秒后 · %s", d.Attempt, max(0, wait), t.lastError)})
	case "session.step.ended", "session.step.failed":
		// Only the envelope ID identifies a distinct event. Several valid
		// steps can belong to one assistant message.
		if e.ID != "" {
			if t.steps[e.ID] {
				return false, nil
			}
			if t.steps == nil {
				t.steps = make(map[string]bool)
			}
			t.steps[e.ID] = true
		}
		if e.Type == "session.step.failed" {
			// Paseo #13230: filtered/failed steps may still report a fresh
			// snapshot. Do not estimate missing counts or add to the ledger.
			if d.Tokens != nil {
				t.reportContext(*d.Tokens, Event{})
			}
			if msg := d.Error.detail(); msg != "" {
				t.lastError = msg
				emit(Event{Status: msg})
			}
			return false, nil
		}
		if d.Finish == "length" {
			emit(Event{Notice: "已达到模型输出长度上限"})
		}
		if d.Finish == "content-filter" {
			emit(Event{Notice: "模型服务限制了本次输出"})
		}
		// Each step reports one model call. session.usage.updated below is a
		// session snapshot, not another call.
		model := t.stepModels[d.AssistantMessageID]
		delete(t.stepModels, d.AssistantMessageID)
		if v := d.Tokens; v != nil && v.total() > 0 {
			t.models = t.models.appendCall(model, TurnTokens{Input: v.Input + v.Cache.Read + v.Cache.Write, Output: v.Output + v.Reasoning, Total: v.total(), Split: true})
		}
		if d.Tokens != nil {
			t.reportContext(*d.Tokens, Event{Recorded: t.models.sum(), ByModel: t.models})
		}
	case "session.usage.updated":
		if d.Tokens == nil {
			return false, nil
		}
		t.usage.Total = d.Tokens.total()
		snapshot := t.usage
		emit(Event{Usage: &snapshot})
	case "session.compaction.started":
		emit(Event{Status: "正在压缩上下文…"})
	case "session.compaction.ended":
		emit(Event{Notice: "上下文已压缩"})
	case "session.compaction.failed":
		emit(Event{Notice: "上下文压缩失败 · " + d.Error.detail()})
	case "session.tool.input.started", "session.tool.called", "session.tool.progress", "session.tool.success", "session.tool.failed":
		if d.Name != "" {
			t.tools[d.ID] = d.Name
		}
		name := t.tools[d.ID]
		a := &Activity{ID: d.ID, Kind: "tool", Status: "running"}
		switch name {
		case "bash", "shell":
			a.Kind = "command"
		case "read", "list":
			a.Kind = "read"
		case "glob", "grep", "websearch", "webfetch":
			a.Kind = "search"
		case "edit", "write", "apply_patch":
			a.Kind = "edit"
		}
		switch e.Type {
		case "session.tool.input.started":
			a.Title = name
		case "session.tool.called":
			var in struct{ Command, FilePath, Pattern, Description string }
			_ = json.Unmarshal(d.Input, &in)
			if a.Kind == "edit" && in.FilePath != "" {
				a.EditPaths = []string{in.FilePath}
			}
			a.Title = name
			a.Input = toolArgumentPreview(d.Input)
			for _, v := range []string{in.Command, in.FilePath, in.Pattern, in.Description} {
				if v != "" {
					a.Title += " · " + diagnostic(v)
					break
				}
			}
		case "session.tool.progress":
			var progress struct{ Title, Output, Message string }
			_ = json.Unmarshal(d.Metadata, &progress)
			a.Title = diagnostic(progress.Title)
			a.Detail = diagnostic(progress.Message)
			a.Output = progress.Output
		case "session.tool.success", "session.tool.failed":
			a.Status = "completed"
			var content []string
			for _, v := range d.Content {
				if v.Type == "text" {
					content = append(content, v.Text)
				}
			}
			if e.Type == "session.tool.failed" {
				a.Status = "failed"
				content = append(content, d.Error.detail())
			}
			a.Output = strings.Join(content, "\n")
		}
		emit(Event{Activity: a})
		// @opencode/client 2.5.1 SessionToolSuccess.content is text | file.
		// Never fetch external URLs or resolve file:// paths from the server.
		if e.Type == "session.tool.success" && d.ID != "" && d.AssistantMessageID != "" && len(d.ID)+len(d.AssistantMessageID) < 4096 {
			call := d.AssistantMessageID + "\x00" + d.ID
			for i, part := range d.Content {
				if t.media.full {
					break
				}
				if part.Type == "file" && strings.HasPrefix(part.URI, "data:") {
					t.media.emitToolMedia(emit, OpenCode, call, i, mediaKind(part.MIME), part.MIME, part.URI)
				}
			}
		}
	case "permission.asked":
		s.permission(e, emit)
	case "permission.replied":
		s.withdraw("permission", d.RequestID, emit)
	case "form.created":
		s.form(d.Form, emit)
	case "form.cancelled", "form.replied":
		s.withdraw("form", d.ID, emit)
	case "session.execution.succeeded":
		return true, nil
	case "session.execution.interrupted":
		if d.Reason == "user" || d.Reason == "" {
			return true, context.Canceled
		}
		return true, fmt.Errorf("OpenCode 回合中断 · %s", diagnostic(d.Reason))
	case "session.execution.failed":
		msg := d.Error.detail()
		if msg == "" {
			msg = t.lastError
		}
		if msg == "" {
			msg = "OpenCode 执行失败"
		}
		return true, errors.New(msg)
	}
	return false, nil
}

// No additional catalog request: the UI can show observed counts even when
// the model's window limit is unknown. Never mutate an earlier snapshot.
func (t *ocTurn) reportContext(tokens ocTokens, e Event) {
	t.usage.ContextUsed = tokens.total()
	t.usage.ContextWindow = t.s.windows[t.s.catalog.Current.Model]
	snapshot := t.usage
	e.Usage = &snapshot
	t.sink(e)
}
