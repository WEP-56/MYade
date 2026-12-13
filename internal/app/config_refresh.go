package app

import (
	"context"

	"myade/internal/agent"
)

// One result per provider. The catalog is read from a neutral directory;
// retain separate workspace fingerprints to avoid probing on each switch.
type modelProbeState struct {
	cancel         context.CancelFunc
	loading        bool
	problem        string
	catalog        *agent.Catalog
	catalogProject string
	user           [32]byte
	projects       map[string][32]byte
}

func (s modelProbeState) revision(project string) agent.ConfigRevision {
	return agent.ConfigRevision{User: s.user, Project: s.projects[project]}
}

func configChanged(old, now agent.ConfigRevision) bool {
	return (old.User != [32]byte{} && old.User != now.User) ||
		(old.Project != [32]byte{} && old.Project != now.Project)
}

type catalogResult struct {
	revision agent.ConfigRevision
	catalog  *agent.Catalog // nil on a cache hit
	err      error
}

// Only startup and explicit composer actions invoke this worker. No idle
// ticker, watcher or background provider rotation. A second save during
// discovery gets one follow-up within the same deadline, never a retry loop.
func checkCatalog(ctx context.Context, host conversationHost, id, cwd string, cached agent.ConfigRevision) catalogResult {
	if err := ctx.Err(); err != nil {
		return catalogResult{err: err}
	}
	current := host.InspectConfig(id, cwd)
	if cached.User != [32]byte{} && !configChanged(cached, current) {
		return catalogResult{revision: current}
	}
	if err := ctx.Err(); err != nil {
		return catalogResult{err: err}
	}
	cat, err := host.ReadCatalog(ctx, id)
	if ctx.Err() == nil {
		if latest := host.InspectConfig(id, cwd); latest != current && ctx.Err() == nil {
			current = latest
			cat, err = host.ReadCatalog(ctx, id)
		}
	}
	return catalogResult{current, &cat, err}
}
