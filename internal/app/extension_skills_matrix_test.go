package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"myade/internal/extensions"
)

func TestSkillMatrixCoverage(t *testing.T) {
	l := &extensionLibrary{skills: []extensions.Skill{
		{Name: "Notes", Scope: "myade", Path: "library", Description: "meeting summaries"},
		{Name: "Notes", Scope: "user", Path: "legacy", Agents: []string{"codex"}},
		{Name: "Notes", Scope: "project", Path: "shared", Agents: []string{"codex", "pi", "opencode", "antigravity"}},
		{Name: "notes", Scope: "myade", Path: "other"},
	}}
	if rows := l.skillMatrixRows("", ""); len(rows) != 2 || rows[1].Cells["codex"].Checked {
		t.Fatalf("different names or library-only skills merged: %+v", rows)
	}
	for _, query := range []string{"meeting", "legacy", "shared", "opencode"} {
		rows := l.skillMatrixRows(query, "pi")
		if len(rows) != 1 || rows[0].Name != "Notes" {
			t.Fatalf("filtered out a matching source: %+v", rows)
		}
		cells := rows[0].Cells
		for _, id := range []string{"codex", "pi", "opencode", "antigravity"} {
			if c := cells[id]; !c.Checked || c.Click != nil || !strings.Contains(c.Hint, "shared") {
				t.Errorf("%s: native copy not marked read-only: %+v", id, c)
			}
		}
		if !strings.Contains(cells["codex"].Hint, "legacy") || cells["claude-code"].Checked || cells["claude-code"].Click == nil {
			t.Fatal("incorrect coverage or missing destination")
		}
	}
}

func TestSkillMatrixReview(t *testing.T) {
	v := extensionTestUI(t)
	v.Resize(960, 760)
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(home, ".pi", "agent", "skills", "notes", "SKILL.md")
	const manifest = "---\nname: daily-notes\ndescription: 每日笔记\n---\nNotes."
	write(source, manifest)
	v.click(t, "Skills")
	extensionWait(t, v, "daily-notes")
	v.click(t, "daily-notes · Codex")
	userTarget := filepath.Join(home, ".agents", "skills", "notes", "SKILL.md")
	v.visible(t, "Codex → "+userTarget, true)
	v.click(t, "取消配置")
	if _, err := os.Stat(userTarget); !os.IsNotExist(err) {
		t.Fatal("cancelled preview changed user files")
	}
	v.click(t, "daily-notes · Codex")
	v.click(t, "仅当前项目")
	projectTarget := filepath.Join(v.root, ".agents", "skills", "notes", "SKILL.md")
	v.visible(t, "Codex → "+projectTarget, true)
	v.click(t, "确认同步")
	extensionWait(t, v, "已同步 daily-notes")
	if content, err := os.ReadFile(projectTarget); err != nil || string(content) != manifest {
		t.Fatal("missing reviewed copy", err)
	}
	v.capture(t, "skills-matrix")
	v.click(t, "daily-notes · Claude Code")
	v.visible(t, "确认同步", false)
	v.visible(t, source, true)
	v.visible(t, projectTarget, true)
	v.capture(t, "skills-matrix-sources")
	v.click(t, "选择来源："+projectTarget)
	v.visible(t, "来源："+projectTarget, true)
	claudeTarget := filepath.Join(v.root, ".claude", "skills", "notes", "SKILL.md")
	v.visible(t, "Claude → "+claudeTarget, true)
	write(claudeTarget, "independent skill")
	v.click(t, "确认同步")
	extensionWait(t, v, "未覆盖")
	v.visible(t, "确认同步", true)
	if content, err := os.ReadFile(claudeTarget); err != nil || string(content) != "independent skill" {
		t.Fatal("independent skill overwritten", err)
	}
	if len(v.Untracked()) > 0 || len(v.StaticEffects()) > 0 {
		t.Error(v.Untracked(), v.StaticEffects())
	}
}
