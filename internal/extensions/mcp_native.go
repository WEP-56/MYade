package extensions

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type mcpFile struct {
	path, provider, project string
}

// Match MYade's config_revision.go and Kettu's mcp-config-paths.ts. Fixed
// candidates only: never recurse through home/workspace or invoke an agent.
func mcpFiles(cwd, only string) []mcpFile {
	home, _ := os.UserHomeDir()
	if !mcpLocal(cwd) {
		cwd = ""
	} else {
		cwd = filepath.Clean(cwd)
	}
	override := func(key, defaultPath string) string {
		if p := os.Getenv(key); mcpLocal(p) {
			return filepath.Clean(p)
		}
		return defaultPath
	}
	var files []mcpFile
	seen := map[string]bool{}
	add := func(provider, project, dir string, leaves ...string) {
		if (only != "" && only != provider) || !mcpLocal(dir) {
			return
		}
		for _, leaf := range leaves {
			path := filepath.Join(dir, leaf)
			key := provider + "\x00" + mcpScope(path)
			if seen[key] {
				continue
			}
			seen[key] = true
			files = append(files, mcpFile{path, provider, project})
		}
	}
	add("codex", "", override("CODEX_HOME", filepath.Join(home, ".codex")), "config.toml")
	add("claude-code", "", override("CLAUDE_CONFIG_DIR", home), ".claude.json")
	add("pi", "", override("PI_CODING_AGENT_DIR", filepath.Join(home, ".pi", "agent")), "mcp.json")
	add("antigravity", "", home, ".gemini/config/mcp_config.json")
	add("opencode", "", filepath.Join(override("XDG_CONFIG_HOME", filepath.Join(home, ".config")), "opencode"), "opencode.json", "opencode.jsonc", "config.json")
	add("opencode", "", os.Getenv("OPENCODE_CONFIG_DIR"), "opencode.json", "opencode.jsonc", "config.json")
	if p := os.Getenv("OPENCODE_CONFIG"); mcpLocal(p) {
		add("opencode", "", filepath.Dir(p), filepath.Base(p))
	}
	if cwd != "" {
		add("codex", cwd, cwd, ".codex/config.toml")
		add("claude-code", cwd, cwd, ".mcp.json")
		add("pi", cwd, cwd, ".pi/mcp.json")
		add("antigravity", cwd, cwd, ".agents/mcp_config.json", ".agent/mcp_config.json", "_agents/mcp_config.json", "_agent/mcp_config.json")
		add("opencode", cwd, cwd, "opencode.json", "opencode.jsonc", ".opencode/opencode.json", ".opencode/opencode.jsonc")
	}
	return files
}

// Refuse symlinks/junctions in configuration directories as well as final
// files. Discovery must not chase a workspace's links outside the workspace.
func mcpReadNative(path string) ([]byte, error) {
	var dirs []string
	for p := filepath.Dir(path); filepath.Dir(p) != p; p = filepath.Dir(p) {
		dirs = append(dirs, p)
	}
	for _, p := range slices.Backward(dirs) {
		st, err := os.Lstat(p)
		if err != nil {
			return nil, err
		}
		if !st.IsDir() || skillLink(st) {
			return nil, errors.New("目录不是本机普通目录")
		}
	}
	return mcpReadFile(path)
}

type mcpNative struct {
	entries    []MCPEntry
	warnings   []string
	names      map[string]map[string]bool
	incomplete map[string]bool
}

func (n mcpNative) has(provider, name string) bool {
	return n.names[provider][strings.ToLower(name)]
}

// CheckNativeMCP protects separately registered built-ins as well as names
// reserved in disabled or partially supported native configurations.
func CheckNativeMCP(cwd, providerID, name string) error {
	if !SupportsMCP(providerID, "stdio") || !mcpName.MatchString(name) {
		return errors.New("无效的 MCP 目标或名称")
	}
	return mcpDiscover(cwd, providerID).checkTarget(providerID, name)
}

func (n mcpNative) checkTarget(provider, name string) error {
	if n.has(provider, name) {
		return mcpCollision(provider, name)
	}
	if n.incomplete[provider] {
		return fmt.Errorf("无法核对 %s 的本机配置，请检查 MCP 页面中的读取提示后再启用", provider)
	}
	return nil
}

func (n *mcpNative) add(f mcpFile, table mcpObject) {
	if n.names[f.provider] == nil {
		n.names[f.provider] = map[string]bool{}
	}
	if len(table) > mcpMaxServers {
		n.warn(f, "服务器过多，已跳过")
		return
	}
	var invalid int
	for _, name := range slices.Sorted(maps.Keys(table)) {
		// Reserve disabled and partially valid names: providers can deep-merge
		// per-name settings with a launch override even if disabled.
		n.names[f.provider][strings.ToLower(name)] = true
		e, err := mcpParseServer(name, mcpConnection(f.provider, table[name]))
		if errors.Is(err, mcpDisabled) {
			continue
		}
		if err != nil {
			if e.Type == "stdio" && mcpName.MatchString(name) && strings.ContainsAny(e.Command, "\r\n") {
				// Never execute or guess a replacement for a damaged path.
				e = MCPEntry{Name: name, Type: "stdio", Issue: "命令含换行符，请检查原生配置中的路径转义"}
				n.warnings = append(n.warnings, f.path+"："+name+" · "+e.Issue)
			} else {
				invalid++
				continue
			}
		}
		e.Native, e.Source, e.Project, e.Agents = true, f.path, f.project, []string{f.provider}
		n.entries = append(n.entries, mcpPreview(e))
	}
	if invalid != 0 {
		n.warnings = append(n.warnings, fmt.Sprintf("%s：%d 项格式或原生选项不兼容，已跳过", f.path, invalid))
	}
}

// Only copy connection details. The destination controls startup time,
// tool exposure and approvals. Keep rejecting unknown or restrictive options.
func mcpConnection(provider string, raw any) any {
	v, ok := raw.(mcpObject)
	if !ok {
		return raw
	}
	spec := maps.Clone(v)
	switch provider {
	case "codex":
		delete(spec, "startup_timeout_sec")
		delete(spec, "tool_timeout_sec")
		tools, ok := spec["tools"].(mcpObject)
		if ok {
			for _, item := range tools {
				opts, ok := item.(mcpObject)
				if _, mode := opts["approval_mode"].(string); !ok || !mode || len(opts) != 1 {
					return spec
				}
			}
			delete(spec, "tools")
		}
	case "pi":
		if _, ok := spec["exposure"].(string); ok {
			delete(spec, "exposure")
		}
	}
	return spec
}

func (n *mcpNative) warn(f mcpFile, msg string) {
	n.incomplete[f.provider] = true
	n.warnings = append(n.warnings, f.path+"："+msg)
}

func mcpDiscover(cwd, only string) mcpNative {
	n := mcpNative{names: map[string]map[string]bool{}, incomplete: map[string]bool{}}
	for _, f := range mcpFiles(cwd, only) {
		data, err := mcpReadNative(f.path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			n.warn(f, "无法读取配置（链接、非普通文件、权限或超过 2 MiB）")
			continue
		}
		if len(data) == 0 {
			continue
		}
		raw, err := mcpDecode(data, f.provider == "codex")
		doc, ok := raw.(mcpObject)
		if err != nil || !ok {
			n.warn(f, "配置格式无效")
			continue
		}
		table, err := mcpTable(doc)
		if err != nil {
			n.warn(f, err.Error())
			continue
		}
		n.add(f, table)
		if f.provider == "claude-code" && f.project == "" && mcpLocal(cwd) {
			// ~/.claude.json can hold per-project local servers. Never enumerate
			// commands, history, or servers from other projects.
			projects, _ := doc["projects"].(mcpObject)
			for path, v := range projects {
				if mcpScope(path) != mcpScope(cwd) {
					continue
				}
				project, _ := v.(mcpObject)
				table, err := mcpTable(project)
				if err != nil {
					n.warn(f, err.Error())
					continue
				}
				f.project = filepath.Clean(cwd)
				n.add(f, table)
			}
		}
	}
	return n
}
