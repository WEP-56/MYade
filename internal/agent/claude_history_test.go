package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestClaudeNativeHistory(t *testing.T) {
	if _, err := claudeNode(); err != nil {
		t.Skip(err)
	}
	dir, base := t.TempDir(), t.TempDir()
	cfg := Config{Cwd: dir, NativeID: "568477db-827f-7ca3-b470-a8234fd39c50", env: map[string]string{"CLAUDE_CONFIG_DIR": base}}
	project := filepath.Join(base, "projects", regexp.MustCompile("[^a-zA-Z0-9]").ReplaceAllString(dir, "-"))
	if err := os.MkdirAll(project, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(project, cfg.NativeID+".jsonl")
	uuid := func(i int) string { return fmt.Sprintf("205047bd-d199-4cf6-ad90-%012d", i) }
	save := func(cwd string) {
		t.Helper()
		f, err := os.Create(file)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		i := 0
		add := func(role string, content any, stop string) {
			msg := map[string]any{"role": role, "content": content}
			if stop != "" {
				msg["stop_reason"] = stop
			}
			e := map[string]any{"sessionId": cfg.NativeID, "uuid": uuid(i), "type": role, "message": msg, "parentUuid": nil, "timestamp": "2026-12-13T12:34:56Z"}
			if cwd != "" {
				e["cwd"] = cwd
			}
			if i > 0 {
				e["parentUuid"] = uuid(i - 1)
			}
			i++
			if _, err := fmt.Fprintln(f, string(raw(e))); err != nil {
				t.Fatal(err)
			}
		}
		add("user", "start", "")
		add("assistant", "previous", "end_turn")
		add("user", "stopped", "")
		add("assistant", []any{map[string]string{"type": "thinking", "thinking": "hidden"}}, "tool_use")
		add("user", "[Request interrupted by user]", "")
		add("user", "next", "")
		add("assistant", []any{map[string]string{"type": "text", "text": "first"}}, "tool_use")
		add("user", []any{map[string]string{"type": "tool_result", "content": "hidden"}}, "")
		add("assistant", []any{map[string]string{"type": "text", "text": "second"}}, "end_turn")
		add("user", "unfinished", "")
	}
	save(dir)
	rows, err := ReadClaudeHistory(t.Context(), cfg, uuid(0))
	if err != nil || len(rows) != 4 || rows[1].Status != "interrupted" || rows[1].AssistantText != "" || rows[2].UserText != "next" || rows[2].AssistantText != "first\n\nsecond" || rows[2].Status != "completed" || rows[3].Status != "incomplete" {
		t.Fatalf("history: %+v %v", rows, err)
	}
	if _, err := ReadClaudeHistory(t.Context(), cfg, uuid(99)); err == nil {
		t.Error("accepted missing cursor")
	}
	for _, cwd := range []string{base, ""} {
		save(cwd)
		if _, err := ReadClaudeHistory(t.Context(), cfg, uuid(0)); err == nil {
			t.Errorf("accepted missing or different workspace: %q", cwd)
		}
	}
}
