package agenthost

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"

	"myade/internal/agent"
)

type mcpSettings struct {
	design           DesignMCP
	designGeneration uint64
	managed          func(providerID, cwd string) ([]agent.MCPServer, error)
	managedRevision  func() [32]byte
	checkBuiltIn     func(providerID, cwd string) error
	builtIn          bool
	intelligentUI    bool
	generation       uint64
}

// SetManagedMCP installs the desktop's in-memory snapshot accessors at
// startup. Both callbacks may run concurrently, outside the host lock.
func (h *Host) SetManagedMCP(load func(providerID, cwd string) ([]agent.MCPServer, error), revision func() [32]byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.managed, h.managedRevision = load, revision
}

// SetBuiltInMCPGuard installs a passive collision check before first use.
func (h *Host) SetBuiltInMCPGuard(check func(providerID, cwd string) error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.checkBuiltIn = check
}

func (h *Host) SetMYadeMCP(enabled bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.builtIn == enabled {
		return
	}
	h.builtIn = enabled
	h.generation++
	if !enabled {
		for _, e := range h.entries {
			if e.consult != nil {
				e.consult.cancel()
			}
			if !h.intelligentUI && e.bridge != nil && e.bridge.selection.binding == "" {
				e.bridge.close()
				e.bridge = nil
			}
		}
	}
}

func (h *Host) mcpRevision(r agent.ConfigRevision) agent.ConfigRevision {
	h.mu.Lock()
	revision, generation := h.managedRevision, h.generation
	h.mu.Unlock()
	if revision == nil && generation == 0 {
		return r
	}
	hash := sha256.New()
	hash.Write(r.User[:])
	if revision != nil {
		digest := revision()
		hash.Write(digest[:])
	}
	hash.Write(binary.BigEndian.AppendUint64(nil, generation))
	copy(r.User[:], hash.Sum(nil))
	return r
}

func (h *Host) appendManaged(id string, cfg *agent.Config) error {
	h.mu.Lock()
	load := h.managed
	h.mu.Unlock()
	if load == nil {
		return nil
	}
	managed, err := load(id, cfg.Cwd)
	if err != nil {
		return err
	}
	used := make(map[string]bool)
	for _, server := range cfg.MCP {
		used[strings.ToLower(server.Name)] = true
	}
	for _, server := range managed {
		key := strings.ToLower(server.Name)
		if used[key] || key == "myade" || key == "" {
			return fmt.Errorf("MCP 名称冲突或保留：%s", server.Name)
		}
		used[key] = true
		cfg.MCP = append(cfg.MCP, server)
	}
	return nil
}

// SetIntelligentUI is independent of the more privileged subagent switch.
func (h *Host) SetIntelligentUI(enabled bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.intelligentUI == enabled {
		return
	}
	h.intelligentUI = enabled
	h.generation++
	if !enabled {
		for _, e := range h.entries {
			e.uiTurn = nil
			if !h.builtIn && e.bridge != nil && e.bridge.selection.binding == "" {
				e.bridge.close()
				e.bridge = nil
			}
		}
	}
}
