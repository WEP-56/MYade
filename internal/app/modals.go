package app

import (
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) overlays(t design.Tokens) {
	a.commandPalette(t)
	a.settingsDialog(t)
	a.agentHubDialog(t)
	a.fullAccessDialog(t)
	a.projectDialog(t)
	a.renameDialog(t)
	a.removalDialog(t)
	a.editDialog(t)
}

func (a *App) commandPalette(t design.Tokens) {
	ui.DialogBase(a.commandOpen, func(back, panel ui.Element) {
		back.Style(s.Background(t.Backdrop))
		panel.Style(s.Width(460), s.MaxWidth(s.Fill), s.Padding(12), s.Radius(design.RadiusPane), s.Background(t.Surface), s.Shadow(t.ShadowFloat))
		q := ui.NewSignal("")
		matches := func(text string) bool {
			return strings.Contains(strings.ToLower(text), strings.ToLower(strings.TrimSpace(q.Get())))
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.TextInput(q).Placeholder("搜索项目、对话或 Agent").Label("搜索项目、对话或 Agent").Style(formInput(t))
			ui.Column().Style(s.MaxHeight(380), s.Width(s.Fill), s.Overflow(s.Scroll), s.Gap(2)).Children(func() {
				ui.For(func() []data.Project {
					var out []data.Project
					for _, p := range a.projectList() {
						if matches(p.Name + " " + p.Path) {
							out = append(out, p)
						}
					}
					return out
				}, func(p data.Project) string { return p.ID }, func(p data.Project) {
					ui.ButtonBase().Style(treeRowStyle(t, 33, 8)).Label(func() string { return a.projectByID(p.ID).Name }).OnClick(func() { a.commandOpen.Set(false); a.startNewSession(p.ID) }).Children(func() { treeIcon(icons.Folder, 14); ui.Text(func() string { return a.projectByID(p.ID).Name }) })
				})
				ui.For(func() []data.Conversation {
					var out []data.Conversation
					for _, c := range a.convList() {
						if !c.Archived && matches(c.Title) && a.projectByID(c.ProjectID).ID != "" {
							out = append(out, c)
						}
					}
					return out
				}, func(c data.Conversation) string { return c.ID }, func(c data.Conversation) {
					ui.ButtonBase().Style(treeRowStyle(t, 33, 8)).Label(func() string {
						if row := a.convByID(c.ID); row != nil {
							return row.Title
						}
						return c.Title
					}).OnClick(func() { a.selectConversation(c.ID); a.commandOpen.Set(false) }).Children(func() {
						if ag := a.agent(c.AgentID); ag != nil {
							agentIcon(ag.Icon, ag.Color, 18)
						}
						ui.Text(func() string {
							if row := a.convByID(c.ID); row != nil {
								return row.Title
							}
							return c.Title
						})
					})
				})
				ui.For(func() []data.Agent {
					var out []data.Agent
					for _, ag := range a.enabledAgents() {
						if matches(ag.Name) {
							out = append(out, ag)
						}
					}
					return out
				}, func(ag data.Agent) string { return ag.ID }, func(ag data.Agent) {
					ui.ButtonBase().Style(treeRowStyle(t, 33, 8)).Label("使用 " + ag.Name).OnClick(func() { a.commandOpen.Set(false); a.startNewSession(a.activeProjectID()); a.changeDraftAgent(ag.ID) }).Children(func() { agentIcon(ag.Icon, ag.Color, 18); ui.Text(ag.Name) })
				})
			})
		})
	})
}

func (a *App) settingsDialog(t design.Tokens) {
	ui.DialogBase(a.settingsOpen, func(back, panel ui.Element) {
		back.Style(s.Background(t.Backdrop))
		panel.Style(s.Width(860), s.MaxWidth(s.Fill), s.Height(660), s.MaxHeight(s.Fill), s.Radius(design.RadiusPane), s.Background(t.Shell), s.Shadow(t.ShadowFloat), s.Padding(7))
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(7), s.MinWidth(0), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(186), s.Height(s.Fill), s.NoShrink(true), s.Justify(s.SpaceBetween), s.Padding(12), s.Radius(design.RadiusCard), s.Background(t.PaneSide), s.Shadow(t.ShadowPane)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Column().Style(s.Padding(4, 6, 8), s.Gap(3)).Children(func() {
						ui.Text("偏好设置").Style(s.FontSize(15), s.FontWeight(s.Semibold))
						ui.Text("把 MYade 捏成你最顺手的样子").Style(s.FontSize(10.5), s.TextColor(t.TextMuted))
					})
					ui.DynamicOn(a.settingsTab.Get, func(selected string) {
						for _, id := range []string{"appearance", "desktop", "agents", "archive", "extensions", "shortcuts"} {
							if id == "desktop" && a.desktop == nil {
								continue
							}
							tab := id
							active := selected == tab
							ui.ButtonBase().Style(s.Width(s.Fill), s.Height(36), s.Padding(0, 10), s.Gap(9), s.Align(s.Center), s.Justify(s.Start), s.Radius(design.RadiusControl), s.Background(func() s.Color {
								if active {
									return t.Surface
								}
								return s.Transparent
							}), s.TextColor(func() s.Color {
								if active {
									return t.TextPrimary
								}
								return t.TextSecondary
							}), s.Shadow(func() []s.BoxShadow {
								if active {
									return t.ShadowPill
								}
								return nil
							}), s.Cursor(s.CursorPointer), s.Hover(s.Background(t.SurfaceHover))).Label(settingsTabLabel(tab)).OnClick(func() { a.settingsTab.Set(tab) }).Children(func() {
								ui.Icon(settingsTabIcon(tab)).Style(s.Width(15), s.Height(15), s.TextColor(func() s.Color {
									if active {
										return t.Accent
									}
									return t.TextMuted
								}))
								ui.Text(settingsTabLabel(tab)).Style(s.FontSize(12), s.FontWeight(s.Medium))
							})
						}
					})
				})
				ui.Text("MYade · 前端预览").Style(s.FontSize(9.5), s.TextColor(t.TextMuted), s.Padding(5, 4, 0, 4))
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Radius(design.RadiusCard), s.Background(t.PaneMain), s.Shadow(t.ShadowPane), s.Overflow(s.Clip)).Children(func() {
				ui.Row().Style(s.Height(54), s.NoShrink(true), s.Padding(0, 18, 0, 20), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					ui.Text(func() string { return settingsTabLabel(a.settingsTab.Get()) }).Style(s.FontSize(15.5), s.FontWeight(s.Semibold))
					iconButton(t, BtnGhost, BtnIconSM, icons.X, 15, "关闭设置", "关闭", func() { a.settingsOpen.Set(false) })
				})
				ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 18, 18, 18), s.Overflow(s.Scroll)).Children(func() {
					ui.DynamicOn(a.settingsTab.Get, func(tab string) {
						switch tab {
						case "desktop":
							a.settingsDesktop(t)
						case "agents":
							a.settingsAgents(t)
						case "archive":
							a.settingsArchive(t)
						case "extensions":
							a.settingsExtensions(t)
						case "shortcuts":
							a.settingsShortcuts(t)
						default:
							a.settingsAppearance(t)
						}
					})
				})
			})
		})
	})
}

func settingsTabIcon(id string) *ui.SVG {
	switch id {
	case "desktop":
		return icons.Monitor
	case "agents":
		return icons.Radar
	case "archive":
		return icons.Archive
	case "extensions":
		return icons.Sliders
	case "shortcuts":
		return icons.Keyboard
	default:
		return icons.Palette
	}
}

func settingsTabLabel(id string) string {
	switch id {
	case "desktop":
		return "启动与托盘"
	case "agents":
		return "Agent 管理"
	case "archive":
		return "归档"
	case "extensions":
		return "扩展与权限"
	case "shortcuts":
		return "快捷键"
	}
	return "外观"
}

func (a *App) settingsAppearance(t design.Tokens) {
	ap := a.appearance.Peek()
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		settingsCard(t, func() {
			ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text("主题色板").Style(s.FontSize(13.5), s.FontWeight(s.Semibold))
					ui.Text("六套无分割线光影配色，点一下就换装").Style(s.FontSize(11.5), s.TextColor(t.TextMuted))
				})
				button(t, BtnGhost, BtnXS, func() { a.startSetup(false) }, func() {
					treeIcon(icons.RotateCcw, 13)
					ui.Text("重新运行设置引导")
				}).Label("重新运行设置引导")
				button(t, BtnSoft, BtnXS, func() {
					cur := a.appearance.Peek()
					for _, id := range design.ThemeOrder {
						if id != cur.Theme {
							cur.Theme = id
							break
						}
					}
					a.appearance.Set(cur)
				}, func() { ui.Text("✦ 随机灵感").Style(s.FontSize(10.5)) })
			})
			for row := 0; row < 2; row++ {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					for col := 0; col < 3; col++ {
						idx := row*3 + col
						id := design.ThemeOrder[idx]
						p := design.Palettes[id]
						active := ap.Theme == id
						ui.ButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Padding(8), s.Radius(design.RadiusControl), s.Background(func() s.Color {
							if active {
								return t.AccentSoft
							}
							return t.Sunken
						}), s.Cursor(s.CursorPointer), s.Hover(s.Background(t.SurfaceHover))).Label(p.Name).OnClick(func() { next := a.appearance.Peek(); next.Theme = id; a.appearance.Set(next) }).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Padding(5), s.Gap(4), s.Radius(design.RadiusSm), s.Background(p.PreviewSwatches[0])).Children(func() {
									ui.Box().Style(s.Width(34), s.Height(s.Fill), s.Radius(4), s.Background(p.PreviewSwatches[1]))
									ui.Row().Style(s.Grow(1), s.Height(s.Fill), s.Padding(4), s.Align(s.End), s.Justify(s.End), s.Radius(4), s.Background(p.PreviewSwatches[2]), s.Shadow(t.ShadowPill)).Children(func() { ui.Box().Style(s.Width(12), s.Height(5), s.Radius(99), s.Background(t.Accent)) })
								})
								ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Padding(3, 1, 0, 1)).Children(func() {
									ui.Text(p.Name).Style(s.FontSize(11.5), s.FontWeight(s.Medium))
									if active {
										ui.Text("✓").Style(s.TextColor(t.Accent), s.FontSize(12))
									}
								})
							})
						})
					}
				})
			}
		})

		settingsCard(t, func() {
			ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text("强调色").Style(s.FontSize(13), s.FontWeight(s.Semibold))
					ui.Text("按钮、选中态和窗体微光都会跟着变色").Style(s.FontSize(11.5), s.TextColor(t.TextMuted))
				})
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					for _, sw := range design.AccentSwatches {
						color := sw.Value
						active := ap.Accent == color
						ui.ButtonBase().Style(s.Width(22), s.Height(22), s.Radius(99), s.Background(s.Hex(color)), s.BorderWidth(func() float32 {
							if active {
								return 2
							}
							return 0
						}), s.BorderColor(t.Surface), s.Cursor(s.CursorPointer)).Label(sw.Name).OnClick(func() { next := a.appearance.Peek(); next.Accent = color; a.appearance.Set(next) })
					}
				})
			})
			ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center), s.MarginTop(5)).Children(func() {
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text("氛围染色浓度").Style(s.FontSize(12.5), s.FontWeight(s.Medium))
					ui.Text("给窗体晕开一层强调色微光").Style(s.FontSize(11), s.TextColor(t.TextMuted))
				})
				ui.Textf("%.0f%%", ap.AmbientTint).Style(s.FontSize(11), s.TextColor(t.TextSecondary), s.Padding(4, 7), s.Radius(5), s.Background(t.Sunken))
			})
			tint := ui.NewSignal(float64(ap.AmbientTint))
			ui.Slider(tint, 0, 100).Style(s.Width(s.Fill), s.MarginTop(2))
			ui.Watch(func() float64 { return tint.Get() }, func(value, _ float64) {
				value32 := float32(value)
				cur := a.appearance.Peek()
				if cur.AmbientTint != value32 {
					cur.AmbientTint = value32
					a.appearance.Set(cur)
				}
			})
			settingChoice(t, "底板材质", "决定三栏缝隙里的 Windows 窗体氛围", []string{"Mica 柔光", "纯色块", "细点阵"}, intMaterial(ap.Material), func(i int) {
				next := a.appearance.Peek()
				next.Material = []design.Material{design.MaterialMica, design.MaterialSolid, design.MaterialDots}[i]
				a.appearance.Set(next)
			})
		})

		settingsCard(t, func() {
			settingChoice(t, "界面字号缩放", "高分屏或小笔记本都能调到舒服的视距", []string{"紧凑", "标准", "舒展"}, intFontScale(ap.FontScale), func(i int) {
				next := a.appearance.Peek()
				next.FontScale = []design.FontScale{design.FontCompact, design.FontNormal, design.FontRelaxed}[i]
				a.appearance.Set(next)
			})
			settingChoice(t, "代码与协议字体", "作用于内联代码、Diff 视图与协议报文", []string{"JetBrains", "Cascadia", "Consolas"}, intMonoFont(ap.MonoFont), func(i int) {
				next := a.appearance.Peek()
				next.MonoFont = []design.MonoFont{design.MonoJetBrains, design.MonoCascadia, design.MonoConsolas}[i]
				a.appearance.Set(next)
			})
			ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center), s.MarginTop(3)).Children(func() {
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text("Windows 悬浮窗体预览").Style(s.FontSize(12.5), s.FontWeight(s.Medium))
					ui.Text("还原窗口外围圆角与桌面投影").Style(s.FontSize(11), s.TextColor(t.TextMuted))
				})
				ui.Switch(a.floatingPreview, "")
			})
		})

		ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text("更改外观后，可随时恢复出厂默认配方").Style(s.FontSize(10.5), s.TextColor(t.TextMuted))
			button(t, BtnGhost, BtnSM, func() { a.appearance.Set(design.DefaultAppearance); a.pushToast("已恢复默认外观", "success") }, func() { ui.Text("↶ 还原默认") })
		})
	})
}

func settingsCard(t design.Tokens, children func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(14), s.Radius(design.RadiusCard), s.Background(t.Surface), s.Shadow(t.ShadowCard)).Children(children)
}

func settingChoice(t design.Tokens, title, hint string, labels []string, selected int, choose func(int)) {
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(10), s.MarginTop(4)).Children(func() {
		ui.Column().Style(s.Gap(3), s.MinWidth(0)).Children(func() {
			ui.Text(title).Style(s.FontSize(12.5), s.FontWeight(s.Medium))
			ui.Text(hint).Style(s.FontSize(11), s.TextColor(t.TextMuted))
		})
		ui.Row().Style(s.Gap(2), s.Padding(3), s.Radius(design.RadiusSm), s.Background(t.Sunken)).Children(func() {
			for i, label := range labels {
				idx, text := i, label
				ui.ButtonBase().Style(s.Padding(6, 8), s.Radius(5), s.Background(func() s.Color {
					if idx == selected {
						return t.Surface
					}
					return s.Transparent
				}), s.TextColor(func() s.Color {
					if idx == selected {
						return t.TextPrimary
					}
					return t.TextSecondary
				}), s.FontSize(10.5), s.Cursor(s.CursorPointer), s.Hover(s.Background(t.SurfaceHover))).Label(text).OnClick(func() { choose(idx) }).Children(func() {
					ui.Text(text).Style(s.FontSize(10.5), s.FontWeight(s.Medium))
				})
			}
		})
	})
}

func intMaterial(v design.Material) int {
	switch v {
	case design.MaterialSolid:
		return 1
	case design.MaterialDots:
		return 2
	}
	return 0
}
func intFontScale(v design.FontScale) int {
	switch v {
	case design.FontCompact:
		return 0
	case design.FontRelaxed:
		return 2
	}
	return 1
}
func intMonoFont(v design.MonoFont) int {
	switch v {
	case design.MonoCascadia:
		return 1
	case design.MonoConsolas:
		return 2
	}
	return 0
}

func (a *App) settingsAgents(t design.Tokens) {
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Text("本机 Agent 管理").Style(s.FontSize(15), s.FontWeight(s.Semibold))
		a.agentInstallations(t)
	})
}

func (a *App) settingsExtensions(t design.Tokens) {
	ui.Column().Style(s.Gap(10)).Children(func() {
		ui.Text("扩展与权限").Style(s.FontSize(15), s.FontWeight(s.Semibold))
		for _, row := range []struct{ label, key string }{{"画布桥接", "canvas"}, {"自动附加选区", "selection"}, {"启动时扫描 Agent", "scan"}, {"最小化到托盘", "tray"}} {
			if row.key == "scan" && a.host != nil {
				continue
			}
			button(t, BtnGhost, BtnSM, func() {
				e := a.extensions.Peek()
				switch row.key {
				case "canvas":
					e.CanvasBridge = !e.CanvasBridge
				case "selection":
					e.AutoAttachSelection = !e.AutoAttachSelection
				case "scan":
					e.AutoScanOnLaunch = !e.AutoScanOnLaunch
				case "tray":
					e.MinimizeToTray = !e.MinimizeToTray
				}
				a.extensions.Set(e)
			}, func() { ui.Text(row.label).Style(s.FontSize(12)) })
		}
	})
}

func (a *App) settingsShortcuts(t design.Tokens) {
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Text("快捷键").Style(s.FontSize(15), s.FontWeight(s.Semibold))
		for _, row := range []struct{ keys, label string }{{"Ctrl K", "搜索项目、对话或 Agent"}, {"Ctrl N", "新建对话"}, {"Ctrl .", "收起 / 展开工作区"}, {"Ctrl ,", "打开设置"}, {"Enter", "发送消息"}, {"Esc", "关闭弹窗"}} {
			row := row
			ui.Row().Style(s.Justify(s.SpaceBetween), s.Padding(8, 4)).Children(func() { ui.Text(row.label).Style(s.FontSize(12)); keycap(t, row.keys) })
		}
	})
}

func (a *App) agentHubDialog(t design.Tokens) {
	ui.DialogBase(a.hubOpen, func(back, panel ui.Element) {
		back.Style(s.Background(t.Backdrop))
		panel.Style(s.Width(620), s.MaxWidth(s.Percent(96)), s.MaxHeight(s.Percent(94)), s.Radius(design.RadiusPane), s.Background(t.Surface), s.Shadow(t.ShadowFloat), s.Padding(16))
		ui.Column().Style(s.MinHeight(0), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("Agent Hub").Style(s.FontSize(18), s.FontWeight(s.Semibold))
				iconButton(t, BtnGhost, BtnIconSM, icons.X, 14, "关闭", "关闭", func() { a.hubOpen.Set(false) })
			})
			ui.Column().Style(s.MinHeight(0), s.Overflow(s.Scroll), s.Gap(10)).Children(func() {
				a.agentInstallations(t)
			})
		})
	})
}

func (a *App) fullAccessDialog(t design.Tokens) {
	ui.DialogBase(a.fullAccessOpen, func(back, panel ui.Element) {
		back.Style(s.Background(t.Backdrop))
		panel.Style(s.Width(450), s.MaxWidth(s.Fill), s.Padding(18), s.Gap(12), s.Radius(design.RadiusPane), s.Background(t.Surface), s.Shadow(t.ShadowFloat))
		ui.Text("为此会话启用完全访问？").Style(s.FontSize(16), s.FontWeight(s.Semibold))
		ui.Text("从下一轮开始，当前 Agent 将不受工作区沙箱限制，且不再请求批准。只在信任此项目时使用。切回「请求批准」会恢复限制。").Style(s.FontSize(12), s.TextColor(t.TextSecondary), s.MinWidth(0))
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			button(t, BtnGhost, BtnSM, func() { a.confirmAccess = nil; a.fullAccessOpen.Set(false) }, func() { ui.Text("取消") }).Label("取消完全访问")
			button(t, BtnDanger, BtnSM, func() {
				if a.confirmAccess != nil {
					a.confirmAccess()
				}
				a.confirmAccess = nil
				a.fullAccessOpen.Set(false)
			}, func() { ui.Text("启用完全访问") }).Label("确认完全访问")
		})
	})
}
