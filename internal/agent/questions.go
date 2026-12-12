package agent

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

type questionOption struct{ Label, Description, Preview string }
type inputQuestion struct {
	ID, Header, Question           string
	IsOther, IsSecret, MultiSelect bool
	Options                        []questionOption
	encode                         func([]int, string) (string, error)
}

// Keep ids separate from free text. Labels can contain commas or be identical.
type multiAnswer struct {
	IDs   []string
	Other string
}

func MultiAnswer(ids []string, other string) string {
	return "multi:" + string(raw(multiAnswer{ids, other}))
}

// A single RPC may carry several questions. Keep one active card per request
// and give the adapter all answers together, or nil on cancellation.
type questionSet struct {
	remaining   []inputQuestion
	nonBlocking bool
	answers     map[string]string
	result      func(map[string]string) any
}

func (s *session) askQuestions(id json.RawMessage, questions []inputQuestion, nonBlocking bool, result func(map[string]string) any) bool {
	return s.askToolQuestions(id, "", questions, nonBlocking, result)
}

func (s *session) askToolQuestions(id json.RawMessage, tool string, questions []inputQuestion, nonBlocking bool, result func(map[string]string) any) bool {
	if len(questions) == 0 {
		return false
	}
	seen := make(map[string]bool)
	for _, q := range questions {
		if q.ID == "" || seen[q.ID] || strings.TrimSpace(q.Question) == "" {
			return false
		}
		seen[q.ID] = true
		for _, o := range q.Options {
			if strings.TrimSpace(o.Label) == "" {
				return false
			}
		}
	}
	set := &questionSet{remaining: questions, nonBlocking: nonBlocking, answers: map[string]string{}, result: result}
	return s.present(pendingApproval{id: id, tool: tool, questions: set}, set.card())
}

func (set *questionSet) card() *Approval {
	q := set.remaining[0]
	a := &Approval{Title: q.Question, Question: true, NonBlocking: set.nonBlocking, MultiSelect: q.MultiSelect}
	if q.Header != "" {
		a.Title = q.Header + " · " + q.Question
	}
	if q.MultiSelect {
		a.Title += "（可多选）"
	}
	var lines []string
	for i, o := range q.Options {
		a.Options = append(a.Options, Option{ID: strconv.Itoa(i), Label: o.Label})
		if o.Description != "" || o.Preview != "" {
			lines = append(lines, strings.TrimSpace(o.Label+" · "+o.Description+"\n"+o.Preview))
		}
	}
	a.Detail = strings.Join(lines, "\n")
	if q.IsOther || len(q.Options) == 0 {
		a.Input = &Input{Secret: q.IsSecret}
		if len(q.Options) > 0 {
			a.Input.Placeholder = "其他回答…"
		}
	} else if !q.MultiSelect {
		a.Options = append(a.Options, Option{ID: "cancel", Label: "取消"})
	}
	return a
}

func (set *questionSet) answer(option string) error {
	if option == "cancel" {
		set.answers = nil
		set.remaining = nil
		return nil
	}
	q := set.remaining[0]
	var reply multiAnswer
	if payload, ok := strings.CutPrefix(option, "multi:"); ok {
		if !q.MultiSelect || json.Unmarshal([]byte(payload), &reply) != nil {
			return errors.New("多选回答无效")
		}
	} else if value, ok := strings.CutPrefix(option, "value:"); ok {
		reply.Other = value
	} else {
		reply.IDs = []string{option}
	}
	if (len(reply.IDs) == 0 && strings.TrimSpace(reply.Other) == "") || (reply.Other != "" && !q.IsOther && len(q.Options) > 0) {
		return errors.New("请输入有效回答")
	}
	var indexes []int
	var labels []string
	seen := map[int]bool{}
	for _, id := range reply.IDs {
		i, err := strconv.Atoi(id)
		if err != nil || i < 0 || i >= len(q.Options) || seen[i] {
			return errors.New("选项无效")
		}
		seen[i] = true
		indexes = append(indexes, i)
		labels = append(labels, q.Options[i].Label)
	}
	if reply.Other != "" {
		labels = append(labels, reply.Other)
	}
	value := strings.Join(labels, ", ")
	if q.encode != nil {
		var err error
		value, err = q.encode(indexes, reply.Other)
		if err != nil {
			return err
		}
	}
	set.answers[q.ID] = value
	set.remaining = set.remaining[1:]
	return nil
}
