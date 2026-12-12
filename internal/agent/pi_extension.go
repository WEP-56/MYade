package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type piDialog struct {
	id      string
	input   bool
	answers map[string]map[string]any
	timer   *time.Timer
}

func (t *piTurn) extension(e piEvent) {
	s := t.s
	var msg string
	_ = json.Unmarshal(e.Message, &msg)
	req := &Approval{Title: diagnostic(e.Title), Detail: diagnostic(msg), Question: true}
	d := &piDialog{id: e.ID, answers: map[string]map[string]any{}}
	add := func(id, label string, value map[string]any) {
		req.Options = append(req.Options, Option{ID: id, Label: label})
		d.answers[id] = value
	}
	switch e.Method {
	case "notify":
		s.emit(Event{Notice: diagnostic(msg)})
		return
	case "setStatus", "setWidget":
		key, detail := e.StatusKey, e.StatusText
		if e.Method == "setWidget" {
			key, detail = e.WidgetKey, strings.Join(e.WidgetLines, "\n")
		}
		s.emit(Event{Activity: &Activity{ID: "extension:" + e.Method + ":" + key, Title: diagnostic(key), Kind: "thought", Status: "completed", Detail: diagnostic(detail)}})
		return
	case "setTitle":
		if e.Title != "" {
			s.emit(Event{Status: diagnostic(e.Title)})
		}
		return
	case "set_editor_text":
		s.emit(Event{EditorText: &e.Text})
		return
	case "confirm":
		add("yes", "确认", map[string]any{"confirmed": true})
		add("no", "拒绝", map[string]any{"confirmed": false})
	case "select":
		for i, v := range e.Options {
			add(fmt.Sprint(i), v, map[string]any{"value": v})
		}
		add("cancel", "取消", map[string]any{"cancelled": true})
	case "input", "editor":
		d.input = true
		req.Input = &Input{Prefill: e.Prefill, Placeholder: e.Placeholder, Multiline: e.Method == "editor"}
		d.answers["cancel"] = map[string]any{"cancelled": true}
	default:
		s.emit(Event{Notice: "Pi 暂不支持此扩展交互 · " + diagnostic(e.Method)})
		_ = s.sendDialog(e.ID, map[string]any{"cancelled": true})
		return
	}
	s.mu.Lock()
	sink := s.sink
	if sink == nil || t.stopping {
		s.mu.Unlock()
		_ = s.sendDialog(e.ID, map[string]any{"cancelled": true})
		return
	}
	s.requestNum++
	req.ID = fmt.Sprint(s.requestNum)
	s.dialogs[req.ID] = d
	s.mu.Unlock()
	sink(Event{Approval: req})
	if e.Timeout > 0 {
		s.mu.Lock()
		if s.dialogs[req.ID] == d {
			d.timer = time.AfterFunc(time.Duration(e.Timeout)*time.Millisecond, func() {
				s.mu.Lock()
				pending := s.dialogs[req.ID] == d
				delete(s.dialogs, req.ID)
				s.mu.Unlock()
				if pending {
					sink(Event{WithdrawnApproval: req.ID})
				}
			})
		}
		s.mu.Unlock()
	}
}

func (s *piSession) sendDialog(id string, value map[string]any) error {
	value["type"] = "extension_ui_response"
	value["id"] = id
	return s.rpc.sendJSON(value)
}

func (s *piSession) Respond(id, option string) error {
	s.mu.Lock()
	d := s.dialogs[id]
	if d == nil {
		s.mu.Unlock()
		return errors.New("Pi 扩展请求已结束")
	}
	answer := d.answers[option]
	if value, ok := strings.CutPrefix(option, "value:"); ok && d.input {
		answer = map[string]any{"value": value}
	}
	if answer == nil {
		s.mu.Unlock()
		return errors.New("Pi 扩展选项不可用")
	}
	if d.timer != nil {
		d.timer.Stop()
	}
	delete(s.dialogs, id)
	s.mu.Unlock()
	return s.sendDialog(d.id, answer)
}

func (s *piSession) clearDialogs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ids []string
	for _, d := range s.dialogs {
		if d.timer != nil {
			d.timer.Stop()
		}
		ids = append(ids, d.id)
	}
	clear(s.dialogs)
	return ids
}

func (s *piSession) cancelDialogs() {
	for _, id := range s.clearDialogs() {
		_ = s.sendDialog(id, map[string]any{"cancelled": true})
	}
}
