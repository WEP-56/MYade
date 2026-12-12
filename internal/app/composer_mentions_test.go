package app

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func waitMention(t *testing.T, v liveTestUI, label string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		v.Frame()
		if _, ok := v.Find(label); ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("no %s in %q", label, v.Texts())
		}
		runtime.Gosched()
	}
}

func TestMentionAtCaret(t *testing.T) {
	if m := mentionAt("看😀＠图 后文", 4, 4); m != (fileMention{2, 4, "图"}) {
		t.Errorf("wrong rune range: %+v", m)
	}
	for _, s := range []string{"name+tag@example.org", "https://x/@dist", "@q rest", "@q\n", "@@foo"} {
		n := len([]rune(s))
		if m := mentionAt(s, n, n); m.end != 0 {
			t.Errorf("%q triggered: %+v", s, m)
		}
	}
	if m := mentionAt("@abc", 1, 3); m.end != 0 {
		t.Error("replaced selection")
	}
	if got := mentionMatches([]string{"app/doc.md", "docs/page.md", "src/DOC.md"}, "src\\do"); !slices.Equal(got, []string{"src/DOC.md"}) {
		t.Fatalf("directory query: %q", got)
	}
}

func TestMentionPicker(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	t.Cleanup(v.Close)
	for _, dir := range []string{"a", "b", ".secret"} {
		if err := os.Mkdir(filepath.Join(v.root, dir), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(v.root, dir, "图 1.png"), []byte("not actually an image"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("看😀 后文")
	for range 3 {
		v.Key(0, ui.KeyLeft)
	}
	v.Type("＠图")
	waitMention(t, v, "引用文件：b/图 1.png")
	if _, ok := v.Find("引用文件：.secret/图 1.png"); ok {
		t.Fatal("hidden file")
	}
	v.capture(t, "mention-files")
	v.Key(0, ui.KeyDown)
	v.Key(0, ui.KeyEnter)
	if len(v.host.starts) != 0 || v.app.draft.Peek() != "看😀 后文" || !v.Focused("会话内容") || len(v.app.attachments) != 1 {
		t.Fatalf("accepted and sent or lost draft: %q, %v, %v", v.app.draft.Peek(), v.host.starts, v.app.attachments)
	}
	file := v.app.attachments[0]
	if file.Kind != "reference" || file.Label != "b/图 1.png" || file.Path != filepath.Join(v.root, "b", "图 1.png") {
		t.Fatalf("selected wrong item: %+v", file)
	}
	v.Type("这里")
	if got := v.app.draft.Peek(); got != "看😀这里 后文" {
		t.Fatalf("lost caret: %q", got)
	}
	v.Type("@a/")
	waitMention(t, v, "引用文件：a/图 1.png")
	v.click(t, "引用文件：a/图 1.png")
	if !v.Focused("会话内容") || len(v.app.attachments) != 2 || v.app.draft.Peek() != "看😀这里 后文" {
		t.Fatalf("mouse acceptance: %q %v", v.app.draft.Peek(), v.app.attachments)
	}
	v.click(t, "移除附件：a/图 1.png")
	v.Key(0, ui.KeyEnter)
	if len(v.host.starts) != 1 {
		t.Fatalf("not submitted: %q", v.Texts())
	}
	start := v.host.starts[0]
	files := start.request.Attachments
	if len(files) != 1 || files[0].Path != file.Path || !files[0].WorkspaceOnly || files[0].Image || start.text != "看😀这里 后文" {
		t.Fatalf("not a path reference: %+v %q", files, start.text)
	}
	start.finish(nil)
	v.Frame()
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatalf("bindings: %v %v", v.Untracked(), v.StaticEffects())
	}
}

func TestMentionEscapeIME(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	t.Cleanup(v.Close)
	file := filepath.Join(v.root, "sample.md")
	if err := os.WriteFile(file, []byte("one"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("a@example.org")
	if v.HasText("引用文件") {
		t.Fatal("email intercepted")
	}
	v.Type(" @sam")
	waitMention(t, v, "引用文件：sample.md")
	v.Compose("ni", 2)
	v.Key(0, ui.KeyEnter)
	if len(v.host.starts) != 0 || len(v.app.attachments) != 0 {
		t.Fatal("IME accepted or sent")
	}
	v.Compose("", 0)
	waitMention(t, v, "引用文件：sample.md")
	v.Key(0, ui.KeyEscape)
	if v.HasText("引用文件") || v.app.draft.Peek() != "a@example.org @sam" {
		t.Fatal("Esc modified draft")
	}
	v.Type("p")
	waitMention(t, v, "引用文件：sample.md")
	v.Key(0, ui.KeyHome)
	if v.HasText("引用文件") {
		t.Fatal("caret left query, menu stayed open")
	}
	v.Key(0, ui.KeyEnd)
	waitMention(t, v, "引用文件：sample.md")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	v.Key(0, ui.KeyEnter)
	if v.app.draft.Peek() != "a@example.org @samp" || len(v.app.attachments) != 0 || len(v.host.starts) != 0 {
		t.Fatal("failed selection dropped draft")
	}
	v.Type("xyz")
	waitMention(t, v, "没有匹配的文件")
	v.Key(0, ui.KeyEnter)
	if len(v.host.starts) != 0 {
		t.Fatal("sent empty picker")
	}
	v.Key(ui.Shift, ui.KeyEnter)
	if v.HasText("引用文件") || v.app.draft.Peek() != "a@example.org @sampxyz\n" {
		t.Fatalf("newline intercepted: %q", v.app.draft.Peek())
	}
}

func TestMentionWithoutProject(t *testing.T) {
	a := New()
	t.Cleanup(func() { _ = a.Close() })
	v := ui.NewTester(a.View, 1200, 800)
	t.Cleanup(v.Close)
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("@")
	if v.HasText("引用文件") || v.HasText("正在读取工作区文件名…") {
		t.Fatal("menu without workspace")
	}
}

func TestMentionSendRejectsChangedParent(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	t.Cleanup(v.Close)
	dir := filepath.Join(v.root, "src")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	external := t.TempDir()
	for _, d := range []string{dir, external} {
		if err := os.WriteFile(filepath.Join(d, "readme.md"), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("请看@src/")
	waitMention(t, v, "引用文件：src/readme.md")
	v.Key(0, ui.KeyTab)
	if len(v.app.attachments) != 1 || v.app.draft.Peek() != "请看" {
		t.Fatal("Tab did not attach")
	}
	if err := os.Rename(dir, filepath.Join(v.root, "backup")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, dir); err != nil {
		t.Skipf("symlinks not available: %v", err)
	}
	v.Key(0, ui.KeyEnter)
	if len(v.host.starts) != 0 || len(v.app.attachments) != 1 || v.app.draft.Peek() != "请看" || !v.HasText("src/readme.md：请选择当前工作区内可访问的普通文件") {
		t.Fatalf("lost draft or sent outside file: %v", v.Texts())
	}
}
