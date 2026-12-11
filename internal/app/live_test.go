package app

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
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
}

type liveTestHost struct {
	*agenthost.Host
	starts    []liveTestStart
	responses chan [3]string
	cancels   []string
	startErr  error
}

func (h *liveTestHost) StartWithSettings(id, provider, cwd, text string, settings agent.Settings, sink agent.Sink, finish func(error)) error {
	h.starts = append(h.starts, liveTestStart{id, provider, cwd, text, sink, finish})
	return h.startErr
}

func (h *liveTestHost) Respond(id, request, option string) error {
	h.responses <- [3]string{id, request, option}
	return nil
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
	a.host = host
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
	if run.id == "" || run.id != v.app.activeConv.Peek() || run.provider != "codex" || run.cwd != v.root || run.text != text {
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
	restored.visible(t, "此会话仅供查看", true)
	if len(restored.host.starts) != 0 {
		t.Fatal("opening history launched an agent")
	}
	restored.click(t, "在当前工作区新建会话")
	fresh := restored.send(t, "重新开始")
	if fresh.id == first.id || fresh.id == second.id {
		t.Fatalf("new conversation reused a historical session %q", fresh.id)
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
	restored.visible(t, "此会话仅供查看", true)
}

func TestLiveStartFailure(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	v.host.startErr = errors.New("测试启动失败")
	v.send(t, "尝试启动")
	v.visible(t, "测试启动失败", true)
	v.visible(t, "未完成", true)
	v.visible(t, "停止本轮", false)
}
