package agenthost

import (
	"context"
	"maps"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"myade/internal/agent"
	"myade/internal/workspace"
)

type turnCapture struct {
	root                    string
	mu                      sync.Mutex
	paths                   map[string]bool
	edit, command, reported bool
}

// Never open a path supplied by an agent. Use it solely to narrow independent
// local observations to the files that an edit tool actually reported.
func (c *turnCapture) activity(a *agent.Activity) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch a.Kind {
	case "edit":
		c.edit = true
	case "command":
		c.command = true
	}
	for _, path := range a.EditPaths {
		if path != "" {
			c.reported = true
		}
		if path == "" || len(c.paths) > 1024 {
			continue
		}
		if filepath.IsAbs(path) {
			var err error
			path, err = filepath.Rel(c.root, path)
			if err != nil {
				continue
			}
		}
		if filepath.IsLocal(path) {
			c.paths[turnPath(path)] = true
		}
	}
}

func turnPath(path string) string {
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	return filepath.ToSlash(filepath.Clean(path))
}

// Keep the snapshot bracket entirely inside the host reservation. In
// particular the next queued prompt cannot race the previous comparison.
func (h *Host) observeChanges(ctx context.Context, r TurnRequest, sink agent.Sink) (agent.Sink, func()) {
	root, err := filepath.EvalSymlinks(r.Cwd)
	if err != nil {
		return sink, func() {}
	}
	c := &turnCapture{root: root, paths: map[string]bool{}}
	h.mu.Lock()
	if h.captures == nil {
		h.captures = map[*turnCapture]bool{}
	}
	h.captures[c] = true
	for other := range h.captures {
		if other == c {
			continue
		}
		a, b := strings.ToLower(other.root)+string(filepath.Separator), strings.ToLower(root)+string(filepath.Separator)
		if strings.HasPrefix(a, b) || strings.HasPrefix(b, a) {
			h.captures[other], h.captures[c] = false, false
		}
	}
	eligible := h.captures[c]
	h.mu.Unlock()
	var before *workspace.TurnBaseline
	if eligible {
		before = workspace.CaptureTurn(ctx, root)
	}
	observe := func(e agent.Event) {
		if e.Activity != nil {
			c.activity(e.Activity)
		}
		if sink != nil {
			sink(e)
		}
	}
	complete := func() {
		h.mu.Lock()
		compare := h.captures[c]
		h.mu.Unlock()
		var diff *workspace.TurnDiff
		if compare && before != nil && ctx.Err() == nil {
			c.mu.Lock()
			edit, command, reported, paths := c.edit, c.command, c.reported, maps.Clone(c.paths)
			c.mu.Unlock()
			if edit || command {
				diff = before.Compare(ctx, func(name string) bool { return command || !reported || paths[turnPath(name)] })
			}
		}
		h.mu.Lock()
		valid := h.captures[c] && !h.closed
		delete(h.captures, c)
		h.mu.Unlock()
		if diff != nil && valid && ctx.Err() == nil {
			r.Diff(diff)
		}
	}
	return observe, complete
}
