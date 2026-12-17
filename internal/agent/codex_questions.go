package agent

import (
	"context"
	"encoding/json"
	"strings"
)

type codexAsyncQuestion struct {
	Title   string
	Options []string
}

// Keep the message text visible if a malformed group cannot be answered.
func validAsyncQuestions(questions []codexAsyncQuestion) bool {
	for _, q := range questions {
		if strings.TrimSpace(q.Title) == "" {
			return false
		}
		for _, label := range q.Options {
			if strings.TrimSpace(label) == "" {
				return false
			}
		}
	}
	return len(questions) > 0
}

func (s *codexSession) requestInput(m wire) {
	if len(m.ID) == 0 {
		return
	}
	var params struct {
		Questions  []inputQuestion
		IsBlocking *bool
	}
	if json.Unmarshal(m.Params, &params) != nil || !s.askQuestions(m.ID, params.Questions, params.IsBlocking != nil && !*params.IsBlocking, func(values map[string]string) any {
		answers := make(map[string]map[string][]string)
		for id, value := range values {
			answers[id] = map[string][]string{"answers": {value}}
		}
		return map[string]any{"answers": answers}
	}) {
		s.rpc.unsupported(m)
	}
}

func (s *codexSession) PrepareSteer(text string) func() error {
	send := s.CaptureSteer()
	return func() error { return send(text, nil) }
}

func (s *codexSession) CaptureSteer() func(string, []PromptImage) error {
	s.turnMu.Lock()
	defer s.turnMu.Unlock()
	if s.turn == nil || s.turn.id == "" {
		return noSteerInput
	}
	turnID := s.turn.id
	return func(text string, images []PromptImage) error {
		ctx, cancel := context.WithTimeout(context.Background(), handshakeTimeout)
		defer cancel()
		input := []map[string]string{{"type": "text", "text": text}}
		for _, img := range images {
			input = append(input, map[string]string{"type": "image", "url": img.dataURI()})
		}
		return s.rpc.call(ctx, "turn/steer", map[string]any{"threadId": s.thread, "expectedTurnId": turnID, "input": input}, nil)
	}
}
