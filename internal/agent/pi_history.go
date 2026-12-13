package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

var errPiHistory = errors.New("无法安全对齐 Pi 历史，已保留本地对话")
var piEntryID = regexp.MustCompile("^[0-9a-f]{8}$")

const piHistoryBytes = 16 << 20

func piAgentDir(c Config) string {
	if dir := c.env["PI_CODING_AGENT_DIR"]; dir != "" {
		return dir
	}
	if dir := os.Getenv("PI_CODING_AGENT_DIR"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".pi", "agent")
}

func samePiPath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	return a == b || (runtime.GOOS == "windows" && strings.EqualFold(a, b))
}

// Pi's default session manager creates exactly this filename beneath its
// per-cwd sessions directory. Keep only the timestamp and a path fingerprint
// in the cursor, never a filename supplied by a saved conversation.
func piTranscript(dir, cwd, id, stamp string) (string, string, error) {
	if !localConfigPath(dir) || !localConfigPath(cwd) || !piUUID.MatchString(id) || len(stamp) != 24 {
		return "", "", errPiHistory
	}
	if _, err := time.Parse("2006-01-02T15-04-05.000Z", stamp[:19]+"."+stamp[20:]); stamp[19] != '-' || err != nil {
		return "", "", errPiHistory
	}
	safe := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(cwd)), "/")
	safe = strings.NewReplacer("/", "-", ":", "-", "\\", "-").Replace(safe)
	file := filepath.Join(dir, "sessions", "--"+safe+"--", stamp+"_"+id+".jsonl")
	hash := sha256.Sum256([]byte(file))
	return file, fmt.Sprintf("%s.%x.", stamp, hash[:16]), nil
}

// Obtain the ID from the settled process's own in-memory entry list, not
// from the last row on disk (which a different client might have written).
// get_fork_messages is a read-only RPC; never send the fork command.
func (t *piTurn) captureCursor(ctx context.Context, id, file string, count int) {
	stamp, _, ok := strings.Cut(filepath.Base(file), "_")
	if !ok || count <= 0 || count > 8192 {
		return
	}
	path, prefix, err := piTranscript(t.s.agentDir, t.s.cwd, id, stamp)
	if err != nil || !samePiPath(path, file) {
		return
	}
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > piHistoryBytes {
		return
	}
	var list struct{ Messages []struct{ EntryID string } }
	if t.call(ctx, "get_fork_messages", nil, &list) != nil || len(list.Messages) != count {
		return
	}
	last := list.Messages[count-1].EntryID
	if piEntryID.MatchString(last) || piUUID.MatchString(last) {
		t.s.emit(Event{NativeID: id, NativeTurnID: prefix + last})
	}
}

// Read exactly the persisted session. No directory discovery, Pi subprocess,
// extension execution or transcript writes. Refuse redirects and moving files.
func ReadPiHistory(ctx context.Context, c Config, lastTurnID string) ([]NativeTurn, error) {
	if ctx.Err() != nil || c.consult || len(lastTurnID) > 128 {
		return nil, errPiHistory
	}
	stamp, _, _ := strings.Cut(lastTurnID, ".")
	dir := piAgentDir(c)
	file, prefix, err := piTranscript(dir, c.Cwd, c.NativeID, stamp)
	anchor, ok := strings.CutPrefix(lastTurnID, prefix)
	if err != nil || !ok || (!piEntryID.MatchString(anchor) && !piUUID.MatchString(anchor)) {
		return nil, errPiHistory
	}
	real, err := filepath.EvalSymlinks(file)
	if err != nil || !samePiPath(real, file) {
		return nil, errPiHistory
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errPiHistory
	}
	defer root.Close()
	local, err := filepath.Rel(dir, file)
	if err != nil || !filepath.IsLocal(local) {
		return nil, errPiHistory
	}
	before, err := root.Lstat(local)
	if err != nil || !before.Mode().IsRegular() || before.Size() <= 0 || before.Size() > piHistoryBytes {
		return nil, errPiHistory
	}
	f, err := root.Open(local)
	if err != nil {
		return nil, errPiHistory
	}
	defer f.Close()
	cur, err := f.Stat()
	if err != nil || !os.SameFile(before, cur) {
		return nil, errPiHistory
	}
	raw, err := io.ReadAll(io.LimitReader(f, before.Size()+1))
	if err != nil || int64(len(raw)) != before.Size() || raw[len(raw)-1] != '\n' {
		return nil, errPiHistory
	}
	turns, err := projectPiBranch(ctx, c, prefix, anchor, raw)
	if err != nil {
		return nil, err
	}
	after, err := root.Lstat(local)
	if err != nil || !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return nil, errPiHistory
	}
	return turns, ctx.Err()
}

type piHistoryEntry struct {
	ID, Type  string
	ParentID  *string
	Timestamp time.Time
	Message   piMessage
}

// Like Paseo's providers/pi/transcript.ts, follow the active ancestry through
// structural records (including compaction) instead of splicing sibling forks.
func projectPiBranch(ctx context.Context, c Config, prefix, anchor string, raw []byte) ([]NativeTurn, error) {
	line, raw, ok := bytes.Cut(raw, []byte{'\n'})
	var head struct {
		Type, ID, Cwd string
		Version       int
	}
	if !ok || json.Unmarshal(line, &head) != nil || head.Type != "session" || head.Version != 3 || head.ID != c.NativeID || !samePiPath(head.Cwd, c.Cwd) {
		return nil, errPiHistory
	}
	tree := map[string]*piHistoryEntry{}
	var leaf *piHistoryEntry
	for line := range bytes.Lines(raw) {
		var e piHistoryEntry
		if ctx.Err() != nil || len(tree) >= 65536 || json.Unmarshal(line, &e) != nil || e.Type == "" || e.Type == "session" {
			return nil, errPiHistory
		}
		if e.ID == "" && e.Type == "session_info" {
			continue
		}
		if (!piEntryID.MatchString(e.ID) && !piUUID.MatchString(e.ID)) || tree[e.ID] != nil || (e.ParentID != nil && tree[*e.ParentID] == nil) {
			return nil, errPiHistory
		}
		tree[e.ID] = &e
		leaf = &e
	}
	var branch []*piHistoryEntry
	for leaf != nil && leaf.ID != anchor {
		branch = append(branch, leaf)
		if leaf.ParentID == nil {
			return nil, errPiHistory
		}
		leaf = tree[*leaf.ParentID]
	}
	if leaf == nil || leaf.Type != "message" || leaf.Message.Role != "user" {
		return nil, errPiHistory
	}
	slices.Reverse(branch)
	out := []NativeTurn{{ID: prefix + anchor, Status: "completed"}}
	var row *NativeTurn
	remaining := 4 << 20
	var reply strings.Builder
	for _, e := range branch {
		// An active context edit may replace or remove an earlier message.
		// Never resurrect the old body when the replacement isn't understood.
		if e.Type == "context_edit" {
			return nil, errPiHistory
		}
		if e.Type != "message" {
			continue
		}
		m := e.Message
		if m.Role != "user" && (m.Role != "assistant" || row == nil) {
			continue
		}
		var text string
		if json.Unmarshal(m.Content, &text) != nil {
			var blocks []piBlock
			if json.Unmarshal(m.Content, &blocks) != nil {
				return nil, errPiHistory
			}
			text = piText(blocks)
		}
		remaining -= len(text)
		if remaining < 0 {
			return nil, errPiHistory
		}
		if m.Role == "user" {
			if len(out) >= maxHistoryTurns {
				return nil, errPiHistory
			}
			if row != nil && row.Status == "incomplete" {
				break
			}
			if row != nil {
				row.AssistantText = reply.String()
				reply.Reset()
			}
			out = append(out, NativeTurn{ID: prefix + e.ID, UserText: text, StartedAt: e.Timestamp, Status: "incomplete"})
			row = &out[len(out)-1]
			continue
		}
		if text != "" {
			if reply.Len() != 0 {
				reply.WriteString("\n\n")
			}
			reply.WriteString(text)
		}
		switch m.StopReason {
		case "stop":
			row.Status = "completed"
		case "error":
			row.Status = "failed"
		case "length", "aborted":
			row.Status = "interrupted"
		default:
			row.Status = "incomplete"
		}
	}
	if row != nil {
		row.AssistantText = reply.String()
	}
	return out, ctx.Err()
}
