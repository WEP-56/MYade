package app

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
)

func (v liveTestUI) capture(t *testing.T, name string) {
	t.Helper()
	if dir := os.Getenv("MYADE_QA_DIR"); dir != "" {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, v.Image()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAntigravityControls(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	modes := []agent.Permission{agent.PermissionAsk, agent.PermissionAcceptEdits, agent.PermissionPlanFirst}
	cat := agent.Catalog{
		Models:      []agent.Model{{ID: "fast", Label: "Fast"}, {ID: "pro", Label: "Pro", Efforts: []agent.Effort{{ID: "high", Label: "High"}, {ID: "low", Label: "Low"}}}},
		Current:     agent.Settings{Model: "fast", Permission: agent.PermissionAsk},
		Permissions: modes,
		Commands:    []agent.Command{{Name: "review", Description: "审查改动", Hint: "文件"}},
	}
	v.host.catalogRead = func(ctx context.Context, id string) (agent.Catalog, error) {
		if id == agent.Antigravity {
			return cat, nil
		}
		return agent.Catalog{}, nil
	}
	const picker = "选择 Agent、模型与思考强度"
	v.click(t, picker)
	v.click(t, "选择 Agent：Antigravity")
	for deadline := time.Now().Add(2 * time.Second); !v.HasText("Fast") && time.Now().Before(deadline); {
		runtime.Gosched()
		v.Frame()
	}
	v.visible(t, "思考强度：", false)
	if model, _ := v.app.composerLabels(); model != "Fast" {
		t.Fatal("missing default model", model)
	}
	v.click(t, "Pro")
	v.click(t, "思考强度：High")
	v.capture(t, "agy-model")
	v.Key(0, ui.KeyEscape)
	v.Frame()
	v.click(t, "选择权限")
	v.visible(t, "仅规划", false)
	v.visible(t, "完全访问", false)
	v.visible(t, "自动接受编辑", true)
	v.click(t, "先规划")
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("/rev")
	v.Frame()
	v.click(t, "插入命令 /review")
	if v.app.draft.Peek() != "/review " || len(v.host.starts) != 0 {
		t.Fatal("command should stay in editor")
	}
	v.Type("main.go")
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if len(v.host.starts) != 1 {
		t.Fatal("command was not sent")
	}
	run := v.host.starts[0]
	if run.provider != agent.Antigravity || run.text != "/review main.go" || run.settings != (agent.Settings{Model: "pro", Effort: "high", Permission: agent.PermissionPlanFirst}) {
		t.Fatal(run.provider, run.text, run.settings)
	}
	run.sink(agent.Event{Status: "思考中…"})
	v.Frame()
	v.visible(t, "思考中…", true)
	run.sink(agent.Event{Activity: &agent.Activity{ID: "1", Kind: "command", Title: "echo", Detail: "echo myade", Status: "in_progress"}})
	run.sink(agent.Event{Activity: &agent.Activity{ID: "1", Status: "completed"}})
	run.sink(agent.Event{Usage: &agent.Usage{ContextUsed: 42, ContextWindow: 200, Total: 150}})
	run.sink(agent.Event{Approval: &agent.Approval{ID: "question", Title: "选择文件", Question: true, MultiSelect: true, Options: []agent.Option{{ID: "0", Label: "a,b"}, {ID: "1", Label: "c"}}}})
	v.Frame()
	v.visible(t, "思考中…", false)
	v.click(t, "展开活动：运行命令")
	v.visible(t, "echo myade", true)
	v.visible(t, "回答 Agent", false)
	v.click(t, "a,b")
	v.click(t, "c")
	v.capture(t, "agy-question")
	v.click(t, "提交回答")
	select {
	case got := <-v.host.responses:
		if got != [3]string{run.id, "question", agent.MultiAnswer([]string{"0", "1"}, "")} {
			t.Fatal(got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("missing multi-answer")
	}
	run.sink(agent.Event{Approval: &agent.Approval{ID: "command", Title: "执行命令", Options: []agent.Option{{ID: "allow", Label: "允许一次"}}}})
	v.Frame()
	v.visible(t, "允许一次", true)
	v.click(t, "停止本轮")
	if len(v.host.cancels) != 1 || v.host.cancels[0] != run.id {
		t.Fatal("cancel")
	}
	run.sink(agent.Event{WithdrawnApproval: "command"})
	run.finish(context.Canceled)
	v.Frame()
	v.visible(t, "允许一次", false)
	v.visible(t, "请求已失效", true)
	v.click(t, "上下文用量")
	v.visible(t, "会话累计 150 tokens", true)
	v.Key(0, ui.KeyEscape)
	v.Frame()
	v.click(t, "选择权限")
	v.click(t, "自动接受编辑")
	next := v.send(t, "继续")
	if next.id != run.id || next.settings.Permission != agent.PermissionAcceptEdits {
		t.Fatal(next.settings)
	}
	live := cat
	live.Models = []agent.Model{{ID: "fast", Label: "Fast"}, {ID: "pro", Label: "Pro"}}
	live.Permissions = []agent.Permission{agent.PermissionAsk}
	next.sink(agent.Event{Catalog: &live})
	next.finish(nil)
	v.Frame()
	v.click(t, picker)
	v.visible(t, "思考强度：High", true)
	v.click(t, "Fast")
	v.visible(t, "思考强度：", false)
	v.Key(0, ui.KeyEscape)
	v.Frame()
	v.click(t, "选择权限")
	v.visible(t, "先规划", false)
	v.click(t, "请求批准")
	last := v.send(t, "检查")
	if last.settings.Permission != agent.PermissionAsk || last.settings.Effort != "" || last.settings.Model != "fast" {
		t.Fatal(last.settings)
	}
	changed := cat
	changed.Models = cat.Models[1:]
	changed.Current = agent.Settings{Model: "pro", Effort: "low", Permission: agent.PermissionAsk}
	last.sink(agent.Event{Catalog: &changed})
	last.sink(agent.Event{Activity: &agent.Activity{ID: "plan", Kind: "plan", Status: "running", Title: "执行计划 1/2", Detail: "✓ 已读取\n→ 检查结果"}})
	v.Frame()
	v.visible(t, "执行计划 1/2", true)
	v.visible(t, "检查结果", true)
	last.sink(agent.Event{Activity: &agent.Activity{ID: "plan", Kind: "plan", Status: "completed", Title: "执行计划 2/2", Detail: "✓ 已读取\n✓ 检查结果"}})
	last.finish(nil)
	v.Frame()
	v.visible(t, "执行计划 2/2", true)
	if model, effort := v.app.composerLabels(); model != "Pro" || effort != "Low" {
		t.Fatal("stale settings after model removal", model, effort)
	}
	again := v.send(t, "采用默认设置")
	if again.settings.Model != "" || again.settings.Effort != "" {
		t.Fatal("unexpected explicit overrides", again.settings)
	}
	again.finish(nil)
	v.Frame()
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
}

func TestAntigravityHub(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	v.app.inspectLocalAgent = func(context.Context, string) agent.Installation {
		return agent.Installation{Version: "test-agy", Path: "agy.exe"}
	}
	v.Resize(960, 580)
	v.click(t, "打开 Agent Hub")
	v.Advance(250 * time.Millisecond)
	v.visible(t, "Antigravity 官方安装和更新", true)
	v.click(t, "检查 Antigravity")
	for deadline := time.Now().Add(2 * time.Second); !v.HasText("本机程序可启动 · test-agy") && time.Now().Before(deadline); {
		runtime.Gosched()
		v.Frame()
	}
	v.visible(t, "本机程序可启动 · test-agy", true)
	v.capture(t, "agy-hub")
	v.Scroll(ui.Point{X: 480, Y: 350}, 0, 950)
	v.Advance(250 * time.Millisecond)
	v.capture(t, "agy-hub-bottom")
	if b, ok := v.Find("检查 Pi"); !ok || b.Y < 0 || b.Y+b.H > 580 {
		t.Fatal("last provider inaccessible", b)
	}
	v.click(t, "关闭")
	v.visible(t, "检查 Antigravity", false)
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
}

// A model catalog from startup is usable even when the ACP command
// notification missed its deadline. Slash explicitly retries that lookup.
func TestAntigravityModelOnlyProbe(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	var probes atomic.Int32
	v.host.catalogRead = func(_ context.Context, id string) (agent.Catalog, error) {
		cat := agent.Catalog{Models: []agent.Model{{ID: "carbon", Label: "Gemini 4 Carbon"}}, Current: agent.Settings{Model: "carbon"}}
		if probes.Add(1) == 2 {
			cat.Commands = []agent.Command{{Name: "plan", Description: "规划任务"}}
		}
		return cat, nil
	}
	v.app.changeDraftAgent(agent.Antigravity)
	waitSlash(t, v)
	if v.app.liveCatalog().Commands != nil || probes.Load() != 1 {
		t.Fatal("expected model-only starting state")
	}
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("/")
	v.Frame()
	waitSlash(t, v)
	v.visible(t, "/plan", true)
	v.visible(t, "Gemini 4 Carbon", true)
	v.capture(t, "agy-recovered")
	v.Type("pl")
	v.Frame()
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if v.app.draft.Peek() != "/plan " || probes.Load() != 2 || len(v.host.starts) > 0 {
		t.Fatal("must only insert; one retry per opening", v.app.draft.Peek(), probes.Load())
	}
}

type agyIdleHost struct {
	*liveTestHost
	updates chan []agent.Command
}

func (h *agyIdleHost) ReadSessionCommands(ctx context.Context, id string) []agent.Command {
	select {
	case rows := <-h.updates:
		return rows
	case <-ctx.Done():
		return nil
	}
}
func TestAntigravityIdleCommands(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	h := &agyIdleHost{v.host, make(chan []agent.Command, 1)}
	v.app.host = h
	v.app.changeDraftAgent(agent.Antigravity)
	waitSlash(t, v)
	first := v.send(t, "ordinary question")
	first.sink(agent.Event{Catalog: &agent.Catalog{Models: []agent.Model{{ID: "carbon", Label: "Gemini 4 Carbon"}}, Current: agent.Settings{Model: "carbon"}}})
	first.finish(nil)
	v.Frame()
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		rows []agent.Command
		want string
	}{
		{[]agent.Command{{Name: "explain"}}, "/explain"},
		{[]agent.Command{}, "Antigravity 返回了空命令列表，仅显示 MYade 本地操作"},
	} {
		v.Key(ui.Cmd, ui.KeyA)
		v.Key(0, ui.KeyBackspace)
		v.Frame()
		v.Type("/")
		v.Frame()
		h.updates <- tc.rows
		for end := time.Now().Add(2 * time.Second); !v.HasText(tc.want) && time.Now().Before(end); {
			runtime.Gosched()
			v.Frame()
		}
		v.visible(t, tc.want, true)
		if len(tc.rows) == 0 {
			v.visible(t, "/explain", false)
		}
		v.Key(0, ui.KeyEscape)
		v.Frame()
	}
	if len(v.host.starts) != 1 {
		t.Fatal("the picker sent a prompt")
	}
}
