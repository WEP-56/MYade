package agent

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

func (m MCPServer) validate() error {
	switch m.Type {
	case "", "stdio":
		if strings.TrimSpace(m.Command) == "" || m.URL != "" || len(m.Headers) != 0 {
			return errors.New("本地 MCP 需要 command，不能同时设置远程连接")
		}
	case "http", "sse":
		u, err := url.Parse(m.URL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.Fragment != "" || m.Command != "" || len(m.Args) != 0 || len(m.Env) != 0 {
			return errors.New("远程 MCP 需要有效的 HTTP(S) URL，不能同时设置本地命令")
		}
	default:
		return errors.New("未知的 MCP 传输方式")
	}
	return nil
}

func unsupportedMCP(name, provider, transport string) error {
	return fmt.Errorf("%s 当前未提供 %s MCP：%s。请在 MCP 配置中调整目标或传输方式", provider, strings.ToUpper(transport), name)
}

func codexMCPEntry(m MCPServer) map[string]any {
	if m.Type == "http" {
		entry := map[string]any{"url": m.URL}
		if len(m.Headers) > 0 {
			entry["http_headers"] = m.Headers
		}
		return entry
	}
	entry := map[string]any{"command": m.Command, "args": append([]string{}, m.Args...)}
	if m.Name == "myade" && m.DirectTools {
		// Codex 0.179 supports a per-server exposure policy. Do not turn off
		// deferred tool loading for the user's other MCP servers.
		entry["omit_tools_from"] = []string{"deferred", "code_mode"}
		// A local display/catalog operation is not a shell, filesystem or
		// delegation action. Only these two non-executing tools are admitted;
		// the collaboration/design tools retain their independent approval gates.
		entry["tools"] = map[string]any{
			"render_ui":      map[string]string{"approval_mode": "approve"},
			"get_ui_catalog": map[string]string{"approval_mode": "approve"},
		}
	}
	if len(m.Env) > 0 {
		entry["env"] = m.Env
	}
	return entry
}

func openCodeMCPEntry(m MCPServer, cwd string) map[string]any {
	if m.Type == "http" {
		entry := map[string]any{"type": "remote", "url": m.URL, "enabled": true}
		if len(m.Headers) > 0 {
			entry["headers"] = m.Headers
		}
		return entry
	}
	entry := map[string]any{"type": "local", "command": append([]string{m.Command}, m.Args...), "cwd": cwd}
	// OpenCode 2.5 defaults MCP servers to Code Mode. Keep only the
	// reserved desktop bridge on the native tool list.
	if m.Name == "myade" {
		entry["codemode"] = false
	}
	if m.Env != nil {
		entry["environment"] = m.Env
	}
	return entry
}

func acpMCPEntry(m MCPServer) map[string]any {
	if m.Type == "http" || m.Type == "sse" {
		return map[string]any{"name": m.Name, "type": m.Type, "url": m.URL, "headers": mcpNameValues(m.Headers, true)}
	}
	return map[string]any{"name": m.Name, "command": m.Command, "args": append([]string{}, m.Args...), "env": mcpNameValues(m.Env, false)}
}

func mcpNameValues(values map[string]string, canonical bool) []map[string]string {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	slices.Sort(names)
	items := make([]map[string]string, 0, len(names))
	for _, key := range names {
		name := key
		if canonical {
			name = http.CanonicalHeaderKey(key)
		}
		items = append(items, map[string]string{"name": name, "value": values[key]})
	}
	return items
}
