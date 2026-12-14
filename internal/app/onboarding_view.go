package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/design"
	"myade/internal/icons"
	"myade/internal/scenes"
)

// The folded mark in docs/assets/icon.svg (not the old placeholder emblem).
var setupMark = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 96 96"><rect x="4" y="4" width="88" height="88" rx="17" fill="#202020"/><path fill="#fff" d="M21 31 32 20h30v11h14v31L65 74H26l17-17V48L21 60Z"/></svg>`))

// Kettu onboarding/stage: persistent illustration, rising content and
// staggered tiles. MyGo handles reduced motion; no animation timer at rest.
func setupRise(delay time.Duration) s.Attr {
	return s.Of(s.Enter(s.Opacity(0), s.Y(10), s.Scale(.98)), s.Exit(s.Opacity(0), s.Y(-5)), ui.Animate(&ui.Transition{
		Animation: ui.Animation{Delay: delay, Duration: 320 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)}, ExitDuration: 100 * time.Millisecond,
	}))
}

func (g *setupGuide) view(t design.Tokens) {
	a := g.app
	page := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill))
	if a.appearance.Peek().Scene != scenes.Off {
		sceneBackdrop(page, t, scenes.Guide, true, func() bool { return g.step.Get() == 0 })
	}
	page.Children(func() {
		ui.Row().DragWindow().OnWindowDoubleClick(a.toggleMaximize).Style(s.Height(titleBarHeight), s.Align(s.Center), s.NoShrink(true), s.PaddingLeft(16)).Children(func() {
			ui.Text("MYade").Style(s.FontWeight(s.Semibold), s.TextColor(t.TextSecondary), s.FontSize(12), s.Grow(1))
			ui.Row().Style(s.Height(s.Fill)).OnWindowDoubleClick(func() {}).Children(func() { a.windowControls(t) })
		})
		body := ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Justify(s.Center), s.Align(s.Center), s.Padding(10, 16, 24))
		body.Children(func() {
			short := func() bool { return body.Size().Get().Height < 632 }
			low := func() bool { return body.Size().Get().Height < 495 }
			compact := func() bool { return body.Size().Get().Width < 846 || body.Size().Get().Height < 460 }
			ui.Row().Label("设置引导").Style(s.Width(s.Fill), s.MaxWidth(func() float32 {
				if compact() {
					return 538
				}
				return 940
			}), s.Height(s.Fill), s.MaxHeight(622), s.MinHeight(0), s.Radius(22), s.Background(t.PaneMain), s.Overflow(s.Clip), s.Shadow(t.ShadowFloat), setupRise(0)).Children(func() {
				ui.Show(func() bool { return !compact() }, func() { g.stage(t) })
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(30, 38), s.Gap(18), s.When(compact, s.Padding(16, 20)), s.When(short, s.PaddingY(16), s.Gap(10)), s.When(low, s.PaddingY(10), s.Gap(6))).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Height(26), s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
						for i := range 4 {
							ui.Box().Style(s.Height(5), s.Width(10), s.Radius(5), s.Background(t.TextMuted.Alpha(.25)), s.When(func() bool { return g.step.Get() >= i }, s.Background(t.Accent)), s.When(func() bool { return g.step.Get() == i }, s.Width(36)), ui.Animate(&ui.Transition{Width: true, Colors: true, Animation: glide}))
						}
						ui.Text(func() string { return fmt.Sprintf("%d / 4", g.step.Get()+1) }).Style(s.FontSize(11.5), s.TextColor(t.TextMuted), s.MarginLeft(6), s.Grow(1))
						if !g.first {
							ui.Show(func() bool { return g.step.Get() != 3 }, func() {
								button(t, BtnGhost, BtnXS, func() { g.leave("") }, func() { ui.Text("取消") }).Label("取消设置引导")
							})
						}
					})
					ui.DynamicOn(g.step.Get, func(step int) {
						ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Scroll), s.Gap(8), s.Padding(4, 3), s.When(short, s.Gap(6)), s.When(low, s.Gap(4)), setupRise(0)).Children(func() {
							if step == 0 {
								ui.Image(setupMark).Style(s.Width(64), s.Height(64), s.NoShrink(true), s.MarginTop(func() float32 { return min(110, max(0, (body.Size().Get().Height-420)/2)) }), s.MarginBottom(10), setupRise(55*time.Millisecond))
							}
							title := []string{"欢迎使用 MYade", "选择要启用的 Agent", "导入本机工作区", "设置完成！"}[step]
							subtitle := []string{"选择常用的 Agent，再把本机项目加入侧栏。", "只查找已选 Agent 的工作区。也可以先不选。", "只添加勾选的目录，不复制文件或历史会话。", g.summary()}[step]
							ui.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(26), s.When(low, s.FontSize(21)), s.NoShrink(true))
							ui.Text(subtitle).Style(s.FontSize(13), s.LineHeight(1.48), s.TextColor(t.TextSecondary), s.NoShrink(true), s.MarginBottom(12), s.When(short, s.MarginBottom(4)))
							switch step {
							case 0:
								ui.Row().Style(s.Gap(7), s.Align(s.Center), s.NoShrink(true), s.MarginTop(12)).Children(func() {
									treeIcon(icons.ShieldCheck, 16)
									ui.Text("设置保存在本机，之后可以随时修改。").Style(s.FontSize(12), s.TextColor(t.TextMuted), s.MinWidth(0))
								})
								ui.Box().Style(s.Grow(1))
							case 1:
								g.agentChoices(t, func() float32 {
									if low() {
										return 42
									}
									if short() {
										return 48
									}
									return 55
								})
							case 2:
								g.workspaceChoices(t)
							case 3:
								g.shortcuts(t)
							}
						})
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.NoShrink(true), s.Gap(4)).Children(func() {
							if step == 1 || step == 2 {
								button(t, BtnGhost, BtnSM, g.back, func() { treeIcon(icons.ArrowLeft, 14); ui.Text("上一步") }).Label("上一步")
							} else {
								ui.Box()
							}
							if step == 2 {
								ui.Text(func() string {
									if g.result.Get() == nil {
										return ""
									}
									return fmt.Sprintf("已选 %d 项", g.paths.Len())
								}).Style(s.FontSize(11.5), s.TextColor(t.TextMuted), s.MaxLines(1), s.MinWidth(0))
							}
							label := []string{"开始设置", "下一步", "确认并完成", "开始使用 MYade"}[step]
							button(t, BtnPrimary, BtnMD, func() {
								if g.step.Peek() == step {
									g.next()
								}
							}, func() { ui.Text(label); treeIcon(icons.ArrowRight, 15) }).Label(label).Disabled(func() bool { return step == 2 && g.result.Get() == nil }).Style(s.Disabled(s.Opacity(.5)))
						})
					})
				})
			})
		})
	})
}

func (g *setupGuide) stage(t design.Tokens) {
	ui.Column().Style(s.Width(s.Percent(43)), s.Height(s.Fill), s.Overflow(s.Clip), s.Align(s.Center), s.Justify(s.Center), s.Background(t.Sunken),
		ui.GradientFill(ui.RadialGradient{Center: ui.Point{X: .5, Y: .45}, Stops: []ui.GradientStop{{Color: t.Accent.Alpha(.22), At: 0}, {Color: t.Accent.Alpha(.025), At: 1}}})).Children(func() {
		for _, d := range []float32{166, 272, 402, 562} {
			ui.Box().Style(s.Attach(s.AnchorCenter, s.AnchorCenter), s.Width(d), s.Height(d), s.Radius(d/2), s.BorderWidth(1), s.BorderColor(t.Accent.Alpha(.13)))
		}
		ui.Box().Style(s.Width(306), s.Height(306)).Children(func() {
			ui.DynamicOn(g.step.Get, func(step int) {
				ui.Box().Style(s.Attach(s.AnchorCenter, s.AnchorCenter), s.Width(94), s.Height(94), s.Radius(26), s.Background(t.Accent), s.TextColor(s.RGB(255, 255, 255)), s.Align(s.Center), s.Justify(s.Center), s.Shadow(t.ShadowFloat), setupRise(20*time.Millisecond)).Children(func() {
					treeIcon([]*ui.SVG{icons.SquareTerminal, icons.Layers, icons.FolderOpen, icons.Check}[step], 44)
				})
			})
			coords := [][3]float32{{119, 0, -6}, {241, 92, 8}, {200, 230, 5}, {38, 218, -8}, {4, 76, -5}}
			for i, ag := range g.app.agents {
				if i >= len(coords) {
					break
				}
				x, y, r := coords[i][0], coords[i][1], coords[i][2]
				ui.Box().Style(s.Position(s.Absolute), s.Top(y), s.Left(x), s.Width(58), s.Height(58), s.Radius(17), s.Rotate(r), s.Align(s.Center), s.Justify(s.Center), s.Background(t.Surface), s.Shadow(t.ShadowCard), s.When(func() bool { return g.step.Get() > 0 && !g.agents.Has(ag.ID) }, s.Opacity(.43), s.Scale(.84)), setupRise(time.Duration(55+i*42)*time.Millisecond)).Children(func() { agentIcon(ag.Icon, ag.Color, 29) })
			}
		})
	})
}

func setupChoice(t design.Tokens, height func() float32, label, title, detail string, checked func() bool, toggle func(), icon func()) {
	ui.ButtonBase().Role(ui.RoleCheckBox).Label(label).Checked(checked).OnClick(toggle).Style(
		s.Width(s.Fill), s.Height(height), s.NoShrink(true), s.Padding(0, 14), s.Gap(12), s.Align(s.Center), s.Justify(s.Start), s.Radius(12), s.Cursor(s.CursorPointer), s.Background(t.Sunken),
		s.When(checked, s.Background(t.AccentSoft)), s.Hover(s.Background(t.SurfaceHover)), s.Pressed(s.Scale(.986)), ui.Animate(&ui.Transition{Animation: fade})).Children(func() {
		icon()
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.MaxLines(1))
			ui.Text(detail).Style(s.FontSize(11), s.TextColor(t.TextSecondary), s.MaxLines(1)).Tooltip(detail)
		})
		ui.Box().Style(s.Width(18), s.Height(18), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(t.TextMuted.Alpha(.6)), s.When(checked, s.Background(t.Accent), s.BorderColor(t.Accent)), s.TextColor(s.RGB(255, 255, 255)), ui.Animate(&ui.Transition{Animation: fade})).Children(func() {
			ui.Show(checked, func() {
				ui.Icon(icons.Check).Style(s.Width(13), s.Height(13), s.Enter(s.Scale(.45), s.Opacity(0)), ui.Animate(&ui.Transition{Animation: press}))
			})
		})
	})
}

func (g *setupGuide) agentChoices(t design.Tokens, height func() float32) {
	for _, ag := range g.app.agents {
		detail := "未检查"
		if x := g.app.installations[ag.ID]; x != nil {
			switch {
			case x.result.Path == "":
				detail = "未检测到本机程序"
			case x.result.Problem != "":
				detail = "已检测到 · " + x.result.Problem
			default:
				detail = strings.TrimSpace("已检测到  " + x.result.Version)
			}
		}
		setupChoice(t, height, "启用 "+ag.Name, ag.Name, detail, func() bool { return g.agents.Has(ag.ID) }, func() { g.agents.Toggle(ag.ID) }, func() { agentIcon(ag.Icon, ag.Color, 23) })
	}
}

func (g *setupGuide) workspaceChoices(t design.Tokens) {
	ui.DynamicOn(g.result.Get, func(found *workspaceDiscovery) {
		if found == nil {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() { ui.Spinner(); ui.Text("正在查找工作区…") })
			return
		}
		if len(g.sources) == 0 {
			ui.Text("没有选择 Agent。你也可以稍后从侧栏添加项目。").Style(s.TextColor(t.TextSecondary))
			return
		}
		if len(found.Rows) == 0 {
			ui.Text("没有可导入的新工作区。").Style(s.TextColor(t.TextSecondary))
		}
		note := func(text string) {
			if text != "" {
				ui.Text(text).Style(s.TextColor(t.TextSecondary), s.FontSize(11.5), s.NoShrink(true))
			}
		}
		note(found.Notes[""])
		for _, ag := range g.app.agents {
			if problem := found.Notes[ag.ID]; problem != "" {
				note(ag.Name + " · " + problem)
			}
		}
		if len(found.Rows) == 0 || len(found.Notes) > 0 {
			button(t, BtnSoft, BtnXS, func() { g.scan(true) }, func() { treeIcon(icons.RefreshCw, 12); ui.Text("重新查找") }).Label("重新查找").Style(s.AlignSelf(s.Start), s.NoShrink(true))
		}
		for _, row := range found.Rows {
			var names []string
			for _, id := range row.Agents {
				if ag := g.app.agent(id); ag != nil {
					names = append(names, ag.ShortName)
				}
			}
			setupChoice(t, func() float32 { return 55 }, "导入 "+row.Path, row.Name+"  ·  "+strings.Join(names, "、"), row.Path, func() bool { return g.paths.Has(row.Path) }, func() { g.paths.Toggle(row.Path) }, func() { treeIcon(icons.Folder, 19) })
		}
	})
}

func (g *setupGuide) shortcuts(t design.Tokens) {
	for _, item := range []struct {
		title, desc, label, tab string
		icon                    *ui.SVG
	}{
		{"设计", "查看本地设计与画布", "打开设计", designTab, icons.Frame},
		{"MCP", "管理可调用的工具", "打开 MCP", "MCP", icons.Braces},
		{"Skills", "为常用任务配置技能", "打开 Skills", "Skills", icons.Layers},
		{"外观", "选择主题、字体与强调色", "设置外观", "appearance", icons.Palette},
	} {
		button(t, BtnSurface, BtnMD, func() { g.leave(item.tab) }, func() {
			ui.Icon(item.icon).Style(s.Width(17), s.Height(17), s.TextColor(t.Accent))
			ui.Text(item.title).Style(s.FontWeight(s.Semibold))
			ui.Text(item.desc).Style(s.FontSize(11.5), s.TextColor(t.TextMuted), s.Grow(1), s.MinWidth(0), s.MaxLines(1))
			treeIcon(icons.ArrowUpRight, 14)
		}).Label(item.label).Style(s.Width(s.Fill), s.Height(48), s.NoShrink(true), s.Gap(12), s.Shadow(t.ShadowCard))
	}
}
