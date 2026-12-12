package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"myade/internal/agent"
	"myade/internal/data"

	"github.com/egoist/mygo/ui"
)

func TestLiveDeleteConversationAndRemoveWorkspaceGuard(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	run := v.send(t, "保留工作区")
	id := run.id
	if err := v.RightClick("会话：保留工作区"); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	v.checkDisabled(t, true, "删除会话")
	v.Key(0, ui.KeyEscape)
	v.Frame()
	if err := v.RightClick("项目：测试项目"); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	v.click(t, "移除工作区")
	if a.removal.Peek() != (removalTarget{}) || len(a.projectList()) != 1 || len(v.host.cancels) > 0 {
		t.Fatal("allowed removing a workspace containing a running session")
	}
	run.finish(nil)
	v.Frame()

	a.draft.Set("保留草稿直到确认")
	a.catalogs[id] = &agent.Catalog{}
	a.usage[id] = agent.Usage{Total: 100}
	v.Frame()
	for _, confirm := range []bool{false, true} {
		if err := v.RightClick("会话：保留工作区"); err != nil {
			t.Fatal(err)
		}
		v.Frame()
		v.click(t, "删除会话")
		if !v.Focused("取消删除会话") {
			t.Fatal("focus should default to cancel")
		}
		if !confirm {
			v.Key(0, ui.KeyEscape)
			v.Frame()
			if a.activeConv.Peek() != id || a.draft.Peek() != "保留草稿直到确认" {
				t.Fatal("cancelled deletion changed the active session")
			}
			continue
		}
		v.capture(t, "confirm-delete-conversation")
		v.click(t, "确认删除会话")
	}
	if a.activeConv.Peek() != "" || len(a.convs) > 0 || a.draft.Peek() != "" || a.drafts[id] != "" || a.catalogs[id] != nil || a.usage[id].Total != 0 || a.draftProject.Peek() != a.projects[0].ID {
		t.Fatal("deletion left session state or lost the current workspace")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	b := New()
	if err := b.attachLocal(filepath.Join(v.root, "sessions.json")); err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if len(b.convs) != 0 || len(b.projectList()) != 1 {
		t.Fatal("session deletion did not persist")
	}
}

func TestArchiveSettingsSearchRestoreAndDelete(t *testing.T) {
	a := New()
	dir := t.TempDir()
	if err := a.attachLocal(filepath.Join(dir, "sessions.json")); err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	p, err := a.importProject("本地项目", dir)
	if err != nil {
		t.Fatal(err)
	}
	a.draftProject.Set(p.ID)
	for _, name := range []string{"History", "要恢复的记录", "当前会话"} {
		a.startNewSession(p.ID)
		a.draft.Set(name)
		a.createSession()
	}
	a.convs[1].Archived, a.convs[2].Archived = true, true
	active := a.activeConv.Peek()
	a.draft.Set("不应丢失的草稿")
	v := liveTestUI{Tester: ui.NewTester(a.View, 960, 600), app: a}
	v.Key(ui.Ctrl, ui.KeyK)
	v.Frame()
	v.visible(t, "History", false)
	v.Key(0, ui.KeyEscape)
	v.Key(ui.Ctrl, ui.KeyComma)
	v.Frame()
	v.click(t, "归档")
	if err := v.Focus("搜索归档会话"); err != nil {
		t.Fatal(err)
	}
	v.Type("hisToRy")
	v.Frame()
	v.visible(t, "要恢复的记录", false)
	v.click(t, "删除归档会话：History")
	v.click(t, "取消删除会话")
	if len(a.convs) != 3 || !a.settingsOpen.Peek() {
		t.Fatal("cancelled delete should return to archive")
	}
	v.click(t, "删除归档会话：History")
	v.click(t, "确认删除会话")
	v.visible(t, "没有匹配的归档会话", true)
	if len(a.convs) != 2 || a.activeConv.Peek() != active || a.draft.Peek() != "不应丢失的草稿" {
		t.Fatal("deleting an unrelated archived session changed current draft")
	}
	if err := v.Focus("搜索归档会话"); err != nil {
		t.Fatal(err)
	}
	v.Key(ui.Ctrl, ui.KeyA)
	v.Type("本地项目")
	v.Frame()
	v.click(t, "恢复归档会话：要恢复的记录")
	v.visible(t, "没有匹配的归档会话", true)
	v.click(t, "关闭设置")
	v.visible(t, "要恢复的记录", true)
	if a.convs[1].Archived || len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal("restore or reactive bindings failed", v.Untracked(), v.StaticEffects())
	}
}

func TestRemoveWorkspacePreservesFilesAndHistoryOnReimport(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(t.TempDir(), "sessions.json")
	file := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(file, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	a := New()
	if err := a.attachLocal(state); err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	p, err := a.importProject("例子", dir)
	if err != nil {
		t.Fatal(err)
	}
	a.draftProject.Set(p.ID)
	a.draft.Set("留存的会话")
	a.createSession()
	id := a.activeConv.Peek()
	a.panelProject()
	v := liveTestUI{Tester: ui.NewTester(a.View, 960, 600), app: a}
	for _, confirm := range []bool{false, true} {
		if err := v.RightClick("项目：例子"); err != nil {
			t.Fatal(err)
		}
		v.Frame()
		v.click(t, "移除工作区")
		if !confirm {
			v.click(t, "取消移除工作区")
			if a.activeConv.Peek() != id || len(a.projectList()) != 1 {
				t.Fatal("cancel removed project or cleared conversation")
			}
			continue
		}
		v.capture(t, "confirm-remove-project")
		v.click(t, "确认移除工作区")
	}
	v.Advance(300 * time.Millisecond)
	if a.activeConv.Peek() != "" || a.activeProjectID() != "" || len(a.projectList()) != 0 || a.panelStates[p.ID] != nil {
		t.Fatal("active workspace state not detached")
	}
	v.visible(t, "还没有项目", true)
	v.Key(ui.Ctrl, ui.KeyK)
	v.Frame()
	v.visible(t, "例子", false)
	v.visible(t, "留存的会话", false)
	v.Key(0, ui.KeyEscape)
	v.Frame()
	v.click(t, "选择工作区")
	v.visible(t, "还没有添加工作区", true)
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	b := New()
	if err := b.attachLocal(state); err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if len(b.projectList()) != 0 || len(b.convs) != 1 || b.convByID(id) == nil {
		t.Fatal("workspace view removal lost history or did not persist")
	}
	back, err := b.importProject("other", dir)
	if err != nil || back.ID != p.ID || back.Hidden || len(b.projects) != 1 || len(b.convsOf(back.ID, false)) != 1 {
		t.Fatalf("reimport lost project identity: %#v %v", back, err)
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != "untouched" {
		t.Fatal("project file modified by list removal")
	}
}

func TestRemovalRechecksRunningTurn(t *testing.T) {
	a := New()
	a.projects = []data.Project{{ID: "p", Name: "项目", Expanded: true}}
	a.convs = []data.Conversation{{ID: "s", Title: "签字前", ProjectID: "p", AgentID: "codex", Messages: []data.Message{{ID: "m", Role: "user", Turn: &data.Turn{State: data.TurnDone}}}}}
	v := liveTestUI{Tester: ui.NewTester(a.View, 960, 600), app: a}
	for _, project := range []bool{false, true} {
		confirm := "确认删除会话"
		if project {
			if err := v.RightClick("项目：项目"); err != nil {
				t.Fatal(err)
			}
			v.Frame()
			v.click(t, "移除工作区")
			confirm = "确认移除工作区"
		} else {
			if err := v.RightClick("会话：签字前"); err != nil {
				t.Fatal(err)
			}
			v.Frame()
			v.click(t, "删除会话")
		}
		a.convs[0].Messages[0].Turn.State = data.TurnRunning
		v.click(t, confirm)
		if len(a.convs) != 1 || len(a.projectList()) != 1 {
			t.Fatal("newly running session not protected at confirm time")
		}
		a.convs[0].Messages[0].Turn.State = data.TurnDone
	}
}

func TestHiddenProjectArchiveActions(t *testing.T) {
	a := New()
	a.projects = []data.Project{{ID: "hidden", Name: "隐藏项目", Hidden: true}}
	a.convs = []data.Conversation{
		{ID: "s1", Title: "恢复我", ProjectID: "hidden", AgentID: "codex", Archived: true},
		{ID: "s2", Title: "删除我", ProjectID: "hidden", AgentID: "codex", Archived: true},
	}
	v := liveTestUI{Tester: ui.NewTester(a.View, 960, 600), app: a}
	v.Key(ui.Ctrl, ui.KeyComma)
	v.Frame()
	v.click(t, "归档")
	v.visible(t, "工作区已移除", true)
	v.checkDisabled(t, true, "查看归档会话：恢复我")
	v.click(t, "删除归档会话：删除我")
	v.click(t, "确认删除会话")
	if len(a.projectList()) != 0 || len(a.convs) != 1 {
		t.Fatal("deleting archive row must not resurrect a hidden workspace")
	}
	v.click(t, "恢复归档会话：恢复我")
	v.visible(t, "还没有归档会话", true)
	v.click(t, "关闭设置")
	v.visible(t, "恢复我", true)
	if len(a.projectList()) != 1 || !a.projects[0].Expanded || a.convs[0].Archived {
		t.Fatal("explicit project + archive restore failed")
	}
}

func TestSessionAndWorkspaceAttachmentIsolation(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	run := v.send(t, "会话附件")
	run.finish(nil)
	v.Frame()

	if err := a.attachBitmap(testPicture(t)); err != nil {
		t.Fatal(err)
	}
	clipboardPath := a.attachments[0].Path
	originalFile := filepath.Join(v.root, "keep-this.txt")
	if err := os.WriteFile(originalFile, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	a.attachPaths([]string{originalFile})
	v.Frame()
	if err := v.RightClick("会话：会话附件"); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	v.click(t, "删除会话")
	v.click(t, "确认删除会话")
	if _, err := os.Stat(clipboardPath); !os.IsNotExist(err) {
		t.Fatalf("unreferenced clipboard image was not removed: %v", err)
	}
	if got, err := os.ReadFile(originalFile); err != nil || string(got) != "keep" {
		t.Fatalf("original attachment was modified: %q %v", got, err)
	}
	if len(a.attachmentDrafts[run.id]) != 0 {
		t.Fatal("deleted conversation still has an attachment draft")
	}

	project := a.projects[0]
	a.attachPaths([]string{originalFile})
	v.Frame()
	if err := v.RightClick("项目：测试项目"); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	v.click(t, "移除工作区")
	v.click(t, "确认移除工作区")
	if len(a.attachments) != 0 || len(a.attachmentDrafts["new:"+project.ID]) != 1 {
		t.Fatal("workspace attachment escaped its removed workspace")
	}
	readded, err := a.importProject(project.Name, project.Path)
	if err != nil || readded.ID != project.ID {
		t.Fatalf("workspace was not restored: %v %v", readded, err)
	}
	a.startNewSession(readded.ID)
	if len(a.attachments) != 1 || a.attachments[0].Path != originalFile {
		t.Fatal("re-added workspace lost its attachment draft")
	}
}
