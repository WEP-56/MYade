package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/design"
)

func (a *App) settingsDesktop(t design.Tokens) {
	d := a.desktop
	if d == nil {
		return
	}
	startup := ui.NewSignal(d.login())
	loginWarning := ui.NewSignal("")
	trayWarning := ui.NewSignal(d.restoreWarning)
	warning := func(message *ui.Signal[string]) {
		ui.Show(func() bool { return message.Get() != "" }, func() {
			ui.Text(message).Style(s.TextColor(t.StatusWarn), s.FontSize(11.5))
		})
	}
	tray := ui.NewSignal(d.prefs.Show)
	closeMode := ui.NewSignal("exit")
	syncMode := func() {
		tray.Set(d.prefs.Show)
		if d.prefs.CloseToTray {
			closeMode.Set("tray")
		} else {
			closeMode.Set("exit")
		}
	}
	syncMode()
	apply := func(p trayPreferences) {
		trayWarning.Set("")
		if err := d.changeTray(p); err != nil {
			trayWarning.Set(err.Error())
		}
		syncMode()
	}
	row := func(title, hint string, control func()) {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
				ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Medium))
				ui.Text(hint).Style(s.FontSize(11.5), s.TextColor(t.TextMuted))
			})
			control()
		})
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		settingsCard(t, func() {
			hint := "登录当前 Windows 账户后自动打开 MYade 主窗口。"
			if d.setLogin == nil {
				hint = "请在正式安装版中设置开机自启。"
			}
			row("开机自启", hint, func() {
				ui.Switch(startup, "").Label("开机自启").Disabled(d.setLogin == nil).OnChange(func() {
					// Only an explicit gesture may change system startup. Re-read
					// Windows, including Task Manager's own disabled state.
					want := startup.Peek()
					var err error
					if d.login() != want {
						err = d.setLogin(want)
					}
					startup.Set(d.login())
					loginWarning.Set("")
					if err != nil || startup.Peek() != want {
						loginWarning.Set("未能更改开机自启，请检查 Windows 启动应用设置")
					}
				})
			})
			warning(loginWarning)
		})
		settingsCard(t, func() {
			row("显示托盘图标", "单击图标显示窗口，右键可退出。关闭图标后，关闭窗口将直接退出。", func() {
				ui.Switch(tray, "").Label("显示托盘图标").OnChange(func() {
					apply(trayPreferences{Show: tray.Peek(), CloseToTray: tray.Peek() && d.prefs.CloseToTray})
				})
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(t.Sunken), s.Margin(4, 0))
			row("关闭主窗口时", "选择最小化到托盘会同时开启托盘图标，正在运行的任务会继续。", func() {
				segmented(t, "desktop-close-mode", closeMode, true, func(mode string) {
					apply(trayPreferences{Show: d.prefs.Show || mode == "tray", CloseToTray: mode == "tray"})
				}, segOption{Value: "exit", Label: "退出 MYade"}, segOption{Value: "tray", Label: "最小化到托盘"})
			})
			warning(trayWarning)
		})
	})
}
