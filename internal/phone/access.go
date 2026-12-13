package phone

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Access is an explicit, desktop-only grant. An R26 record or a newly
// approved device has the zero value: a read-only connection.
type Access struct {
	SendEnabled    bool `json:"sendEnabled"`
	ResolveEnabled bool `json:"resolveEnabled"`
}

type accessKey struct{}

func Scope(ctx context.Context) Access {
	v, _ := ctx.Value(accessKey{}).(Access)
	return v
}

func (s *Service) SetAccess(id string, access Access) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Devices {
		d := &s.data.Devices[i]
		if d.ID != id || s.closed || d.Trust == "" && (d.session == "" || time.Since(d.seen) >= temporaryWindow) {
			continue
		}
		prior := d.Access
		d.Access = access
		if d.Trust != "" {
			if s.saveLocked() != nil {
				d.Access = prior
				return errors.New("未能保存权限，原设置未更改")
			}
		}
		d.generation++
		return nil
	}
	return errors.New("设备授权已失效，请重新配对")
}

type Answers struct {
	Choices []string `json:"choices"`
	Text    string   `json:"text"`
}

type Action struct {
	ID, RequestID, Text, ActionID, Decision string
	Answers                                 *Answers
}

type controls struct {
	dispatch func(context.Context, func() int) int
	apply    func(Action) int
	recent   map[string]time.Time
}

// Handle binds the only two mobile writes. dispatch transfers ownership
// to the UI thread; apply accepts a typed chat action, never an agent RPC.
func (s *Service) Handle(dispatch func(context.Context, func() int) int, apply func(Action) int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.control = controls{dispatch, apply, make(map[string]time.Time)}
}

var requestID = regexp.MustCompile(`^[a-zA-Z0-9_-]{16,64}$`)

func validText(s string) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= 4000 && strings.IndexFunc(s, func(r rune) bool {
		return unicode.IsControl(r) && r != '\t' && r != '\r' && r != '\n'
	}) < 0
}
func decodeOne(b []byte, v any) bool {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	return utf8.Valid(b) && dec.Decode(v) == nil && dec.Decode(&struct{}{}) == io.EOF
}
func parseAction(b []byte, resolve bool) (Action, bool) {
	var a Action
	if resolve {
		var v struct {
			ID        string          `json:"id"`
			RequestID string          `json:"requestId"`
			ActionID  string          `json:"actionId"`
			Decision  string          `json:"decision"`
			Answers   json.RawMessage `json:"answers"`
		}
		if !decodeOne(b, &v) || !requestID.MatchString(v.ActionID) {
			return a, false
		}
		a.ID, a.RequestID, a.ActionID, a.Decision = v.ID, v.RequestID, v.ActionID, v.Decision
		switch v.Decision {
		case "allow", "deny":
			if v.Answers != nil {
				return a, false
			}
		case "answer":
			if !decodeOne(v.Answers, &a.Answers) || a.Answers == nil || len(a.Answers.Choices) > 32 || !validText(a.Answers.Text) {
				return a, false
			}
			a.Answers.Text = strings.TrimSpace(a.Answers.Text)
			if len(a.Answers.Choices) == 0 && a.Answers.Text == "" {
				return a, false
			}
			seen := map[string]bool{}
			for _, id := range a.Answers.Choices {
				if !requestID.MatchString(id) || seen[id] {
					return a, false
				}
				seen[id] = true
			}
		default:
			return a, false
		}
	} else {
		var v struct {
			ID        string `json:"id"`
			RequestID string `json:"requestId"`
			Text      string `json:"text"`
		}
		if !decodeOne(b, &v) || !validText(v.Text) {
			return a, false
		}
		a.ID, a.RequestID, a.Text = v.ID, v.RequestID, strings.TrimSpace(v.Text)
		if a.Text == "" || strings.HasPrefix(a.Text, "/") {
			return a, false
		}
	}
	return a, a.ID != "" && len(a.ID) <= 128 && requestID.MatchString(a.RequestID)
}

func (s *Service) writeAction(w http.ResponseWriter, r *http.Request, hash string, generation uint64, access Access) {
	resolve := r.URL.Path == "/v1/chat/resolve"
	if resolve && !access.ResolveEnabled || !resolve && !access.SendEnabled {
		w.WriteHeader(403)
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<10))
	a, valid := parseAction(b, resolve)
	if err != nil || !valid || r.URL.RawQuery != "" {
		w.WriteHeader(400)
		return
	}
	s.mu.Lock()
	dispatch := s.control.dispatch
	s.mu.Unlock()
	if dispatch == nil {
		w.WriteHeader(503)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	status := dispatch(ctx, func() int {
		// Check again on the UI thread. Serialize the final check and the
		// synchronous enqueue with revocation. Never hold mu while waiting
		// for the UI queue, the provider or a network response.
		s.mu.Lock()
		defer s.mu.Unlock()
		if ctx.Err() != nil || s.control.apply == nil {
			return 503
		}
		d := s.findLocked(hash)
		if d == nil {
			return 401
		}
		if d.generation != generation || d.Access != access {
			return 403
		}
		key := d.ID + "/" + a.RequestID
		now := time.Now()
		for k, t := range s.control.recent {
			if now.Sub(t) >= 5*time.Minute {
				delete(s.control.recent, k)
			}
		}
		if _, ok := s.control.recent[key]; ok {
			return 409
		}
		if len(s.control.recent) >= 1024 {
			return 503
		}
		s.control.recent[key] = now
		return s.control.apply(a)
	})
	switch status {
	case 200:
		reply(w, struct {
			Accepted bool `json:"accepted"`
		}{true})
	case 400, 401, 403, 404, 409:
		w.WriteHeader(status)
	default:
		w.WriteHeader(503)
	}
}
