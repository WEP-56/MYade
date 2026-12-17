package app

import (
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/workspace"
)

func TestWorkspaceLauncher(t *testing.T) {
	a := New()
	t.Cleanup(func() { _ = a.Close() })
	v := liveTestUI{Tester: ui.NewTester(a.View, 1440, 900), app: a}
	click := func(label string) {
		t.Helper()
		v.click(t, label)
		v.Advance(300 * time.Millisecond)
	}
	check := func(active string, tabs ...string) {
		t.Helper()
		p := a.panelProject()
		if !a.workspaceOpen.Peek() || p.activeTab.Peek() != active || !slices.Equal(p.tabs.Peek(), tabs) {
			t.Fatalf("want %s in %v, got %s in %v", active, tabs, p.activeTab.Peek(), p.tabs.Peek())
		}
	}
	click("展开右侧面板")
	check(newTab, newTab)
	v.capture(t, "workspace-launcher")
	for _, kind := range workspaceTabOrder {
		click("打开 " + workspaceTabs[kind].Label)
		check(kind, kind)
		click("关闭" + workspaceTabs[kind].Label)
		check(newTab, newTab)
	}
	click("打开 文件")
	click("新建标签页")
	click("新建标签页")
	check(newTab, "files", newTab)
	if !v.HasText("新开一个") {
		t.Fatal("missing open panel indicator")
	}
	click("打开 变更")
	click("新建标签页")
	click("打开 文件")
	extra := a.panelProject().activeTab.Peek()
	if extra == "files" || dockKind(extra) != "files" {
		t.Fatal(extra)
	}
	a.closeWorkspaceTab(extra)
	v.Advance(300 * time.Millisecond)
	click("关闭变更")
	check("files", "files")
	click("收起工作区")
	if a.workspaceOpen.Peek() {
		t.Fatal("pane did not collapse")
	}
	v.Key(ui.Ctrl, ui.KeyPeriod)
	v.Advance(300 * time.Millisecond)
	check("files", "files")
	for _, kind := range workspaceTabOrder[1:] {
		click("新建标签页")
		click("打开 " + workspaceTabs[kind].Label)
	}
	click("新建标签页")
	check(newTab, "files", "git", "terminal", "browser", "design", newTab)
	v.capture(t, "workspace-many-tabs")
	a.closeWorkspaceTab(newTab)
	a.panelProject().activeTab.Set("files")
	v.Advance(300 * time.Millisecond)
	a.closeWorkspaceTab("files")
	v.Advance(300 * time.Millisecond)
	check("git", "git", "terminal", "browser", "design")
	click("新建标签页")
	click("打开 文件")
	check("files", "git", "terminal", "browser", "design", "files")
	v.Resize(960, 600)
	v.Advance(300 * time.Millisecond)
	if !v.HasText("新建标签页") || !v.HasText("收起工作区") {
		t.Fatal("narrow workspace lost its active tab or controls")
	}
	v.Resize(1440, 900)
	v.Advance(300 * time.Millisecond)
	click("新建标签页")
	click("关闭新标签页")
	check("files", "git", "terminal", "browser", "design", "files")
	click("新建标签页")
	click("打开 终端")
	check("terminal:2", "git", "terminal", "browser", "design", "files", "terminal:2")
	a.draftProject.Set("other")
	v.Advance(300 * time.Millisecond)
	check(newTab, newTab)
	click("关闭新标签页")
	if a.workspaceOpen.Peek() {
		t.Fatal("closing the only launcher should fold the pane")
	}
	a.activatePreview("https://example.org/")
	v.Advance(300 * time.Millisecond)
	check("browser", "browser")
	if !v.HasText("https://example.org/") {
		t.Fatal("missing preview address")
	}
	a.draftProject.Set("")
	v.Advance(300 * time.Millisecond)
	check("terminal:2", "git", "terminal", "browser", "design", "files", "terminal:2")
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
}

func TestWorkspaceFilePreviewAndCollapsedDiff(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "visible.go"), []byte("package previewvisible\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a := New()
	t.Cleanup(func() { _ = a.Close() })
	p := newPanelProjectState(root)
	a.panelStates["test-project"] = p
	a.draftProject.Set("test-project")
	p.selected.Set("visible.go")
	p.document.Set(&workspace.Document{Text: "package previewvisible\n", Lines: 1, Encoding: "UTF-8"})
	p.git.Set(workspace.GitSnapshot{
		Branch: "main", Files: 2, Added: 2,
		Changes: []workspace.Change{
			{Path: "visible.go", Code: "diff --git a/visible.go b/visible.go\n+package previewvisible\n", Added: 1},
			{Path: "second.go", Code: "diff --git a/second.go b/second.go\n+package second\n", Added: 1},
		},
	})
	a.workspaceWidth.Set(650)
	a.openWorkspaceTab("files")
	v := ui.NewTester(a.View, 1440, 900)
	t.Cleanup(v.Close)
	if !v.HasText("visible.go") || !v.HasText("1 行 · UTF-8") {
		t.Fatalf("file selection or preview metadata missing: %q", v.Texts())
	}
	if v.HasText("diff --git") {
		t.Fatal("diff content should start collapsed")
	}
	if dir := os.Getenv("MYADE_QA_DIR"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "workspace-file-preview.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, v.Image()); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		_ = f.Close()
	}
	if err := v.Click("收起目录栏"); err != nil {
		t.Fatal(err)
	}
	if p.fileTreeOpen.Peek() {
		t.Fatal("directory tree did not collapse")
	}
	if err := v.Click("展开目录栏"); err != nil {
		t.Fatal(err)
	}
	if !p.fileTreeOpen.Peek() {
		t.Fatal("directory tree did not reopen")
	}
	divider, ok := v.Find("调整目录栏宽度")
	if !ok {
		t.Fatal("directory resize handle is not accessible")
	}
	before := p.fileTreeWidth.Peek()
	v.Drag(ui.Point{X: divider.X + divider.W/2, Y: divider.Y + divider.H/2}, ui.Point{X: divider.X + divider.W/2 + 42, Y: divider.Y + divider.H/2})
	if p.fileTreeWidth.Peek() <= before {
		t.Fatalf("directory tree did not resize: before=%v after=%v", before, p.fileTreeWidth.Peek())
	}
	a.openWorkspaceTab("git")
	v.Frame()
	if v.HasText("diff --git") || v.HasText("package previewvisible") {
		t.Fatal("diff content should start collapsed after opening changes")
	}
	if !v.HasText("visible.go") || !v.HasText("second.go") || !v.HasText("未暂存") {
		t.Fatalf("collapsed diff rows are missing: %q", v.Texts())
	}
	if dir := os.Getenv("MYADE_QA_DIR"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "workspace-changes-collapsed.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, v.Image()); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		_ = f.Close()
	}
	if err := v.Click("展开差异 未暂存 second.go"); err != nil {
		t.Fatal(err)
	}
	if !v.HasText("diff --git a/second.go") || v.HasText("diff --git a/visible.go") {
		t.Fatalf("only the selected file diff should expand: %q", v.Texts())
	}
	if err := v.Click("收起差异 未暂存 second.go"); err != nil {
		t.Fatal(err)
	}
	if v.HasText("diff --git a/second.go") {
		t.Fatal("clicking the open row did not collapse its diff")
	}
	if err := v.Click("展开差异 未暂存 visible.go"); err != nil {
		t.Fatal(err)
	}
	if !v.HasText("diff --git a/visible.go") {
		t.Fatal("second diff did not expand")
	}
	if err := v.Click("丢弃 visible.go"); err != nil {
		t.Fatal(err)
	}
	if !v.HasText("确认丢弃此文件的未暂存修改？") {
		t.Fatal("discard confirmation did not appear")
	}
	if err := v.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if v.HasText("确认丢弃此文件的未暂存修改？") {
		t.Fatal("discard confirmation did not close")
	}

	// The tree fills a narrow panel when the file/preview split is collapsed.
	a.openWorkspaceTab("files")
	v.Frame()
	p.selected.Set("")
	a.workspaceWidth.Set(400)
	v.Frame()
	tree, ok := v.Find("项目目录")
	if !ok {
		t.Fatalf("narrow mode did not show the full-width directory list: %q", v.Texts())
	}
	if tree.W < 360 {
		t.Fatalf("narrow directory list did not fill the panel: %+v", tree)
	}
	if _, ok := v.Find("文件正文"); ok {
		t.Fatal("narrow mode should show the list before selecting a file")
	}
	a.workspaceWidth.Set(650)
	p.git.Set(workspace.GitSnapshot{Branch: "main", Files: 2, Changes: []workspace.Change{
		{Path: "same.go", Staged: true, Code: "diff --git a/same.go b/same.go\n+staged\n", Added: 1},
		{Path: "same.go", Code: "diff --git a/same.go b/same.go\n+unstaged\n", Added: 1},
	}})
	a.openWorkspaceTab("git")
	v.Frame()
	if v.HasText("diff --git") {
		t.Fatal("staged and unstaged changes should each start collapsed")
	}
	if err := v.Click("展开差异 已暂存 same.go"); err != nil {
		t.Fatal(err)
	}
	if !v.HasText("+staged") || v.HasText("+unstaged") {
		t.Fatalf("staged diff key collisions: %q", v.Texts())
	}
	if err := v.Click("展开差异 未暂存 same.go"); err != nil {
		t.Fatal(err)
	}
	if !v.HasText("+staged") || !v.HasText("+unstaged") {
		t.Fatalf("same-path diffs should expand independently: %q", v.Texts())
	}
	if dir := os.Getenv("MYADE_QA_DIR"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "workspace-changes-expanded.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, v.Image()); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		_ = f.Close()
	}
}

func TestWorkspaceIndependentLocalShells(t *testing.T) {
	if runtime.GOOS != "linux" || os.Getenv("MYGO_GHOSTTY_VT") == "" {
		t.Skip("requires explicit native VT plugin on Linux")
	}
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("HOME", t.TempDir())
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	a.openWorkspaceTab("terminal")
	v.Advance(350 * time.Millisecond)
	p := a.panelProject()
	one := p.term
	id := a.newDockInstance("terminal")
	v.Advance(350 * time.Millisecond)
	two := p.dockPanel(id).term
	if one == nil || two == nil || one == two {
		t.Fatal("expected two real terminals")
	}
	two.Send([]byte("export DOCKTEST=two\n"))
	one.Send([]byte("export DOCKTEST=one\n"))
	wait := func(read func() string, label string) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for !strings.Contains(read(), label) && time.Now().Before(deadline) {
			time.Sleep(15 * time.Millisecond)
		}
		if !strings.Contains(read(), label) {
			t.Fatalf("missing %q in %q", label, read())
		}
	}
	one.Send([]byte("echo identity-$DOCKTEST\n"))
	two.Send([]byte("echo identity-$DOCKTEST\n"))
	wait(one.Text, "identity-one")
	wait(two.Text, "identity-two")
	a.closeWorkspaceTab("terminal")
	v.Advance(350 * time.Millisecond)
	select {
	case <-one.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("closed shell still running")
	}
	if !p.hasTerminal() || p.activeTab.Peek() != id {
		t.Fatal("remaining shell did not survive")
	}
	two.Send([]byte("echo alive-$DOCKTEST\n"))
	wait(two.Text, "alive-two")
	a.closeWorkspaceTab(id)
	if p.hasTerminal() {
		t.Fatal("shell retained after last instance closed")
	}
}
