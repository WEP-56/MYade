package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/data"
)

func chatMenuAt(t *testing.T, v *ui.Tester, label string, x float32) []string {
	t.Helper()
	r, ok := v.Find(label)
	if !ok {
		t.Fatalf("missing %q in %q", label, v.Texts())
	}
	v.RightClickAt(ui.Point{X: r.X + x, Y: r.Y + r.H/2})
	if len(v.Menu()) == 0 {
		t.Fatalf("no menu on %q", label)
	}
	return v.Menu()
}

func chooseChatMenu(t *testing.T, v *ui.Tester, item string) {
	t.Helper()
	if err := v.ChooseMenuItem(item); err != nil {
		t.Fatalf("%v; available: %q", err, v.Menu())
	}
}

func TestChatLinkMenuWeb(t *testing.T) {
	a := NewTimelinePreview()
	t.Cleanup(func() { _ = a.Close() })
	const site = "https://example.org/a(b)?x=1#link"
	const sent = site + "). 后面不是链接"
	const answer = "打开网页 普通的文字也能复制"
	msg := &a.convs[0].Messages[0]
	msg.Content = sent
	msg.Turn.Entries[2].Text = "[打开网页](https://example.org/docs%20here) 普通的文字也能复制"
	v := ui.NewTester(a.View, 1440, 900)
	t.Cleanup(v.Close)
	v.Advance(300 * time.Millisecond)
	openPreviewTurnProcess(t, v)

	chatMenuAt(t, v, sent, 10)
	chooseChatMenu(t, v, "复制地址")
	if v.Clipboard() != site || len(v.OpenedURLs()) != 0 {
		t.Fatalf("sent URL punctuation: %q, opened %v", v.Clipboard(), v.OpenedURLs())
	}
	chatMenuAt(t, v, sent, 10)
	chooseChatMenu(t, v, "在系统浏览器中打开")
	if !slices.Equal(v.OpenedURLs(), []string{site}) || a.workspaceOpen.Peek() {
		t.Fatalf("external action incorrectly routed: %q", v.OpenedURLs())
	}
	r, _ := v.Find(sent)
	if menu := chatMenuAt(t, v, sent, r.W-10); slices.Contains(menu, "复制地址") || slices.Contains(menu, "在 MYade 中预览") {
		t.Fatalf("sent link menu leaked onto surrounding text: %q", menu)
	}
	v.CloseMenu()
	v.Drag(ui.Point{X: r.X + r.W - 2, Y: r.Y + r.H/2}, ui.Point{X: r.X + 1, Y: r.Y + r.H/2})
	v.Key(ui.Cmd, ui.KeyC)
	if v.Clipboard() != sent {
		t.Fatalf("cannot select sent prose including URL: %q", v.Clipboard())
	}
	menu := chatMenuAt(t, v, answer, 106)
	if slices.Contains(menu, "复制地址") || slices.Contains(menu, "在 MYade 中预览") || !strings.Contains(strings.Join(menu, " "), "Markdown") {
		t.Fatalf("non-link lost Markdown menu: %q", menu)
	}
	v.CloseMenu()
	r, _ = v.Find(answer)
	y := r.Y + r.H/2
	v.Drag(ui.Point{X: r.X + 115, Y: y}, ui.Point{X: r.X + 2, Y: y})
	v.Key(ui.Cmd, ui.KeyC)
	if !strings.HasPrefix(v.Clipboard(), "打开网页 普通") {
		t.Fatalf("cannot copy across link: %q", v.Clipboard())
	}
	chatMenuAt(t, v, answer, 12)
	chooseChatMenu(t, v, "在 MYade 中预览")
	if p := a.panelProject(); p.activeTab.Peek() != "browser" || p.browser.current.Peek() != "https://example.org/docs%20here" || len(v.OpenedURLs()) != 1 {
		t.Fatalf("in-app route: %q, external: %q", p.browser.current.Peek(), v.OpenedURLs())
	}
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatalf("binding errors %v %v", v.Untracked(), v.StaticEffects())
	}
}

func TestChatLinkMenuFiles(t *testing.T) {
	a := NewTimelinePreview()
	t.Cleanup(func() { _ = a.Close() })
	root := t.TempDir()
	a.projects[0].Path = root
	path := filepath.Join(root, "a b.md")
	if err := os.WriteFile(path, []byte("first\nsecond\nthird\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var opened, shown string
	a.openPath = func(name string) error { opened = name; return nil }
	a.showItemInFolder = func(name string) { shown = name }
	msg := &a.convs[0].Messages[0]
	msg.Turn.Entries[2].Text = "[文档](a%20b.md#L2-L3)"
	msg.Turn.Entries[5].PreviewTarget = "a%20b.md:3:2"
	msg.Attachments = []data.Attachment{
		{ID: "local", Kind: "file", Path: filepath.Join(root, "a%20b.md"), Label: "显示名"},
		{ID: "other", Kind: "file", Path: filepath.Join(t.TempDir(), "x.md"), Label: "外部"},
	}
	v := ui.NewTester(a.View, 1440, 900)
	t.Cleanup(v.Close)
	v.Advance(300 * time.Millisecond)
	openPreviewTurnProcess(t, v)
	chatMenuAt(t, v, "附件 · 显示名", 12)
	chooseChatMenu(t, v, "复制文件路径")
	if v.Clipboard() != msg.Attachments[0].Path {
		t.Fatalf("attachment decoded as URL or read from label: %q", v.Clipboard())
	}
	if m := chatMenuAt(t, v, "附件 · 外部", 12); slices.Contains(m, "在 MYade 中预览") || slices.Contains(m, "用系统默认应用打开") {
		t.Fatalf("outside attachment: %q", m)
	}
	chooseChatMenu(t, v, "复制文件路径")
	if v.Clipboard() != msg.Attachments[1].Path {
		t.Fatalf("lost outside attachment path: %q", v.Clipboard())
	}
	chatMenuAt(t, v, "文档", 12)
	chooseChatMenu(t, v, "复制地址")
	if v.Clipboard() != "a%20b.md#L2-L3" {
		t.Fatalf("lost line anchor: %q", v.Clipboard())
	}
	if desktopFileManager {
		chatMenuAt(t, v, "文档", 12)
		chooseChatMenu(t, v, "用系统默认应用打开")
		chatMenuAt(t, v, "文件预览", 12)
		chooseChatMenu(t, v, "在文件管理器中定位")
		if opened != path || shown != path {
			t.Fatalf("resolved document: opened=%q shown=%q", opened, shown)
		}
	}
	chatMenuAt(t, v, "文档", 12)
	chooseChatMenu(t, v, "在 MYade 中预览")
	p := a.panelProject()
	if p.activeTab.Peek() != "files" || p.selected.Peek() != "a b.md" || p.line.Peek() != 2 {
		t.Fatalf("file preview: %q line %d", p.selected.Peek(), p.line.Peek())
	}
}

func TestChatLinkMenuLimits(t *testing.T) {
	a := NewTimelinePreview()
	t.Cleanup(func() { _ = a.Close() })
	a.projects[0].Path = t.TempDir()
	a.convs[0].Messages[0].Turn.Entries[2].Text = "[外部](../outside.txt)\n\n[登录](https://user@host.com)\n\n[其他](mailto:user@example.org)\n\n`run.cmd:7`"
	v := ui.NewTester(a.View, 1440, 900)
	t.Cleanup(v.Close)
	v.Advance(300 * time.Millisecond)
	openPreviewTurnProcess(t, v)
	for _, s := range []string{"外部", "登录", "其他", "run.cmd:7"} {
		m := chatMenuAt(t, v, s, 10)
		if slices.Contains(m, "用系统默认应用打开") || slices.Contains(m, "在系统浏览器中打开") || slices.Contains(m, "在 MYade 中预览") != (s == "run.cmd:7") {
			t.Errorf("unexpected menu for %q: %q", s, m)
		}
		v.CloseMenu()
	}
	if len(v.OpenedURLs()) != 0 {
		t.Fatal("merely showing menu opened a URL")
	}
}
