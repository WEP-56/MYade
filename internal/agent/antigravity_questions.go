package agent

import (
	"cmp"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
)

type agyChoice struct{ Const, Title string }
type agyField struct {
	Type, Title, Description, Format string
	OneOf                            []agyChoice
	Enum                             []string
	Items                            struct {
		AnyOf []agyChoice
		Enum  []string
	}
}
type agyForm struct {
	ToolCallID, Mode, Message string
	RequestedSchema           struct {
		Type       string
		Properties map[string]agyField
	}
}

// The native ask_question form uses q1, q1_other, q2, ... . The answer is
// a const (or an array of consts); custom text belongs in a sibling property.
func (s *agySession) askAgyForm(id json.RawMessage, form agyForm) bool {
	if (form.Mode != "" && form.Mode != "form") || form.RequestedSchema.Type != "object" {
		return false
	}
	fields := form.RequestedSchema.Properties
	keys := slices.Sorted(maps.Keys(fields))
	slices.SortStableFunc(keys, func(a, b string) int {
		ai, ea := strconv.Atoi(strings.TrimPrefix(a, "q"))
		bi, eb := strconv.Atoi(strings.TrimPrefix(b, "q"))
		if ea == nil && eb == nil {
			return cmp.Compare(ai, bi)
		}
		if ea == nil {
			return -1
		}
		if eb == nil {
			return 1
		}
		return strings.Compare(a, b)
	})
	var questions []inputQuestion
	for _, key := range keys {
		field := fields[key]
		if base, ok := strings.CutSuffix(key, "_other"); ok {
			if _, exists := fields[base]; exists {
				continue
			}
		}
		choices, enum := field.OneOf, field.Enum
		other, hasOther := fields[key+"_other"]
		q := inputQuestion{ID: key, Question: field.Title, IsOther: hasOther && other.Type == "string", IsSecret: field.Format == "password" || other.Format == "password"}
		if q.Question == "" {
			q.Question = field.Description
		}
		if q.Question == "" {
			q.Question = form.Message
		}
		if q.Question == "" {
			q.Question = key
		}
		switch field.Type {
		case "array":
			q.MultiSelect = true
			choices, enum = field.Items.AnyOf, field.Items.Enum
			if len(choices)+len(enum) == 0 {
				return false
			}
		case "string", "number", "integer":
		case "boolean":
			choices = []agyChoice{{"true", "是"}, {"false", "否"}}
		default:
			return false
		}
		for _, v := range enum {
			choices = append(choices, agyChoice{v, v})
		}
		for _, choice := range choices {
			label := choice.Title
			if label == "" {
				label = choice.Const
			}
			if choice.Const == "" {
				return false
			}
			q.Options = append(q.Options, questionOption{Label: label})
		}
		q.encode = func(indexes []int, other string) (string, error) {
			if field.Type == "integer" || field.Type == "number" {
				var number json.Number
				value := strings.TrimSpace(other)
				if json.Unmarshal([]byte(value), &number) != nil || number.String() == "" || number.String() != value {
					return "", errors.New("请输入有效数字")
				}
				if field.Type == "integer" && strings.ContainsAny(value, ".eE") {
					return "", errors.New("请输入整数")
				}
				return value, nil
			}
			values := make([]string, 0, len(indexes))
			for _, i := range indexes {
				values = append(values, choices[i].Const)
			}
			return string(raw(agyAnswer{values, other})), nil
		}
		questions = append(questions, q)
	}
	return s.askToolQuestions(id, form.ToolCallID, questions, false, func(answers map[string]string) any {
		if answers == nil {
			return map[string]string{"action": "cancel"}
		}
		content := map[string]any{}
		for key, value := range answers {
			if fields[key].Type == "integer" || fields[key].Type == "number" {
				content[key] = json.Number(value)
				continue
			}
			var answer agyAnswer
			_ = json.Unmarshal([]byte(value), &answer)
			if len(answer.Values) > 0 {
				switch fields[key].Type {
				case "array":
					content[key] = answer.Values
				case "boolean":
					content[key] = answer.Values[0] == "true"
				default:
					content[key] = answer.Values[0]
				}
			}
			if answer.Other != "" {
				if _, ok := fields[key+"_other"]; ok {
					content[key+"_other"] = answer.Other
				} else {
					content[key] = answer.Other
				}
			}
		}
		return map[string]any{"action": "accept", "content": content}
	})
}

type agyAnswer struct {
	Values []string
	Other  string
}
