package app

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"myade/internal/agent"
	"myade/internal/agenthost"
	"myade/internal/extensions"
)

func (a *App) extensionStoreDir() string {
	if a.local == nil {
		return ""
	}
	return filepath.Dir(a.local.path)
}

func configureMCPLibrary(host *agenthost.Host, dir string) {
	host.SetBuiltInMCPGuard(func(providerID, cwd string) error {
		return extensions.CheckNativeMCP(cwd, providerID, "myade")
	})
	host.SetManagedMCP(func(providerID, cwd string) ([]agent.MCPServer, error) {
		entries, err := extensions.ActiveMCP(dir, cwd, providerID)
		if err != nil {
			return nil, err
		}
		servers := make([]agent.MCPServer, 0, len(entries))
		for _, m := range entries {
			servers = append(servers, agent.MCPServer{
				Name: m.Name, Type: m.Type, Command: m.Command, Args: m.Args,
				Env: m.Env, URL: m.URL, Headers: m.Headers,
			})
		}
		return servers, nil
	}, func() [32]byte {
		// Check one file only and only when the host already checks provider
		// config. No watchers and no serialized credentials in the fingerprint.
		info, err := os.Lstat(extensions.MCPPath(dir))
		if err != nil || !info.Mode().IsRegular() {
			return [32]byte{}
		}
		return sha256.Sum256(fmt.Appendf(nil, "%d:%d", info.ModTime().UnixNano(), info.Size()))
	})
}

func (a *App) builtInMCPEnabled() bool {
	return a.extensions.Peek().BuiltInMCP
}

func (a *App) setBuiltInMCP(enabled bool) error {
	host, ok := a.host.(*agenthost.Host)
	if !ok || a.local == nil || a.local.preferences == "" {
		return errors.New("当前窗口不能启用 MYade 内置 MCP")
	}
	old := a.extensions.Peek()
	if old.BuiltInMCP == enabled {
		return nil
	}
	updated := old
	updated.BuiltInMCP = enabled
	a.extensions.Set(updated)
	if !enabled {
		// Revoking should take effect immediately, even if disk is unavailable.
		host.SetMYadeMCP(false)
	}
	if err := a.FlushPreferences(); err != nil {
		if enabled {
			a.extensions.Set(old)
		}
		return fmt.Errorf("保存 MYade 内置 MCP 设置失败：%w", err)
	}
	if enabled {
		host.SetMYadeMCP(true)
	}
	return nil
}

func (a *App) intelligentUIEnabled() bool { return a.extensions.Peek().IntelligentUI }

func (a *App) setIntelligentUI(enabled bool) error {
	host, ok := a.host.(*agenthost.Host)
	if !ok || a.local == nil || a.local.preferences == "" {
		return errors.New("当前窗口无法配置 Intelligent UI")
	}
	old := a.extensions.Peek()
	if old.IntelligentUI == enabled {
		return nil
	}
	next := old
	next.IntelligentUI = enabled
	a.extensions.Set(next)
	if !enabled {
		host.SetIntelligentUI(false)
	}
	if err := a.FlushPreferences(); err != nil {
		if enabled {
			a.extensions.Set(old)
		}
		return err
	}
	if enabled {
		host.SetIntelligentUI(true)
	}
	return nil
}
