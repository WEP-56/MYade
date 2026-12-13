package app

import (
	"myade/internal/design"
	"myade/internal/icons"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// titleBar is the frame MYade draws in place of the system's: the tree
// toggle on the left, the search pill in the middle, and the settings cog
// beside the window controls on the right.
func (a *App) titleBar(t design.Tokens) {
	ui.Row().DragWindow().OnWindowDoubleClick(a.toggleMaximize).Style(
		s.Height(titleBarHeight), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.TextColor(t.TextPrimary),
	).Children(func() {
		// Left: the project tree toggle.
		ui.Row().Style(s.Gap(6), s.PaddingLeft(12)).OnWindowDoubleClick(func() {}).Children(func() {
			ui.ButtonBase().Style(
				s.Width(28), s.Height(28),
				s.Radius(design.RadiusSm),
				s.Cursor(s.CursorPointer),
				s.TextColor(func() s.Color {
					if a.leftOpen.Get() {
						return t.TextPrimary
					}
					return t.TextMuted
				}),
				s.Hover(s.Background(t.SurfaceHover)),
				s.Pressed(s.Scale(0.92)),
				ui.Animate(&ui.Transition{Animation: press}),
			).Label(func() string {
				if a.leftOpen.Get() {
					return "收起项目树"
				}
				return "展开项目树"
			}).Tooltip(func() string {
				if a.leftOpen.Get() {
					return "收起项目树 (Ctrl+\\)"
				}
				return "展开项目树 (Ctrl+\\)"
			}).OnClick(func() { a.leftOpen.Update(func(v bool) bool { return !v }) }).Children(func() {
				ui.Icon(icons.PanelLeft).Style(s.Width(15), s.Height(15))
			})
			ui.Text("MYade").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(t.TextSecondary))
		})

		// Middle: the search pill, centred on the bar whatever is beside it.
		ui.ButtonBase().Style(
			s.Attach(s.AnchorCenter, s.AnchorCenter),
			s.Width(270), s.Height(28),
			s.Padding(0, 12),
			s.Radius(999),
			s.Background(t.PaneSide),
			s.Shadow(t.ShadowPill),
			s.TextColor(t.TextMuted),
			s.Cursor(s.CursorPointer),
			s.Justify(s.SpaceBetween),
			s.Hover(s.Translate(0, -0.5), s.Scale(1.01)),
			s.Pressed(s.Scale(0.98)),
			ui.Animate(&ui.Transition{Animation: press}),
		).Label("搜索项目、对话或 Agent").OnClick(func() { a.commandOpen.Set(true) }).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Icon(icons.Search).Style(s.Width(13), s.Height(13))
				ui.Text("搜索项目、对话或 Agent").Style(s.FontSize(12))
			})
			keycap(t, "Ctrl K")
		})

		// Right: Agent tools, settings and window controls.
		ui.Row().Style(s.Height(s.Fill), s.Align(s.Center)).OnWindowDoubleClick(func() {}).Children(func() {
			if a.host != nil {
				iconButton(t, BtnGhost, BtnIconSM, icons.Radar, 14, "打开 Agent Hub", "本机 Agent 管理", func() { a.hubOpen.Set(true) }).Style(s.MarginRight(4))
			}
			ui.Box().Style(s.MarginRight(8)).Children(func() {
				ui.ButtonBase().Style(
					s.Width(28), s.Height(28),
					s.Radius(design.RadiusSm),
					s.Cursor(s.CursorPointer),
					s.TextColor(t.TextSecondary),
					s.Hover(s.Background(t.SurfaceHover), s.Rotate(42)),
					s.Pressed(s.Scale(0.91)),
					ui.Animate(&ui.Transition{Animation: twist}),
				).Label("打开设置").Tooltip("设置 (Ctrl+,)").OnClick(func() {
					a.settingsTab.Set("appearance")
					a.settingsOpen.Set(true)
				}).Children(func() {
					ui.Icon(icons.Settings).Style(s.Width(15), s.Height(15))
				})
			})

			a.windowControls(t)
		})
	})
}

func (a *App) windowControls(t design.Tokens) {
	a.captionButton(t, icons.Minimize, "最小化", 44, func() {
		if a.win != nil {
			a.win.Minimize()
		}
	}, false)
	a.captionButton(t, nil, "", 44, a.toggleMaximize, true)
	a.captionButton(t, icons.Close, "关闭", 46, func() {
		if a.win != nil {
			a.win.Close()
		}
	}, false)
}

// captionButton is one of the window controls; maximize takes the glyph
// of the state it would leave.
func (a *App) captionButton(t design.Tokens, glyph *ui.SVG, tip string, w float32, onClick func(), maximize bool) {
	hover := s.Of(s.Background(t.SurfaceHover))
	if glyph == icons.Close {
		hover = s.Of(s.Background(s.Hex("#e81123")), s.TextColor(s.RGB(255, 255, 255)))
	}
	el := ui.ButtonBase().Style(
		s.Width(w), s.Height(s.Fill),
		s.Cursor(s.CursorPointer),
		s.TextColor(t.TextSecondary),
		s.Hover(hover),
		ui.Animate(&ui.Transition{Animation: fade}),
	)
	if maximize {
		el = el.MaximizeButton().Tooltip(func() string {
			if a.floating.Get() {
				return "最大化"
			}
			return "还原为悬浮窗体"
		}).OnClick(onClick).Children(func() {
			ui.Show(a.floating.Get, func() {
				ui.Icon(icons.Maximize).Style(s.Width(10), s.Height(10))
			}, func() {
				ui.Icon(icons.Restore).Style(s.Width(10), s.Height(10))
			})
		})
	} else {
		el = el.Tooltip(tip).OnClick(onClick).Children(func() {
			ui.Icon(glyph).Style(s.Width(10), s.Height(10))
		})
	}
}

// toggleMaximize puts the window between filling the screen and floating.
func (a *App) toggleMaximize() {
	if a.win == nil {
		return
	}
	if a.win.IsMaximized() {
		a.win.Unmaximize()
	} else {
		a.win.Maximize()
	}
	a.floating.Set(!a.win.IsMaximized())
}
