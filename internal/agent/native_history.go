package agent

import (
	"context"
	"time"
)

// NativeTurn contains display data only. Never infer per-turn charges from
// cumulative thread counters or restore actionable requests from history.
type NativeTurn struct {
	ID, UserText, AssistantText, Status string
	StartedAt                           time.Time
	Usage                               Usage
	Media                               []*Media
}

// The exact requested anchor must be the first row; newer turns follow it in
// chronological order. A provider without a side-effect-free read has no reader.
func HistoryReader(provider string) func(context.Context, Config, string) ([]NativeTurn, error) {
	switch provider {
	case Codex:
		return ReadCodexHistory
	case Claude:
		return ReadClaudeHistory
	case Pi:
		return ReadPiHistory
	case OpenCode:
		return ReadOpenCodeHistory
	default:
		return nil
	}
}
