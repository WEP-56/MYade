package app

import (
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/design"
	"myade/internal/icons"
	"myade/internal/scenes"
)

const releasesURL = "https://github.com/WEP-56/MYade/releases"

// MyGo embeds mygo.json's version at packaging time. A plain go run
// may not have package metadata; never infer it from the active workspace.
func desktopVersionLabel() string {
	if version := strings.TrimSpace(mygo.App.Version()); version != "" {
		return "v" + strings.TrimPrefix(version, "v")
	}
	return "开发版"
}

func settingsAbout(t design.Tokens) {
	settingsCard(t, func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14), s.Padding(4)).Children(func() {
			ui.Image(setupMark).Style(s.Width(56), s.Height(56), s.NoShrink(true))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text("MYade").Style(s.FontSize(20), s.FontWeight(s.Bold))
				ui.Text("当前版本 · "+desktopVersionLabel()).Selectable().Style(s.FontSize(12), s.TextColor(t.TextSecondary))
			})
			button(t, BtnPrimary, BtnSM, func() {
				ui.Current().OpenURL(releasesURL)
			}, func() {
				ui.Text("检查更新")
				treeIcon(icons.ExternalLink, 13)
			}).Label("检查更新").Tooltip(releasesURL)
		})
		ui.Text("在系统浏览器中查看 GitHub 发布页，不会自动下载或安装更新。").Style(s.FontSize(12), s.TextColor(t.TextMuted), s.Padding(0, 6, 4))
		show := ui.NewSignal(false)
		button(t, BtnGhost, BtnSM, func() { show.Set(!show.Peek()) }, func() { ui.Text("ASCII 场景 · ascii.rest · MIT 许可") }).Label("ASCII 场景许可")
		ui.Show(show.Get, func() { ui.Text(scenes.License).Selectable().Style(s.FontSize(11), s.TextColor(t.TextMuted)) })
	})
}
