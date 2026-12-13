package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"myade/internal/agent"
	"myade/internal/data"
)

type workspaceCandidate struct {
	Name, Path string
	Agents     []string
}
type workspaceDiscovery struct {
	Rows  []workspaceCandidate
	Notes map[string]string
	files map[string]os.FileInfo
}

const workspaceSourceLimit = 128

var errWorkspaceSource = errors.New("目录索引不可用")

// Discovery metadata can name obsolete, network or redirected paths. Validate
// each component before touching the next one, including on the final click.
func localWorkspaceInfo(path string, dir bool) (os.FileInfo, error) {
	if !workspaceLocalPath(path) || len(path) > 4096 || !localWorkspaceVolume(path) {
		return nil, errWorkspaceSource
	}
	var parts []string
	for p := path; filepath.Dir(p) != p; p = filepath.Dir(p) {
		if len(parts) >= 48 {
			return nil, errWorkspaceSource
		}
		parts = append(parts, p)
	}
	if len(parts) == 0 {
		return nil, errWorkspaceSource
	}
	var st os.FileInfo
	for i, p := range slices.Backward(parts) {
		var err error
		st, err = os.Lstat(p)
		if err != nil {
			return nil, err
		}
		if workspaceRedirect(st) || st.IsDir() != (i > 0 || dir) || (!st.IsDir() && !st.Mode().IsRegular()) {
			return nil, errWorkspaceSource
		}
	}
	// Windows resolves os.Lstat file IDs lazily. Snapshot now, not when
	// the user clicks Finish after a directory may have been replaced.
	if runtime.GOOS == "windows" && !os.SameFile(st, st) {
		return nil, errWorkspaceSource
	}
	return st, nil
}

func workspacePathKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}
func workspaceRoot(key, fallback string) string {
	if p := os.Getenv(key); p != "" {
		return filepath.Clean(p)
	}
	return fallback
}

// Run only for the active wizard page, with a snapshot of enabled providers
// and sidebar projects. Never execute an agent, load plug-ins or import chats.
func discoverWorkspaces(ctx context.Context, enabled map[string]bool, existing []data.Project) workspaceDiscovery {
	d := workspaceDiscovery{Notes: map[string]string{}, files: map[string]os.FileInfo{}}
	home, err := os.UserHomeDir()
	if err != nil || !workspaceLocalPath(home) {
		return d
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	found := map[string][]string{}
	for _, id := range []string{agent.Codex, agent.Claude, agent.Pi} {
		if !enabled[id] || ctx.Err() != nil {
			continue
		}
		paths, err := workspaceIndex(ctx, home, id)
		if err != nil && !os.IsNotExist(err) {
			d.Notes[id] = "部分目录索引不可用，可手动添加"
		}
		found[id] = paths
	}
	if ctx.Err() == nil {
		workspaceDatabases(ctx, home, enabled, found, d.Notes)
	}
	byKey := map[string]int{}
	for _, p := range existing {
		if !p.Hidden {
			byKey[workspacePathKey(p.Path)] = -1
		}
	}
	for _, id := range []string{agent.Codex, agent.Claude, agent.Pi, agent.OpenCode, agent.Antigravity} {
		if !enabled[id] {
			continue
		}
		if len(found[id]) > workspaceSourceLimit {
			d.Notes[id] = "仅检查前 128 个候选目录"
		}
		for _, raw := range found[id][:min(len(found[id]), workspaceSourceLimit)] {
			if ctx.Err() != nil {
				d.Notes[id] = "检查已超时，可手动添加"
				break
			}
			if len(raw) > 4096 || strings.HasPrefix(filepath.ToSlash(raw), "//") || strings.Contains("/"+filepath.ToSlash(raw)+"/", "/../") {
				continue
			}
			path := filepath.Clean(raw)
			key := workspacePathKey(path)
			if i, ok := byKey[key]; ok {
				if i >= 0 && !slices.Contains(d.Rows[i].Agents, id) {
					d.Rows[i].Agents = append(d.Rows[i].Agents, id)
				}
				continue
			}
			if len(d.Rows) >= workspaceSourceLimit {
				d.Notes[id] = "最多显示 128 个目录，也可手动添加"
				continue
			}
			info, err := localWorkspaceInfo(path, true)
			if err != nil {
				continue
			}
			byKey[key] = len(d.Rows)
			d.files[path] = info
			d.Rows = append(d.Rows, workspaceCandidate{Name: filepath.Base(path), Path: path, Agents: []string{id}})
		}
	}
	slices.SortFunc(d.Rows, func(a, b workspaceCandidate) int {
		if n := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); n != 0 {
			return n
		}
		return strings.Compare(a.Path, b.Path)
	})
	return d
}

// Only the explicit intersection of a verified result, current enabled
// providers and checked paths may enter the sidebar. Never change selection.
func (a *App) importDiscoveredWorkspaces(result workspaceDiscovery, selected, enabled map[string]bool) (added, skipped int) {
	known := map[string]int{}
	for i, p := range a.projects {
		known[workspacePathKey(p.Path)] = i
	}
	for _, row := range result.Rows {
		if !selected[row.Path] {
			continue
		}
		info := result.files[row.Path]
		if info == nil || !slices.ContainsFunc(row.Agents, func(id string) bool { return enabled[id] }) {
			skipped++
			continue
		}
		current, err := localWorkspaceInfo(row.Path, true)
		if err != nil || !os.SameFile(info, current) {
			skipped++
			continue
		}
		key := workspacePathKey(row.Path)
		i, ok := known[key]
		if ok && !a.projects[i].Hidden {
			skipped++
			continue
		}
		if !ok {
			i = -1
			known[key] = len(a.projects)
		}
		a.addValidatedProject(filepath.Base(row.Path), row.Path, i, false)
		added++
	}
	if added > 0 {
		a.bump(a.projRev)
		a.saveLocal()
	}
	return
}
