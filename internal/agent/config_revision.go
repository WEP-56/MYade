package agent

import (
	"crypto/sha256"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ConfigRevision is process-local comparison data, not a copy of a provider's
// settings. Only stat metadata and directory entry names enter the digest.
// Keep the scopes separate: one user's edit can affect several workspaces.
type ConfigRevision struct {
	User, Project [sha256.Size]byte
}

// InspectConfig runs on a worker. Never walk the workspace, follow directory
// links under a watched root, parse credentials or run a CLI to check freshness.
func InspectConfig(id, cwd string) ConfigRevision {
	home, _ := os.UserHomeDir()
	user, project := sha256.New(), sha256.New()
	u, p := configDir{home, user}, configDir{cwd, project}
	switch id {
	case Codex:
		c := u.sub(".codex").override("CODEX_HOME")
		c.files("config.toml")
		c.skills()
		p.sub(".codex").files("config.toml")
		u.sub(".agents").skills()
		p.sub(".agents").skills()
	case Claude:
		c := u.sub(".claude").override("CLAUDE_CONFIG_DIR")
		for _, dir := range []configDir{c, p.sub(".claude")} {
			dir.files("settings.json", "settings.local.json")
			dir.skills()
		}
		p.files(".mcp.json")
		// ~/.claude.json also changes during ordinary CLI use. Comparing
		// that mixed state file would reset the session after each turn.
	case Pi:
		c := u.sub(".pi").sub("agent").override("PI_CODING_AGENT_DIR")
		c.files("models.json")
		for _, dir := range []configDir{c, p.sub(".pi")} {
			dir.files("settings.json", "mcp.json")
			dir.skills()
		}
		u.sub(".agents").skills()
		p.sub(".agents").skills()
	case OpenCode:
		c := u.sub(".config").override("XDG_CONFIG_HOME").sub("opencode")
		for _, dir := range []configDir{c, (configDir{sum: user}).override("OPENCODE_CONFIG_DIR")} {
			dir.files("opencode.json", "opencode.jsonc", "config.json")
			dir.skills()
		}
		if file := os.Getenv("OPENCODE_CONFIG"); localConfigPath(file) {
			configDir{filepath.Dir(file), user}.files(filepath.Base(file))
		}
		p.files("opencode.json", "opencode.jsonc")
		p.sub(".opencode").files("opencode.json", "opencode.jsonc")
		p.sub(".opencode").skills()
		for _, dir := range []configDir{u, p} {
			dir.sub(".agents").skills()
			dir.sub(".claude").skills()
		}
	case Antigravity:
		g := u.sub(".gemini")
		g.sub("antigravity-cli").files("settings.json")
		g.sub("config").files("mcp_config.json")
		for _, dir := range []configDir{g, g.sub("config"), g.sub("antigravity-cli")} {
			dir.skills()
		}
		for _, name := range []string{".agents", ".agent", "_agents", "_agent"} {
			dir := p.sub(name)
			dir.files("mcp_config.json")
			dir.skills()
		}
	}
	return ConfigRevision{User: [sha256.Size]byte(user.Sum(nil)), Project: [sha256.Size]byte(project.Sum(nil))}
}

type configDir struct {
	path string
	sum  hash.Hash
}

func localConfigPath(path string) bool {
	return filepath.IsAbs(path) && !strings.HasPrefix(filepath.ToSlash(path), "//")
}

func (d configDir) override(name string) configDir {
	if path := os.Getenv(name); localConfigPath(path) {
		d.path = filepath.Clean(path)
	}
	return d
}

func (d configDir) exists() bool {
	if !localConfigPath(d.path) {
		return false
	}
	st, err := os.Lstat(d.path)
	return err == nil && st.IsDir() && st.Mode()&os.ModeSymlink == 0
}

func (d configDir) sub(name string) configDir {
	if !d.exists() {
		return configDir{sum: d.sum}
	}
	return configDir{filepath.Join(d.path, name), d.sum}
}

func (d configDir) files(names ...string) {
	if !d.exists() {
		return
	}
	for _, name := range names {
		path := filepath.Join(d.path, name)
		if st, err := os.Lstat(path); err == nil && st.Mode().IsRegular() {
			fmt.Fprintf(d.sum, "%s\x00%d:%d:%d\n", path, st.Size(), st.ModTime().UnixNano(), st.Mode())
		}
	}
}

// Limit each skill root to one directory listing and one manifest per skill.
// Changes to caches, logs and bundled scripts aren't configuration changes.
func (d configDir) skills() {
	root := d.sub("skills")
	if !root.exists() {
		return
	}
	f, err := os.Open(root.path)
	if err != nil {
		return
	}
	defer f.Close()
	entries, _ := f.ReadDir(256)
	slices.SortFunc(entries, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	for _, entry := range entries {
		if entry.IsDir() && entry.Type()&os.ModeSymlink == 0 {
			configDir{filepath.Join(root.path, entry.Name()), d.sum}.files("SKILL.md")
		}
	}
}
