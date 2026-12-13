package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"myade/internal/agent"
)

// Only deserialize workspace keys, not MCP, account or conversation fields.
func readWorkspaceIndex(path string, out any) error {
	const max = 4 << 20
	before, err := localWorkspaceInfo(path, false)
	if err != nil {
		return err
	}
	if before.Size() > max {
		return errWorkspaceSource
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !os.SameFile(before, st) {
		return errWorkspaceSource
	}
	raw, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || len(raw) > max {
		return errWorkspaceSource
	}
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	if filepath.Ext(path) == ".toml" {
		return toml.Unmarshal(raw, out)
	}
	return json.Unmarshal(raw, out)
}

func workspaceIndex(ctx context.Context, home, id string) ([]string, error) {
	var projects struct {
		Projects map[string]struct{} `toml:"projects" json:"projects"`
	}
	switch id {
	case agent.Codex:
		dir := workspaceRoot("CODEX_HOME", filepath.Join(home, ".codex"))
		var desktop struct {
			Roots []string `json:"electron-saved-workspace-roots"`
		}
		var issue error
		if err := readWorkspaceIndex(filepath.Join(dir, ".codex-global-state.json"), &desktop); err != nil && !os.IsNotExist(err) {
			issue = errWorkspaceSource
			desktop.Roots = nil
		}
		if err := readWorkspaceIndex(filepath.Join(dir, "config.toml"), &projects); err != nil && !os.IsNotExist(err) {
			issue = errWorkspaceSource
			projects.Projects = nil
		}
		return append(desktop.Roots, slices.Sorted(maps.Keys(projects.Projects))...), issue
	case agent.Claude:
		file := filepath.Join(workspaceRoot("CLAUDE_CONFIG_DIR", home), ".claude.json")
		if err := readWorkspaceIndex(file, &projects); err != nil {
			return nil, err
		}
		return slices.Sorted(maps.Keys(projects.Projects)), nil
	case agent.Pi:
		base := workspaceRoot("PI_CODING_AGENT_DIR", filepath.Join(home, ".pi", "agent"))
		root := os.Getenv("PI_CODING_AGENT_SESSION_DIR")
		if root == "" {
			var settings struct{ SessionDir string }
			if err := readWorkspaceIndex(filepath.Join(base, "settings.json"), &settings); err != nil && !os.IsNotExist(err) {
				return nil, err
			}
			root = settings.SessionDir
		}
		if root == "" {
			root = filepath.Join(base, "sessions")
		}
		if strings.HasPrefix(root, "~/") {
			root = filepath.Join(home, root[2:])
		}
		return piWorkspaceHeaders(ctx, filepath.Clean(root))
	}
	return nil, errWorkspaceSource
}

// Paseo's pi/session-descriptor.ts uses the JSONL session header's cwd.
// Keep discovery shallower: only the fixed session root and Pi's first
// --encoded-directory-- layer, no recursive walk or prompt/tail parsing.
func piWorkspaceHeaders(ctx context.Context, root string) ([]string, error) {
	var paths []string
	seen := map[string]bool{}
	remaining := 256
	entriesLeft := 1024
	var issue error
	var visit func(string, int)
	visit = func(dir string, depth int) {
		if _, err := localWorkspaceInfo(dir, true); err != nil {
			if !os.IsNotExist(err) {
				issue = errWorkspaceSource
			}
			return
		}
		d, err := os.Open(dir)
		if err != nil {
			issue = errWorkspaceSource
			return
		}
		entries, err := d.ReadDir(min(entriesLeft, 256) + 1)
		d.Close()
		if err != nil && err != io.EOF {
			issue = errWorkspaceSource
			return
		}
		if len(entries) > min(entriesLeft, 256) {
			issue = errWorkspaceSource
			entries = entries[:min(entriesLeft, 256)]
		}
		entriesLeft -= len(entries)
		for _, e := range entries {
			if ctx.Err() != nil || remaining <= 0 || len(paths) > workspaceSourceLimit {
				issue = errWorkspaceSource
				return
			}
			path := filepath.Join(dir, e.Name())
			if e.IsDir() && depth == 0 && strings.HasPrefix(e.Name(), "--") && strings.HasSuffix(e.Name(), "--") {
				if entriesLeft == 0 {
					issue = errWorkspaceSource
					continue
				}
				visit(path, 1)
				continue
			}
			if !e.Type().IsRegular() || filepath.Ext(path) != ".jsonl" {
				continue
			}
			remaining--
			cwd := piWorkspaceHeader(path)
			if cwd == "" {
				continue
			}
			if !seen[cwd] {
				seen[cwd] = true
				paths = append(paths, cwd)
			}
			if depth == 1 {
				return
			}
		}
	}
	visit(root, 0)
	return paths, issue
}

func piWorkspaceHeader(path string) string {
	st, err := localWorkspaceInfo(path, false)
	if err != nil {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	if live, err := f.Stat(); err != nil || !os.SameFile(st, live) {
		return ""
	}
	header, err := bufio.NewReaderSize(f, 8192).ReadSlice('\n')
	var first struct{ Type, Cwd string }
	if (err != nil && err != io.EOF) || json.Unmarshal(header, &first) != nil || first.Type != "session" {
		return ""
	}
	return first.Cwd
}
