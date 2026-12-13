package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPiNativeHistory(t *testing.T) {
	base, dir := t.TempDir(), t.TempDir()
	cfg := Config{NativeID: "568477db-827f-7ca3-b470-a8234fd39c50", Cwd: dir, env: map[string]string{"PI_CODING_AGENT_DIR": base}}
	file, pre, err := piTranscript(base, dir, cfg.NativeID, "2026-12-13T12-03-00-743Z")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	stamp := pre + "00000001"
	head := fmt.Sprintf(`{"type":"session","version":3,"id":"%s","cwd":%q}
`, cfg.NativeID, dir)
	history := `{"type":"message","id":"00000001","parentId":null,"message":{"role":"user","content":"anchor"}}
{"type":"message","id":"00000002","parentId":"00000001","message":{"role":"user","content":"sibling"}}
{"type":"message","id":"00000003","parentId":"00000001","message":{"role":"user","content":"question"}}
{"type":"message","id":"00000004","parentId":"00000003","message":{"role":"assistant","content":[{"type":"text","text":"first"},{"type":"thinking","text":"hidden"}],"stopReason":"toolUse"}}
{"type":"message","id":"00000005","parentId":"00000004","message":{"role":"toolResult","content":"hidden"}}
{"type":"message","id":"00000006","parentId":"00000005","message":{"role":"assistant","content":[{"type":"text","text":"answer"}],"stopReason":"stop"}}
{"type":"message","id":"00000007","parentId":"00000006","message":{"role":"user","content":"pending"}}
`
	save := func(s string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	save(head + history)
	rows, err := ReadPiHistory(t.Context(), cfg, stamp)
	if err != nil || len(rows) != 3 || rows[0].ID != stamp || rows[1].ID != pre+"00000003" || rows[1].UserText != "question" || rows[1].AssistantText != "first\n\nanswer" || rows[1].Status != "completed" || rows[2].Status != "incomplete" {
		t.Fatalf("rows: %+v %v", rows, err)
	}
	if rows, err = ReadPiHistory(t.Context(), cfg, pre+"00000003"); err != nil || len(rows) != 2 {
		t.Fatal("failed to read incremental marker")
	}
	for _, bad := range []string{"", pre + "00000002", pre + "00000004", pre + "deadbeef", pre + "../../other", "../anything"} {
		if _, err := ReadPiHistory(t.Context(), cfg, bad); err == nil {
			t.Errorf("accepted invalid cursor %q", bad)
		}
	}
	for _, body := range []string{
		strings.Replace(head, cfg.NativeID, "other", 1) + history,
		strings.Replace(head, fmt.Sprintf("%q", dir), `"missing"`, 1) + history,
		head + strings.TrimSuffix(history, "\n"),
		head + history + `{"type":"context_edit","id":"00000008","parentId":"00000007","targetId":"00000003","replacement":null}` + "\n",
		head + history + `{"type":"message","id":"00000003","parentId":"00000007"}` + "\n",
		head + history + `{"type":"message","id":"00000008","parentId":"00000009"}` + "\n",
	} {
		save(body)
		if _, err := ReadPiHistory(t.Context(), cfg, stamp); err == nil {
			t.Error("accepted invalid history")
		}
	}
	other := filepath.Join(t.TempDir(), "fixture.jsonl")
	save(head + history)
	if err := os.Rename(file, other); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, file); err == nil {
		if _, err := ReadPiHistory(t.Context(), cfg, stamp); err == nil {
			t.Error("followed symlink")
		}
	}
}
