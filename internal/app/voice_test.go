package app

import (
	"bytes"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/voice"
)

// No device opens or network requests in this suite. Exercise the real
// window's keyboard dispatch, layout and async result callback.
type testVoice struct {
	state                 voice.State
	result                string
	calls, stops, cancels int
	model                 string
}

func (f *testVoice) Snapshot() voice.State { return f.state }
func (f *testVoice) Download(id string) error {
	f.state.Downloading = id
	f.state.Total = 60000000
	return nil
}
func (f *testVoice) CancelDownload() { f.state.Downloading = "" }
func (f *testVoice) Remove(id string) error {
	for i := range f.state.Models {
		if f.state.Models[i].ID == id {
			f.state.Models[i].Installed = false
		}
	}
	return nil
}
func (f *testVoice) Start(id string) error {
	f.calls++
	f.model = id
	f.state.Phase = "starting"
	return nil
}
func (f *testVoice) Stop() {
	f.stops++
	f.state.Phase = "transcribing"
	f.state.Level = 0
	f.state.Bands = [21]float64{}
}
func (f *testVoice) Close()                      {}
func (f *testVoice) Cancel()                     { f.cancels++; f.state.Phase = "idle"; f.result = "" }
func (f *testVoice) TakeResult() (string, error) { s := f.result; f.result = ""; return s, nil }
func (f *testVoice) publish(v liveTestUI) {
	v.app.post(v.app.refreshVoice)
	v.Frame()
}
func (f *testVoice) speaking(v liveTestUI) {
	f.state.Phase = "recording"
	f.state.Level = .62
	f.state.Bands = [21]float64{.02, .08, .19, .02, .05, .27, .16, .46, .31, .61, .93, .45, .57, .23, .21, .06, .03, .15, .05, .07, .02}
	f.publish(v)
}
func (f *testVoice) finish(v liveTestUI, text string) {
	f.state.Phase = "idle"
	f.result = text
	f.publish(v)
}

func voiceWindow(t *testing.T, theme design.ThemeID) (liveTestUI, *testVoice) {
	t.Helper()
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	engine := voice.New(t.TempDir(), nil)
	f := &testVoice{state: engine.Snapshot()}
	engine.Close()
	for i, m := range f.state.Models {
		f.state.Models[i].Installed = m.ID == "small"
	}
	a.voice.engine = f
	a.voice.enabled.Set(true)
	a.projects[0].Name = "MYade"
	ap := a.appearance.Peek()
	ap.Theme = theme
	ap.Scene = "aurora-fjord"
	a.appearance.Set(ap)
	v.Resize(1024, 780)
	v.Frame()
	v.Advance(300 * time.Millisecond)
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	return v, f
}

func TestVoiceComposer(t *testing.T) {
	for _, theme := range []design.ThemeID{design.SlateDark, design.WarmPaper} {
		t.Run(string(theme), func(t *testing.T) {
			v, f := voiceWindow(t, theme)
			defer v.Close()
			a := v.app
			run := v.send(t, "帮我总结一下今天的工作。")
			run.sink(agent.Event{Text: "好的，我来为你整理今天的工作要点。"})
			run.finish(nil)
			v.Frame()
			a.draft.Set("保留草稿：")
			a.voice.autoSend.Set(true)
			v.Frame()
			v.Advance(450 * time.Millisecond)
			name := "MYade-Voice-" + string(theme) + "-"
			v.capture(t, name+"draft")
			sequence := func(phase string) {
				if os.Getenv("MYADE_QA_DIR") == "" {
					v.Advance(350 * time.Millisecond)
					return
				}
				for i := range 18 {
					v.Frame()
					v.capture(t, name+phase+fmt.Sprintf("-%02d", i))
				}
			}
			v.KeyPress(0, ui.KeyF8)
			v.Frame()
			if f.calls != 1 || f.model != "small" || a.voice.state.Peek().Phase != "starting" {
				t.Fatal("shortcut did not start", f.calls, f.model, a.voice.state.Peek().Phase)
			}
			v.KeyRepeat(0, ui.KeyF8)
			f.speaking(v)
			sequence("in")
			if f.calls != 1 || !a.voice.held.Peek() {
				t.Fatalf("unexpected repeat or early stop: %+v", f)
			}
			v.capture(t, name+"recording")
			v.KeyRelease(0, ui.KeyF8)
			v.Frame()
			if f.stops != 1 || !a.voice.pending.Peek() || a.voice.held.Peek() {
				t.Fatalf("didn't release %+v", f)
			}
			sequence("out")
			f.finish(v, "把测试结果按时间排序。")
			if a.draft.Peek() != "保留草稿：把测试结果按时间排序。" || len(v.host.starts) != 1 {
				t.Fatal("lost original draft", a.draft.Peek(), len(v.host.starts))
			}
			v.Advance(500 * time.Millisecond)
			v.capture(t, name+"restored")
			if err := v.Focus("会话内容"); err != nil {
				t.Fatal(err)
			}
			v.Key(ui.Ctrl, ui.KeyZ)
			v.Frame()
			if a.draft.Peek() != "保留草稿：" {
				t.Fatal("not one undo", a.draft.Peek())
			}
		})
	}
}

func TestVoiceSafety(t *testing.T) {
	v, f := voiceWindow(t, design.SlateDark)
	defer v.Close()
	a := v.app
	a.voice.autoSend.Set(true)
	v.Type("hello")
	a.attachments = []data.Attachment{{Label: "keep.md"}}
	a.bump(a.attachRev)
	v.Key(0, ui.KeyF8)
	v.Frame()
	if f.cancels != 1 || f.stops != 0 {
		t.Fatal("short tap", f)
	}
	for _, action := range []string{"escape", "blur", "keyboard", "hidden", "disable", "settings"} {
		v.KeyPress(0, ui.KeyF8)
		v.Advance(230 * time.Millisecond)
		if !a.voice.held.Peek() {
			t.Fatal("didn't begin", action)
		}
		switch action {
		case "escape":
			v.Key(0, ui.KeyEscape)
		case "keyboard":
			v.SetFocused(false)
		case "blur":
			v.SetWindowActive(false)
		case "hidden":
			v.SetWindowHidden(true)
		case "disable":
			a.voice.enabled.Set(false)
		case "settings":
			v.Key(ui.Ctrl, ui.KeyComma)
		}
		v.Frame()
		v.KeyRelease(0, ui.KeyF8)
		v.SetFocused(true)
		v.SetWindowActive(true)
		v.SetWindowHidden(false)
		a.voice.enabled.Set(true)
		a.settingsOpen.Set(false)
		v.Frame()
		f.finish(v, "stale")
		if a.voice.take != nil || a.draft.Peek() != "hello" || len(a.attachments) != 1 || len(v.host.starts) != 0 {
			t.Fatal("failed cancel", action, a.draft.Peek(), f)
		}
	}
	v.KeyPress(0, ui.KeyF8)
	v.Advance(300 * time.Millisecond)
	v.KeyRelease(0, ui.KeyF8)
	v.Frame()
	v.Key(ui.Ctrl, ui.KeyN)
	v.Frame()
	draft := a.draft.Peek()
	f.finish(v, "stale")
	if a.draft.Peek() != draft || len(v.host.starts) != 0 {
		t.Fatal("stale after changing session")
	}
}

func TestVoiceAutoSend(t *testing.T) {
	for _, what := range []string{"empty", "typing", "erased", "slash", "manual", "escape", "IME"} {
		t.Run(what, func(t *testing.T) {
			v, f := voiceWindow(t, design.SlateDark)
			defer v.Close()
			a := v.app
			a.voice.autoSend.Set(what != "manual")
			v.KeyPress(0, ui.KeyF8)
			v.Advance(300 * time.Millisecond)
			v.KeyRelease(0, ui.KeyF8)
			v.Frame()
			if !a.voice.pending.Peek() {
				t.Fatal("not pending")
			}
			result := "world"
			want := result
			switch what {
			case "typing", "erased":
				v.Type("hello")
				v.Frame()
				if a.draft.Peek() != "hello" {
					t.Fatal("focus lost", a.draft.Peek())
				}
				want = "hello world"
				if what == "erased" {
					v.Key(ui.Ctrl, ui.KeyA)
					v.Key(0, ui.KeyBackspace)
					v.Frame()
					want = result
				}
			case "IME":
				v.Compose("ni", 2)
				f.finish(v, "world")
				if !a.voice.pending.Peek() || !a.voice.editor.Composing() {
					t.Fatal("disturbed composition")
				}
				v.Type("你")
				v.Frame()
				if len(v.host.starts) != 0 || a.draft.Peek() != "你world" {
					t.Fatal("failed after IME commit", a.draft.Peek())
				}
				return
			case "slash":
				result = "/clear"
				want = result
			case "escape":
				v.Key(0, ui.KeyEscape)
				want = ""
			}
			f.finish(v, result)
			if what == "empty" {
				if len(v.host.starts) != 1 || v.host.starts[0].text != result {
					t.Fatal("auto-send not routed through host", len(v.host.starts), a.draft.Peek())
				}
				v.host.starts[0].finish(nil)
				return
			}
			if len(v.host.starts) != 0 || a.draft.Peek() != want {
				t.Fatal("unexpected delivery", len(v.host.starts), a.draft.Peek(), want)
			}
		})
	}
}

func TestVoiceSettings(t *testing.T) {
	v, f := voiceWindow(t, design.SlateDark)
	defer v.Close()
	a := v.app
	v.Key(ui.Ctrl, ui.KeyComma)
	v.Frame()
	v.click(t, "语音输入")
	v.Advance(400 * time.Millisecond)
	v.capture(t, "MYade-Voice-Settings")
	v.click(t, "下载 base")
	f.state.Downloaded = f.state.Total / 2
	f.publish(v)
	v.visible(t, "50%", true)
	v.click(t, "取消下载 base")
	f.publish(v)
	v.click(t, "移除 small")
	v.click(t, "确认移除 small")
	v.click(t, "下载 base")
	f.state.Downloading = ""
	f.state.Models[0].Installed = true
	f.publish(v)
	if a.voice.model.Peek() != "base" {
		t.Fatal("failed to select only available model")
	}
	v.click(t, "启用语音输入")
	v.click(t, "关闭设置")
	v.KeyPress(0, ui.KeyF8)
	v.Frame()
	if f.calls != 0 {
		t.Fatal("activated when disabled")
	}
	v.KeyRelease(0, ui.KeyF8)
	a.voice.enabled.Set(true)
	a.voice.shortcut.Set(ui.KeyShortcut{Key: ui.KeyF9})
	v.Frame()
	v.KeyPress(0, ui.KeyF9)
	v.Frame()
	if f.model != "base" {
		t.Fatal("didn't rebind", f)
	}
	p := a.preferencesSnapshot()
	second := newVoicePane()
	second.load(p.Voice)
	if second.preferences() != p.Voice {
		t.Fatal("voice preferences didn't survive snapshot")
	}
}

func TestVoiceReducedMotion(t *testing.T) {
	v, f := voiceWindow(t, design.WarmPaper)
	defer v.Close()
	v.SetReduceMotion(true)
	v.KeyPress(0, ui.KeyF8)
	f.speaking(v)
	v.Advance(250 * time.Millisecond)
	still := bytes.Clone(v.Image().Pix)
	v.Advance(250 * time.Millisecond)
	if !bytes.Equal(still, v.Image().Pix) {
		t.Fatal("static mic state animated under reduce motion")
	}
	v.KeyRelease(0, ui.KeyF8)
	v.Frame()
	if v.app.voice.held.Peek() {
		t.Fatal("didn't restore")
	}
}

func TestVoiceComposerPopups(t *testing.T) {
	v, f := voiceWindow(t, design.SlateDark)
	defer v.Close()
	for _, label := range []string{configPicker, "选择权限", "选择工作区", "添加附件"} {
		v.click(t, label)
		v.Key(0, ui.KeyF8)
		if f.calls != 0 {
			t.Fatalf("microphone activated over %s", label)
		}
		v.Key(0, ui.KeyEscape)
		v.Frame()
	}
	v.Key(0, ui.KeyF8)
	if f.calls != 1 {
		t.Fatal("shortcut didn't resume on closing menu")
	}
}
