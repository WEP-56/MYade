package app

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myade/internal/design"
)

func TestSceneScreens(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	a := v.app
	a.projects[0].Name = "myade"
	a.projects[0].Path = "E:/demo"
	ap := a.appearance.Peek()
	ap.Theme = design.SlateDark
	ap.Scene = "aurora-fjord"
	a.appearance.Set(ap)
	v.Resize(1360, 840)
	v.Frame()
	v.Advance(950 * time.Millisecond)
	v.capture(t, "MYade-Scene-Chat")
	art := func() []byte {
		im := v.Image()
		var lines []byte
		for y := 190; y < 460; y++ {
			x := im.PixOffset(500, y)
			lines = append(lines, im.Pix[x:x+600*4]...)
		}
		return lines
	}
	one := art()
	v.Advance(260 * time.Millisecond)
	if bytes.Equal(one, art()) {
		t.Fatal("art did not animate")
	}
	v.Advance(3 * time.Second)
	end := art()
	v.Advance(2 * time.Second)
	if !bytes.Equal(end, art()) {
		t.Fatal("art still moving after 3s")
	}
	if v.Timers() != 0 {
		t.Fatal("animation must stop when finished", v.Timers())
	}
	v.click(t, "会话内容")
	v.Type("准备做点什么？")
	v.Frame()
	if got := a.draft.Peek(); got != "准备做点什么？" {
		t.Fatalf("draft=%q", got)
	}
	a.startSetup(true)
	v.Frame()
	v.Advance(time.Second)
	v.capture(t, "MYade-Scene-Guide")
	v.SetWindowHidden(true)
	v.Advance(2 * time.Second)
	v.Advance(time.Second)
	if v.Timers() != 0 {
		t.Fatal("hidden timers", v.Timers())
	}
	v.SetWindowHidden(false)
	v.Frame()
	v.click(t, "开始设置")
	v.Advance(time.Second)
	v.visible(t, "选择要启用的 Agent", true)
	v.click(t, "启用 Codex")
	v.Advance(time.Second)
	v.capture(t, "MYade-Scene-Agents")
	if !v.Checked("启用 Codex") {
		t.Fatal("agent selection failed")
	}
	v.Resize(580, 480)
	v.SetReduceMotion(true)
	v.Frame()
	v.Advance(time.Second)
	v.visible(t, "下一步", true)
	v.click(t, "上一步")
	v.Advance(time.Second)
	v.visible(t, "欢迎使用 MYade", true)
	v.Resize(1360, 840)
	ap.Theme = design.MicaLight
	a.appearance.Set(ap)
	v.Frame()
	v.Advance(time.Second)
	v.capture(t, "MYade-Scene-Guide-Light")
	if v.Timers() != 0 {
		t.Fatal("reduced motion timers", v.Timers())
	}
}
func TestSceneSettings(t *testing.T) {
	a := New()
	v := liveTestUI{Tester: ui.NewTester(func() {
		ui.DynamicOn(a.appearance.Get, func(ap design.Appearance) { a.sceneSettings(design.Derive(ap), ap) })
	}, 540, 480), app: a}
	defer v.Close()
	v.click(t, "固定场景")
	v.Advance(time.Second)
	v.click(t, "选择固定场景")
	v.Key(0, ui.KeyEnd)
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if a.appearance.Peek().Scene != "saturn-rise" {
		t.Fatal(a.appearance.Peek().Scene)
	}
	v.click(t, "关闭")
	if a.appearance.Peek().Scene != "off" {
		t.Fatal("off")
	}
	v.click(t, "时令随机")
	if a.appearance.Peek().Scene != "" {
		t.Fatal("auto")
	}
}
