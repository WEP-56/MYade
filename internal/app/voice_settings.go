package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/design"
	"myade/internal/voice"
)

func (a *App) settingsVoice(t design.Tokens) {
	engine := a.voiceEngine()
	if engine == nil {
		return
	}
	v := a.voice
	a.refreshVoice()
	rule := func() { ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(t.Sunken), s.Margin(2, 0)) }
	row := func(title, hint string, action func()) {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Medium))
				ui.Text(hint).Style(s.FontSize(11.5), s.TextColor(t.TextMuted))
			})
			action()
		})
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		settingsCard(t, func() {
			row("启用语音输入", "仅在 MYade 前台对话中生效。录音在本机转写，不上传音频。", func() {
				ui.Switch(v.enabled, "").Label("启用语音输入")
			})
			rule()
			row("按住说话", "松开转写，按 Esc 取消。单次最长 2 分钟。", func() {
				ui.ShortcutRecorder(v.shortcut).Label("语音输入快捷键").Placeholder("F8").Validate(validateVoiceKey)
				ui.Watch(v.shortcut.Get, func(k, _ ui.KeyShortcut) {
					if k.IsZero() {
						v.shortcut.Set(defaultVoiceKey)
					}
				})
			})
			rule()
			row("转写后直接发送", "仅限空白草稿和空闲对话。已有内容时只追加文字。", func() {
				ui.Switch(v.autoSend, "").Label("转写后直接发送").Disabled(func() bool { return !v.enabled.Get() })
			})
		})
		settingsCard(t, func() {
			ui.Text("本地语音模型").Style(s.FontSize(13), s.FontWeight(s.Semibold))
			ui.Text(func() string {
				st := v.state.Get()
				if !voiceInstalled(*st, v.model.Get()) {
					return "首次使用请先下载一个模型。下载完成后即可离线识别。"
				}
				return "使用 whisper.cpp 转写简体中文。模型可切换或移除。"
			}).Style(s.FontSize(11.5), s.TextColor(t.TextMuted))
			for _, m := range v.state.Peek().Models {
				rule()
				hint := "响应更快，适合短句"
				if m.ID == "small" {
					hint = "中文识别更细致，转写稍慢"
				}
				row(m.Name, fmt.Sprintf("%.1f MB  ·  %s", float64(m.Size)/1e6, hint), func() { a.voiceModelActions(t, m) })
			}
			ui.Show(func() bool { return v.state.Get().DownloadError != "" }, func() {
				ui.Text(func() string { return v.state.Get().DownloadError }).Style(s.TextColor(t.StatusWarn), s.FontSize(11.5))
			})
		})
	})
}

func (a *App) voiceModelActions(t design.Tokens, m voice.Model) {
	v := a.voice
	run := func(err error) {
		if err != nil {
			a.pushToast(err.Error(), "warn")
		}
		a.refreshVoice()
	}
	status := func() string {
		st := v.state.Get()
		if st.Downloading == m.ID {
			return "progress"
		}
		if !voiceInstalled(*st, m.ID) {
			return "missing"
		}
		if v.model.Get() == m.ID {
			return "active"
		}
		return "available"
	}
	busy := func() bool { return v.state.Get().Downloading != "" }
	ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		ui.DynamicOn(status, func(which string) {
			switch which {
			case "progress":
				ui.Text(func() string {
					st := v.state.Get()
					return fmt.Sprintf("%.0f%%", 100*float64(st.Downloaded)/float64(max(1, st.Total)))
				}).Style(s.FontSize(12), s.TextColor(t.Accent))
				button(t, BtnSoft, BtnSM, v.engine.CancelDownload, func() { ui.Text("取消") }).Label("取消下载 " + m.ID)
			case "missing":
				button(t, BtnSoft, BtnSM, func() { run(v.engine.Download(m.ID)) }, func() { ui.Text("下载") }).Label("下载 " + m.ID).Disabled(busy)
			default:
				if which == "active" {
					ui.Text("使用中").Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(t.Accent))
				} else {
					button(t, BtnSoft, BtnSM, func() { v.model.Set(m.ID) }, func() { ui.Text("使用") }).Label("使用 " + m.ID)
				}
				confirm := ui.NewSignal(false)
				ui.Show(confirm.Get, func() {
					button(t, BtnGhost, BtnSM, func() { confirm.Set(false) }, func() { ui.Text("取消") }).Label("取消移除 " + m.ID)
					button(t, BtnSoft, BtnSM, func() {
						err := v.engine.Remove(m.ID)
						run(err)
						if err == nil && which == "active" {
							for _, other := range v.state.Peek().Models {
								if other.Installed {
									v.model.Set(other.ID)
									break
								}
							}
						}
					}, func() { ui.Text("确认移除") }).Label("确认移除 " + m.ID).Disabled(busy)
				}, func() {
					button(t, BtnGhost, BtnSM, func() { confirm.Set(true) }, func() { ui.Text("移除") }).Label("移除 " + m.ID).Disabled(busy)
				})
			}
		})
	})
}
