package app

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/design"
	"myade/internal/icons"
)

// Bind the menu and any late discovery result to exactly what opened it.
type chatActionScope struct {
	chat, project, path string
	pinned              bool
}

func (a *App) chatScope() chatActionScope {
	p := a.activeProject()
	if p.ID == "" || p.Path == "" || a.closed || a.libraryOpen() {
		return chatActionScope{}
	}
	c := a.activeConversation()
	if c != nil && c.Archived {
		return chatActionScope{}
	}
	return chatActionScope{a.activeConv.Get(), p.ID, p.Path, c != nil && c.Pinned}
}

func (a *App) chatToolbar(t design.Tokens) {
	ui.Row().Style(s.NoShrink(true), s.Gap(2), s.Align(s.Center)).Children(func() {
		ui.DynamicOn(a.chatScope, func(scope chatActionScope) {
			if scope.project != "" {
				a.chatActionsMenu(t, scope)
			}
		})
		a.nativeHistoryButton(t)
		iconButton(t, BtnGhost, BtnIconSM, icons.Sliders, 15, "扩展与权限设置", "扩展与权限", func() {
			a.settingsTab.Set("extensions")
			a.settingsOpen.Set(true)
		})
		ui.Show(func() bool { return !a.workspaceOpen.Get() }, func() {
			ui.Box().Style(s.Width(1), s.Height(14), s.MarginX(5), s.Background(t.SurfaceHover))
			iconButton(t, BtnGhost, BtnIconSM, icons.PanelRight, 15, "展开右侧面板", "展开右侧面板 (Ctrl+.)", a.toggleWorkspace)
		})
	})
}

func (a *App) chatActionsMenu(t design.Tokens, scope chatActionScope) {
	open := ui.NewSignal(false)
	menu := ui.MenuBase(open)
	menu.Trigger.Label("会话操作").Tooltip("更多操作").Style(
		s.Width(28), s.Height(28), s.Radius(design.RadiusControl), s.Align(s.Center), s.Justify(s.Center), s.Gap(3),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(t.SurfaceHover)), s.When(open.Get, s.Background(t.SurfaceHover)),
		s.FocusVisible(s.BorderWidth(1), s.BorderColor(t.Accent)),
	).Children(func() {
		for range 3 {
			ui.Box().Style(s.Width(3), s.Height(3), s.Radius(2), s.Background(t.TextSecondary))
		}
	})
	menu.Popup(func(panel ui.Element) {
		panel.Style(menuStyle(t), s.Width(204))
		line := func() {
			menu.Separator().Style(s.Width(s.Fill), s.Height(1), s.MarginY(3), s.Background(t.SurfaceHover))
		}
		if scope.chat != "" {
			a.conversationActions(t, menu, scope.chat, scope.pinned)
			line()
		}
		a.copyProjectAction(t, menu, scope.project)
		a.openWithSubmenu(t, menu, scope)
		if scope.chat != "" {
			line()
			menuAction(t, menu, icons.Archive, "归档会话", func() {
				if a.chatScope() == scope {
					a.archiveConversation(scope.chat, true)
				}
			}).Disabled(func() bool { return runningTurnFor(a.convByID(scope.chat)) != nil })
		}
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 5})
}

func (a *App) openWithSubmenu(t design.Tokens, menu *ui.MenuParts, scope chatActionScope) {
	tools, post := a.workspaceApps, a.post
	if tools.find == nil || tools.launch == nil || !workspaceLocalPath(scope.path) {
		return
	}
	// Resolve fixed installation locations only while the menu is requested.
	// The view's lifetime is shorter than the window's, including rapid reopens.
	active := true
	ui.OnCleanup(func() { active = false })
	options := ui.NewSignalFunc([]workspaceApp(nil), slices.Equal[[]workspaceApp])
	go func() {
		list := tools.find(scope.path)
		post(func() {
			if active && a.chatScope() == scope {
				options.Set(list)
			}
		})
	}()
	ui.Show(func() bool { return len(options.Get()) > 0 }, func() {
		sub := menu.Submenu()
		sub.Trigger.Label("打开方式").Style(treeRowStyle(t, 31, 9), s.Focused(s.Background(t.SurfaceHover))).Children(func() {
			treeIcon(icons.ExternalLink, 14)
			ui.Text("打开方式")
			ui.Spacer()
			treeIcon(icons.ChevronRight, 13)
		})
		sub.Popup(func(panel ui.Element) {
			panel.Style(menuStyle(t), s.Width(174))
			for _, app := range options.Peek() {
				menuAction(t, sub, app.kind.icon(), string(app.kind), func() {
					if a.chatScope() != scope {
						return
					}
					go func() {
						if err := tools.launch(app, scope.path); err != nil {
							post(func() {
								if !a.closed && a.chatScope() == scope {
									a.pushToast("无法使用 "+string(app.kind)+" 打开项目，请检查应用和目录", "warn")
								}
							})
						}
					}()
				})
			}
		})
	})
}

func (kind workspaceAppKind) icon() *ui.SVG {
	switch kind {
	case openVSCode:
		return icons.FileCode2
	case openStudio:
		return icons.Layers
	case openExplorer:
		return icons.FolderOpen
	case openTerminal:
		return icons.SquareTerminal
	default:
		return icons.Terminal
	}
}
