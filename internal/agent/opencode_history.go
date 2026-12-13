package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

var errOpenCodeHistory = errors.New("无法安全对齐 OpenCode 历史，已保留本地对话")

// ReadOpenCodeHistory starts a private read-only client, not a chat session.
// No model discovery, MCP registration, prompt, attachment fetch or direct
// database access. The server is always closed, including on a canceled selection.
func ReadOpenCodeHistory(ctx context.Context, c Config, lastTurnID string) ([]NativeTurn, error) {
	if c.consult || !filepath.IsAbs(c.Cwd) || !ocID.MatchString(c.NativeID) || c.NativeID == "active" || !ocID.MatchString(lastTurnID) {
		return nil, errOpenCodeHistory
	}
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	// OpenCode 2.5.1 cli/src/server-process.ts and util/src/global.ts:
	// separate config roots from data. Neither read endpoint needs a
	// project instance. Keep HOME and the native database unchanged.
	dir, err := os.MkdirTemp("", "myade-oc-read-")
	if err != nil {
		return nil, errOpenCodeHistory
	}
	defer os.RemoveAll(dir)
	reader := c
	reader.Cwd, reader.MCP = dir, nil
	reader.env = map[string]string{
		"OPENCODE_CONFIG_DIR": dir, "OPENCODE_CONFIG": "", "OPENCODE_CONFIG_CONTENT": "{}",
		"OPENCODE_CONFIG_PROJECT_DISABLE": "1", "OPENCODE_DISABLE_PROJECT_CONFIG": "1",
		"OPENCODE_DISABLE_MODELS_FETCH": "1", "OPENCODE_DISABLE_AUTOUPDATE": "1",
		"OPENCODE_FILEWATCHER_DISABLE": "1", "OPENCODE_DISABLE_FFF": "1",
		"OPENCODE_DISABLE_CLAUDE_CODE": "1",
	}
	for key, value := range c.env {
		if _, overridden := reader.env[strings.ToUpper(key)]; !overridden {
			reader.env[key] = value
		}
	}
	s, err := startOpenCode(ctx, reader)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.readHistory(ctx, c.NativeID, c.Cwd, lastTurnID)
}

// OpenCode v2 records a flat stream, not parented assistant turns. Each idle
// marks the end of one execution, including any intervening user steers.
type ocHistoryMessage struct {
	ID, SessionID, Type, Text, Outcome string
	Time                               struct{ Created int64 }
	Content                            json.RawMessage
}

func (s *ocServer) readHistory(ctx context.Context, id, cwd, anchor string) ([]NativeTurn, error) {
	meta, err := s.sessionInfo(ctx, id, cwd)
	if err != nil {
		return nil, err
	}
	// Never import messages behind a pending native rollback.
	if meta.Revert != nil {
		return nil, errOpenCodeHistory
	}
	msgs, err := s.messageTail(ctx, id, anchor)
	if err != nil {
		return nil, err
	}
	current, err := s.sessionInfo(ctx, id, cwd)
	if err != nil || current.Revert != nil || current.Time != meta.Time {
		return nil, errOpenCodeHistory
	}
	return projectOCMessages(ctx, msgs)
}

// Paseo's providers/opencode/v2/history.ts: walk backward until the exact
// overlap, never combine cursor with order. Stop on gaps instead of fetching
// an unbounded transcript or searching for duplicate prompt text.
func (s *ocServer) messageTail(ctx context.Context, id, anchor string) ([]ocHistoryMessage, error) {
	const pageSize = 25
	var tail []ocHistoryMessage
	seen := map[string]bool{}
	cursors := map[string]bool{}
	q := url.Values{"limit": {"25"}, "order": {"desc"}}
	var budget int64 = 48 << 20
	for range 8 {
		path := "/session/" + url.PathEscape(id) + "/message?" + q.Encode()
		r, err := s.request(ctx, "GET", path, nil)
		if err != nil {
			return nil, errOpenCodeHistory
		}
		var page struct {
			Data   ocHistoryList[ocHistoryMessage]
			Cursor struct{ Next string }
		}
		reader := io.LimitedReader{R: r.Body, N: budget + 1}
		err = json.NewDecoder(&reader).Decode(&page)
		r.Body.Close()
		budget = reader.N - 1
		if err != nil || budget < 0 || len(page.Data) == 0 || len(page.Data) > pageSize {
			return nil, errOpenCodeHistory
		}
		for _, m := range page.Data {
			if !ocID.MatchString(m.ID) || m.SessionID != "" && m.SessionID != id {
				return nil, errOpenCodeHistory
			}
			if seen[m.ID] {
				continue
			}
			seen[m.ID] = true
			tail = append(tail, m)
			if m.ID == anchor {
				if m.Type != "user" {
					return nil, errOpenCodeHistory
				}
				slices.Reverse(tail)
				return tail, nil
			}
		}
		next := page.Cursor.Next
		if next == "" || len(next) > 4096 || cursors[next] {
			return nil, errOpenCodeHistory
		}
		cursors[next] = true
		q.Del("order")
		q.Set("cursor", next)
	}
	return nil, errOpenCodeHistory
}

func projectOCMessages(ctx context.Context, msgs []ocHistoryMessage) ([]NativeTurn, error) {
	var out []NativeTurn
	var current *NativeTurn
	var users, assistant []string
	var media mediaBatch
	textLeft, mediaLeft := 4<<20, 32<<20
	for _, m := range msgs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		switch m.Type {
		case "location-switched":
			return nil, errOpenCodeHistory
		case "user":
			if current == nil {
				if len(out) >= 64 {
					return nil, errOpenCodeHistory
				}
				out = append(out, NativeTurn{ID: m.ID, Status: "incomplete"})
				current = &out[len(out)-1]
				if m.Time.Created > 0 {
					current.StartedAt = time.UnixMilli(m.Time.Created)
				}
				users, assistant, media = nil, nil, mediaBatch{}
			}
			if len(out) > 1 && m.Text != "" {
				textLeft -= len(m.Text)
				users = append(users, m.Text)
			}
		case "assistant":
			if current == nil || len(out) == 1 {
				continue
			}
			var parts ocHistoryList[struct {
				ID, Type, Text string
				State          struct {
					Status  string
					Content ocHistoryList[struct{ Type, MIME, URI string }]
				}
			}]
			if json.Unmarshal(m.Content, &parts) != nil {
				return nil, errOpenCodeHistory
			}
			for _, part := range parts {
				if part.Type == "text" && part.Text != "" {
					textLeft -= len(part.Text)
					assistant = append(assistant, part.Text)
				}
				if part.Type != "tool" || part.State.Status != "completed" || part.ID == "" || len(part.ID) > 1024 {
					continue
				}
				for i, b := range part.State.Content {
					if b.Type == "file" && strings.HasPrefix(b.URI, "data:") {
						media.emitToolMedia(func(e Event) {
							if len(e.Media.Data) > mediaLeft {
								e.Media = &Media{ID: e.Media.ID, Kind: e.Media.Kind, Error: "请在 OpenCode 中查看原始媒体"}
							}
							mediaLeft -= len(e.Media.Data)
							current.Media = append(current.Media, e.Media)
						}, OpenCode, m.ID+"\x00"+part.ID, i, mediaKind(b.MIME), b.MIME, b.URI)
					}
				}
			}
		case "idle":
			if current == nil {
				continue
			}
			switch m.Outcome {
			case "succeeded":
				current.Status = "completed"
			case "failed", "interrupted":
				current.Status = m.Outcome
			default:
				return nil, errOpenCodeHistory
			}
			current.UserText = strings.Join(users, "\n")
			current.AssistantText = strings.Join(assistant, "\n\n")
			current = nil
		}
		if textLeft < 0 {
			return nil, errOpenCodeHistory
		}
	}
	return out, nil
}

// The wire byte cap alone would allow arrays containing millions of tiny
// objects. Enforce the element limit before allocating the whole typed slice.
type ocHistoryList[T any] []T

func (items *ocHistoryList[T]) UnmarshalJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if token, err := d.Token(); err != nil || token != json.Delim('[') {
		return errOpenCodeHistory
	}
	for d.More() {
		if len(*items) >= 4096 {
			return errOpenCodeHistory
		}
		var item T
		if err := d.Decode(&item); err != nil {
			return err
		}
		*items = append(*items, item)
	}
	_, err := d.Token()
	return err
}
