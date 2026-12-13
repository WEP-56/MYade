package agenthost

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"myade/internal/agent"
	"myade/internal/data"
)

var errHistoryUnavailable = errors.New("无法确认原生历史记录")

// ReadNativeHistory runs on the selection worker. Like Paseo's history-only
// resume, this never touches the interactive writer or registers tools.
func (h *Host) ReadNativeHistory(ctx context.Context, b data.NativeBinding) ([]agent.NativeTurn, error) {
	if h.unavailable(b.Provider) {
		return nil, errAgentDisabled
	}
	read := agent.HistoryReader(b.Provider)
	if read == nil || strings.TrimSpace(b.ID) == "" || strings.TrimSpace(b.TurnID) == "" {
		return nil, errHistoryUnavailable
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(b.Cwd) || filepath.Clean(b.Cwd) != b.Cwd {
		return nil, errHistoryUnavailable
	}
	if st, err := os.Stat(b.Cwd); err != nil || !st.IsDir() {
		return nil, errHistoryUnavailable
	}
	revision := h.InspectConfig(b.Provider, b.Cwd)
	cfg := agent.Config{NativeID: b.ID, Cwd: b.Cwd}
	// Offline readers should not require an installed CLI or inherit MCP
	// settings. Only the protocol-backed readers need a resolved executable.
	if b.Provider == agent.Codex || b.Provider == agent.OpenCode {
		executable, err := agent.Resolve(b.Provider)
		if err != nil {
			return nil, errHistoryUnavailable
		}
		cfg.Executable = executable
	}
	rows, err := read(ctx, cfg, b.TurnID)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if h.InspectConfig(b.Provider, b.Cwd) != revision {
		return nil, errHistoryUnavailable
	}
	return rows, nil
}
