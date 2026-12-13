package extensions

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Skill is one concrete installation. A shared directory may be read by
// several providers; two distinct installations with the same name must not
// be merged, since the user may wish to select either as the sync source.
type Skill struct {
	Name, Description, Path, Scope string
	Agents                         []string
}

type skillLocation struct {
	dir, scope string
	agents     []string
}

const (
	skillManifest    = "SKILL.md"
	skillRootLimit   = 256 // match agent.InspectConfig
	skillHeaderLimit = 16 << 10
)

func skillLocal(path string) bool {
	return filepath.IsAbs(path) && path == filepath.Clean(path) && !strings.HasPrefix(filepath.ToSlash(path), "//") && filepath.Dir(path) != path
}

func skillSafeName(name string) bool {
	return name != "." && filepath.IsLocal(name) && utf8.ValidString(name) &&
		!strings.ContainsAny(name, ":/\\") && strings.TrimRight(name, " .") == name &&
		strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }) < 0
}

// Keep these roots in step with internal/agent/config_revision.go. The first
// location for a given agent/scope is its install target. As in Paseo, Codex
// writes to .agents, not its legacy directory. No CLI or workspace walk.
func skillLocations(cwd string) (roots []skillLocation, issues []string) {
	add := func(scope, dir string, ids ...string) {
		if !skillLocal(dir) {
			return
		}
		path := filepath.Join(dir, "skills")
		for i, r := range roots {
			if r.dir == path && r.scope == scope {
				for _, id := range ids {
					if !slices.Contains(r.agents, id) {
						roots[i].agents = append(roots[i].agents, id)
					}
				}
				return
			}
		}
		roots = append(roots, skillLocation{path, scope, ids})
	}
	if cfg, err := os.UserConfigDir(); err == nil && skillLocal(cfg) {
		add("myade", filepath.Join(cfg, "MYade"))
	} else {
		issues = append(issues, "MYade 技能库不可用")
	}
	if home, err := os.UserHomeDir(); err == nil && skillLocal(home) {
		override := func(key, fallback string) string {
			if p := os.Getenv(key); p != "" {
				if skillLocal(filepath.Clean(p)) {
					return filepath.Clean(p)
				}
				issues = append(issues, key+" 不是可用的本地绝对路径")
				return ""
			}
			return fallback
		}
		add("user", override("PI_CODING_AGENT_DIR", filepath.Join(home, ".pi", "agent")), "pi")
		xdg := override("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
		oc := filepath.Join(xdg, "opencode")
		add("user", override("OPENCODE_CONFIG_DIR", oc), "opencode")
		add("user", oc, "opencode")
		add("user", override("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude")), "claude-code")
		add("user", filepath.Join(home, ".gemini", "config"), "antigravity")
		add("user", filepath.Join(home, ".agents"), "codex", "pi", "opencode")
		add("user", filepath.Join(home, ".claude"), "opencode")
		add("user", override("CODEX_HOME", filepath.Join(home, ".codex")), "codex")
		add("user", filepath.Join(home, ".gemini"), "antigravity")
		add("user", filepath.Join(home, ".gemini", "antigravity-cli"), "antigravity")
	} else {
		issues = append(issues, "无法读取用户技能目录")
	}
	if cwd != "" {
		if !skillLocal(cwd) {
			issues = append(issues, "项目目录不可用")
		} else {
			add("project", filepath.Join(cwd, ".pi"), "pi")
			add("project", filepath.Join(cwd, ".opencode"), "opencode")
			add("project", filepath.Join(cwd, ".claude"), "claude-code", "opencode")
			add("project", filepath.Join(cwd, ".agents"), "codex", "antigravity", "pi", "opencode")
			for _, alias := range []string{".agent", "_agents", "_agent"} {
				add("project", filepath.Join(cwd, alias), "antigravity")
			}
		}
	}
	return roots, issues
}

// Open one component at a time; reject links/junctions including ancestors.
// Never create a missing component during discovery.
func skillOpenDir(path string, create bool) (*os.Root, error) {
	if !skillLocal(path) {
		return nil, errors.New("请选择本地绝对路径，不能是磁盘根目录或网络路径")
	}
	base := filepath.VolumeName(path) + string(filepath.Separator)
	r, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	for _, part := range strings.Split(strings.TrimPrefix(path, base), string(filepath.Separator)) {
		if !skillSafeName(part) {
			r.Close()
			return nil, errors.New("不可用的技能目录名")
		}
		info, err := r.Lstat(part)
		if create && errors.Is(err, os.ErrNotExist) {
			if err = r.Mkdir(part, 0700); err == nil || errors.Is(err, os.ErrExist) {
				info, err = r.Lstat(part)
			}
		}
		if err != nil {
			r.Close()
			return nil, err
		}
		if !info.IsDir() || skillLink(info) {
			r.Close()
			return nil, fmt.Errorf("%s 不是普通目录或含链接", part)
		}
		next, err := r.OpenRoot(part)
		r.Close()
		if err != nil {
			return nil, err
		}
		r = next
	}
	return r, nil
}

func skillDirEntries(r *os.Root, limit int) ([]os.DirEntry, error) {
	f, err := r.Open(".")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	entries, err := f.ReadDir(limit + 1)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	slices.SortFunc(entries, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, err
}

// Only index the two display scalars. The manifest is copied verbatim;
// do not render instructions, evaluate YAML tags or deserialize its body.
func skillHeader(data []byte, folder string) (string, string) {
	name, description := folder, ""
	lines := strings.Split(strings.ReplaceAll(strings.TrimPrefix(string(data), "\ufeff"), "\r\n", "\n"), "\n")
	if strings.TrimSpace(lines[0]) != "---" {
		return name, description
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			break
		}
		key, value, ok := strings.Cut(lines[i], ":")
		if !ok || (key != "name" && key != "description") {
			continue
		}
		value = strings.TrimSpace(value)
		if value == "" || strings.HasPrefix(value, ">") || strings.HasPrefix(value, "|") {
			var parts []string
			for i+1 < len(lines) && (strings.HasPrefix(lines[i+1], " ") || strings.HasPrefix(lines[i+1], "\t") || lines[i+1] == "") {
				i++
				parts = append(parts, strings.TrimSpace(lines[i]))
			}
			value = strings.Join(parts, " ")
		} else if unquoted, err := strconv.Unquote(value); err == nil {
			value = unquoted
		} else if len(value) >= 2 && value[0] == '\'' && value[len(value)-1] == '\'' {
			value = strings.ReplaceAll(value[1:len(value)-1], "''", "'")
		}
		value = strings.Join(strings.Fields(value), " ")
		if key == "name" && len(value) <= 256 && skillSafeName(value) {
			name = value
		}
		if key == "description" {
			runes := []rune(value)
			if len(runes) > 500 {
				value = string(runes[:500]) + "…"
			}
			description = value
		}
	}
	return name, description
}

func skillReadEntry(r *os.Root, folder string, location skillLocation) (Skill, error) {
	info, err := r.Lstat(folder)
	if err != nil {
		return Skill{}, err
	}
	if !info.IsDir() || skillLink(info) {
		return Skill{}, errors.New("已跳过链接或非普通目录")
	}
	sub, err := r.OpenRoot(folder)
	if err != nil {
		return Skill{}, err
	}
	defer sub.Close()
	info, err = sub.Lstat(skillManifest)
	if err != nil {
		return Skill{}, err
	}
	if !info.Mode().IsRegular() || skillLink(info) {
		return Skill{}, errors.New("SKILL.md 必须是普通文件")
	}
	f, err := sub.Open(skillManifest)
	if err != nil {
		return Skill{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, skillHeaderLimit))
	if err != nil {
		return Skill{}, err
	}
	if len(bytes.TrimSpace(data)) == 0 || bytes.IndexByte(data, 0) >= 0 {
		return Skill{}, errors.New("SKILL.md 为空或不是文本")
	}
	name, desc := skillHeader(data, folder)
	return Skill{Name: name, Description: desc, Path: filepath.Join(location.dir, folder, skillManifest), Scope: location.scope, Agents: location.agents}, nil
}

// DiscoverSkills only touches immediate directories and bounded headers.
// Diagnostics remain visible even if another provider or scope succeeded.
func DiscoverSkills(cwd string) ([]Skill, []string) {
	roots, issues := skillLocations(cwd)
	var found []Skill
	for _, loc := range roots {
		r, err := skillOpenDir(loc.dir, false)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			issues = append(issues, loc.dir+": "+err.Error())
			continue
		}
		entries, err := skillDirEntries(r, skillRootLimit)
		if err != nil {
			issues = append(issues, loc.dir+": "+err.Error())
		}
		if len(entries) > skillRootLimit {
			issues = append(issues, fmt.Sprintf("%s：仅检查前 %d 个条目", loc.dir, skillRootLimit))
			entries = entries[:skillRootLimit]
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || !skillSafeName(e.Name()) {
				continue
			}
			item, err := skillReadEntry(r, e.Name(), loc)
			if err == nil {
				found = append(found, item)
			} else if !errors.Is(err, os.ErrNotExist) && len(issues) < 32 {
				issues = append(issues, filepath.Join(loc.dir, e.Name())+": "+err.Error())
			}
		}
		r.Close()
	}
	slices.SortStableFunc(found, func(a, b Skill) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return found, issues
}
