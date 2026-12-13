package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestChatToolbarActions(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	a := v.app
	run := v.send(t, "项目工作区")
	v.click(t, "会话操作")
	v.checkDisabled(t, true, "归档会话", "从最近完成的回复分支")
	v.Key(0, ui.KeyEscape)
	run.finish(nil)
	v.Frame()
	v.click(t, "会话操作")
	v.click(t, "置顶会话")
	if !a.activeConversation().Pinned {
		t.Fatal("did not pin")
	}
	v.click(t, "会话操作")
	v.click(t, "取消置顶")
	if v.HasText("扩展与权限设置") {
		t.Fatal("placeholder remains in the chat toolbar")
	}
	v.click(t, "打开设置")
	if !a.settingsOpen.Peek() || v.HasText("扩展与权限") || !v.HasText("重新运行设置引导") {
		t.Fatal("placeholder remains or the Appearance guide entry was lost")
	}
	v.click(t, "关闭设置")
	v.click(t, "会话操作")
	v.click(t, "从最近完成的回复分支")
	if len(a.convs) != 2 || a.activeConversation().ID == run.id || a.activeConversation().Pinned {
		t.Fatal("fork action")
	}
	v.click(t, "会话操作")
	v.click(t, "归档会话")
	if !a.convs[0].Archived || a.convByID(run.id).Archived {
		t.Fatal("archived wrong conversation")
	}
}

func awaitHeaderItem(t *testing.T, v liveTestUI, item string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !v.HasText(item) {
		if time.Now().After(deadline) {
			t.Fatalf("missing %s in %v", item, v.Texts())
		}
		runtime.Gosched()
		v.Frame()
	}
}

func TestChatToolbarOpenWith(t *testing.T) {
	root := filepath.Join(t.TempDir(), "文 档 ; & % #")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	v := newLiveTestUI(t, root)
	defer v.Close()
	a := v.app
	launches := make(chan string, 3)
	finds := make(chan string, 3)
	a.workspaceApps = workspaceLaunchers{
		find: func(path string) []workspaceApp {
			finds <- path
			return []workspaceApp{{kind: openVSCode}, {kind: openStudio}, {kind: openExplorer}, {kind: openTerminal}, {kind: openGitBash}}
		},
		launch: func(tool workspaceApp, dir string) error { launches <- string(tool.kind) + ":" + dir; return nil },
	}
	r := v.send(t, "打开方式演练")
	r.finish(nil)
	a.draft.Set("待发送")
	v.Frame()
	if len(finds) != 0 {
		t.Fatal("eager discovery")
	}
	v.click(t, "会话操作")
	awaitHeaderItem(t, v, "打开方式")
	if path := <-finds; path != root {
		t.Fatal(path)
	}
	if err := v.Hover("打开方式"); err != nil {
		t.Fatal(err)
	}
	v.Advance(350 * time.Millisecond)
	awaitHeaderItem(t, v, "Git Bash")
	v.capture(t, "chat-toolbar")
	if len(launches) != 0 {
		t.Fatal("hover must not launch")
	}
	v.click(t, "VS Code")
	select {
	case got := <-launches:
		if got != "VS Code:"+root {
			t.Fatal(got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no click delivery")
	}
	if a.draft.Peek() != "待发送" || len(v.host.starts) != 1 || len(launches) != 0 || len(finds) != 0 {
		t.Fatal("extra launch, prompt or draft loss")
	}
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
}

func TestChatToolbarNoApps(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	var n atomic.Int32
	v.app.workspaceApps = workspaceLaunchers{find: func(root string) []workspaceApp { n.Add(1); return nil }, launch: func(workspaceApp, string) error { return errors.New("unexpected launch") }}
	r := v.send(t, "会话工具")
	r.finish(nil)
	v.Frame()
	if n.Load() != 0 {
		t.Fatal("eager discovery")
	}
	for i := int32(1); i <= 2; i++ {
		v.click(t, "会话操作")
		deadline := time.Now().Add(time.Second)
		for n.Load() < i && time.Now().Before(deadline) {
			runtime.Gosched()
			v.Frame()
		}
		v.Advance(220 * time.Millisecond)
		v.visible(t, "打开方式", false)
		v.visible(t, "复制项目路径", true)
		v.Key(0, ui.KeyEscape)
		v.Frame()
		if n.Load() != i {
			t.Fatal(n.Load())
		}
	}
	if len(v.Untracked()) != 0 {
		t.Fatal(v.Untracked())
	}
}

func TestChatToolbarDelayedDiscovery(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	a := v.app
	ready, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	a.workspaceApps = workspaceLaunchers{
		find: func(string) []workspaceApp {
			close(ready)
			<-release
			close(done)
			return []workspaceApp{{kind: openVSCode}}
		},
		launch: func(workspaceApp, string) error { t.Error("unexpected launch"); return errors.New("unexpected") },
	}
	v.click(t, "会话操作")
	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		t.Fatal("menu did not open")
	}
	a.draftProject.Set("")
	v.Frame()
	close(release)
	<-done
	v.Advance(200 * time.Millisecond)
	v.visible(t, "打开方式", false)
	v.visible(t, "复制项目路径", false)
}

func TestWorkspaceAppChoicesAndArgs(t *testing.T) {
	root := filepath.Join(t.TempDir(), "文 档 ; & % #")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	cmd := workspaceCommand(workspaceApp{kind: openVSCode, exe: filepath.Join(t.TempDir(), "Code.exe")}, root)
	if len(cmd.Args) != 2 || cmd.Args[1] != root {
		t.Fatal(cmd.Args)
	}
	paths := workspaceLocations{openVSCode: {"Code.exe", filepath.Join(root, "absent.exe")}, openTerminal: {filepath.Join(root, "wt.exe")}, openGitBash: {filepath.Join(root, "git-bash.exe")}, openStudio: {filepath.Join(root, "devenv.exe")}}
	exists := func(exe string) bool { return filepath.Base(exe) != "absent.exe" }
	options := workspaceOptions(root, paths, exists)
	if len(options) != 2 || options[0].kind != openTerminal || options[1].kind != openGitBash {
		t.Fatal(options)
	}
	for _, cmd := range []*workspaceApp{&options[0], &options[1]} {
		got := workspaceCommand(*cmd, root)
		if got.Dir != root || len(got.Args) > 1 && !slices.Equal(got.Args[1:], []string{"-d", "."}) {
			t.Fatal(got)
		}
	}
	for _, file := range []string{"project.csproj", "文 档.sln", "ambiguous.sln"} {
		if err := os.WriteFile(filepath.Join(root, file), nil, 0600); err != nil {
			t.Fatal(err)
		}
		options = workspaceOptions(root, paths, exists)
		if file == "ambiguous.sln" {
			if len(options) != 2 {
				t.Fatal(options)
			}
			continue
		}
		if len(options) != 3 || options[0].kind != openStudio {
			t.Fatal(options)
		}
		cmd := workspaceCommand(options[0], root)
		if !slices.Equal(cmd.Args, []string{paths[openStudio][0], filepath.Join(root, file)}) {
			t.Fatal(cmd.Args)
		}
	}
	if launchWorkspace(workspaceApp{kind: openExplorer}, root, func(string) []workspaceApp { return nil }, func(string) error { t.Fatal("missing app invoked"); return nil }) == nil {
		t.Fatal("accepted stale choice")
	}
}
