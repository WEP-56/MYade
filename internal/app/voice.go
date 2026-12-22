package app

import (
	"errors"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"myade/internal/voice"
)

// Only preferences go in the UI snapshot. Audio, in-progress recognition,
// device levels and the permission to send are deliberately not restored.
type voicePreferences struct {
	Enabled, AutoSend bool
	Shortcut, Model   string
}

type voiceEngine interface {
	Snapshot() voice.State
	Start(string) error
	Stop()
	Cancel()
	TakeResult() (string, error)
	Download(string) error
	CancelDownload()
	Remove(string) error
	Close()
}

type voicePane struct {
	enabled, autoSend *ui.Signal[bool]
	shortcut          *ui.Signal[ui.KeyShortcut]
	model             *ui.Signal[string]
	engine            voiceEngine
	state             *ui.Signal[*voice.State]
	held, pending     *ui.Signal[bool]
	editor            *ui.TextAreaElement
	popups            int
	take              *voiceTake
}

type voiceTake struct {
	key, edit            string
	config               composerConfig
	editor               *ui.TextAreaElement
	armed, send, focused bool
	disarm               func()
}

var defaultVoiceKey = ui.KeyShortcut{Key: ui.KeyF8}

func newVoicePane() *voicePane {
	return &voicePane{
		enabled: ui.NewSignal(false), autoSend: ui.NewSignal(false),
		shortcut: ui.NewSignal(defaultVoiceKey), model: ui.NewSignal("small"),
		state: ui.NewSignal(&voice.State{Phase: "idle"}),
		held:  ui.NewSignal(false), pending: ui.NewSignal(false),
	}
}

func (v *voicePane) preferences() voicePreferences {
	return voicePreferences{v.enabled.Peek(), v.autoSend.Peek(), v.shortcut.Peek().Accelerator(), v.model.Peek()}
}

func (v *voicePane) load(p voicePreferences) {
	v.enabled.Set(p.Enabled)
	v.autoSend.Set(p.AutoSend)
	if p.Model == "base" || p.Model == "small" {
		v.model.Set(p.Model)
	}
	if k, err := ui.ParseKeyShortcut(p.Shortcut); err == nil && validateVoiceKey(k) == nil {
		v.shortcut.Set(k)
	}
}

func validateVoiceKey(k ui.KeyShortcut) error {
	if k.Mods == 0 && k.Key >= ui.KeyF1 && k.Key <= ui.KeyF12 {
		return nil
	}
	if k.Mods == ui.Ctrl|ui.Shift && k.Key >= ui.KeyA && k.Key <= ui.KeyZ && k.Key != ui.KeyA && k.Key != ui.KeyV && k.Key != ui.KeyC && k.Key != ui.KeyZ {
		return nil
	}
	return errors.New("请使用 F1–F12 或未占用的 Ctrl + Shift + 字母")
}

func (a *App) supportsVoice() bool {
	return a.voice.engine != nil || runtime.GOOS == "windows" && a.local != nil
}

// Lazy: a user who has never opened Voice Input doesn't trigger a model
// inventory, a download, or even construction of the device service.
func (a *App) voiceEngine() voiceEngine {
	v := a.voice
	if v.engine == nil && a.supportsVoice() {
		post := a.post
		var scheduled atomic.Bool
		v.engine = voice.New("", func() {
			if scheduled.CompareAndSwap(false, true) {
				post(func() {
					scheduled.Store(false)
					if !a.closed {
						a.refreshVoice()
					}
				})
			}
		})
	}
	return v.engine
}

func (a *App) refreshVoice() {
	v := a.voice
	st := v.engine.Snapshot()
	prev := v.state.Peek()
	v.state.Set(&st)
	// If this was their first download, the downloaded model is immediately
	// usable, even when they picked the faster of the two choices.
	if prev.Downloading != "" && st.Downloading == "" && st.DownloadError == "" &&
		!voiceInstalled(st, v.model.Peek()) && voiceInstalled(st, prev.Downloading) {
		v.model.Set(prev.Downloading)
	}
	if st.Phase != "idle" {
		return
	}
	x := v.take
	// Leave the result with the service until the IME commits its candidate;
	// Esc and navigation can still discard the whole operation.
	if x != nil && x.editor.Composing() {
		x.send = false
		return
	}
	text, err := v.engine.TakeResult()
	if x == nil || text == "" && err == nil {
		return
	}
	ok := v.pending.Peek() && a.ownsVoice(x)
	a.finishVoice(x)
	if err != nil {
		a.pushToast(err.Error(), "warn")
		return
	}
	text = strings.TrimSpace(text)
	if !ok || text == "" {
		return
	}
	draft := a.draft.Peek()
	send := x.send && v.autoSend.Peek() && a.voiceCanSend() && !strings.HasPrefix(text, "/")
	n := utf8.RuneCountInString(draft)
	x.editor.ReplaceText(n, n, voiceSuffix(draft, text))
	if send && a.draft.Peek() == text {
		a.submitDraft()
	}
}

func voiceInstalled(st voice.State, id string) bool {
	for _, m := range st.Models {
		if m.ID == id {
			return m.Installed
		}
	}
	return false
}

func voiceSuffix(draft, text string) string {
	// A boundary for English/code, but no artificial spaces in Chinese.
	word := func(b byte) bool {
		return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b == '_'
	}
	if len(draft) > 0 && len(text) > 0 && word(draft[len(draft)-1]) && word(text[0]) {
		return " " + text
	}
	return text
}

func (a *App) voiceCanSend() bool {
	return a.draft.Peek() == "" && len(a.attachments) == 0 && a.editMessage.Peek() == "" &&
		a.runningTurn() == nil && a.pendingPrompt() == nil && a.queued[a.activeConv.Peek()] == nil &&
		!a.handoffPending() && !a.composerUnavailable()
}

func (a *App) voiceAvailable() bool {
	c := ui.Current()
	return !a.closed && c.WindowActive().Get() && !c.WindowHidden().Get() && !a.minimized.Get() &&
		a.voice.enabled.Get() && !a.settingsOpen.Get() && !a.commandOpen.Get() &&
		!a.hubOpen.Get() && !a.fullAccessOpen.Get() && !a.modelOpen.Get() &&
		!a.addProjectOpen.Get() && !a.renameOpen.Get() && a.imageViewer.Get() == nil && a.onboarding.Get() == nil
}

func (a *App) ownsVoice(x *voiceTake) bool {
	return x != nil && x == a.voice.take && x.editor == a.voice.editor && x.key == a.composerKey() &&
		x.edit == a.editMessage.Peek() && x.config == a.currentComposerConfig() && a.voiceAvailable()
}

// Non-modal composer menus still dispatch window shortcuts. Suspend
// dictation while any of their temporary layers has the keyboard.
func (a *App) composerPopup() *ui.Signal[bool] {
	open := ui.NewSignal(false)
	ui.Watch(open.Get, func(show, _ bool) {
		if show {
			a.voice.popups++
			a.cancelVoice()
			ui.OnCleanup(func() { a.voice.popups-- })
		}
	})
	return open
}

func (a *App) startVoice(card ui.Element) {
	c, v := ui.Current(), a.voice
	ed := v.editor
	if c.ShortcutRepeated() || v.popups > 0 || !a.voiceAvailable() || ed == nil || ed.Composing() || c.FocusTakesText() && !ed.Focused() {
		return
	}
	if v.take != nil {
		if v.pending.Peek() {
			a.pushToast("正在转写，按 Esc 取消", "warn")
		}
		return
	}
	if err := a.voiceEngine().Start(v.model.Peek()); err != nil {
		a.pushToast(err.Error(), "warn")
		return
	}
	x := &voiceTake{key: a.composerKey(), config: a.currentComposerConfig(), edit: a.editMessage.Peek(), editor: ed, focused: ed.Focused(), send: v.autoSend.Peek() && a.voiceCanSend()}
	card.Focus(ui.FocusOptions{PreventScroll: true})
	v.take = x
	v.held.Set(true)
	x.disarm = c.After(140*time.Millisecond, func() { x.armed = true })
	a.refreshVoice()
}

func (a *App) releaseVoice() {
	v := a.voice
	x := v.take
	if x == nil || !v.held.Peek() {
		return
	}
	if !x.armed || !a.ownsVoice(x) {
		a.cancelVoice()
		return
	}
	v.held.Set(false)
	v.pending.Set(true)
	v.engine.Stop()
	a.restoreVoiceFocus(x)
	a.refreshVoice()
}

func (a *App) restoreVoiceFocus(x *voiceTake) {
	if !x.focused || a.closed {
		return
	}
	x.focused = false
	a.post(func() {
		if !a.closed && x.editor == a.voice.editor && x.key == a.composerKey() && !a.voice.held.Peek() && a.voiceAvailable() {
			x.editor.Focus()
		}
	})
}

func (a *App) finishVoice(x *voiceTake) {
	x.disarm()
	a.voice.take = nil
	a.voice.held.Set(false)
	a.voice.pending.Set(false)
	a.restoreVoiceFocus(x)
}

func (a *App) cancelVoice() {
	v := a.voice
	if v == nil || v.take == nil {
		return
	}
	v.engine.Cancel()
	a.finishVoice(v.take)
	st := v.engine.Snapshot()
	v.state.Set(&st)
}

// Window-scoped, not a system hook. MyGo starts observing held keys when
// first read, so subscribe before registering the edge-triggered shortcut.
func (a *App) bindVoiceComposer(card ui.Element) {
	if !a.supportsVoice() || a.viewingChatImageNow() {
		return
	}
	c, v := ui.Current(), a.voice
	// Give the live microphone a focus owner even while its text field is
	// disabled. A window blur must cancel, not masquerade as a key release.
	card.Focusable().TabStop(false).FocusRing(false).OnFocusLeave(func() {
		if x := v.take; x != nil {
			x.focused = false
			a.cancelVoice()
		}
	})
	ui.DynamicOn(func() ui.KeyShortcut {
		if v.enabled.Get() {
			return v.shortcut.Get()
		}
		return ui.KeyShortcut{}
	}, func(k ui.KeyShortcut) {
		if k.IsZero() {
			return
		}
		ui.Watch(func() bool { return c.KeyDown(k.Key) && c.Modifiers()&k.Mods == k.Mods }, func(down, _ bool) {
			if !down {
				a.releaseVoice()
			}
		})
		ui.Watch(func() bool { return c.KeyDown(ui.KeyEscape) }, func(down, _ bool) {
			if down {
				a.cancelVoice()
			}
		})
		ui.Shortcut(k.Mods, k.Key, func() { a.startVoice(card) })
		ui.OnCleanup(a.cancelVoice)
	})
	ui.Watch(a.voiceAvailable, func(active, _ bool) {
		if !active {
			a.cancelVoice()
		}
	})
	ui.Watch(a.activeConv.Get, func(_, _ string) { a.cancelVoice() })
	ui.Watch(a.draftProject.Get, func(_, _ string) { a.cancelVoice() })
	ui.Watch(a.editMessage.Get, func(_, _ string) { a.cancelVoice() })
	ui.Watch(a.currentComposerConfig, func(_, _ composerConfig) { a.cancelVoice() })
	// Even if a user types then deletes the text, this gesture is no longer
	// allowed to submit automatically. Keep the result as an editable draft.
	ui.Watch(a.draft.Get, func(_, _ string) {
		if x := v.take; x != nil {
			x.send = false
		}
	})
	ui.Watch(a.attachRev.Get, func(_, _ int) {
		if x := v.take; x != nil {
			x.send = false
		}
	})
}
