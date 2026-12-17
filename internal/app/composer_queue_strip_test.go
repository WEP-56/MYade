package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
)

func TestQueueFloatingStrip(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	run := v.send(t, "整理最近的变更")
	run.sink(agent.Event{SteerReady: true})
	v.Frame()
	v.queue(t, "把测试也补上，顺便看一下 Windows 的回归。")
	assertStrip := func() {
		t.Helper()
		v.Frame()
		row, ok := v.Find("待发消息")
		edit, hasEdit := v.Find("会话内容")
		if !ok || !hasEdit || row.Y+row.H >= edit.Y || row.H > 40 || row.H < 30 {
			t.Fatalf("queue not a compact row above the editor: %+v %+v", row, edit)
		}
		for _, name := range []string{"立即插话", "撤回到输入框"} {
			r, ok := v.Find(name)
			if !ok || r.X < row.X || r.X+r.W > row.X+row.W+1 || r.Y < row.Y || r.Y+r.H > row.Y+row.H+1 {
				t.Fatalf("action %s overflowed: %+v / %+v", name, r, row)
			}
		}
	}
	assertStrip()
	v.capture(t, "queue-floating")
	if err := v.Focus("本轮结束后发"); err != nil {
		t.Fatal(err)
	}
	v.Key(0, ui.KeyEscape)
	v.Frame()
	v.Type("下一个草稿")
	v.Frame()
	if v.app.draft.Peek() != "下一个草稿" || v.app.pendingPrompt().after {
		t.Fatal("Escape lost focus or armed automatic continuation")
	}
	v.click(t, "本轮结束后发")
	v.app.draft.Set(strings.Repeat("分行验证\n", 5))
	v.Resize(960, 600)
	v.Frame()
	v.click(t, "展开右侧面板")
	v.Advance(300 * time.Millisecond)
	assertStrip()
	v.capture(t, "queue-floating-narrow")
	v.click(t, "取消自动发送")
	if v.app.pendingPrompt().after {
		t.Fatal("continuation remained armed")
	}
	run.finish(nil)
	v.Frame()
	v.visible(t, "未发送", true)
	v.click(t, "撤回到输入框")
	if !strings.HasPrefix(v.app.draft.Peek(), "把测试也补上") || v.app.pendingPrompt().Text != strings.Repeat("分行验证\n", 5) {
		t.Fatal("withdraw failed to exchange drafts")
	}
}
