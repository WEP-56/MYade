package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/design"
)

func readPersonal(t *testing.T, root string) uiSnapshot {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, "ui-state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var state uiSnapshot
	if err = json.Unmarshal(b, &state); err != nil {
		t.Fatal(err)
	}
	return state
}

func TestPersonalDraftsAndPanesRestart(t *testing.T) {
	root := t.TempDir()
	v := newLiveTestUI(t, root)
	t.Cleanup(v.Close)
	first := v.send(t, "第一轮")
	first.finish(nil)
	v.Frame()
	v.click(t, "展开右侧面板")
	v.Advance(250 * time.Millisecond)
	v.click(t, "打开 浏览器")
	v.app.panelProject().browser.input.Set("https://user.invalid/private")
	v.app.panelProject().commitText.Set("不保存的提交内容")
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("  第一份草稿\n第二行 ")
	v.Key(ui.Ctrl, ui.KeyN)
	v.Frame()
	if v.app.workspaceOpen.Peek() {
		t.Fatal("new composer reused an existing chat's open panel")
	}
	another := v.send(t, "第二轮")
	another.finish(nil)
	v.Frame()
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("第二份草稿")
	v.Key(ui.Ctrl, ui.KeyN)
	v.Frame()
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("未创建会话的草稿")
	v.click(t, "会话：第一轮")
	if !v.app.workspaceOpen.Peek() || v.app.draft.Peek() != "  第一份草稿\n第二行 " {
		t.Fatal("lost first composer")
	}
	v.click(t, "会话：第二轮")
	if v.app.workspaceOpen.Peek() || v.app.draft.Peek() != "第二份草稿" {
		t.Fatal("leaked pane to second chat")
	}
	v.Key(ui.Ctrl, ui.KeyComma)
	v.Frame()
	v.click(t, "暖砂纸")
	v.click(t, "苔绿")
	v.click(t, "关闭设置")
	v.app.leftWidth.Set(276)
	v.app.workspaceWidth.Set(525)
	v.app.floatingPreview.Set(false)
	v.app.permission.Set(data.PermissionAuto)
	if err := v.app.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "ui-state.json"))
	if err != nil || strings.Contains(string(raw), "user.invalid") || strings.Contains(string(raw), "提交内容") || strings.Contains(string(raw), "第一轮") {
		t.Fatal("captured tabs, browser, or history", err)
	}
	b := newLiveTestUI(t, root)
	t.Cleanup(b.Close)
	a := b.app
	if a.appearance.Peek().Theme != design.WarmPaper || a.appearance.Peek().Accent != "#25906a" || a.leftWidth.Peek() != 276 || a.workspaceWidth.Peek() != 525 || a.floatingPreview.Peek() {
		t.Fatal("preferences missing", a.appearance.Peek())
	}
	if a.permission.Peek() != data.PermissionSupervised || a.draft.Peek() != "未创建会话的草稿" || a.workspaceOpen.Peek() {
		t.Fatal("wrong startup draft or permission", a.draft.Peek())
	}
	b.click(t, "会话：第一轮")
	if !a.workspaceOpen.Peek() || a.draft.Peek() != "  第一份草稿\n第二行 " || a.panelProject().activeTab.Peek() != newTab {
		t.Fatal("wrong reopened panel or draft")
	}
	b.click(t, "会话：第二轮")
	if a.workspaceOpen.Peek() || a.draft.Peek() != "第二份草稿" || len(b.host.starts) != 0 {
		t.Fatal("switched to wrong state or sent automatically")
	}
	b.Key(0, ui.KeyEscape)
	if err := b.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	b.Key(0, ui.KeyEnter)
	b.Frame()
	if len(b.host.starts) != 1 || b.host.starts[0].text != "第二份草稿" {
		t.Fatal("explicit submit lost draft")
	}
	b.host.starts[0].finish(nil)
	b.Frame()
	if err := a.FlushPreferences(); err != nil {
		t.Fatal(err)
	}
	if _, ok := readPersonal(t, root).Drafts[another.id]; ok {
		t.Fatal("sent draft would reappear")
	}
	if len(b.Untracked()) != 0 || len(b.StaticEffects()) != 0 {
		t.Fatal(b.Untracked(), b.StaticEffects())
	}
}

func TestPersonalEditArchiveDelete(t *testing.T) {
	root := t.TempDir()
	v := newLiveTestUI(t, root)
	t.Cleanup(v.Close)
	run := v.send(t, "已发送的原文")
	run.finish(nil)
	v.Frame()
	v.app.draft.Set("编辑前的草稿")
	parked := editPicture(t, v)
	v.click(t, "撤回并编辑消息")
	v.click(t, "确认重新编辑")
	v.app.draft.Set("未重发的新版本")
	unsent := editPicture(t, v)
	v.Key(ui.Ctrl|ui.Shift, ui.KeyA)
	v.Frame()
	if err := v.app.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(parked.Path); err != nil {
		t.Fatal("swept parked draft", err)
	}
	if _, err := os.Stat(unsent.Path); !os.IsNotExist(err) {
		t.Fatal("retained uncommitted edit image", err)
	}
	b := newLiveTestUI(t, root)
	t.Cleanup(b.Close)
	b.Key(ui.Ctrl, ui.KeyComma)
	b.Frame()
	b.click(t, "归档")
	b.click(t, "恢复归档会话：已发送的原文")
	b.click(t, "关闭设置")
	b.click(t, "会话：已发送的原文")
	if b.app.draft.Peek() != "编辑前的草稿" || b.app.editMessage.Peek() != "" || len(b.app.attachments) != 1 || b.app.attachments[0].Path != parked.Path || len(b.app.activeConversation().Messages) != 1 {
		t.Fatal("did not restore pre-edit state")
	}
	if err := b.RightClick("会话：已发送的原文"); err != nil {
		t.Fatal(err)
	}
	b.Frame()
	b.click(t, "删除会话")
	b.click(t, "确认删除会话")
	if err := b.app.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(parked.Path); !os.IsNotExist(err) {
		t.Errorf("unused clipboard file retained: %v", err)
	}
	if _, ok := readPersonal(t, root).Drafts[run.id]; ok {
		t.Fatal("deleted draft persisted")
	}
}

func TestPersonalNewDraftIsolation(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	v := newLiveTestUI(t, root)
	t.Cleanup(v.Close)
	p, err := v.app.importProject("另一个", other)
	if err != nil {
		t.Fatal(err)
	}
	v.app.draft.Set("项目甲")
	v.Frame()
	v.click(t, "选择工作区")
	v.click(t, "选择：另一个")
	if v.app.draft.Peek() != "" {
		t.Fatal("cross-project text leak")
	}
	v.app.draft.Set("项目乙")
	file := filepath.Join(other, "later.txt")
	if err := os.WriteFile(file, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	v.app.attachPaths([]string{file})
	if err := v.app.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	a := New()
	a.bindHost(v.host)
	if err := a.attachLocal(filepath.Join(root, "sessions.json")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	b := liveTestUI{Tester: ui.NewTester(a.View, 1440, 900), app: a, host: v.host, root: root}
	t.Cleanup(b.Close)
	if a.draftProject.Peek() != p.ID || a.draft.Peek() != "项目乙" || len(a.attachments) != 1 {
		t.Fatal("wrong project restored")
	}
	b.click(t, "创建会话")
	if len(b.host.starts) != 0 || len(a.attachments) != 1 || a.draft.Peek() != "项目乙" {
		t.Fatal("stale file was silently sent or lost")
	}
	b.click(t, "选择工作区")
	b.click(t, "选择：测试项目")
	if a.draft.Peek() != "项目甲" || len(a.attachments) != 0 {
		t.Fatal("other workspace stole attachments or text")
	}
}

func TestPersonalDebouncedFlushAndUnknownVersion(t *testing.T) {
	root := t.TempDir()
	v := newLiveTestUI(t, root)
	t.Cleanup(v.Close)
	path := filepath.Join(root, "ui-state.json")
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("unfinished")
	v.Advance(200 * time.Millisecond)
	v.Type("最新")
	v.Advance(200 * time.Millisecond)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("did not debounce typing")
	}
	v.Advance(time.Second)
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, err := os.Stat(path); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no automatic draft persistence")
		}
		runtime.Gosched()
	}
	key := v.app.composerKey()
	if readPersonal(t, root).Drafts[key].Text != "unfinished最新" {
		t.Fatal("stale saved draft")
	}
	v.Type(" now")
	if err := v.app.FlushPreferences(); err != nil {
		t.Fatal(err)
	}
	if readPersonal(t, root).Drafts[key].Text != "unfinished最新 now" {
		t.Fatal("shutdown barrier missed final keystroke")
	}
	if err := v.app.Close(); err != nil {
		t.Fatal(err)
	}
	const future = "{\"Version\":99}"
	if err := os.WriteFile(path, []byte(future), 0600); err != nil {
		t.Fatal(err)
	}
	a := New()
	if err := a.attachLocal(filepath.Join(root, "sessions.json")); err == nil || len(a.projects) != 1 {
		t.Fatal("future UI file corrupted history or went unnoticed")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != future {
		t.Fatal("overwrote future UI file")
	}
}

func TestPersonalCustomAccentAndLegacyHistory(t *testing.T) {
	dir := t.TempDir()
	sessions := filepath.Join(dir, "sessions.json")
	const legacy = `{"version":1,"projects":[{"ID":"p","Name":"Project"}],"conversations":[{"ID":"old","ProjectID":"p","Title":"Old"}]}`
	if err := os.WriteFile(sessions, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	for _, accent := range []string{"#3e21ba", "not-a-color"} {
		a := New()
		if err := a.attachLocal(sessions); err != nil {
			t.Fatal(err)
		}
		ap := design.DefaultAppearance
		ap.Theme, ap.Accent, ap.MonoFont, ap.FontScale, ap.Material = design.DeepOcean, accent, design.MonoCascadia, design.FontCompact, design.MaterialSolid
		a.appearance.Set(ap)
		if err := a.Close(); err != nil {
			t.Fatal(err)
		}
		if accent == "not-a-color" {
			ap.Accent = design.DefaultAppearance.Accent
		}
		b := New()
		if err := b.attachLocal(sessions); err != nil {
			t.Fatal(err)
		}
		if b.appearance.Peek() != ap || len(b.convs) != 1 || b.convs[0].ID != "old" {
			t.Fatalf("appearance or history changed: %+v", b.appearance.Peek())
		}
		if err := b.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if raw, err := os.ReadFile(sessions); err != nil || string(raw) != legacy {
		t.Fatal("settings writes rewrote a v1 transcript")
	}
}

func TestPersonalNeverOwnExternalPath(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(t.TempDir(), "myade-paste-12345.png")
	if err := os.WriteFile(real, []byte("not owned"), 0600); err != nil {
		t.Fatal(err)
	}
	p := uiSnapshot{Version: 1, Pictures: []string{filepath.Base(real)}, Drafts: map[string]localDraft{
		"new:": {Files: []data.Attachment{{ID: "file:" + real, Path: real, Kind: "image", Label: "伪造"}}},
	}}
	if err := writeLocal(filepath.Join(dir, "ui-state.json"), &p); err != nil {
		t.Fatal(err)
	}
	a := New()
	if err := a.attachLocal(filepath.Join(dir, "sessions.json")); err != nil {
		t.Fatal(err)
	}
	if len(a.ownedPictures) != 0 || len(a.attachments) != 1 || !a.attachments[0].Restored {
		t.Fatal("restored an external path as a managed image")
	}
	a.removeAttachment("file:" + real)
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(real); err != nil || string(raw) != "not owned" {
		t.Fatal("removed user's file")
	}
}
