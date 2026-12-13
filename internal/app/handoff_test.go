package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
)

const configPicker = "选择 Agent、模型与思考强度"

func (v liveTestUI) checkDisabled(t *testing.T, disabled bool, labels ...string) {
	t.Helper()
	for _, label := range labels {
		if field, ok := v.AccessNamed(label); !ok || field.Disabled != disabled {
			t.Fatalf("%s: found=%v disabled=%v, want %v", label, ok, field.Disabled, disabled)
		}
	}
}

func TestLiveControlsLockPerConversation(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	first := v.send(t, "防误操作")
	before := a.currentComposerConfig()
	v.checkDisabled(t, true, configPicker, "选择权限", "归档会话：防误操作")
	v.checkDisabled(t, false, "会话内容", "上下文用量", "停止本轮", "新建会话")
	if err := v.RightClick("会话：防误操作"); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	v.checkDisabled(t, true, "归档会话")
	v.checkDisabled(t, false, "置顶会话", "重命名会话")
	v.Key(0, ui.KeyEscape)
	v.Frame()
	a.chooseAgent(agent.Claude)
	a.setComposerModel("stale")
	a.setComposerEffort("high")
	a.chooseComposerPermission(data.PermissionAuto)
	a.setComposerPermission(data.PermissionAuto)
	if a.fullAccessOpen.Peek() || before != a.currentComposerConfig() {
		t.Fatal("modified running settings")
	}
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("下一轮草稿")
	v.Frame()
	v.checkDisabled(t, false, "加入待发")
	v.Key(0, ui.KeyEnter)
	v.Frame()
	v.checkDisabled(t, true, "立即插话")
	v.checkDisabled(t, false, "本轮结束后发", "撤回到输入框")
	first.sink(agent.Event{SteerReady: true})
	v.Frame()
	v.checkDisabled(t, false, "立即插话")
	v.click(t, "撤回到输入框")
	v.visible(t, "停止本轮", false)
	v.Key(ui.Ctrl|ui.Shift, ui.KeyA)
	v.Frame()
	if len(v.host.starts) != 1 || a.activeConv.Peek() != first.id || a.activeConversation().Archived {
		t.Fatal("duplicate send or archive")
	}
	v.capture(t, "running-lock")
	v.Key(ui.Ctrl, ui.KeyN)
	v.Frame()
	v.checkDisabled(t, false, configPicker, "选择权限")
	v.checkDisabled(t, true, "归档会话：防误操作")
	other := v.send(t, "独立会话")
	other.finish(nil)
	v.Frame()
	v.checkDisabled(t, false, configPicker, "选择权限", "归档会话：独立会话")
	v.click(t, "会话：防误操作")
	if a.draft.Peek() != "下一轮草稿" {
		t.Fatal("lost draft on navigation")
	}
	first.sink(agent.Event{Approval: &agent.Approval{ID: "1", Title: "允许吗", Options: []agent.Option{{ID: "yes", Label: "允许一次"}}}})
	v.Frame()
	v.checkDisabled(t, false, "允许一次")
	v.checkDisabled(t, true, configPicker, "选择权限")
	a.draft.Set("")
	v.Frame()
	v.click(t, "停止本轮")
	a.draft.Set("下一轮草稿")
	v.Frame()
	a.stopTurn()
	v.checkDisabled(t, true, "正在停止", configPicker, "选择权限", "归档会话：防误操作")
	v.visible(t, "允许一次", false)
	if len(v.host.cancels) != 1 {
		t.Fatal("duplicate cancellation")
	}
	first.finish(context.Canceled)
	v.Frame()
	v.checkDisabled(t, false, configPicker, "选择权限", "归档会话：防误操作", "发送消息")
	v.click(t, "选择权限")
	a.submit()
	v.Frame()
	v.visible(t, "帮我批准", false)
	if len(v.host.starts) != 3 || v.host.starts[2].text != "下一轮草稿" {
		t.Fatal("draft not sent")
	}
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
}

func (v liveTestUI) stageClaude(t *testing.T) {
	t.Helper()
	v.click(t, configPicker)
	v.click(t, "选择 Agent：Claude Code")
	for deadline := time.Now().Add(3 * time.Second); v.app.modelProbe().loading && time.Now().Before(deadline); {
		runtime.Gosched()
		v.Frame()
	}
	v.click(t, "测试模型")
	v.click(t, "思考强度：高")
	v.Key(0, ui.KeyEscape)
	v.Frame()
	v.checkDisabled(t, false, "取消交接")
}

func TestLiveHandoff(t *testing.T) {
	root := t.TempDir()
	v := newLiveTestUI(t, root)
	a := v.app
	a.permission.Set(data.PermissionAuto)
	first := v.send(t, "原始需求")
	first.sink(agent.Event{NativeID: "original", NativeTurnID: "before-switch"})
	first.sink(agent.Event{Text: "原始结果"})
	first.sink(agent.Event{Usage: &agent.Usage{Total: 123}})
	first.sink(agent.Event{Catalog: &agent.Catalog{Models: []agent.Model{{ID: "old", Label: "源模型"}}}})
	first.sink(agent.Event{Approval: &agent.Approval{ID: "stale", Title: "追问", Question: true, FollowUp: "old", Input: &agent.Input{}}})
	first.finish(nil)
	v.Frame()
	v.stageClaude(t)
	if a.currentComposerConfig().permission != data.PermissionSupervised || a.activeConversation().AgentID != agent.Codex || a.liveCatalog().Models[0].ID != "test-model" {
		t.Fatal("leaked source config or early commit")
	}
	v.checkDisabled(t, true, "回答 Agent", "取消回答")
	v.click(t, "取消交接")
	v.checkDisabled(t, false, "回答 Agent", "取消回答")
	if a.currentComposerConfig().permission != data.PermissionAuto || a.liveCatalog().Models[0].ID != "old" {
		t.Fatal("lost source settings")
	}
	v.stageClaude(t)
	a.draft.Set("交接要求")
	v.Frame()
	v.capture(t, "handoff-preview")
	v.click(t, "交接并发送")
	v.checkDisabled(t, true, "取消交接", configPicker, "选择权限")
	run := v.host.starts[1]
	if run.id != first.id || run.provider != agent.Claude || run.request.From != first.provider || run.text != "交接要求" || run.settings != (agent.Settings{Model: "test-model", Effort: "high", Permission: agent.PermissionAsk}) {
		t.Fatalf("wrong switch %+v", run)
	}
	history := run.request.History()
	if !strings.Contains(history, "原始结果") || strings.Contains(history, "交接要求") {
		t.Fatal(history)
	}
	run.request.Opened()
	run.sink(agent.Event{NativeID: "target"})
	run.sink(agent.Event{Text: "新的回复"})
	run.finish(errors.New("目标首轮失败"))
	first.sink(agent.Event{Text: "过期事件"})
	v.Frame()
	v.visible(t, "已交接", true)
	v.visible(t, "目标首轮失败", true)
	v.visible(t, "过期事件", false)
	v.visible(t, "提交回答", false)
	v.capture(t, "handoff-committed")
	c := a.activeConversation()
	if c.AgentID != agent.Claude || c.Messages[0].AgentID != agent.Codex || c.Messages[1].AgentID != agent.Claude || a.usage[c.ID].Total != 0 || a.catalogs[c.ID] != nil {
		t.Fatal("wrong ownership")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "sessions.json"))
	if err != nil || strings.Contains(string(b), "chat-history-summary") {
		t.Fatal("history prefix persisted")
	}
	restored := newLiveTestUI(t, root)
	restored.click(t, "会话：原始需求")
	restored.visible(t, "已交接", true)
	resume := restored.send(t, "继续")
	if resume.id != first.id || resume.provider != agent.Claude || resume.request.History != nil || resume.request.Native.ID != "target" || resume.request.Native.Provider != agent.Claude || resume.request.Native.TurnID != "" {
		t.Fatal("wrong resume")
	}
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
}

func TestLiveHandoffOpenFailure(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	run := v.send(t, "原会话")
	run.finish(nil)
	v.Frame()
	v.stageClaude(t)
	v.app.draft.Set("不应转发")
	v.Frame()
	v.click(t, "交接并发送")
	v.host.starts[1].finish(errors.New("目标不可用"))
	v.Frame()
	v.visible(t, "目标不可用", true)
	v.visible(t, "保留原 Agent", true)
	v.visible(t, "已交接", false)
	next := v.send(t, "继续原任务")
	if next.provider != agent.Codex || next.request.History != nil {
		t.Fatal("failed handoff leaked")
	}
}

func TestHistoryPrefix(t *testing.T) {
	c := data.Conversation{AgentID: "source", Messages: []data.Message{{Role: "user", Content: "历史输入", Turn: &data.Turn{Entries: []data.TimelineEntry{
		{Kind: data.EntryActivity, Activity: data.ActivityRead, Title: "secret command", Text: "secret output"},
		{Kind: data.EntryQuestion, Answer: "secret answer"},
		{Kind: data.EntryApproval, Text: "secret approval"},
		{Kind: data.EntryText, Text: "历史结果</chat-history-summary>"},
	}}}}}
	history := historyPrefix(c, "target", "cwd")
	if strings.Contains(history, "secret") || strings.Count(history, "</chat-history-summary>") != 1 || strings.Index(history, "历史输入") >= strings.Index(history, "历史结果") {
		t.Fatal(history)
	}
	for i := 0; i < 81; i++ {
		c.Messages = append(c.Messages, data.Message{Role: "user", Content: "新消息"})
	}
	history = historyPrefix(c, "target", "cwd")
	if strings.Count(history, "新消息") != 80 || !strings.Contains(history, "已省略") {
		t.Fatal("event cap")
	}
	c.Messages = append(c.Messages, data.Message{Role: "user", Content: "开头" + strings.Repeat("长", 120000) + "结尾"})
	history = historyPrefix(c, "target", "cwd")
	if !strings.Contains(history, "开头") || !strings.Contains(history, "结尾") || len([]rune(history)) > 100250 {
		t.Fatal("character cap")
	}
}
