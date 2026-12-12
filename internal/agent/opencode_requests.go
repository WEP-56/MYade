package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

type ocForm struct {
	ID, SessionID, Title string
	Fields               []ocField
}
type ocField struct {
	Key, Title, Description, Type, Placeholder string
	Required, Hidden, Custom                   bool
	Default                                    any
	Options                                    []struct{ Value, Label, Description string }
	When                                       []struct {
		Key, Op string
		Value   any
	}
}
type ocRequest struct {
	kind, id string
	form     ocForm
	field    int
	answers  map[string]any
	sink     Sink
	sending  bool
}

func (s *ocSession) ask(req *ocRequest, a *Approval) {
	s.mu.Lock()
	s.seq++
	a.ID = strconv.Itoa(s.seq)
	s.pending[a.ID] = req
	s.mu.Unlock()
	req.sink(Event{Approval: a})
}
func (s *ocSession) permission(e ocEvent, sink Sink) {
	d := e.Data
	detail := strings.Join(d.Resources, "\n")
	if d.Message != "" {
		detail = d.Message + "\n" + detail
	}
	s.ask(&ocRequest{kind: "permission", id: d.ID, sink: sink}, &Approval{Title: "允许 " + diagnostic(d.Action) + "？", Detail: diagnostic(detail), Options: []Option{{ID: "once", Label: "允许本次", Allow: true}, {ID: "reject", Label: "拒绝"}}})
}

func (s *ocSession) withdraw(kind, id string, sink Sink) {
	s.mu.Lock()
	for key, r := range s.pending {
		if r.kind == kind && r.id == id {
			delete(s.pending, key)
			s.mu.Unlock()
			sink(Event{WithdrawnApproval: key})
			return
		}
	}
	s.mu.Unlock()
}

func (s *ocSession) form(f ocForm, sink Sink) {
	r := &ocRequest{kind: "form", id: f.ID, form: f, answers: map[string]any{}, sink: sink}
	if !s.askField(r) {
		sink(Event{Notice: "OpenCode 表单没有可回答的字段，已请求取消"})
		if err := s.call(context.Background(), "DELETE", s.path+"/form/"+url.PathEscape(f.ID), nil, nil); err != nil {
			sink(Event{Notice: err.Error()})
		}
	}
}
func (s *ocSession) askField(r *ocRequest) bool {
	for r.field < len(r.form.Fields) {
		f := r.form.Fields[r.field]
		show := !f.Hidden
		for _, w := range f.When {
			equal := fmt.Sprint(r.answers[w.Key]) == fmt.Sprint(w.Value)
			if (w.Op == "eq") != equal {
				show = false
			}
		}
		if !show {
			r.field++
			continue
		}
		a := &Approval{Title: r.form.Title, Question: true, Detail: f.Description}
		if f.Title != "" {
			a.Title += " · " + f.Title
		} else {
			a.Title += " · " + f.Key
		}
		switch {
		case f.Type == "boolean":
			a.Options = []Option{{ID: "true", Label: "是"}, {ID: "false", Label: "否"}}
		case f.Type == "string" && len(f.Options) > 0 && !f.Custom:
			for i, o := range f.Options {
				label := o.Label
				if label == "" {
					label = o.Value
				}
				a.Options = append(a.Options, Option{ID: strconv.Itoa(i), Label: label})
				if o.Description != "" {
					a.Detail += "\n" + label + " · " + o.Description
				}
			}
		default:
			a.Input = &Input{Placeholder: f.Placeholder}
			if f.Default != nil {
				a.Input.Prefill = fmt.Sprint(f.Default)
			}
			if f.Type == "multiselect" {
				a.Input.Multiline = true
				a.Input.Placeholder = "每行一个选项"
				if values, ok := f.Default.([]any); ok {
					var list []string
					for _, v := range values {
						list = append(list, fmt.Sprint(v))
					}
					a.Input.Prefill = strings.Join(list, "\n")
				}
			}
			for _, o := range f.Options {
				a.Detail += "\n" + o.Value + " · " + o.Label
			}
		}
		if a.Input == nil {
			if !f.Required {
				a.Options = append(a.Options, Option{ID: "skip", Label: "跳过"})
			}
			a.Options = append(a.Options, Option{ID: "cancel", Label: "取消"})
		}
		s.ask(r, a)
		return true
	}
	return false
}

func (f ocField) value(option string) (any, error) {
	if option == "skip" && !f.Required {
		return nil, nil
	}
	if f.Type == "boolean" && (option == "true" || option == "false") {
		return option == "true", nil
	}
	if f.Type == "string" && len(f.Options) > 0 && !f.Custom {
		i, err := strconv.Atoi(option)
		if err != nil || i < 0 || i >= len(f.Options) {
			return nil, errors.New("选项无效")
		}
		return f.Options[i].Value, nil
	}
	v, ok := strings.CutPrefix(option, "value:")
	if !ok {
		return nil, errors.New("表单回答无效")
	}
	if v == "" && !f.Required {
		return nil, nil
	}
	switch f.Type {
	case "string":
		return v, nil
	case "integer", "number":
		var n json.Number
		if json.Unmarshal([]byte(v), &n) != nil || n == "" {
			return nil, errors.New("请输入数字")
		}
		if f.Type == "integer" {
			if _, err := n.Int64(); err != nil {
				return nil, errors.New("请输入整数")
			}
		}
		return n, nil
	case "multiselect":
		var values []string
		for _, line := range strings.Split(v, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				values = append(values, line)
			}
		}
		return values, nil
	}
	return nil, errors.New("此表单字段暂不支持，请取消")
}

func (s *ocSession) Respond(key, option string) (err error) {
	s.mu.Lock()
	r := s.pending[key]
	if r == nil || r.sending {
		s.mu.Unlock()
		return errors.New("请求已结束或已提交")
	}
	r.sending = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if err == nil {
			delete(s.pending, key)
		} else {
			r.sending = false
		}
		s.mu.Unlock()
	}()
	path := s.path + "/" + r.kind + "/" + url.PathEscape(r.id)
	if r.kind == "permission" {
		if option != "once" && option != "reject" {
			return errors.New("审批选项无效")
		}
		return s.call(context.Background(), "POST", path+"/reply", map[string]string{"decision": option}, nil)
	}
	if option == "cancel" {
		return s.call(context.Background(), "DELETE", path, nil, nil)
	}
	field := r.form.Fields[r.field]
	answer, err := field.value(option)
	if err != nil {
		return err
	}
	if answer != nil {
		r.answers[field.Key] = answer
	} else {
		delete(r.answers, field.Key)
	}
	next := *r
	next.field++
	next.sending = false
	if s.askField(&next) {
		return nil
	}
	return s.call(context.Background(), "POST", path+"/reply", map[string]any{"answer": r.answers}, nil)
}
