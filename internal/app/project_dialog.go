package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/design"
	"myade/internal/icons"
	"strings"
)

func (a *App) projectDialog(t design.Tokens) {
	ui.DialogBase(a.addProjectOpen, func(back, panel ui.Element) {
		back.Style(s.Background(t.Backdrop))
		panel.Style(s.Width(490), s.MaxWidth(s.Fill), s.Padding(20), s.Radius(design.RadiusPane), s.Background(t.Surface), s.Shadow(t.ShadowFloat))
		ui.Column().Style(s.Width(s.Fill), s.Gap(13)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("添加本地项目").Style(s.FontSize(19), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary))
				iconButton(t, BtnGhost, BtnIconSM, icons.X, 13, "关闭添加项目", "关闭", func() { a.addProjectOpen.Set(false) })
			})
			ui.Column().Style(s.Gap(5)).Children(func() {
				ui.Text("项目名称（可选）").Style(formLabel(t))
				ui.TextInput(a.projectName).Placeholder("默认使用目录名称").Label("项目名称").Style(formInput(t))
			})
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text("工作区目录").Style(formLabel(t))
				ui.ButtonBase().Style(s.Width(s.Fill), s.MinHeight(68), s.Padding(10, 12), s.Gap(10), s.Align(s.Center), s.MinWidth(0), s.Radius(9), s.Background(t.Sunken), s.TextColor(t.TextPrimary), s.BorderWidth(1), s.BorderColor(t.SurfaceHover), s.Hover(s.Background(t.SurfaceHover)), s.FocusVisible(s.BorderColor(t.Accent)), s.Cursor(s.CursorPointer)).Label("选择本地目录").Tooltip(a.projectPath).OnClick(a.pickProjectFolder).Children(func() {
					treeIcon(icons.FolderPlus, 20)
					ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(4)).Children(func() {
						ui.Text(func() string {
							if a.projectPath.Get() == "" {
								return "选择本地目录"
							}
							return "更换本地目录"
						}).Style(s.FontWeight(s.Medium), s.FontSize(13))
						ui.Text(func() string {
							if path := a.projectPath.Get(); path != "" {
								return path
							}
							return "只添加目录引用，不复制或修改文件。"
						}).Style(s.FontSize(11.5), s.TextColor(t.TextSecondary), s.SingleLine(true), s.MinWidth(0))
					})
				})
			})
			ui.Show(func() bool { return a.projectError.Get() != "" }, func() { ui.Text(a.projectError).Style(s.FontSize(12), s.TextColor(t.StatusDanger)) })
			ui.Row().Style(s.Justify(s.End), s.Gap(8), s.MarginTop(4)).Children(func() {
				button(t, BtnGhost, BtnSM, func() { a.addProjectOpen.Set(false) }, func() { ui.Text("取消") }).Label("取消添加项目")
				button(t, BtnPrimary, BtnSM, a.addProject, func() { ui.Text("添加项目") }).Label("确认添加项目").Disabled(func() bool { return a.projectPath.Get() == "" }).Style(s.Disabled(s.Opacity(.5)))
			})
		})
	})
}
func formLabel(t design.Tokens) s.Attr {
	return s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(t.TextSecondary))
}
func formInput(t design.Tokens) s.Attr {
	return s.Of(s.Width(s.Fill), s.Height(36), s.Padding(0, 10), s.Radius(8), s.FontSize(13), s.BorderWidth(1), s.BorderColor(t.SurfaceHover), s.Background(t.Sunken), s.TextColor(t.TextPrimary), s.FocusVisible(s.BorderColor(t.Accent)))
}
func (a *App) renameDialog(t design.Tokens) {
	ui.DialogBase(a.renameOpen, func(back, panel ui.Element) {
		back.Style(s.Background(t.Backdrop))
		panel.Style(s.Width(390), s.MaxWidth(s.Fill), s.Padding(18), s.Background(t.Surface), s.Shadow(t.ShadowFloat), s.Radius(design.RadiusPane))
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			title := "重命名会话"
			if a.renameKind == "project" {
				title = "重命名项目"
			}
			ui.Text(title).Style(s.FontWeight(s.Semibold), s.FontSize(17), s.TextColor(t.TextPrimary))
			ui.TextInput(a.renameText).OnSubmit(a.rename).Label("新名称").AutoFocus().Style(formInput(t))
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				button(t, BtnGhost, BtnSM, func() { a.renameOpen.Set(false) }, func() { ui.Text("取消") })
				button(t, BtnPrimary, BtnSM, a.rename, func() { ui.Text("保存名称") }).Label("保存名称").Disabled(func() bool { return strings.TrimSpace(a.renameText.Get()) == "" }).Style(s.Disabled(s.Opacity(.5)))
			})
		})
	})
}
