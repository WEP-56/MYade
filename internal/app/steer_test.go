package app

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
)

func TestLiveSteer(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	run := v.send(t, "实测插话")
	run.sink(agent.Event{SteerReady: true})
	run.sink(agent.Event{Text: "执行中"})
	v.Frame()
	v.host.steerResult = make(chan error, 1)
	receive := func(text string) {
		t.Helper()
		select {
		case got := <-v.host.responses:
			if got != [3]string{run.id, "steer", text} {
				t.Fatal(got)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("steer did not reach host")
		}
	}
	wait := func(title string) {
		t.Helper()
		for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
			runtime.Gosched()
			v.Frame()
			for _, e := range lastMessage(a.convByID(run.id)).Turn.Entries {
				if e.Kind == data.EntrySteer && e.Title == title && (title != "" || e.Request == data.RequestAnswered) {
					return
				}
			}
		}
		t.Fatalf("missing %s in %v", title, v.Texts())
	}
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("先检查界面")
	v.Frame()
	v.checkDisabled(t, false, "加入待发")
	v.visible(t, "停止本轮", false)
	v.capture(t, "steer-ready")
	v.Key(0, ui.KeyEnter)
	v.Frame()
	v.checkDisabled(t, false, "立即插话", "本轮结束后发", "撤回到输入框")
	v.capture(t, "queue-ready")
	v.click(t, "立即插话")
	receive("先检查界面")
	v.checkDisabled(t, false, "停止本轮")
	v.visible(t, "立即插话", false)
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("保留这个草稿")
	v.Key(0, ui.KeyEnter)
	v.Frame()
	v.checkDisabled(t, true, "正在发送补充消息", configPicker)
	v.visible(t, "停止本轮", false)
	run.sink(agent.Event{Text: "下一步"})
	v.host.steerResult <- nil
	wait("")
	v.visible(t, "你调整了本轮方向", false)
	v.visible(t, "正在发送补充消息…", false)
	v.visible(t, "先检查界面", true)
	v.click(t, "复制补充消息")
	if v.Clipboard() != "先检查界面" {
		t.Fatal("incorrect bubble text")
	}
	c := a.activeConversation()
	if len(c.Messages) != 1 || len(v.host.starts) != 1 || len(v.host.cancels) != 0 || len(v.host.responses) != 0 || a.draft.Peek() != "保留这个草稿" || a.runningTurn().Entries[1].Kind != data.EntrySteer {
		t.Fatal("steer changed the turn or lost a draft")
	}
	v.capture(t, "steer-sent")
	v.click(t, "加入待发")
	v.click(t, "立即插话")
	receive("保留这个草稿")
	v.Key(ui.Ctrl, ui.KeyN)
	v.Frame()
	a.draft.Set("别的会话")
	v.host.steerResult <- errors.New("拒绝插话")
	wait("补充消息发送失败 · 拒绝插话")
	if a.draft.Peek() != "别的会话" {
		t.Fatal("wrong conversation")
	}
	v.click(t, "会话：实测插话")
	if a.draft.Peek() != "保留这个草稿" {
		t.Fatal("failed steer lost draft")
	}
	history := historyPrefix(*a.activeConversation(), "test", v.root)
	if !strings.Contains(history, "用户补充: 先检查界面") || strings.Contains(history, "保留这个草稿") {
		t.Fatal(history)
	}
	v.click(t, "加入待发")
	v.click(t, "立即插话")
	receive("保留这个草稿")
	v.click(t, "停止本轮")
	run.finish(context.Canceled)
	v.Frame()
	v.send(t, "新回合")
	v.host.steerResult <- errors.New("插话已取消")
	for end := time.Now().Add(2 * time.Second); !v.HasText("补充消息发送失败 · 插话已取消") && time.Now().Before(end); {
		runtime.Gosched()
		v.Frame()
	}
	v.visible(t, "补充消息发送失败 · 插话已取消", true)
	if a.draft.Peek() != "" || len(a.runningTurn().Entries) != 0 || len(v.host.cancels) != 1 || len(v.host.starts) != 2 {
		t.Fatal("late ack leaked into next turn")
	}
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
}
