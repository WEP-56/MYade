// Package extensions owns MYade's session-local integrations. Discovery is
// read-only: native files are never rewritten, and no executable is probed.
package extensions

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
)

// MCPEntry is one wire-ready definition plus its private routing metadata.
// The list view never serializes command arguments, URL paths, or credentials.
// Only a user-initiated edit/review should request those via MCPForEdit.
type MCPEntry struct {
	Name    string            `json:"name"`
	Type    string            `json:"type"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	EnvVars []string          `json:"env_vars,omitempty"`
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`

	Agents  []string `json:"-"`
	Project string   `json:"-"`
	Native  bool     `json:"-"`
	Issue   string   `json:"-"`
	Source  string   `json:"-"`
	private *MCPEntry
}

const mcpLimit = 2 << 20
const mcpMaxServers = 512

var (
	mcpStoreMu   sync.Mutex
	mcpName      = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	mcpEnvKey    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	mcpEnvRef    = regexp.MustCompile(`\$\{[A-Za-z_][A-Za-z0-9_]*\}`)
	mcpHeaderKey = regexp.MustCompile("^[A-Za-z0-9!#$%&'*+.^_`|~-]+$")
)

func SupportsMCP(providerID, transport string) bool {
	switch providerID {
	case "claude-code", "antigravity":
		return transport == "stdio" || transport == "http" || transport == "sse"
	case "opencode", "pi", "codex":
		return transport == "stdio" || transport == "http"
	}
	return false
}

func mcpLocal(p string) bool {
	return filepath.IsAbs(p) && !strings.HasPrefix(filepath.ToSlash(p), "//") && !strings.ContainsRune(p, 0)
}

func mcpScope(p string) string {
	if p == "" {
		return ""
	}
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		return strings.ToLower(p)
	}
	return p
}

func mcpCheck(e MCPEntry) error {
	if !mcpName.MatchString(e.Name) || strings.EqualFold(e.Name, "myade") {
		return errors.New("MCP 名称仅限 1–128 位英文字母、数字、短横线和下划线；myade 为保留名")
	}
	if e.Project != "" && !mcpLocal(e.Project) {
		return errors.New("MCP 项目必须是本机绝对路径")
	}
	for _, id := range e.Agents {
		if !SupportsMCP(id, e.Type) {
			return errors.New("目标 Agent 不支持此 MCP 传输方式")
		}
	}
	if len(e.EnvVars) > 0 && e.Type != "stdio" {
		return mcpMalformed
	}
	seenVars := map[string]bool{}
	for _, k := range e.EnvVars {
		if _, explicit := e.Env[k]; explicit || seenVars[k] || !mcpEnvKey.MatchString(k) {
			return mcpMalformed
		}
		seenVars[k] = true
	}
	switch e.Type {
	case "stdio":
		if strings.TrimSpace(e.Command) == "" || strings.ContainsAny(e.Command, "\r\n\x00") || e.URL != "" || len(e.Headers) > 0 {
			return errors.New("stdio 需要 command，不能同时设置远程地址或请求头")
		}
		for _, arg := range e.Args {
			if strings.IndexByte(arg, 0) >= 0 {
				return errors.New("参数包含无效字符")
			}
		}
		for k, v := range e.Env {
			if !mcpEnvKey.MatchString(k) || strings.IndexByte(v, 0) >= 0 {
				return errors.New("环境变量格式无效")
			}
		}
	case "http", "sse":
		u, err := url.Parse(e.URL)
		if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Fragment != "" || e.Command != "" || len(e.Args) > 0 || len(e.Env) > 0 {
			return errors.New("远程 MCP 需要独立的 HTTP(S) 地址，不能包含用户信息、片段或本地命令")
		}
		seen := map[string]bool{}
		for k, v := range e.Headers {
			name := strings.ToLower(k)
			if !mcpHeaderKey.MatchString(k) || strings.ContainsAny(v, "\r\n\x00") || seen[name] {
				return errors.New("请求头格式无效或重复")
			}
			seen[name] = true
		}
	default:
		return errors.New("仅支持 stdio、http 和 sse")
	}
	return nil
}

// A global definition runs in arbitrarily many workspaces. A relative path
// would silently select a different executable in each one. Keep this check
// out of paste/discovery: the user chooses the scope after reviewing a draft.
func mcpCheckManaged(e MCPEntry) error {
	if e.Issue != "" {
		return errors.New(e.Issue)
	}
	if err := mcpCheck(e); err != nil {
		return err
	}
	if e.Type != "stdio" {
		return nil
	}
	cmd := strings.TrimSpace(e.Command)
	if strings.HasPrefix(cmd, "//") || strings.HasPrefix(cmd, `\\`) {
		return errors.New("MCP 命令不支持网络路径")
	}
	if e.Project == "" && !mcpLocal(cmd) && (strings.ContainsAny(cmd, `/\:`) || cmd == "." || cmd == "..") {
		return errors.New("全局 MCP 请使用命令名或本机绝对路径；相对路径仅限项目配置")
	}
	return nil
}

func mcpPreview(e MCPEntry) MCPEntry {
	view := e
	view.private = &e
	view.Args, view.Env, view.Headers = nil, nil, nil
	view.EnvVars = nil
	if u, err := url.Parse(view.URL); err == nil && u.Host != "" {
		view.URL = u.Scheme + "://" + u.Host
	} else {
		view.URL = ""
	}
	return view
}

func MCPForEdit(e MCPEntry) MCPEntry {
	if e.private != nil {
		entry := *e.private
		entry.Agents, entry.Project, entry.Name = e.Agents, e.Project, e.Name
		e = entry
	}
	e.Args = slices.Clone(e.Args)
	e.EnvVars = slices.Clone(e.EnvVars)
	e.Agents = slices.Clone(e.Agents)
	e.Env = maps.Clone(e.Env)
	e.Headers = maps.Clone(e.Headers)
	return e
}

type mcpRecord struct {
	Server  MCPEntry `json:"server"`
	Agents  []string `json:"agents"`
	Project string   `json:"project,omitempty"`
}
type mcpDocument struct {
	Version int         `json:"version"`
	Entries []mcpRecord `json:"entries"`
}

func MCPPath(dir string) string { return filepath.Join(dir, "mcp.json") }

func mcpReadFile(path string) ([]byte, error) {
	if !mcpLocal(path) {
		return nil, errors.New("不是本机绝对路径")
	}
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || skillLink(st) || st.Size() > mcpLimit {
		return nil, errors.New("配置不是普通文件或大于 2 MiB")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !actual.Mode().IsRegular() || !os.SameFile(st, actual) {
		return nil, errors.New("配置已变化")
	}
	b, err := io.ReadAll(io.LimitReader(f, mcpLimit+1))
	if err != nil || len(b) > mcpLimit {
		return nil, errors.New("无法读取配置或配置大于 2 MiB")
	}
	return b, nil
}

func mcpKey(e MCPEntry) string { return mcpScope(e.Project) + "\x00" + strings.ToLower(e.Name) }

func mcpLoad(dir string) ([]MCPEntry, error) {
	if !mcpLocal(dir) {
		return nil, errors.New("MYade 配置目录不可用")
	}
	b, err := mcpReadFile(MCPPath(dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New("无法读取 MYade 的 MCP 配置")
	}
	var doc mcpDocument
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&doc) != nil || d.Decode(new(any)) != io.EOF || doc.Version != 1 || len(doc.Entries) > mcpMaxServers {
		return nil, errors.New("MYade MCP 配置无效、过大或版本不兼容，未覆盖")
	}
	entries := make([]MCPEntry, 0, len(doc.Entries))
	seen := map[string]bool{}
	for _, record := range doc.Entries {
		e := record.Server
		e.Agents, e.Project = record.Agents, record.Project
		if seen[mcpKey(e)] || mcpCheckManaged(e) != nil {
			return nil, errors.New("MYade 中有无效或同名 MCP 配置，未覆盖")
		}
		seen[mcpKey(e)] = true
		entries = append(entries, e)
	}
	return entries, nil
}

func mcpWrite(dir string, entries []MCPEntry) error {
	if len(entries) > mcpMaxServers {
		return errors.New("MCP 配置不能超过 512 项")
	}
	doc := mcpDocument{Version: 1, Entries: make([]mcpRecord, 0, len(entries))}
	for _, e := range entries {
		doc.Entries = append(doc.Entries, mcpRecord{e, e.Agents, e.Project})
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil || len(data)+1 > mcpLimit {
		return errors.New("MCP 配置过大或格式无效")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".mcp-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(data, '\n'))
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), MCPPath(dir))
}

// ListMCP returns active-project and global definitions only. Native sources
// are display/import candidates, never implicitly mirrored to other providers.
func ListMCP(dir, cwd string) ([]MCPEntry, []string) {
	entries, err := mcpLoad(dir)
	native := mcpDiscover(cwd, "")
	warnings := native.warnings
	if err != nil {
		warnings = append(warnings, err.Error())
	}
	var out []MCPEntry
	for _, e := range entries {
		if e.Project != "" && mcpScope(e.Project) != mcpScope(cwd) {
			continue
		}
		for _, id := range e.Agents {
			if native.has(id, e.Name) {
				warnings = append(warnings, mcpCollision(id, e.Name).Error())
			}
		}
		out = append(out, mcpPreview(e))
	}
	return append(out, native.entries...), warnings
}

func mcpCollision(id, name string) error {
	return fmt.Errorf("%s 已存在原生 MCP「%s」，请换名或取消该目标", id, name)
}

func SaveMCP(dir string, e MCPEntry) error { return SaveMCPBatch(dir, []MCPEntry{e}) }

// SaveMCPBatch atomically upserts by (scope, name). A native import may not
// replace an existing managed entry. No target means saved but not enabled.
func SaveMCPBatch(dir string, items []MCPEntry) error {
	mcpStoreMu.Lock()
	defer mcpStoreMu.Unlock()
	if len(items) == 0 || len(items) > mcpMaxServers {
		return errors.New("请选择 1–512 项 MCP")
	}
	entries, err := mcpLoad(dir)
	if err != nil {
		return err
	}
	indices := map[string]int{}
	for i, e := range entries {
		indices[mcpKey(e)] = i
	}
	seen := map[string]bool{}
	scopes := map[string]mcpNative{}
	for _, item := range items {
		e := MCPForEdit(item)
		if e.Type == "" {
			e.Type = "stdio"
			if e.URL != "" {
				e.Type = "http"
			}
		}
		if err := mcpCheckManaged(e); err != nil {
			return err
		}
		if e.Project != "" {
			e.Project = filepath.Clean(e.Project)
		}
		key := mcpKey(e)
		if seen[key] {
			return errors.New("同一范围内的 MCP 名称不能重复")
		}
		seen[key] = true
		slices.Sort(e.Agents)
		e.Agents = slices.Compact(e.Agents)
		if len(e.Agents) > 0 {
			scope := mcpScope(e.Project)
			native, ok := scopes[scope]
			if !ok {
				native = mcpDiscover(e.Project, "")
				scopes[scope] = native
			}
			for _, id := range e.Agents {
				if err := native.checkTarget(id, e.Name); err != nil {
					return err
				}
			}
		}
		i, exists := indices[key]
		if exists && e.Native {
			return errors.New("此名称已由 MYade 管理，请先更名")
		}
		e.Native, e.Source = false, ""
		if exists {
			entries[i] = e
		} else {
			entries = append(entries, e)
		}
	}
	return mcpWrite(dir, entries)
}

func DeleteMCP(dir, name, project string) error {
	mcpStoreMu.Lock()
	defer mcpStoreMu.Unlock()
	entries, err := mcpLoad(dir)
	if err != nil {
		return err
	}
	for i, e := range entries {
		if strings.EqualFold(e.Name, name) && mcpScope(e.Project) == mcpScope(project) {
			return mcpWrite(dir, slices.Delete(entries, i, i+1))
		}
	}
	return errors.New("MYade 中已无此 MCP 配置")
}

// Expand explicit references only for the selected session. Neither discovery
// nor saving dereferences variables; remote URLs/commands are always literal.
func mcpExpand(e *MCPEntry) error {
	var missing bool
	for _, values := range []map[string]string{e.Env, e.Headers} {
		for k, v := range values {
			values[k] = mcpEnvRef.ReplaceAllStringFunc(v, func(match string) string {
				value, ok := os.LookupEnv(match[2 : len(match)-1])
				if !ok {
					missing = true
				}
				return value
			})
		}
	}
	if missing {
		return fmt.Errorf("MCP「%s」引用了未设置的环境变量", e.Name)
	}
	// Codex env_vars forwards available variables, unlike required ${...}
	// references. Never persist their resolved values.
	for _, k := range e.EnvVars {
		if value, ok := os.LookupEnv(k); ok {
			if e.Env == nil {
				e.Env = map[string]string{}
			}
			e.Env[k] = value
		}
	}
	e.EnvVars = nil
	return mcpCheck(*e)
}

// ActiveMCP is called on session creation, not during catalog/CLI discovery.
// A project definition shadows the global definition of the same name, even
// when disabled. Reject collisions instead of silently overriding native tools.
func ActiveMCP(dir, cwd, agentID string) ([]MCPEntry, error) {
	entries, err := mcpLoad(dir)
	if err != nil {
		return nil, err
	}
	local := map[string]bool{}
	for _, e := range entries {
		if e.Project != "" && mcpScope(e.Project) == mcpScope(cwd) {
			local[strings.ToLower(e.Name)] = true
		}
	}
	var active []MCPEntry
	for _, e := range entries {
		if (e.Project != "" && mcpScope(e.Project) != mcpScope(cwd)) || (e.Project == "" && local[strings.ToLower(e.Name)]) || !slices.Contains(e.Agents, agentID) {
			continue
		}
		active = append(active, e)
	}
	if len(active) == 0 {
		return nil, nil
	}
	native := mcpDiscover(cwd, agentID)
	for i := range active {
		e := &active[i]
		if err := native.checkTarget(agentID, e.Name); err != nil {
			return nil, err
		}
		if err := mcpExpand(e); err != nil {
			return nil, err
		}
	}
	return active, nil
}
