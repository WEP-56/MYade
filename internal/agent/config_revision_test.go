package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func isolatedConfig(t *testing.T) (string, string) {
	t.Helper()
	home, project := t.TempDir(), t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE"} {
		t.Setenv(key, home)
	}
	for _, key := range []string{"CODEX_HOME", "CLAUDE_CONFIG_DIR", "PI_CODING_AGENT_DIR", "XDG_CONFIG_HOME", "OPENCODE_CONFIG_DIR", "OPENCODE_CONFIG"} {
		t.Setenv(key, "")
	}
	return home, project
}

func writeSetting(t *testing.T, root, name, value string) string {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestConfigRevisionSources(t *testing.T) {
	for _, tt := range []struct{ id, config, mcp, skill string }{
		{Codex, ".codex/config.toml", ".codex/config.toml", ".agents/skills/a/SKILL.md"},
		{Claude, ".claude/settings.json", ".mcp.json", ".claude/skills/a/SKILL.md"},
		{Pi, ".pi/agent/models.json", ".pi/mcp.json", ".pi/skills/a/SKILL.md"},
		{OpenCode, ".config/opencode/opencode.jsonc", ".opencode/opencode.json", ".opencode/skills/a/SKILL.md"},
		{Antigravity, ".gemini/antigravity-cli/settings.json", ".agents/mcp_config.json", ".agents/skills/a/SKILL.md"},
	} {
		t.Run(tt.id, func(t *testing.T) {
			home, cwd := isolatedConfig(t)
			before := InspectConfig(tt.id, cwd)
			writeSetting(t, home, tt.config, "initial")
			user := InspectConfig(tt.id, cwd)
			if user.User == before.User || user.Project != before.Project {
				t.Fatal("user change not isolated")
			}
			writeSetting(t, cwd, tt.mcp, "mcp")
			local := InspectConfig(tt.id, cwd)
			if local.Project == user.Project || local.User != user.User {
				t.Fatal("workspace change not isolated")
			}
			path := writeSetting(t, cwd, tt.skill, "first")
			added := InspectConfig(tt.id, cwd)
			writeSetting(t, cwd, tt.skill, "modified")
			edited := InspectConfig(tt.id, cwd)
			if added.Project == local.Project || added.Project == edited.Project {
				t.Fatal("missing skill change")
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if InspectConfig(tt.id, cwd) != local {
				t.Fatal("deleted skill remained in fingerprint")
			}
		})
	}
}

func TestConfigRevisionIgnoresRuntimeStateAndLinks(t *testing.T) {
	home, cwd := isolatedConfig(t)
	before := InspectConfig(Claude, cwd)
	for _, name := range []string{".claude.json", ".claude/projects/a/transcript.jsonl", ".claude/skills/a/scripts/tool.js", ".claude/.credentials.json"} {
		writeSetting(t, home, name, "state")
	}
	writeSetting(t, cwd, "subfolder/.claude/settings.json", "not a root")
	if InspectConfig(Claude, cwd) != before {
		t.Fatal("runtime or nested workspace file triggered a reload")
	}
	other := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", other)
	writeSetting(t, other, "settings.local.json", "override")
	changed := InspectConfig(Claude, cwd)
	if changed.User == before.User {
		t.Fatal("custom config directory ignored")
	}
	writeSetting(t, other, "skills/a/SKILL.md", "external")
	if err := os.Symlink(other, filepath.Join(cwd, ".claude")); err != nil {
		t.Skip("symlinks unavailable")
	}
	if InspectConfig(Claude, cwd).Project != before.Project {
		t.Fatal("followed linked directory")
	}
}
