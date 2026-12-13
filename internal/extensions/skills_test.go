package extensions

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func skillTestHome(t *testing.T) (string, string) {
	t.Helper()
	home, project := t.TempDir(), t.TempDir()
	for _, k := range []string{"HOME", "USERPROFILE"} {
		t.Setenv(k, home)
	}
	for _, k := range []string{"XDG_CONFIG_HOME", "APPDATA"} {
		t.Setenv(k, filepath.Join(home, ".config"))
	}
	for _, k := range []string{"CODEX_HOME", "CLAUDE_CONFIG_DIR", "PI_CODING_AGENT_DIR", "OPENCODE_CONFIG_DIR"} {
		t.Setenv(k, "")
	}
	return home, project
}

func skillTestWrite(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}
func skillTestRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func skillTestAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected missing %s: %v", path, err)
	}
}

func TestSkillDiscoveryIsBoundedReadOnly(t *testing.T) {
	home, cwd := skillTestHome(t)
	desc := "\ufeff---\r\nname: 'test-library'\r\ndescription: >-\r\n  查找笔记\r\n  生成摘要\r\n---\r\nprivate body"
	skillTestWrite(t, filepath.Join(home, ".agents/skills/library/SKILL.md"), desc)
	skillTestWrite(t, filepath.Join(cwd, ".agents/skills/library/SKILL.md"), desc)
	skillTestWrite(t, filepath.Join(cwd, ".agents/skills/library/reference/another/SKILL.md"), desc)
	skillTestWrite(t, filepath.Join(cwd, "other/.claude/skills/library/SKILL.md"), desc)
	skillTestWrite(t, filepath.Join(cwd, ".claude/skills/broken/SKILL.md"), "")
	custom := t.TempDir()
	t.Setenv("PI_CODING_AGENT_DIR", custom)
	skillTestWrite(t, filepath.Join(custom, "skills/notes/SKILL.md"), "# notes")
	got, issues := DiscoverSkills(cwd)
	if len(got) != 3 || len(issues) != 1 {
		t.Fatalf("unexpected skills %#v issues %v", got, issues)
	}
	if got[0].Name != "notes" || got[0].Agents[0] != "pi" || got[1].Scope != "user" || got[2].Scope != "project" {
		t.Fatalf("bad precedence: %#v", got)
	}
	if got[1].Description != "查找笔记 生成摘要" || !slices.Contains(got[1].Agents, "codex") || !slices.Contains(got[2].Agents, "antigravity") {
		t.Fatalf("missing metadata: %#v", got)
	}
	skillTestAbsent(t, filepath.Join(home, ".config", "MYade"))
}

func TestSkillImportAndSync(t *testing.T) {
	home, cwd := skillTestHome(t)
	source := filepath.Join(t.TempDir(), "my-notes")
	file := filepath.Join(source, "SKILL.md")
	skillTestWrite(t, file, "---\nname: my-notes\ndescription: '笔记: 集中整理'\n---\nv1")
	skillTestWrite(t, filepath.Join(source, "references", "manual.md"), "appendix")
	entry, err := ImportSkill(file)
	if err != nil {
		t.Fatal(err)
	}
	if entry.Scope != "myade" || entry.Name != "my-notes" || entry.Description != "笔记: 集中整理" {
		t.Fatalf("wrong import: %#v", entry)
	}
	if skills, issues := DiscoverSkills(cwd); len(skills) != 1 || skills[0].Path != entry.Path || len(issues) != 0 {
		t.Fatalf("not persisted: %#v / %v", skills, issues)
	}
	for _, tc := range []struct{ id, user, project string }{
		{"codex", ".agents", ".agents"}, {"pi", ".pi/agent", ".pi"}, {"claude-code", ".claude", ".claude"}, {"opencode", ".config/opencode", ".opencode"}, {"antigravity", ".gemini/config", ".agents"},
	} {
		for _, scope := range []string{"", cwd} {
			root, dir := home, tc.user
			if scope != "" {
				root, dir = cwd, tc.project
			}
			want := filepath.Join(root, dir, "skills", "my-notes", "SKILL.md")
			if p, err := SkillTargetPath(entry, tc.id, scope); err != nil || p != want {
				t.Fatalf("preview: got %q want %q err %v", p, want, err)
			}
			if err := SyncSkill(entry, tc.id, scope); err != nil {
				t.Fatal(err)
			}
			if got := skillTestRead(t, want); got != skillTestRead(t, file) {
				t.Errorf("manifest mismatch %s", want)
			}
			if got := skillTestRead(t, filepath.Join(filepath.Dir(want), "references/manual.md")); got != "appendix" {
				t.Errorf("package mismatch: %s", got)
			}
		}
	}
	// Explicit resync only, with unchanged ownership for the imported copy.
	skillTestWrite(t, file, "v2")
	if _, err := ImportSkill(source); err != nil {
		t.Fatal(err)
	}
	target, _ := SkillTargetPath(entry, "pi", "")
	if !strings.Contains(skillTestRead(t, target), "v1") {
		t.Fatal("import mutated agent directory")
	}
	if err := SyncSkill(entry, "pi", ""); err != nil {
		t.Fatal(err)
	}
	if got := skillTestRead(t, target); got != "v2" {
		t.Fatalf("no update: %q", got)
	}
	if err := SyncSkill(entry, "pi", ""); err != nil {
		t.Fatal(err)
	}
}

func TestSkillCollisionAndModifiedCopy(t *testing.T) {
	home, _ := skillTestHome(t)
	src := filepath.Join(t.TempDir(), "panels", "SKILL.md")
	skillTestWrite(t, src, "first")
	item, err := ImportSkill(src)
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "panels", "SKILL.md")
	skillTestWrite(t, other, "other")
	if _, err := ImportSkill(other); err == nil || skillTestRead(t, item.Path) != "first" {
		t.Fatal("replaced independent package")
	}
	sameName := filepath.Join(home, ".agents", "skills", "panels", "SKILL.md")
	skillTestWrite(t, sameName, "user")
	if err := SyncSkill(item, "codex", ""); err == nil || skillTestRead(t, sameName) != "user" {
		t.Fatal("replaced native package")
	}
	if err := SyncSkill(item, "pi", ""); err != nil {
		t.Fatal(err)
	}
	pi, _ := SkillTargetPath(item, "pi", "")
	added := filepath.Join(filepath.Dir(pi), "local.txt")
	skillTestWrite(t, added, "untouched")
	skillTestWrite(t, item.Path, "revision")
	if err := SyncSkill(item, "pi", ""); err == nil || skillTestRead(t, pi) != "first" || skillTestRead(t, added) != "untouched" {
		t.Fatal("overwrote user modification")
	}
	if _, err := SkillTargetPath(item, "pi", "relative"); err == nil {
		t.Fatal("bad project must not target user")
	}
	if _, err := SkillTargetPath(item, "unknown", ""); err == nil {
		t.Fatal("unknown provider")
	}
	if err := SyncSkill(item, "pi", filepath.Join(home, "missing")); err == nil {
		t.Fatal("created missing project")
	}
	t.Setenv("PI_CODING_AGENT_DIR", "not-absolute")
	if err := SyncSkill(item, "pi", ""); err == nil {
		t.Fatal("fell back to shared root")
	}
}

func TestSkillSymlinksAndBounds(t *testing.T) {
	home, cwd := skillTestHome(t)
	dir := filepath.Join(t.TempDir(), "notes")
	skillTestWrite(t, filepath.Join(dir, "SKILL.md"), "metadata")
	item, err := ImportSkill(dir)
	if err != nil {
		t.Fatal(err)
	}
	external := t.TempDir()
	if err := os.Symlink(external, filepath.Join(dir, "link")); err != nil {
		t.Skip("symlink not supported")
	}
	if _, err := ImportSkill(dir); err == nil {
		t.Fatal("followed child link")
	}
	if err := os.Symlink(external, filepath.Join(cwd, ".claude")); err != nil {
		t.Fatal(err)
	}
	if err := SyncSkill(item, "claude-code", cwd); err == nil {
		t.Fatal("followed project alias")
	}
	skillTestAbsent(t, filepath.Join(external, "skills"))
	if err := os.Symlink(filepath.Join(dir, "SKILL.md"), filepath.Join(home, "manifest")); err != nil {
		t.Fatal(err)
	}
	fake := filepath.Join(home, ".agents/skills/bad/SKILL.md")
	if err := os.MkdirAll(filepath.Dir(fake), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, "manifest"), fake); err != nil {
		t.Fatal(err)
	}
	if found, issues := DiscoverSkills(cwd); len(found) != 1 || len(issues) == 0 {
		t.Fatalf("followed linked skill or missed diagnostics: %#v %v", found, issues)
	}
	large := filepath.Join(t.TempDir(), "too-large", "SKILL.md")
	skillTestWrite(t, large, "metadata")
	if err := os.Truncate(large, skillPackageBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportSkill(large); err == nil {
		t.Fatal("copied excess data")
	}
}

func TestSkillsNeverCopiesEnvironmentSecretFiles(t *testing.T) {
	_, _ = skillTestHome(t)
	base := filepath.Join(t.TempDir(), "documentation")
	skillTestWrite(t, filepath.Join(base, "SKILL.md"), "# Allowed manifest")
	skillTestWrite(t, filepath.Join(base, ".env.example"), "TOKEN=example")
	first, err := ImportSkill(base)
	if err != nil {
		t.Fatal(err)
	}
	if got := skillTestRead(t, filepath.Join(filepath.Dir(first.Path), ".env.example")); got != "TOKEN=example" {
		t.Fatal("safe example was not preserved")
	}
	skillTestWrite(t, filepath.Join(base, "scripts", ".ENV.LOCAL"), "secret value")
	if _, err := ImportSkill(base); err == nil || strings.Contains(err.Error(), "secret value") {
		t.Fatalf("expected a sanitized package rejection, got %v", err)
	}
	skillTestAbsent(t, filepath.Join(filepath.Dir(first.Path), "scripts", ".ENV.LOCAL"))
}
