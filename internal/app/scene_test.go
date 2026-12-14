package app

import (
	"bytes"
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/scenes"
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
	v.capture(t, "MYade-Loop-Chat-Dark")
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
	for i := range 3 {
		v.Advance(6 * time.Second)
		frame := art()
		v.Advance(260 * time.Millisecond)
		if bytes.Equal(frame, art()) {
			t.Fatal("loop froze", i)
		}
		if c := v.Timers(); c != 1 {
			t.Fatal("unexpected animation timers", c)
		}
	}
	v.SetWindowActive(false)
	v.Advance(time.Second)
	if c := v.Timers(); c != 0 {
		t.Fatal("inactive animation timers", c)
	}
	frame := art()
	v.Advance(time.Second)
	if !bytes.Equal(frame, art()) {
		t.Fatal("inactive animation")
	}
	v.SetWindowActive(true)
	v.Frame()
	v.Advance(time.Second)
	if bytes.Equal(frame, art()) {
		t.Fatal("loop did not resume")
	}
	v.SetReduceMotion(true)
	v.Advance(time.Second)
	if v.Timers() != 0 {
		t.Fatal("reduced-motion animation timer")
	}
	frame = art()
	v.Advance(time.Second)
	if !bytes.Equal(frame, art()) {
		t.Fatal("reduce motion loop")
	}
	v.SetReduceMotion(false)
	v.Frame()

	v.click(t, "会话内容")
	v.Type("准备做点什么？")
	v.Frame()
	if got := a.draft.Peek(); got != "准备做点什么？" {
		t.Fatalf("draft=%q", got)
	}
	a.convs = append(a.convs, data.Conversation{ID: "old-chat", ProjectID: a.projects[0].ID, Title: "已有对话", AgentID: "codex"})
	a.bump(a.convRev)
	a.activeConv.Set("old-chat")
	v.Frame()
	if err := v.Focus("打开设置"); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	v.Advance(time.Second)
	if v.Timers() != 0 {
		t.Fatal("scene leaked into existing chat", v.Timers())
	}
	a.activeConv.Set("")
	v.Frame()
	a.startSetup(true)

	v.Frame()
	v.Advance(time.Second)
	v.capture(t, "MYade-Loop-Guide-Dark")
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
	v.capture(t, "MYade-Loop-Agents")
	if v.Timers() != 0 {
		t.Fatal("animation should pause after welcome step")
	}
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
	v.capture(t, "MYade-Loop-Guide-Light")
	if v.Timers() != 0 {
		t.Fatal("reduced motion timers", v.Timers())
	}
	// Disabling the preference must unmount both surfaces, not merely
	// freeze art. Reuse the welcome screen with OS motion still enabled.
	a.onboarding.Set(nil)
	ap.Scene = scenes.Off
	a.appearance.Set(ap)
	v.SetReduceMotion(false)
	v.Frame()
	v.Advance(time.Second)
	v.visible(t, "我们要构建什么？", true)
	if v.Timers() != 0 {
		t.Fatal("disabled scene still scheduled", v.Timers())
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

func TestSceneAnimationContinuity(t *testing.T) {
	var a sceneAnimation
	now := time.Unix(2000, 0)
	last := -1
	for i := range sceneCycle*3 + 1 {
		f, wait := a.tick(now, true, false)
		if last >= 0 && (f-last > 1 || last-f > 1) {
			t.Fatal("jump", last, f)
		}
		if i%sceneCycle == 0 && f != 0 {
			t.Fatal("seam", i, f)
		}
		if i%sceneCycle == scenes.Frames-1 && f != scenes.Frames-1 {
			t.Fatal("endpoint", i, f)
		}
		if wait != scenes.FrameTime {
			t.Fatal("invalid schedule", wait)
		}
		last = f
		now = now.Add(scenes.FrameTime)
	}
	a.tick(now, false, false)
	f, wait := a.tick(now.Add(time.Minute), true, false)
	if f != last || wait == 0 {
		t.Fatal("resume jumps", f, last, wait)
	}
}

func TestScenePalettes(t *testing.T) {
	for _, scene := range []string{"misty-forest", "kyoto-dusk", "aurora-fjord"} {
		for _, theme := range []design.ThemeID{design.MicaLight, design.SlateDark} {
			a := New()
			ap := a.appearance.Peek()
			ap.Theme = theme
			ap.Scene = scene
			a.appearance.Set(ap)
			v := liveTestUI{Tester: ui.NewTester(a.View, 1280, 800), app: a}
			v.SetReduceMotion(true)
			v.Frame()
			v.Advance(time.Second)
			v.capture(t, "MYade-Palette-"+scene+"-"+string(theme))
			v.visible(t, "我们要构建什么？", true)
			if v.Timers() != 0 {
				t.Fatal("unexpected timer in static test", v.Timers())
			}
			v.Close()
		}
	}
}

func BenchmarkSceneFrame(b *testing.B) {
	clip, err := scenes.Load("kyoto-dusk")
	if err != nil {
		b.Fatal(err)
	}
	stamps := newSceneStamps(clip, false, false)
	img := image.NewRGBA(image.Rect(0, 0, 4*scenes.Width, 4*scenes.Height))
	fade := sceneFade(false, false)
	b.ReportAllocs()
	for b.Loop() {
		paintScene(img, clip, 12, stamps, fade)
	}
}
