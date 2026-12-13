package app

import (
	"context"
	"errors"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
)

func TestSidebarTurnStatus(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	check := func(title string, running, unread bool) {
		t.Helper()
		_, r := v.Find("运行中：" + title)
		_, u := v.Find("已完成，未读：" + title)
		if r != running || u != unread {
			t.Fatalf("%s: running=%t unread=%t, want %t %t", title, r, u, running, unread)
		}
	}
	first := v.send(t, "检查样式")
	check("检查样式", true, false)
	v.Key(ui.Ctrl, ui.KeyN)
	second := v.send(t, "整理项目")
	first.sink(agent.Event{Text: "已检查"})
	first.finish(nil)
	v.Frame()
	check("检查样式", false, true)
	check("整理项目", true, false)
	v.capture(t, "sidebar-turns")
	// The dot is a part of the row, not a second action or an inert hit area.
	dot, _ := v.Find("已完成，未读：检查样式")
	v.ClickAt(dot.Center())
	v.Frame()
	v.visible(t, "已检查", true)
	check("检查样式", false, false)
	second.finish(context.Canceled)
	v.Frame()
	check("整理项目", false, false)
	run := v.send(t, "前台完成")
	run.finish(nil)
	v.Frame()
	check("检查样式", false, false)
	run = v.send(t, "后台失败")
	v.click(t, "会话：整理项目")
	run.finish(errors.New("断开"))
	v.Frame()
	check("检查样式", false, false)
	if len(v.Untracked())+len(v.StaticEffects()) > 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
}

func TestSidebarReadRequiresForegroundConversation(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	run := v.send(t, "可见性")
	check := func(want bool) {
		t.Helper()
		v.Frame()
		if v.app.unread.PeekHas(run.id) != want {
			t.Fatalf("unread: want %t", want)
		}
	}
	v.click(t, "用量统计")
	run.finish(nil)
	check(true)
	v.SetWindowActive(false)
	v.SetWindowActive(true)
	check(true)
	v.click(t, "返回对话")
	check(false)

	run = v.send(t, "后台完成")
	v.SetWindowActive(false)
	run.finish(nil)
	check(true)
	v.SetWindowHidden(true)
	v.SetWindowActive(true)
	check(true)
	v.SetWindowHidden(false)
	check(false)

	run = v.send(t, "最小化期间")
	v.SetWindowHidden(true)
	run.finish(nil)
	check(true)
	v.SetWindowHidden(false)
	check(false)

	run = v.send(t, "设置期间")
	v.Key(ui.Ctrl, ui.KeyComma)
	v.Frame()
	run.finish(nil)
	check(true)
	v.click(t, "关闭设置")
	check(false)

	run = v.send(t, "关闭侧栏")
	v.Key(ui.Ctrl, ui.KeyBackslash)
	v.Frame()
	v.SetWindowActive(false)
	run.finish(nil)
	check(true)
	v.SetWindowActive(true)
	check(false)
	if len(v.Untracked())+len(v.StaticEffects()) > 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
}

func TestSidebarDotsRespectMotion(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	run := v.send(t, "运行任务")
	v.Advance(time.Second)
	// Compare the painted mark only; unrelated timeline and caret ticks
	// elsewhere in the window are allowed to change.
	sample := func() [144]color.RGBA {
		t.Helper()
		r, ok := v.Find("运行中：运行任务")
		if !ok || r.W != 12 || r.H != 12 {
			t.Fatalf("bad mark: %v %v", ok, r)
		}
		img := v.Image()
		var pixels [144]color.RGBA
		for i := range pixels {
			pixels[i] = img.RGBAAt(int(r.X)+i%12, int(r.Y)+i/12)
		}
		return pixels
	}
	motion := func(want bool) {
		t.Helper()
		a := sample()
		v.Advance(240 * time.Millisecond)
		if (a != sample()) != want {
			t.Fatalf("expected motion=%t", want)
		}
	}
	motion(true)
	v.SetReduceMotion(true)
	v.Frame()
	motion(false)
	v.SetReduceMotion(false)
	v.SetWindowActive(false)
	motion(false)
	v.SetWindowActive(true)
	motion(true)
	run.finish(nil)
	v.Frame()
}
