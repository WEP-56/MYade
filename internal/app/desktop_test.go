package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestWindowsDesktopSettings(t *testing.T) {
	root := t.TempDir()
	v := newLiveTestUI(t, root)
	defer v.Close()
	a := v.app
	var login, reject bool
	var writes, adds, removes, hidden, minimized int
	shell := true
	d := &desktopState{
		path:  filepath.Join(root, "tray.json"),
		login: func() bool { return login },
		setLogin: func(on bool) error {
			writes++
			if reject {
				return errors.New("access denied")
			}
			login = on
			return nil
		},
		createTray: func() (func(), error) { adds++; return func() { removes++ }, nil },
		shellReady: func() bool { return shell },
		hide:       func() { hidden++ }, minimize: func() { minimized++ },
	}
	a.desktop = d
	if err := d.restore(); err != nil || d.interceptClose() {
		t.Fatalf("defaults must exit normally: %v", err)
	}
	run := v.send(t, "保留正在运行的任务")
	v.click(t, "打开设置")
	v.click(t, "启动与托盘")
	check := func(label string, want bool) {
		t.Helper()
		got, ok := v.AccessByRole(ui.RoleSwitch, label)
		if !ok || got.Checked != want {
			t.Fatalf("switch %q: found=%v on=%v, want %v", label, ok, got.Checked, want)
		}
	}
	check("开机自启", false)
	check("显示托盘图标", false)
	if writes != 0 || adds != 0 {
		t.Fatal("opening settings changed system state")
	}
	v.click(t, "开机自启")
	check("开机自启", true)
	if !login || writes != 1 {
		t.Fatal("login switch not applied")
	}
	v.click(t, "开机自启")
	reject = true
	v.click(t, "开机自启")
	check("开机自启", false)
	v.visible(t, "未能更改开机自启，请检查 Windows 启动应用设置", true)
	reject = false
	v.click(t, "开机自启")
	writesBeforeReopen := writes
	shell = false
	v.click(t, "最小化到托盘")
	check("显示托盘图标", false)
	v.visible(t, "Windows 托盘暂不可用", true)
	shell = true
	v.click(t, "显示托盘图标")
	if adds != 1 || d.interceptClose() {
		t.Fatal("tray icon alone should not change X")
	}
	v.click(t, "最小化到托盘")
	v.Advance(300 * time.Millisecond)
	v.capture(t, "desktop-tray")
	if !d.interceptClose() || hidden != 1 || a.closed || a.activeConv.Peek() != run.id || len(v.host.cancels) > 0 {
		t.Fatal("closing to tray lost a running turn")
	}
	shell = false
	if !d.interceptClose() || hidden != 1 || minimized != 1 {
		t.Fatal("minimize instead of hiding when explorer is unavailable")
	}
	shell = true
	d.quitting = true
	if d.interceptClose() {
		t.Fatal("intercepted quit/logout")
	}
	d.quitting = false
	reloaded := &desktopState{path: d.path, createTray: d.createTray}
	if err := reloaded.restore(); err != nil || reloaded.prefs != d.prefs || reloaded.removeTray == nil {
		t.Fatalf("mode not restored: %v", err)
	}
	reloaded.destroyTray()
	v.click(t, "退出 MYade")
	if d.interceptClose() || d.removeTray == nil {
		t.Fatal("exit mode should retain the user's icon choice")
	}
	v.click(t, "最小化到托盘")
	v.click(t, "显示托盘图标")
	if d.interceptClose() || d.removeTray != nil || removes != 2 || d.prefs.CloseToTray {
		t.Fatal("disabled tray must no longer handle close")
	}
	v.click(t, "最小化到托盘")
	check("显示托盘图标", true)
	if adds != 3 || !d.prefs.CloseToTray {
		t.Fatal("tray not enabled by close mode")
	}
	v.click(t, "关闭设置")
	login = false // Task Manager disabled startup while settings were closed.
	v.click(t, "打开设置")
	v.click(t, "启动与托盘")
	check("开机自启", false)
	if writes != writesBeforeReopen {
		t.Fatal("opening settings wrote the startup preference")
	}
	v.click(t, "关闭设置")
	run.finish(nil)
	v.Frame()
	d.destroyTray()
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
}

func TestWindowsTrayFailures(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tray.json")
	d := desktopState{
		path: path, shellReady: func() bool { return true },
		createTray: func() (func(), error) { return nil, errors.New("no tray") },
	}
	prefs := trayPreferences{Show: true, CloseToTray: true}
	if err := d.changeTray(prefs); err == nil || d.interceptClose() {
		t.Fatal("missing tray should not intercept X")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("failed enable wrote settings")
	}
	if err := writeTrayPreferences(path, prefs); err != nil {
		t.Fatal(err)
	}
	if err := d.restore(); err == nil || d.interceptClose() {
		t.Fatal("startup tray failure must leave window reachable")
	}
	removed := false
	d.createTray = func() (func(), error) { return func() { removed = true }, nil }
	d.path = filepath.Join(path, "not-a-directory")
	if err := d.changeTray(prefs); err == nil || !removed || d.interceptClose() {
		t.Fatal("write failure did not undo tray creation")
	}
	d.path = path
	for _, contents := range []string{"{broken", `{"version":2,"show":true}`, `{"version":1,"closeToTray":true}`, `{"version":1,"show":true}` + strings.Repeat(" ", 4096)} {
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		if err := d.restore(); err == nil || d.interceptClose() || d.removeTray != nil {
			t.Fatal("invalid prefs enabled tray")
		}
	}
}

func TestTrayActions(t *testing.T) {
	var shown, quit bool
	items := trayMenu(func() { shown = true }, func() { quit = true }).Items()
	if len(items) != 3 || items[0].Label != "显示 MYade" || items[2].Label != "退出" {
		t.Fatal("tray actions missing")
	}
	items[0].Click(items[0], nil)
	if !shown || quit {
		t.Fatal("show should not quit")
	}
	items[2].Click(items[2], nil)
	if !quit {
		t.Fatal("quit action ignored")
	}
}

func TestNoDesktopHooksInPreview(t *testing.T) {
	a := NewTimelinePreview()
	defer a.Close()
	v := liveTestUI{Tester: ui.NewTester(a.View, 1440, 900), app: a}
	defer v.Close()
	v.click(t, "打开设置")
	v.visible(t, "启动与托盘", false)
}
