package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestFileTreeOpeningModes(t *testing.T) {
	root := t.TempDir()
	const rel = "文 档/说明%20#L2.md"
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.Mkdir(filepath.Dir(full), 0700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{full, filepath.Join(root, "other.txt"), filepath.Join(root, "tool.exe")} {
		if err := os.WriteFile(file, []byte("preview "+filepath.Base(file)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	v := newLiveTestUI(t, root)
	defer v.Close()
	a := v.app
	var opened, revealed string
	var openErr error
	a.openPath = func(path string) error { opened = path; return openErr }
	a.showItemInFolder = func(path string) { revealed = path }
	p := a.panelProject()
	a.workspaceWidth.Set(650)
	v.click(t, "展开右侧面板")
	v.Advance(300 * time.Millisecond)
	v.click(t, "打开 文件")
	wait := func(ok func() bool) {
		t.Helper()
		until := time.Now().Add(3 * time.Second)
		for !ok() {
			if time.Now().After(until) {
				t.Fatalf("file tree did not settle: %q", v.Texts())
			}
			runtime.Gosched()
			v.Frame()
		}
	}
	menu := func(name string) {
		t.Helper()
		if err := v.RightClick("项目条目：" + name); err != nil {
			t.Fatal(err)
		}
		v.Frame()
	}
	wait(func() bool { return v.HasText("文 档") })
	v.click(t, "项目条目：文 档")
	wait(func() bool { return v.HasText(filepath.Base(full)) })
	v.click(t, "项目条目：other.txt")
	wait(func() bool { return p.document.Peek() != nil })
	menu(rel)
	v.capture(t, "file-opening-menu")
	v.visible(t, "复制绝对路径", false)
	v.visible(t, "添加为对话附件", false)
	v.click(t, "用系统默认应用打开")
	if opened != full || revealed != "" || p.selected.Peek() != "other.txt" {
		t.Fatalf("wrong open target: open=%q reveal=%q preview=%q", opened, revealed, p.selected.Peek())
	}
	menu(rel)
	v.click(t, "在文件管理器中定位")
	if revealed != full || p.selected.Peek() != "other.txt" {
		t.Fatalf("wrong reveal target: %q", revealed)
	}
	menu("tool.exe")
	v.visible(t, "用系统默认应用打开", false)
	v.click(t, "在文件管理器中定位")
	if revealed != filepath.Join(root, "tool.exe") || opened != full {
		t.Fatal("revealing a binary should not run it")
	}
	menu(rel)
	v.click(t, "在 MYade 中预览")
	first := p
	p = first.dockPanel(first.activeTab.Peek())
	if p == first || first.selected.Peek() != "other.txt" || first.document.Peek() == nil {
		t.Fatal("opening a new preview must preserve other.txt in its own tab")
	}
	wait(func() bool { return p.document.Peek() != nil })
	if p.selected.Peek() != rel || p.document.Peek().Text != "preview "+filepath.Base(full) {
		t.Fatalf("wrong preview target: %q", p.selected.Peek())
	}
	wait(func() bool { return v.HasText("other.txt") })
	tabs := len(first.tabs.Peek())
	original := first.activeTab.Peek()
	v.click(t, "项目条目：other.txt")
	v.click(t, "项目条目：other.txt")
	v.Advance(350 * time.Millisecond)
	if p.selected.Peek() != rel || len(first.tabs.Peek()) != tabs+1 || first.dockPanel(first.activeTab.Peek()).selected.Peek() != "other.txt" {
		t.Fatal("double click should open exactly one new tab")
	}
	a.openWorkspaceTab(original)
	v.Frame()
	v.click(t, "项目条目：other.txt")
	v.Advance(350 * time.Millisecond)
	if p.selected.Peek() != "other.txt" || len(first.tabs.Peek()) != tabs+1 || first.dockPanel(first.activeTab.Peek()) != p {
		t.Fatal("single click should reuse the current tab even if another tab has the file")
	}
	a.openWorkspaceTab("files")
	v.Advance(300 * time.Millisecond)
	wait(func() bool { return v.HasText(filepath.Base(full)) })
	openErr = errors.New("unavailable")
	menu(rel)
	v.click(t, "用系统默认应用打开")
	v.visible(t, "无法打开此文件，请检查系统默认应用", true)
	opened = ""
	menu(rel)
	if err := os.Rename(full, full+".new"); err != nil {
		t.Fatal(err)
	}
	v.click(t, "用系统默认应用打开")
	if opened != "" {
		t.Fatal("opened a stale file")
	}
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
}
