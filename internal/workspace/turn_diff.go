package workspace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// A TurnDiff is an immutable display snapshot, not a staging or restore target.
// Persist only bounded, context-free hunks, not the working baselines.
type TurnDiff struct {
	Files   []TurnFile
	Partial bool `json:",omitempty"`
}
type TurnFile struct {
	Path           string
	Added, Deleted int
	Code           string `json:",omitempty"`
	Truncated      bool   `json:",omitempty"`
}

const (
	maxTurnFile    = 512 << 10
	maxTurnText    = 8 << 20
	maxTurnFiles   = 64
	maxTurnPreview = 64 << 10
)

// Clean files only need the index object ID. A modified or untracked file
// needs actual text: diffing against HEAD would include the user's own work.
type turnFileState struct {
	oid, text string
	skipped   bool
}
type TurnBaseline struct {
	root  string
	files map[string]turnFileState
}

type limitedOutput struct {
	overflow bool
	buf      bytes.Buffer
	max      int
}

func (b *limitedOutput) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > b.max {
		b.overflow = true
		return 0, io.ErrShortWrite
	}
	return b.buf.Write(p)
}

// Always use the same hidden Git process as the Changes panel. Bound output
// as well as elapsed time, including for large repos and partial clones.
func turnGit(ctx context.Context, root string, limit int, args ...string) ([]byte, error) {
	out := &limitedOutput{max: limit}
	cmd := gitCommand(ctx, root, append([]string{"-c", "core.fsmonitor=false"}, args...)...)
	cmd.Env = append(cmd.Env, "GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0")
	cmd.Stdout = out
	cmd.WaitDelay = 100 * time.Millisecond
	err := cmd.Run()
	var exit *exec.ExitError
	if args[0] == "diff" && errors.As(err, &exit) && exit.ExitCode() == 1 {
		err = nil
	}
	if err != nil || ctx.Err() != nil || out.overflow {
		return nil, errors.New("无法读取本轮变更")
	}
	return out.buf.Bytes(), nil
}

func turnName(path string) bool {
	if len(path) > 768 || !filepath.IsLocal(path) {
		return false
	}
	for part := range strings.SplitSeq(path, "/") {
		if !referenceName(part) {
			return false
		}
	}
	return true
}

func turnText(b []byte) turnFileState {
	if bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b) {
		return turnFileState{skipped: true}
	}
	return turnFileState{text: strings.ReplaceAll(string(b), "\r\n", "\n")}
}

func readTurnFile(r *os.Root, name string, left *int) (turnFileState, bool) {
	skipped := turnFileState{skipped: true}
	// Reject aliases inside the selected folder too: an indexed directory
	// may have been replaced with a link since Git enumerated its paths.
	for i, c := range name {
		if c != '/' {
			continue
		}
		info, err := r.Lstat(name[:i])
		if errors.Is(err, os.ErrNotExist) {
			return turnFileState{}, false
		}
		if err != nil || !info.IsDir() || referenceExcluded(info) {
			return skipped, true
		}
	}
	info, err := r.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return turnFileState{}, false
	}
	if err != nil || !info.Mode().IsRegular() || referenceExcluded(info) || info.Size() > int64(min(*left, maxTurnFile)) {
		return skipped, true
	}
	f, err := r.Open(name)
	if err != nil {
		return skipped, true
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, info.Size()+1))
	if err != nil || int64(len(b)) != info.Size() {
		return skipped, true
	}
	*left -= len(b)
	return turnText(b), true
}

// CaptureTurn runs only on a host worker at a prompt boundary. ls-files
// reports paths relative to the selected folder, even in nested workspaces.
func CaptureTurn(ctx context.Context, root string) *TurnBaseline {
	ctx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	defer cancel()
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil
	}
	defer r.Close()
	raw, err := turnGit(ctx, root, 4<<20, "ls-files", "-t", "-z", "--cached", "--stage", "--modified", "--others", "--exclude-standard")
	if err != nil {
		return nil
	}
	files := make(map[string]turnFileState)
	left := maxTurnText
	for line := range strings.SplitSeq(string(raw), "\x00") {
		if ctx.Err() != nil || len(files) > 40000 {
			return nil
		}
		if len(line) < 3 {
			continue
		}
		tag, name := line[0], line[2:]
		var oid string
		if tag != '?' {
			meta, path, ok := strings.Cut(name, "\t")
			fields := strings.Fields(meta)
			if !ok || len(fields) != 3 {
				return nil
			}
			name, oid = path, fields[1]
			if fields[2] != "0" || !strings.HasPrefix(fields[0], "100") {
				files[name] = turnFileState{skipped: true}
				continue
			}
		}
		if !turnName(name) {
			continue
		}
		switch tag {
		case 'H':
			files[name] = turnFileState{oid: oid}
		case 'C', '?':
			// C follows H for the same path. Missing means already deleted.
			if f, ok := readTurnFile(r, name, &left); ok {
				files[name] = f
			} else {
				delete(files, name)
			}
		default:
			files[name] = turnFileState{skipped: true}
		}
	}
	return &TurnBaseline{root, files}
}

func (b *TurnBaseline) Compare(ctx context.Context, include func(string) bool) *TurnDiff {
	if b == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()
	after := CaptureTurn(ctx, b.root)
	if after == nil {
		return nil
	}
	var names []string
	for name, old := range b.files {
		if f, ok := after.files[name]; !ok || old != f {
			names = append(names, name)
		}
	}
	for name := range after.files {
		if _, ok := b.files[name]; !ok {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	root, err := os.OpenRoot(b.root)
	if err != nil {
		return nil
	}
	defer root.Close()
	slices.Sort(names)
	diff := &TurnDiff{}
	left := maxTurnText
	// Synthetic file names keep user paths out of git arguments and diff
	// headers. No index changes, object writes, stashes or worktree writes.
	tmp, err := os.MkdirTemp("", "myade-turn-")
	if err != nil {
		return nil
	}
	defer os.RemoveAll(tmp)
	if os.Mkdir(filepath.Join(tmp, "old"), 0700) != nil || os.Mkdir(filepath.Join(tmp, "new"), 0700) != nil {
		return nil
	}
	for _, name := range names {
		if include != nil && !include(name) {
			continue
		}
		if len(diff.Files) >= maxTurnFiles || left <= 0 || ctx.Err() != nil {
			diff.Partial = true
			break
		}
		old := b.files[name]
		new, exists := after.files[name]
		if !exists {
			// No longer tracked or newly ignored is not the same as deleted.
			if _, err := root.Lstat(name); !errors.Is(err, os.ErrNotExist) {
				continue
			}
		}
		if old.skipped || new.skipped {
			diff.Partial = true
			continue
		}
		for _, f := range []*turnFileState{&old, &new} {
			if f.oid != "" {
				blob, err := turnGit(ctx, b.root, min(maxTurnFile, left), "cat-file", "blob", f.oid)
				if err != nil {
					f.skipped = true
					break
				}
				*f = turnText(blob)
			}
			left -= len(f.text)
		}
		if old.skipped || new.skipped || left < 0 {
			diff.Partial = true
			continue
		}
		if old.text == new.text {
			continue
		}
		id := strconv.Itoa(len(diff.Files))
		if os.WriteFile(filepath.Join(tmp, "old", id), []byte(old.text), 0600) != nil ||
			os.WriteFile(filepath.Join(tmp, "new", id), []byte(new.text), 0600) != nil {
			return nil
		}
		diff.Files = append(diff.Files, TurnFile{Path: name})
	}
	if len(diff.Files) == 0 {
		return nil
	}
	patch, err := turnGit(ctx, tmp, 3*maxTurnText, "diff", "--no-index", "--no-ext-diff", "--no-textconv", "--no-color", "--no-prefix", "--no-renames", "--text", "-U0", "old", "new")
	if err != nil {
		return nil
	}
	return parseTurnPatch(diff, patch)
}

func parseTurnPatch(diff *TurnDiff, patch []byte) *TurnDiff {
	var file *TurnFile
	var code strings.Builder
	lines, budget := 0, maxTurnPreview
	for line := range strings.SplitSeq(string(patch), "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			var i int
			if _, err := fmt.Sscanf(line, "diff --git old/%d ", &i); err != nil || i < 0 || i >= len(diff.Files) {
				return nil
			}
			code.Reset()
			lines = 0
			file = &diff.Files[i]
			continue
		}
		if file == nil || line == "" {
			continue
		}
		if strings.HasPrefix(line, "@@ ") {
			// Drop Git's optional function context after the hunk header.
			if h, _, ok := strings.Cut(line, " @@"); ok {
				line = h + " @@"
			}
		} else if lines == 0 {
			continue
		} else if line[0] == '+' {
			file.Added++
		} else if line[0] == '-' {
			file.Deleted++
		}
		lines++
		if file.Truncated || lines > 240 || len(line)+1 > budget || len(line) > 2048 {
			file.Truncated = true
			continue
		}
		budget -= len(line) + 1
		code.WriteString(line)
		code.WriteByte('\n')
		file.Code = code.String()
	}
	for _, f := range diff.Files {
		if f.Added+f.Deleted == 0 {
			return nil
		}
	}
	return diff
}
