package extensions

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"
	"github.com/tidwall/jsonc"
)

type mcpObject = map[string]any

// Match the common layouts accepted by Kettu's marketplace, including Codex
// TOML tables and OpenCode's command arrays. Never include source values (which
// can contain credentials) in parser errors or warnings.
func mcpDecode(data []byte, isToml bool) (any, error) {
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}))
	if !utf8.Valid(data) || len(data) == 0 || len(data) > mcpLimit {
		return nil, errors.New("MCP 配置须为非空 UTF-8 文本，最大 2 MiB")
	}
	var value any
	if isToml {
		var doc mcpObject
		if toml.Unmarshal(data, &doc) != nil {
			return nil, errors.New("无法解析 TOML 配置")
		}
		// Normalize TOML arrays of tables to the same representation as JSON.
		b, err := json.Marshal(doc)
		if err != nil {
			return nil, errors.New("TOML 含有不支持的值")
		}
		data = b
	} else {
		data = jsonc.ToJSON(data)
	}
	if json.Unmarshal(data, &value) != nil {
		return nil, errors.New("无法解析 MCP 配置，请检查 JSON、JSONC 或 Codex TOML")
	}
	return value, nil
}

func mcpNamed(raw any) (mcpObject, error) {
	if doc, ok := raw.(mcpObject); ok {
		return doc, nil
	}
	if list, ok := raw.([]any); ok {
		out := mcpObject{}
		for _, v := range list {
			obj, _ := v.(mcpObject)
			name, _ := obj["name"].(string)
			if name == "" || out[name] != nil {
				return nil, errors.New("MCP 数组每项必须包含不重复的 name")
			}
			out[name] = obj
		}
		return out, nil
	}
	return nil, errors.New("需要 MCP 服务器列表")
}

// Do not guess that arbitrary top-level properties of a native config
// (particularly ~/.claude.json) describe MCP servers.
func mcpTable(doc mcpObject) (mcpObject, error) {
	for _, key := range []string{"mcpServers", "mcp_servers", "servers", "mcp", "context_servers"} {
		if v, ok := doc[key]; ok {
			if obj, ok := v.(mcpObject); ok && key == "mcp" && obj["servers"] != nil {
				if server, _ := obj["servers"].(mcpObject); server["command"] == nil && server["url"] == nil {
					v = obj["servers"]
				}
			}
			return mcpNamed(v)
		}
	}
	return nil, nil
}

// ParseMCP imports a named definition, a list, a name-to-spec map or a
// provider's configuration block. Target providers and scope must be chosen
// separately and are never accepted from the pasted document.
func ParseMCP(raw string) ([]MCPEntry, error) {
	if len(raw) > mcpLimit {
		return nil, errors.New("MCP 配置最大 2 MiB")
	}
	value, err := mcpDecode([]byte(raw), false)
	if err != nil {
		if !strings.Contains(raw, "mcp_servers") {
			return nil, err
		}
		value, err = mcpDecode([]byte(raw), true)
		if err != nil {
			return nil, err
		}
	}
	var table mcpObject
	if doc, ok := value.(mcpObject); ok {
		if name, ok := doc["name"].(string); ok {
			table = mcpObject{name: doc}
		} else if doc["command"] != nil || doc["url"] != nil {
			return nil, errors.New("单个 MCP 配置须包含 name")
		} else {
			table, err = mcpTable(doc)
			if table == nil && err == nil {
				table = doc
			}
		}
	} else {
		table, err = mcpNamed(value)
	}
	if err != nil {
		return nil, err
	}
	if len(table) == 0 || len(table) > mcpMaxServers {
		return nil, errors.New("需要 1–512 个 MCP 服务器配置")
	}
	entries := make([]MCPEntry, 0, len(table))
	seen := map[string]bool{}
	for n, name := range slices.Sorted(maps.Keys(table)) {
		key := strings.ToLower(name)
		if seen[key] {
			return nil, errors.New("MCP 名称重复")
		}
		seen[key] = true
		e, err := mcpParseServer(name, table[name])
		if err != nil {
			return nil, fmt.Errorf("第 %d 项：%w", n+1, err)
		}
		entries = append(entries, e)
	}
	return entries, nil
}

var (
	mcpMalformed   = errors.New("MCP 参数无效，命令、参数、环境变量和请求头应为字符串")
	mcpDisabled    = errors.New("原生配置中已停用该 MCP")
	mcpUnsupported = errors.New("配置包含尚不支持的选项，未自动简化；请检查工作目录、认证和工具权限等设置")
)

func mcpParseServer(name string, raw any) (MCPEntry, error) {
	v, ok := raw.(mcpObject)
	if !ok {
		return MCPEntry{}, mcpMalformed
	}
	e := MCPEntry{Name: name}
	if v["disabled"] == true || v["enabled"] == false {
		return MCPEntry{}, mcpDisabled
	}
	// Don't drop unknown semantics such as OAuth, cwd or a tool allowlist
	// while suggesting that the resulting definition is equivalent.
	for key := range v {
		switch key {
		case "type", "transport", "url", "serverUrl", "httpUrl", "command", "args", "env", "environment", "headers", "http_headers", "env_http_headers", "bearer_token_env_var", "env_vars", "description", "title":
		case "name":
			if v[key] != name {
				return e, mcpMalformed
			}
		case "enabled", "disabled":
			if _, ok := v[key].(bool); !ok {
				return e, mcpMalformed
			}
		default:
			return e, mcpUnsupported
		}
	}
	for _, key := range []string{"url", "httpUrl", "serverUrl"} {
		if value, ok := v[key]; ok {
			s, ok := value.(string)
			if !ok || e.URL != "" || s == "" {
				return e, mcpMalformed
			}
			e.URL = s
		}
	}
	for _, key := range []string{"type", "transport"} {
		if value, ok := v[key]; ok {
			s, ok := value.(string)
			if !ok {
				return e, mcpMalformed
			}
			switch strings.ToLower(s) {
			case "local", "stdio":
				e.Type = "stdio"
			case "http", "streamable-http", "streamablehttp", "remote":
				e.Type = "http"
			case "sse":
				e.Type = "sse"
			default:
				return e, mcpUnsupported
			}
		}
	}
	if e.Type == "" {
		e.Type = "stdio"
		if e.URL != "" {
			e.Type = "http"
		}
	}
	if command, ok := v["command"]; ok {
		switch c := command.(type) {
		case string:
			e.Command = c
		case []any:
			if len(c) == 0 || v["args"] != nil {
				return e, mcpMalformed
			}
			words, err := mcpStrings(c)
			if err != nil {
				return e, err
			}
			e.Command, e.Args = words[0], words[1:]
		default:
			return e, mcpMalformed
		}
	}
	if args, ok := v["args"]; ok {
		var err error
		e.Args, err = mcpStrings(args)
		if err != nil {
			return e, err
		}
	}
	for _, key := range []string{"env", "environment", "headers", "http_headers", "env_http_headers"} {
		value, present := v[key]
		if !present {
			continue
		}
		m, ok := value.(mcpObject)
		if !ok {
			return e, mcpMalformed
		}
		dst := &e.Headers
		if key == "env" || key == "environment" {
			dst = &e.Env
		}
		if *dst == nil {
			*dst = map[string]string{}
		}
		for k, x := range m {
			s, ok := x.(string)
			if !ok {
				return e, mcpMalformed
			}
			if _, duplicate := (*dst)[k]; duplicate {
				return e, mcpMalformed
			}
			if key == "env_http_headers" {
				if !mcpEnvKey.MatchString(s) {
					return e, mcpMalformed
				}
				s = "$" + "{" + s + "}"
			}
			(*dst)[k] = s
		}
	}
	if value, ok := v["bearer_token_env_var"]; ok {
		k, ok := value.(string)
		if !ok || !mcpEnvKey.MatchString(k) {
			return e, mcpMalformed
		}
		if e.Headers == nil {
			e.Headers = map[string]string{}
		}
		if _, duplicate := e.Headers["Authorization"]; duplicate {
			return e, mcpMalformed
		}
		e.Headers["Authorization"] = "Bearer $" + "{" + k + "}"
	}
	if vars, ok := v["env_vars"]; ok {
		names, err := mcpStrings(vars)
		if err != nil {
			return e, err
		}
		if e.Env == nil {
			e.Env = map[string]string{}
		}
		for _, k := range names {
			if _, found := e.Env[k]; found {
				return e, mcpMalformed
			}
			e.Env[k] = "$" + "{" + k + "}"
		}
	}
	return e, mcpCheck(e)
}

func mcpStrings(v any) ([]string, error) {
	values, ok := v.([]any)
	if !ok {
		return nil, mcpMalformed
	}
	out := make([]string, 0, len(values))
	for _, item := range values {
		s, ok := item.(string)
		if !ok {
			return nil, mcpMalformed
		}
		out = append(out, s)
	}
	return out, nil
}
