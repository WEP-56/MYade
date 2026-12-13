package extensions

import (
	"maps"
	"slices"
)

// SameDefinition compares public previews without exposing the underlying
// parameters to the UI. Identical display text alone cannot establish that
// two servers use the same credentials, arguments or remote endpoint.
func (e MCPEntry) SameDefinition(other MCPEntry) bool {
	if e.Issue != "" || other.Issue != "" || e.Name != other.Name || mcpScope(e.Project) != mcpScope(other.Project) {
		return false
	}
	if e.private != nil {
		e = *e.private
	}
	if other.private != nil {
		other = *other.private
	}
	return e.Type == other.Type && e.Command == other.Command && e.URL == other.URL &&
		slices.Equal(e.Args, other.Args) && slices.Equal(e.EnvVars, other.EnvVars) &&
		maps.Equal(e.Env, other.Env) && maps.Equal(e.Headers, other.Headers)
}
