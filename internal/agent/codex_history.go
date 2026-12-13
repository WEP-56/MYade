package agent

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
)

// NativeTurn is a read-only projection. Codex v2 Turn does not expose usage:
// never infer per-turn charges from a restored cumulative thread counter.
type NativeTurn struct {
	ID, UserText, AssistantText, Status string
	StartedAt                           time.Time
	Usage                               Usage
	Media                               []*Media
}

const maxHistoryTurns = 64

var errCodexHistory = errors.New("无法安全对齐 Codex 历史，已保留本地对话")

// ReadCodexHistory follows Paseo's history-only path: short-lived server,
// metadata first, no resume, model calls or rollout access. Include the exact
// local cursor as a marker so the caller cannot silently append across a gap.
func ReadCodexHistory(ctx context.Context, c Config, lastTurnID string) ([]NativeTurn, error) {
	if c.NativeID == "" || c.consult || c.Cwd == "" {
		return nil, errCodexMismatch
	}
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	s, err := connectCodex(ctx, c)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	meta, err := s.threadMetadata(ctx, c, false)
	if err != nil {
		return nil, err
	}
	var turns []codexHistoryTurn
	switch meta.HistoryMode {
	case "legacy", "":
		var read struct {
			Thread struct {
				codexThreadInfo
				Turns []codexHistoryTurn
			}
		}
		if err := s.rpc.call(ctx, "thread/read", map[string]any{"threadId": c.NativeID, "includeTurns": true}, &read); err != nil {
			return nil, codexThreadError(err)
		}
		if err := read.Thread.verify(c, false); err != nil {
			return nil, err
		}
		turns = read.Thread.Turns
		if len(turns) > maxHistoryTurns {
			turns = turns[len(turns)-maxHistoryTurns:]
		}
	case "paginated":
		turns, err = s.historyTurnPage(ctx, c.NativeID, lastTurnID)
		if err != nil {
			return nil, err
		}
	default:
		return nil, errCodexHistory
	}
	if lastTurnID != "" {
		i := slices.IndexFunc(turns, func(t codexHistoryTurn) bool { return t.ID == lastTurnID })
		if i < 0 {
			return nil, errCodexHistory
		}
		turns = turns[i:]
	}
	seen := map[string]bool{}
	var out []NativeTurn
	budget := historyBudget{text: 4 << 20, media: 32 << 20, pages: 128}
	for _, t := range turns {
		if t.ID == "" || len(t.ID) > 512 || seen[t.ID] {
			return nil, errCodexHistory
		}
		seen[t.ID] = true
		row := NativeTurn{ID: t.ID, Status: t.Status}
		if t.StartedAt > 0 {
			row.StartedAt = time.Unix(t.StartedAt, 0)
		}
		if t.ID != lastTurnID && t.Status != "inProgress" {
			p := turnProjection{row: &row, budget: &budget, seen: map[string]bool{}}
			if meta.HistoryMode == "paginated" {
				err = s.historyItems(ctx, c.NativeID, t.ID, &p)
			} else {
				for _, item := range t.Items {
					if err = p.add(item); err != nil {
						break
					}
				}
			}
			if err != nil {
				return nil, err
			}
			row.UserText, row.AssistantText = strings.Join(p.user, "\n"), strings.Join(p.reply, "\n\n")
		}
		out = append(out, row)
	}
	return out, ctx.Err()
}

type codexHistoryTurn struct {
	ID, Status string
	StartedAt  int64
	Items      []json.RawMessage
}

func (s *codexSession) historyTurnPage(ctx context.Context, threadID, anchor string) ([]codexHistoryTurn, error) {
	args := map[string]any{"threadId": threadID, "limit": maxHistoryTurns, "sortDirection": "desc", "itemsView": "notLoaded"}
	var turns []codexHistoryTurn
	seen := map[string]bool{}
	for len(turns) < maxHistoryTurns {
		var page struct {
			Data       []codexHistoryTurn
			NextCursor string
		}
		if err := s.rpc.call(ctx, "thread/turns/list", args, &page); err != nil {
			return nil, codexThreadError(err)
		}
		if len(page.Data) == 0 && page.NextCursor != "" {
			return nil, errCodexHistory
		}
		turns = append(turns, page.Data...)
		if len(turns) > maxHistoryTurns {
			turns = turns[:maxHistoryTurns]
		}
		if page.NextCursor == "" || slices.ContainsFunc(page.Data, func(t codexHistoryTurn) bool { return t.ID == anchor }) {
			break
		}
		if seen[page.NextCursor] {
			return nil, errCodexHistory
		}
		seen[page.NextCursor] = true
		args["cursor"] = page.NextCursor
	}
	slices.Reverse(turns)
	return turns, nil
}

func (s *codexSession) historyItems(ctx context.Context, threadID, turnID string, p *turnProjection) error {
	args := map[string]any{"threadId": threadID, "turnId": turnID, "limit": 16, "sortDirection": "asc"}
	seen := map[string]bool{}
	for p.budget.pages > 0 {
		p.budget.pages--
		var page struct {
			Data []struct {
				TurnID string
				Item   json.RawMessage
			}
			NextCursor string
		}
		if err := s.rpc.call(ctx, "thread/items/list", args, &page); err != nil {
			return codexThreadError(err)
		}
		for _, entry := range page.Data {
			if entry.TurnID != turnID {
				return errCodexHistory
			}
			if err := p.add(entry.Item); err != nil {
				return err
			}
		}
		if page.NextCursor == "" {
			return nil
		}
		if seen[page.NextCursor] || len(page.Data) == 0 {
			return errCodexHistory
		}
		seen[page.NextCursor] = true
		args["cursor"] = page.NextCursor
	}
	return errCodexHistory
}

type historyBudget struct{ text, media, pages int }
type turnProjection struct {
	row         *NativeTurn
	user, reply []string
	budget      *historyBudget
	seen        map[string]bool
	media       mediaBatch
}

func (p *turnProjection) add(raw json.RawMessage) error {
	var item struct {
		codexOutput
		Type, ID, Status, Text string
		Content                json.RawMessage
	}
	if json.Unmarshal(raw, &item) != nil || len(item.ID) > 512 || len(p.seen) >= 4096 {
		return errCodexHistory
	}
	if item.ID != "" {
		if p.seen[item.ID] {
			return nil
		}
		p.seen[item.ID] = true
	}
	switch item.Type {
	case "userMessage":
		var parts []struct{ Type, Text string }
		if json.Unmarshal(item.Content, &parts) != nil {
			return errCodexHistory
		}
		for _, part := range parts {
			if part.Type == "text" && part.Text != "" {
				p.budget.text -= len(part.Text)
				p.user = append(p.user, part.Text)
			}
		}
	case "agentMessage":
		if item.Text != "" {
			p.budget.text -= len(item.Text)
			p.reply = append(p.reply, item.Text)
		}
	case "imageGeneration", "mcpToolCall", "dynamicToolCall":
		item.outputs(&p.media, "", item.Type, item.ID, item.Status, func(e Event) {
			m := e.Media
			if m.Path != "" || len(m.Data) > p.budget.media {
				m = &Media{ID: m.ID, Kind: m.Kind, Error: "请在 Codex 中查看原始媒体"}
			}
			p.budget.media -= len(m.Data)
			p.row.Media = append(p.row.Media, m)
		})
	}
	if p.budget.text < 0 {
		return errCodexHistory
	}
	return nil
}
