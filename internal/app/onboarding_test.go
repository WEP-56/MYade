package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/agenthost"
	"myade/internal/data"
	"myade/internal/design"
)

func waitGuide(t *testing.T, v liveTestUI, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !ready() {
		if time.Now().After(deadline) {
			t.Fatalf("setup timed out: %q", v.Texts())
		}
		runtime.Gosched()
		v.Frame()
	}
	v.Advance(600 * time.Millisecond)
}

func TestSetupGuideFromDesktopStartup(t *testing.T) {
	home := t.TempDir()
	for _, k := range []string{"HOME", "USERPROFILE", "CODEX_HOME", "XDG_CONFIG_HOME", "APPDATA"} {
		t.Setenv(k, home)
	}
	path := filepath.Join(home, "my-project")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(fmt.Sprintf("[projects.%q]\ntrust_level='trusted'\n", path)), 0600); err != nil {
		t.Fatal(err)
	}
	history := filepath.Join(home, "sessions.json")
	a := New()
	host := &liveTestHost{Host: agenthost.NewHost()}
	a.bindHost(host)
	a.starting.Set(true)
	if err := a.attachLocal(history); err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	synced := make(chan struct{})
	a.inspectLocalAgent = func(ctx context.Context, id string) agent.Installation {
		select {
		case <-synced:
		case <-ctx.Done():
		}
		if id == agent.Codex {
			return agent.Installation{Path: "codex", Version: "codex-cli 0.177.3"}
		}
		return agent.Installation{Problem: "not found"}
	}
	v := liveTestUI{ui.NewTester(a.View, 1200, 800), a, host, home}
	defer v.Close()
	v.Frame()
	v.visible(t, "正在同步本机 Agent 配置…", true)
	v.visible(t, "欢迎使用 MYade", false)
	close(synced)
	waitGuide(t, v, func() bool { return !a.starting.Peek() })
	v.visible(t, "欢迎使用 MYade", true)
	v.capture(t, "setup-welcome")
	click := func(label string) { t.Helper(); v.click(t, label); v.Advance(550 * time.Millisecond) }
	click("开始设置")
	v.capture(t, "setup-agents")
	if !v.Checked("启用 Codex") || v.Checked("启用 Pi") {
		t.Fatal("installation staging")
	}
	click("启用 Pi")
	click("上一步")
	click("开始设置")
	if !v.Checked("启用 Pi") {
		t.Fatal("staged choice lost on Back")
	}
	click("启用 Pi")
	click("下一步")
	waitGuide(t, v, func() bool { return a.onboarding.Peek().result.Peek() != nil })
	v.capture(t, "setup-workspaces")
	if v.Checked("导入 " + path) {
		t.Fatal("silent selection")
	}
	click("导入 " + path)
	click("上一步")
	if len(a.projects) > 0 || !a.agentEnabled("pi") || !a.setupPending {
		t.Fatal("early changes")
	}
	click("下一步")
	if !v.Checked("导入 " + path) {
		t.Fatal("workspace choice lost")
	}
	click("确认并完成")
	v.capture(t, "setup-ready")
	if len(a.projects) != 1 || a.projects[0].Path != path || a.agentEnabled("pi") || a.setupPending || len(host.starts) > 0 {
		t.Fatal(a.projects, a.setupPending)
	}
	click("设置外观")
	v.visible(t, "偏好设置", true)
	click("重新运行设置引导")
	click("开始设置")
	if !v.Checked("启用 Codex") || v.Checked("启用 Pi") {
		t.Fatal("rerun changed choices")
	}
	click("启用 Pi")
	click("取消设置引导")
	v.visible(t, "偏好设置", true)
	if a.agentEnabled("pi") {
		t.Fatal("rerun cancel applied")
	}
	if err := a.FlushPreferences(); err != nil {
		t.Fatal(err)
	}
	b := New()
	b.starting.Set(true)
	if err := b.attachLocal(history); err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if b.setupPending || len(b.projects) != 1 || b.agentEnabled("pi") {
		t.Fatal("setup not durable")
	}
	if len(v.Untracked()) != 0 || len(v.OwnedWrites()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.OwnedWrites(), v.StaticEffects())
	}
}

func TestSetupGuideCompactAndEmpty(t *testing.T) {
	a := New()
	ap := a.appearance.Peek()
	ap.Theme = design.SlateDark
	a.appearance.Set(ap)
	a.startSetup(true)
	a.discoverSetup = func(context.Context, map[string]bool, []data.Project) workspaceDiscovery {
		t.Error("no chosen agents")
		return workspaceDiscovery{}
	}
	v := liveTestUI{Tester: ui.NewTester(a.View, 580, 480), app: a}
	defer v.Close()
	v.SetReduceMotion(true)
	v.Frame()
	if err := v.Focus("开始设置"); err != nil {
		t.Fatal(err)
	}
	v.Key(0, ui.KeyEnter)
	v.Frame()
	v.Advance(250 * time.Millisecond)
	v.capture(t, "setup-compact")
	last, ok := v.Find("启用 Antigravity")
	next, _ := v.Find("下一步")
	if !ok || last.Y+last.H > next.Y {
		t.Fatal("compact list folded", last, next)
	}
	v.click(t, "下一步")
	v.visible(t, "没有选择 Agent。你也可以稍后从侧栏添加项目。", true)
	v.click(t, "确认并完成")
	v.click(t, "开始使用 MYade")
	if a.onboarding.Peek() != nil || len(a.enabledAgentSet()) != 0 {
		t.Fatal("empty selection not preserved")
	}
}

func TestSetupGuideInterruptedAndLegacy(t *testing.T) {
	for _, tc := range []struct {
		name, file, content string
		fresh               bool
	}{
		{"interrupted", "", "", true}, {"legacy history", "sessions.json", `{"version":1}`, false}, {"legacy preferences", "ui-state.json", `{"Version":1}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if tc.file != "" {
				if err := os.WriteFile(filepath.Join(root, tc.file), []byte(tc.content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			for range 2 {
				a := New()
				a.starting.Set(true)
				if err := a.attachLocal(filepath.Join(root, "sessions.json")); err != nil {
					t.Fatal(err)
				}
				if a.setupPending != tc.fresh {
					t.Fatal(a.setupPending)
				}
				if err := a.Close(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestSetupGuideBackAndRetry(t *testing.T) {
	a := New()
	a.draft.Set("待发草稿")
	a.startSetup(false)
	g := a.onboarding.Peek()
	started := make(chan struct{})
	stopped := make(chan struct{})
	a.discoverSetup = func(ctx context.Context, _ map[string]bool, _ []data.Project) workspaceDiscovery {
		close(started)
		<-ctx.Done()
		close(stopped)
		return workspaceDiscovery{Rows: []workspaceCandidate{{Path: "stale", Name: "过期"}}}
	}
	v := liveTestUI{Tester: ui.NewTester(a.View, 1100, 730), app: a}
	defer v.Close()
	click := func(label string) { t.Helper(); v.click(t, label); v.Advance(550 * time.Millisecond) }
	v.Advance(600 * time.Millisecond)
	click("开始设置")
	click("下一步")
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("missing lookup")
	}
	click("上一步")
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("lookup not cancelled")
	}
	a.discoverSetup = func(context.Context, map[string]bool, []data.Project) workspaceDiscovery {
		return workspaceDiscovery{Notes: map[string]string{agent.Codex: "读取失败"}}
	}
	click("下一步")
	waitGuide(t, v, func() bool { return g.result.Peek() != nil })
	v.visible(t, "Codex · 读取失败", true)
	a.discoverSetup = func(context.Context, map[string]bool, []data.Project) workspaceDiscovery { return workspaceDiscovery{} }
	click("重新查找")
	waitGuide(t, v, func() bool { return g.result.Peek() != nil })
	v.visible(t, "没有可导入的新工作区。", true)
	v.visible(t, "Codex · 读取失败", false)
	click("取消设置引导")
	if a.draft.Peek() != "待发草稿" || len(a.projects) > 0 || a.onboarding.Peek() != nil {
		t.Fatal("rerun touched draft or workspaces")
	}
}
