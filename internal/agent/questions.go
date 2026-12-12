package agent

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

type inputQuestion struct {
	ID, Header, Question           string
	IsOther, IsSecret, MultiSelect bool
	Options                        []struct{ Label, Description, Preview string }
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
	return s.present(pendingApproval{id: id, questions: set}, set.card())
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
	} else {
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
	value, custom := strings.CutPrefix(option, "value:")
	if custom {
		if (!q.IsOther && len(q.Options) > 0) || strings.TrimSpace(value) == "" {
			return errors.New("请输入有效回答")
		}
	} else {
		i, err := strconv.Atoi(option)
		if err != nil || i < 0 || i >= len(q.Options) {
			return errors.New("选项无效")
		}
		value = q.Options[i].Label
	}
	set.answers[q.ID] = value
	set.remaining = set.remaining[1:]
	return nil
}
