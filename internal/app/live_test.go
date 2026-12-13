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
	"myade/internal/agenthost"
	"myade/internal/data"
)

type liveTestStart struct {
	id, provider, cwd, text string
	sink                    agent.Sink
	finish                  func(error)
	settings                agent.Settings
	request                 agenthost.TurnRequest
}

type liveTestHost struct {
	*agenthost.Host
	starts      []liveTestStart
	responses   chan [3]string
	cancels     []string
	startErr    error
	steerResult chan error
	catalogRead func(context.Context, string) (agent.Catalog, error)
}

func (h *liveTestHost) StartTurn(r agenthost.TurnRequest, sink agent.Sink, finish func(error)) error {
	h.starts = append(h.starts, liveTestStart{r.ID, r.Provider, r.Cwd, r.Text, sink, finish, r.Settings, r})
	return h.startErr
}

func (h *liveTestHost) PrepareResponse(id, request, option string) func() error {
	return func() error { return h.Respond(id, request, option) }
}
func (h *liveTestHost) Respond(id, request, option string) error {
	h.responses <- [3]string{id, request, option}
	return nil
}

func (h *liveTestHost) PrepareSteer(id, text string) func() error {
	reply := h.steerResult
	return func() error {
		h.responses <- [3]string{id, "steer", text}
		if reply != nil {
			return <-reply
		}
		return nil
	}
}

func (h *liveTestHost) ReadCatalog(ctx context.Context, id string) (agent.Catalog, error) {
	if h.catalogRead != nil {
		return h.catalogRead(ctx, id)
	}
	return agent.Catalog{Models: []agent.Model{{ID: "test-model", Label: "测试模型", Efforts: []agent.Effort{{ID: "high", Label: "高"}}}}}, nil
}

func (h *liveTestHost) Cancel(id string) { h.cancels = append(h.cancels, id) }

type liveTestUI struct {
	*ui.Tester
	app  *App
	host *liveTestHost
	root string
}

func newLiveTestUI(t *testing.T, root string) liveTestUI {
	t.Helper()
	a := New()
	host := &liveTestHost{Host: agenthost.NewHost(), responses: make(chan [3]string, 1)}
	a.bindHost(host)
	if err := a.attachLocal(filepath.Join(root, "sessions.json")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	project, err := a.importProject("测试项目", root)
	if err != nil {
		t.Fatal(err)
	}
	a.draftProject.Set(project.ID)
	return liveTestUI{ui.NewTester(a.View, 1440, 900), a, host, root}
}

func (v liveTestUI) click(t *testing.T, label string) {
	t.Helper()
	if err := v.Click(label); err != nil {
		t.Fatal(err)
	}
	v.Frame()
}

func (v liveTestUI) send(t *testing.T, text string) liveTestStart {
	t.Helper()
	before := len(v.host.starts)
	// Switching the draft agent and Ctrl+N refresh the model catalog in
	// a goroutine. The composer deliberately ignores Enter until it returns.
	if v.app.activeConv.Peek() == "" {
		deadline := time.Now().Add(3 * time.Second)
		for v.app.modelProbe().loading {
			if time.Now().After(deadline) {
				t.Fatal("model catalog did not settle before test submission")
			}
			runtime.Gosched()
			v.Frame()
		}
	}
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type(text)
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if len(v.host.starts) != before+1 {
		t.Fatalf("sending %q made %d host calls, want 1", text, len(v.host.starts)-before)
	}
	run := v.host.starts[before]
	if run.id == "" || run.id != v.app.activeConv.Peek() || run.provider != v.app.activeConversation().AgentID || run.cwd != v.root || run.text != text {
		t.Fatalf("unexpected host start: id=%q provider=%q cwd=%q text=%q", run.id, run.provider, run.cwd, run.text)
	}
	return run
}

func (v liveTestUI) visible(t *testing.T, text string, want bool) {
	t.Helper()
	if v.HasText(text) != want {
		t.Fatalf("visibility of %q: want %t, got texts %q", text, want, v.Texts())
	}
}

func TestLiveFollowUp(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	run := v.send(t, "测试提问")
	ask := func(id, title string) {
		run.sink(agent.Event{Approval: &agent.Approval{ID: id, Title: title, Question: true, FollowUp: "group", Input: &agent.Input{}, Options: []agent.Option{{ID: "0", Label: "正常"}, {ID: "1", Label: "异常"}}}})
	}
	ask("first", "显示正常吗？")
	v.Frame()
	v.visible(t, "等待回答", false)
	v.visible(t, "提交回答", true)
	v.click(t, "正常")
	v.click(t, "提交回答")
	select {
	case got := <-v.host.responses:
		if got[0] != run.id || got[1] != "steer" || !strings.Contains(got[2], "显示正常吗？\n正常") {
			t.Fatalf("wrong steer %v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("missing steer")
	}
	run.finish(nil)
	v.Frame()
	run = v.send(t, "再问两个问题")
	ask("second", "第二题")
	ask("third", "第三题")
	run.finish(nil)
	v.Frame()
	v.visible(t, "第二题", true)
	v.visible(t, "第三题", true)
	v.app.draft.Set("保留草稿")
	v.app.attachments = []data.Attachment{{}}
	m := lastMessage(v.app.activeConversation())
	v.app.respondTurn(m.ID, "second", "1")
	v.Frame()
	if len(v.host.starts) != 2 {
		t.Fatal("partial response sent")
	}
	if err := v.Focus("回答 Agent"); err != nil {
		t.Fatal(err)
	}
	v.Type("自填回答")
	v.Frame()
	v.click(t, "提交回答")
	if len(v.host.starts) != 3 {
		t.Fatalf("missing follow-up: %v", v.Texts())
	}
	reply := v.host.starts[2]
	if reply.id != run.id || !strings.Contains(reply.text, "第二题\n异常\n\n第三题\n自填回答") || v.app.draft.Peek() != "保留草稿" || len(v.app.attachments) != 1 {
		t.Fatalf("wrong follow-up or lost draft: %+v", reply)
	}
	run = reply
	ask("fourth", "第四题")
	v.Frame()
	v.click(t, "取消回答")
	v.visible(t, "已回应：已取消", true)
	run.finish(nil)
	v.Frame()
	if len(v.host.starts) != 3 || len(v.host.responses) != 0 {
		t.Fatal("dismiss sent input")
	}
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatalf("reactivity %v %v", v.Untracked(), v.StaticEffects())
	}
}

func TestLiveMultiSelectQuestion(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	v.app.changeDraftAgent(agent.Claude)
	v.Frame()
	run := v.send(t, "测试多选")
	run.sink(agent.Event{Approval: &agent.Approval{ID: "colors", Title: "选哪些颜色？", Question: true, MultiSelect: true, Input: &agent.Input{}, Options: []agent.Option{{ID: "0", Label: "蓝色"}, {ID: "1", Label: "红色"}, {ID: "2", Label: "绿色"}}}})
	v.Frame()
	v.visible(t, "等待回答", true)
	for _, label := range []string{"红色", "绿色", "红色", "蓝色"} {
		v.click(t, label)
	}
	if len(v.host.responses) != 0 {
		t.Fatal("sent before confirmation")
	}
	if err := v.Focus("回答 Agent"); err != nil {
		t.Fatal(err)
	}
	v.Type("紫色")
	v.Frame()
	v.click(t, "提交回答")
	select {
	case got := <-v.host.responses:
		if got != [3]string{run.id, "colors", agent.MultiAnswer([]string{"0", "2"}, "紫色")} {
			t.Fatalf("wrong multi-select response %v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("missing answer")
	}
	run.finish(nil)
	v.Frame()
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatalf("reactivity %v %v", v.Untracked(), v.StaticEffects())
	}
}

func TestLiveQuestionHistory(t *testing.T) {
	root := t.TempDir()
	v := newLiveTestUI(t, root)
	run := v.send(t, "回答测试")
	run.sink(agent.Event{Approval: &agent.Approval{ID: "private", Title: "保密输入", Question: true, Input: &agent.Input{Secret: true}}})
	v.Frame()
	if err := v.Focus("回答 Agent"); err != nil {
		t.Fatal(err)
	}
	v.Type("fixture-private-text")
	v.Frame()
	if field, ok := v.AccessNamed("回答 Agent"); !ok || !field.Password || field.Value != "" {
		t.Fatal("unmasked field")
	}
	v.click(t, "提交回答")
	select {
	case got := <-v.host.responses:
		if got[2] != "value:fixture-private-text" {
			t.Fatal("wrong private response")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no response")
	}
	run.sink(agent.Event{Approval: &agent.Approval{ID: "late", Title: "稍后回答", Question: true, FollowUp: "later", Input: &agent.Input{}}})
	run.finish(nil)
	v.Frame()
	v.visible(t, "提交回答", true)
	if err := v.app.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "sessions.json"))
	if err != nil || strings.Contains(string(b), "fixture-private-text") {
		t.Fatal("private text persisted or history unavailable")
	}
	restored := newLiveTestUI(t, root)
	restored.click(t, "会话：回答测试")
	restored.visible(t, "稍后回答", true)
	restored.visible(t, "请求已失效", true)
	restored.visible(t, "提交回答", false)
}

func TestPiLiveQuestion(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	v.host.catalogRead = func(_ context.Context, _ string) (agent.Catalog, error) {
		return agent.Catalog{Models: []agent.Model{{ID: "pi"}}, Commands: []agent.Command{{Name: "edit"}}}, nil
	}
	v.app.changeDraftAgent(agent.Pi)
	v.Frame()
	waitSlash(t, v)
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("/edit")
	v.Frame()
	v.Key(0, ui.KeyEnter) // insert, then confirm
	v.Frame()
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if len(v.host.starts) != 1 || v.host.starts[0].text != "/edit" {
		t.Fatal("expected an explicit Pi command")
	}
	run := v.host.starts[0]
	if run.provider != agent.Pi || run.settings.Permission != "" || v.app.composerHasPermissions() {
		t.Fatal("unexpected permission control for Pi")
	}
	run.sink(agent.Event{Approval: &agent.Approval{ID: "edit", Title: "编辑", Question: true, Input: &agent.Input{Multiline: true, Prefill: "cancel"}}})
	v.Frame()
	v.visible(t, "等待回答", true)
	v.click(t, "提交回答")
	select {
	case got := <-v.host.responses:
		if got != [3]string{run.id, "edit", "value:cancel"} {
			t.Fatalf("unexpected answer %v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no answer")
	}
	run.sink(agent.Event{Approval: &agent.Approval{ID: "ask", Title: "输入", Question: true, Input: &agent.Input{}}})
	v.Frame()
	v.visible(t, "取消回答", true)
	run.sink(agent.Event{WithdrawnApproval: "ask"})
	v.Frame()
	v.visible(t, "取消回答", false)
	run.finish(nil)
	v.Frame()
}

func TestLiveSendApprovalAndStop(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	first := v.send(t, "检查项目")
	first.sink(agent.Event{Activity: &agent.Activity{ID: "work-1", Kind: "read", Title: "读取活动文案", Status: "running"}})
	first.sink(agent.Event{Text: "检查"})
	first.sink(agent.Event{Activity: &agent.Activity{ID: "work-1", Status: "completed"}})
	first.sink(agent.Event{Text: "完毕。"})
	first.sink(agent.Event{Approval: &agent.Approval{ID: "req-17", Title: "可以继续吗？", Options: []agent.Option{
		{ID: "native-7", Label: "同意本轮", Allow: true}, {ID: "native-9", Label: "拒绝本轮"},
	}}})
	v.Frame()
	v.visible(t, "检查完毕。", true)
	v.visible(t, "展开活动：读取文件", true)
	v.visible(t, "读取活动文案", false)
	v.click(t, "展开活动：读取文件")
	v.visible(t, "读取活动文案", true)
	v.visible(t, "读取活动文案 · 进行中", false)
	v.visible(t, "等待审批", true)
	v.click(t, "拒绝本轮")
	select {
	case got := <-v.host.responses:
		if got != [3]string{first.id, "req-17", "native-9"} {
			t.Fatalf("wrong approval response: %v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("approval never reached the host")
	}
	first.finish(nil)
	v.Frame()
	deadline := time.Now().Add(2 * time.Second)
	for !v.HasText("已回应：拒绝本轮") && time.Now().Before(deadline) {
		runtime.Gosched()
		v.Frame()
	}
	v.visible(t, "已回应：拒绝本轮", true)

	second := v.send(t, "再检查一次")
	if second.id != first.id {
		t.Fatalf("follow-up started session %q, want %q", second.id, first.id)
	}
	first.sink(agent.Event{Text: "过期回调"})
	second.sink(agent.Event{Approval: &agent.Approval{ID: "req-18", Title: "再次确认？", Options: []agent.Option{{ID: "continue", Label: "继续检查"}}}})
	v.Frame()
	v.visible(t, "过期回调", false)
	v.visible(t, "继续检查", true)
	second.sink(agent.Event{WithdrawnApproval: "req-18"})
	v.Frame()
	v.visible(t, "请求已失效", true)
	v.visible(t, "继续检查", false)
	v.click(t, "停止本轮")
	if got := v.host.cancels; len(got) != 1 || got[0] != first.id {
		t.Fatalf("wrong cancellation: %v", got)
	}
	second.finish(context.Canceled)
	v.Frame()
	v.visible(t, "已停止", true)
	v.visible(t, "请求已失效", true)
	v.visible(t, "继续检查", false)
	c := v.app.convByID(first.id)
	if len(c.Messages) != 2 || c.Messages[0].Turn.State != data.TurnDone || c.Messages[1].Turn.State != data.TurnStopped {
		t.Fatalf("wrong turn history after cancellation: %+v", c.Messages)
	}
	if got := v.Untracked(); len(got) != 0 {
		t.Fatalf("untracked signal reads: %v", got)
	}
	if got := v.StaticEffects(); len(got) != 0 {
		t.Fatalf("static effects: %v", got)
	}
}

func TestLiveBackgroundTurnAndHistory(t *testing.T) {
	root := t.TempDir()
	v := newLiveTestUI(t, root)
	first := v.send(t, "第一个会话")
	v.Key(ui.Ctrl, ui.KeyN)
	second := v.send(t, "另一个会话")
	if first.id == second.id {
		t.Fatal("both conversations used the same host ID")
	}
	first.sink(agent.Event{Text: "第一个后台结果"})
	first.finish(nil)
	second.sink(agent.Event{NativeID: "external-session", NativeTurnID: "external-turn"})
	second.sink(agent.Event{Text: "第二个部分结果"})
	second.finish(errors.New("测试连接中断"))
	v.Frame()
	v.visible(t, "第一个后台结果", false)
	v.visible(t, "第二个部分结果", true)
	v.visible(t, "测试连接中断", true)
	v.visible(t, "未完成", true)
	v.click(t, "会话：第一个会话")
	v.visible(t, "第一个后台结果", true)
	v.visible(t, "第二个部分结果", false)
	v.visible(t, "测试连接中断", false)

	if err := v.app.Close(); err != nil {
		t.Fatal(err)
	}
	restored := newLiveTestUI(t, root)
	restored.click(t, "会话：另一个会话")
	restored.visible(t, "第二个部分结果", true)
	restored.visible(t, "测试连接中断", true)
	restored.visible(t, "此会话仅供查看", false)
	if len(restored.host.starts) != 0 {
		t.Fatal("opening history launched an agent")
	}
	fresh := restored.send(t, "继续上次对话")
	if fresh.id != second.id || fresh.request.History != nil || fresh.request.Native.ID != "external-session" || fresh.request.Native.TurnID != "external-turn" || fresh.request.Native.Cwd != root || fresh.request.Native.Provider != second.provider {
		t.Fatal("missing native binding or unexpected handoff on resume")
	}
	fresh.finish(nil)
	restored.Frame()
}

func TestLiveRestoreInterruptedApproval(t *testing.T) {
	root := t.TempDir()
	v := newLiveTestUI(t, root)
	run := v.send(t, "正在工作")
	run.sink(agent.Event{Approval: &agent.Approval{ID: "old-request", Title: "未处理的请求", Options: []agent.Option{{ID: "yes", Label: "确认执行"}}}})
	v.Frame()
	v.visible(t, "等待审批", true)
	// Read the saved snapshot before orderly shutdown can change the running turn.
	// Closing the store flushes pending writes while preserving the snapshot contents.
	store := v.app.local
	v.app.local = nil
	close(store.pending)
	<-store.done
	if store.err != nil {
		t.Fatal(store.err)
	}
	restored := newLiveTestUI(t, root)
	restored.click(t, "会话：正在工作")
	restored.visible(t, "未处理的请求", true)
	restored.visible(t, "已停止", true)
	restored.visible(t, "请求已失效", true)
	restored.visible(t, "确认执行", false)
	restored.visible(t, "此会话仅供查看", false)
}

func TestLiveStartFailure(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	v.host.startErr = errors.New("测试启动失败")
	v.send(t, "尝试启动")
	v.visible(t, "测试启动失败", true)
	v.visible(t, "未完成", true)
	v.visible(t, "停止本轮", false)
}

func TestCodexDraftModelAndLivePermissions(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	v.click(t, "选择 Agent、模型与思考强度")
	until := time.Now().Add(3 * time.Second)
	for !v.HasText("测试模型") && time.Now().Before(until) {
		runtime.Gosched()
		v.Frame()
	}
	v.click(t, "测试模型")
	v.click(t, "思考强度：高")
	v.Key(0, ui.KeyEscape)
	v.Frame()
	v.click(t, "选择权限")
	v.click(t, "帮我批准")
	run := v.send(t, "首轮")
	if got := run.settings; got.Model != "test-model" || got.Effort != "high" || got.Permission != agent.PermissionReview {
		t.Fatalf("unexpected first-turn settings: %+v", got)
	}
	run.finish(nil)
	v.Frame()
	v.click(t, "选择权限")
	v.click(t, "完全访问")
	if v.app.activeConversation().PermissionMode == data.PermissionAuto {
		t.Fatal("full access applied before confirmation")
	}
	v.click(t, "取消完全访问")
	v.click(t, "选择权限")
	v.click(t, "完全访问")
	v.click(t, "确认完全访问")
	run = v.send(t, "第二轮")
	if run.settings.Permission != agent.PermissionFull {
		t.Fatalf("full access not applied: %+v", run.settings)
	}
	run.finish(nil)
	v.Frame()
	v.click(t, "选择权限")
	v.click(t, "请求批准")
	run = v.send(t, "第三轮")
	if run.settings.Permission != agent.PermissionAsk {
		t.Fatalf("did not reset approval policy: %+v", run.settings)
	}
	run.finish(nil)
	v.Frame()
}

func TestLiveRetryRecoveryAndFailure(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	run := v.send(t, "测试重试")
	run.sink(agent.Event{Usage: &agent.Usage{ContextUsed: 42, ContextWindow: 200, Total: 150}})
	v.Frame()
	v.click(t, "上下文用量")
	v.visible(t, "42 / 200 tokens · 21.0%", true)
	v.visible(t, "会话累计 150 tokens", true)
	v.Key(0, ui.KeyEscape)
	v.Frame()
	run.sink(agent.Event{Status: "HTTP 429 · 第 1/2 次重试"})
	v.Frame()
	v.visible(t, "HTTP 429 · 第 1/2 次重试", true)
	run.sink(agent.Event{Status: "HTTP 429 · 第 2/2 次重试"})
	v.Frame()
	v.visible(t, "HTTP 429 · 第 1/2 次重试", false)
	v.visible(t, "HTTP 429 · 第 2/2 次重试", true)
	run.sink(agent.Event{Text: "恢复成功"})
	v.Frame()
	v.visible(t, "HTTP 429 · 第 2/2 次重试", false)
	run.finish(nil)
	v.Frame()
	run = v.send(t, "测试失败")
	run.sink(agent.Event{Activity: &agent.Activity{ID: "r1", Kind: "tool", Status: "running"}})
	run.sink(agent.Event{Status: "正在重试"})
	run.finish(errors.New("HTTP 429 · quota exceeded"))
	v.Frame()
	v.visible(t, "正在重试", false)
	v.visible(t, "HTTP 429 · quota exceeded", true)
	if lastMessage(v.app.activeConversation()).Turn.Entries[0].ActivityStatus != "incomplete" {
		t.Fatal("tool still running")
	}
}

func TestLiveProviderSwitchWhileReadingModels(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	release := make(chan struct{})
	v.host.catalogRead = func(ctx context.Context, id string) (agent.Catalog, error) {
		if id == agent.Codex {
			select {
			case <-release:
			case <-ctx.Done():
				return agent.Catalog{}, ctx.Err()
			}
		}
		return agent.Catalog{Models: []agent.Model{{ID: id + "-model", Label: id + " 模型"}}}, nil
	}
	v.click(t, "选择 Agent、模型与思考强度")
	v.click(t, "选择 Agent：Claude Code")
	until := time.Now().Add(3 * time.Second)
	for !v.HasText("claude-code 模型") && time.Now().Before(until) {
		runtime.Gosched()
		v.Frame()
	}
	v.click(t, "claude-code 模型")
	close(release)
	for v.app.probes[agent.Codex].loading && time.Now().Before(until) {
		runtime.Gosched()
		v.Frame()
	}
	if v.app.probes[agent.Codex].catalog == nil {
		t.Fatal("missing late catalog")
	}
	v.visible(t, "codex 模型", false)
	v.Key(0, ui.KeyEscape)
	v.Frame()
	v.click(t, "选择权限")
	v.visible(t, "完全访问", false)
	v.visible(t, "帮我批准", false)
	v.click(t, "仅规划")
	run := v.send(t, "规划")
	if run.provider != agent.Claude || run.settings.Model != "claude-code-model" || run.settings.Permission != agent.PermissionPlan {
		t.Fatal(run.provider, run.settings)
	}
	run.finish(nil)
	v.Frame()
	if reads := v.Untracked(); len(reads) > 0 {
		t.Fatal(reads)
	}
}

func TestDesktopStartupSyncPublishesBeforeComposer(t *testing.T) {
	a := New()
	release := make(chan struct{})
	a.bindHost(&liveTestHost{Host: agenthost.NewHost(), catalogRead: func(ctx context.Context, id string) (agent.Catalog, error) {
		select {
		case <-ctx.Done():
			return agent.Catalog{}, ctx.Err()
		case <-release:
			return agent.Catalog{Models: []agent.Model{{ID: "startup-model", Label: "启动同步模型"}}}, nil
		}
	}})
	a.inspectLocalAgent = func(context.Context, string) agent.Installation {
		return agent.Installation{Version: "fixture-version"}
	}
	a.starting.Set(true)
	t.Cleanup(func() { _ = a.Close() })
	tt := ui.NewTester(a.View, 1100, 720)
	if !tt.HasText("正在同步本机 Agent 配置") || tt.HasText("聊天工具栏") {
		t.Fatal("composer mounted before metadata sync")
	}
	close(release)
	until := time.Now().Add(3 * time.Second)
	for !tt.HasText("聊天工具栏") && time.Now().Before(until) {
		runtime.Gosched()
		tt.Frame()
	}
	if tt.HasText("正在同步本机 Agent 配置") || !tt.HasText("聊天工具栏") {
		t.Fatal("did not dismiss startup after publishing metadata")
	}
	if err := tt.Click("选择 Agent、模型与思考强度"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("启动同步模型") {
		t.Fatal("preloaded catalog not available in first composer")
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Fatalf("untracked reads: %v", got)
	}
}

func TestNativeResumeKeepsDraftOrExplicitRetry(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	first := v.send(t, "已发送")
	first.sink(agent.Event{NativeID: "original", NativeTurnID: "before", Text: "收到"})
	first.finish(nil)
	v.Frame()
	c := v.app.activeConversation()
	v.host.startErr = agenthost.ErrNoNative
	v.send(t, "未发送")
	if v.app.draft.Peek() != "未发送" || len(c.Messages) != 1 {
		t.Fatal("rejected legacy send discarded the draft")
	}
	v.host.startErr = nil
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if len(c.Messages) != 2 {
		t.Fatal("submit failed")
	}
	v.host.starts[len(v.host.starts)-1].finish(agenthost.ErrNativeResume)
	v.Frame()
	failed := lastMessage(c)
	if !failed.Unsent || !v.app.canRetry(failed.ID) || strings.Contains(historyPrefix(*c, agent.Claude, c.Native.Cwd), "未发送") {
		t.Fatal("unavailable native session leaked failed prompt")
	}
	v.click(t, "重试本轮")
	retry := v.host.starts[len(v.host.starts)-1]
	if retry.request.Native.ID != "original" || retry.request.History != nil || retry.text != "未发送" {
		t.Fatal("retry lost the original native binding")
	}
	retry.finish(nil)
	v.Frame()
}
