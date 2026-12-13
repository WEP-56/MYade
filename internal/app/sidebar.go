package app

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
	"sort"
)

func (a *App) sidebar(t design.Tokens) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(minSideWidth), s.Background(t.PaneSide), s.Radius(design.RadiusPane), s.Shadow(t.ShadowPane), s.Overflow(s.Clip)).Unselectable().Children(func() {
		ui.Column().Style(s.Padding(12, 12, 7), s.Gap(12), s.NoShrink(true)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				newDraft := func() bool { return !a.libraryOpen() && a.activeConv.Get() == "" }
				ui.ButtonBase().Label("新建会话").Style(
					treeRowStyle(t, 36, 10), s.Justify(s.Start), s.Gap(8),
					s.When(newDraft, s.Background(t.AccentSoft), s.TextColor(t.Accent)),
				).OnClick(func() { a.startNewSession(a.activeProjectID()) }).Children(func() {
					ui.Icon(icons.Pencil).Style(s.Width(15), s.Height(15))
					ui.Text("新建会话").Style(s.Grow(1), s.FontWeight(s.Semibold))
					keycap(t, "Ctrl N")
				})
				a.extensionButton(t, overviewTab, icons.Layout)
				a.usageButton(t)
				a.extensionButton(t, "MCP", icons.Braces)
				a.extensionButton(t, "Skills", icons.Layers)
				a.extensionButton(t, designTab, icons.Frame)
			})
			ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.PaddingLeft(5)).Children(func() {
				ui.Text("项目").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(t.TextSecondary))
				iconButton(t, BtnGhost, BtnIconSM, icons.FolderPlus, 15, "添加项目", "添加本地工作区", a.openProjectDialog)
			})
		})
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Overflow(s.Scroll), s.Padding(0, 8, 10), s.Gap(3)).Children(func() {
			ui.Show(func() bool { return len(a.projectList()) == 0 }, func() {
				ui.Column().Style(s.Padding(12, 10), s.Gap(5)).Children(func() {
					ui.Text("还没有项目").Style(s.FontSize(12), s.TextColor(t.TextPrimary), s.FontWeight(s.Medium))
					ui.Text("添加一个本地目录，按项目整理会话。").Style(s.FontSize(12), s.TextColor(t.TextMuted))
				})
			})
			ui.ForStore(a.projectList, func(p data.Project) string { return p.ID }, func(p *ui.Store[data.Project]) { a.projectRow(t, p) })
		})
		a.phoneFooter(t)
	})
}

func (a *App) projectRow(t design.Tokens, p *ui.Store[data.Project]) {
	id := p.Peek().ID
	ui.Column().Style(s.Gap(2), s.Width(s.Fill), s.NoShrink(true)).Children(func() {
		row := ui.ButtonBase().Style(treeRowStyle(t, 33, 8), s.FontWeight(s.Medium)).Label(func() string { return "项目：" + p.Get().Name }).Tooltip(func() string { return p.Get().Path }).OnClick(func() { a.toggleProject(id) })
		row.Children(func() {
			ui.Icon(icons.ChevronRight).Style(s.Width(11), s.Height(11), s.TextColor(t.TextMuted), s.Rotate(func() float32 {
				if p.Get().Expanded {
					return 90
				}
				return 0
			}))
			ui.Show(func() bool { return p.Get().Expanded }, func() { treeIcon(icons.FolderOpen, 15) }, func() { treeIcon(icons.Folder, 15) })
			ui.Text(func() string { return p.Get().Name }).Style(s.SingleLine(true), s.MinWidth(0), s.Grow(1))
		})
		menu := ui.ContextMenuBase(row, ui.NewSignal(false))
		menu.Popup(func(panel ui.Element) {
			panel.Style(menuStyle(t), s.Width(200))
			menuAction(t, menu, icons.Pencil, "在此项目新建会话", func() { a.startNewSession(id) })
			menuAction(t, menu, icons.Folder, "重命名项目", func() { a.openRename("project", id) })
			a.copyProjectAction(t, menu, id)
			menuAction(t, menu, icons.ChevronRight, "展开或收起项目", func() { a.toggleProject(id) })
			menuAction(t, menu, icons.Minus, "移除工作区", func() {
				a.requestProjectRemoval(id)
			})
		})
		ui.Show(func() bool { return p.Get().Expanded }, func() {
			ui.Column().Style(s.PaddingLeft(16), s.Gap(1)).Children(func() {
				ui.ForStore(func() []data.Conversation { return a.convsOf(id, false) }, func(c data.Conversation) string { return c.ID }, func(c *ui.Store[data.Conversation]) { a.threadRow(t, c) })
				ui.Show(func() bool { return len(a.convsOf(id, false)) == 0 }, func() {
					ui.ButtonBase().Style(treeRowStyle(t, 29, 8), s.TextColor(t.TextMuted)).Label("在此项目新建会话").OnClick(func() { a.startNewSession(id) }).Children(func() { treeIcon(icons.Plus, 13); ui.Text("新建会话").Style(s.FontSize(11.5)) })
				})
			})
		})
	})
}

// Follow the page actually in front, not just the last selected ID.
// The usage view and modal dialogs keep the underlying chat selected.
// This watcher lives above the sidebar so collapsed rows can be read too.
func (a *App) watchReadConversation(c *ui.Context) {
	active, hidden := c.WindowActive(), c.WindowHidden()
	ui.Watch(func() string {
		id := a.activeConv.Get()
		if id == "" || !a.unread.Has(id) || !active.Get() || hidden.Get() || a.libraryOpen() ||
			a.phone.open.Get() || a.phone.action.Get().ID != "" || a.settingsOpen.Get() || a.hubOpen.Get() || a.commandOpen.Get() || a.fullAccessOpen.Get() ||
			a.addProjectOpen.Get() || a.renameOpen.Get() || a.removal.Get() != (removalTarget{}) || a.editTarget.Get() != (editTarget{}) {
			return ""
		}
		return id
	}, func(id, _ string) {
		if id != "" {
			a.unread.Delete(id)
		}
	})
}

func (a *App) threadRow(t design.Tokens, c *ui.Store[data.Conversation]) {
	id := c.Peek().ID
	busy := ui.NewMemo(func() bool { return runningTurnFor(a.convByID(id)) != nil }).Get
	status := func() string {
		if busy() {
			return "运行中"
		}
		if a.unread.Has(id) {
			return "已完成，未读"
		}
		return ""
	}
	ui.Row().Style(s.Height(31), s.Width(s.Fill), s.Radius(design.RadiusControl), s.Align(s.Center), s.Gap(1), s.PaddingRight(3), s.Background(func() s.Color {
		if !a.libraryOpen() && a.activeConv.Get() == id {
			return t.AccentSoft
		}
		return s.Transparent
	}), s.Hover(s.Background(t.SurfaceHover))).Children(func() {
		row := ui.ButtonBase().Style(treeRowStyle(t, 31, 7), s.Grow(1), s.Width(s.Px(0)), s.MinWidth(0)).Label(func() string { return "会话：" + c.Get().Title }).Description(status).Tooltip(func() string {
			v := c.Get()
			tip := v.Title
			if ag := a.agent(v.AgentID); ag != nil {
				tip += " · " + ag.Name
			}
			if state := status(); state != "" {
				tip += " · " + state
			}
			return tip
		}).OnClick(func() { a.selectConversation(id) })
		row.Children(func() {
			ui.DynamicOn(func() string { return c.Get().AgentID }, func(id string) {
				if ag := a.agent(id); ag != nil {
					agentIcon(ag.Icon, ag.Color, 18)
				}
			})
			ui.Text(func() string { return c.Get().Title }).Style(s.SingleLine(true), s.MinWidth(0), s.Grow(1), s.FontSize(12.5))
			ui.Show(busy, func() {
				phaseDots(t, "").Label(func() string { return "运行中：" + c.Get().Title })
			}, func() {
				ui.Show(func() bool { return a.unread.Has(id) }, func() {
					ui.Box().Label(func() string { return "已完成，未读：" + c.Get().Title }).Style(
						s.Width(7), s.Height(7), s.NoShrink(true), s.Margin(0, 2.5), s.Radius(4), s.Background(t.Accent),
					)
				})
			})
		})
		menu := ui.ContextMenuBase(row, ui.NewSignal(false))
		menu.Popup(func(panel ui.Element) {
			panel.Style(menuStyle(t), s.Width(184))
			ui.Dynamic(func() {
				v := c.Get()
				a.conversationActions(t, menu, id, v.Pinned)
				menuAction(t, menu, icons.Archive, "归档会话", func() { a.archiveConversation(id, true) }).Disabled(busy)
				menuAction(t, menu, icons.Trash2, "删除会话", func() { a.requestConversationDeletion(id) }).Disabled(busy).Style(s.TextColor(t.StatusDanger))
			})
		})
		smallTreeAction(t, icons.Archive, "归档会话：", func() string { return c.Get().Title }, func() { a.archiveConversation(id, true) }).Disabled(busy)
	})
}

func (a *App) copyProjectAction(t design.Tokens, menu *ui.MenuParts, id string) {
	menuAction(t, menu, icons.Copy, "复制项目路径", func() {
		if path := a.projectByID(id).Path; path != "" {
			mygo.Clipboard.WriteText(path)
			a.pushToast("已复制项目路径", "neutral")
		}
	})
}

func (a *App) conversationActions(t design.Tokens, menu *ui.MenuParts, id string, pinned bool) {
	menuAction(t, menu, icons.Pencil, "重命名会话", func() { a.openRename("session", id) })
	title := "置顶会话"
	if pinned {
		title = "取消置顶"
	}
	menuAction(t, menu, icons.ArrowUp, title, func() { a.mutateConv(id, func(c *data.Conversation) { c.Pinned = !c.Pinned }) })
	menuAction(t, menu, icons.GitBranch, "从最近完成的回复分支", func() {
		if source, i := a.latestForkPoint(id); source != nil {
			a.createFork(source, i)
		}
	}).Disabled(func() bool { _, i := a.latestForkPoint(id); return i < 0 })
}

func treeIcon(glyph *ui.SVG, size float32) {
	ui.Icon(glyph).Style(s.Width(size), s.Height(size), s.NoShrink(true))
}
func treeRowStyle(t design.Tokens, height, pad float32) s.Attr {
	return s.Of(s.Width(s.Fill), s.Height(height), s.Padding(0, pad), s.Gap(7), s.Align(s.Center), s.TextColor(t.TextPrimary), s.FontSize(13), s.Radius(design.RadiusControl), s.Hover(s.Background(t.SurfaceHover)), s.FocusVisible(s.BorderWidth(1), s.BorderColor(t.Accent)), s.Cursor(s.CursorPointer))
}
func menuStyle(t design.Tokens) s.Attr {
	return s.Of(s.Padding(5), s.Gap(2), s.Radius(design.RadiusCard), s.Background(t.Surface), s.BorderWidth(1), s.BorderColor(t.SurfaceHover), s.Shadow(t.ShadowFloat))
}
func menuAction(t design.Tokens, m *ui.MenuParts, glyph *ui.SVG, label string, run func()) ui.Element {
	return m.Item().Style(s.Disabled(s.Opacity(.4)), treeRowStyle(t, 31, 9), s.Focused(s.Background(t.SurfaceHover))).Label(label).OnClick(run).Children(func() { treeIcon(glyph, 14); ui.Text(label) })
}
func smallTreeAction(t design.Tokens, glyph *ui.SVG, prefix string, title func() string, run func()) ui.Element {
	return ui.ButtonBase().Style(s.Disabled(s.Opacity(.4)), s.Width(26), s.Height(26), s.NoShrink(true), s.Radius(6), s.TextColor(t.TextMuted), s.Hover(s.Background(t.SurfaceAlt), s.TextColor(t.TextPrimary)), s.FocusVisible(s.BorderWidth(1), s.BorderColor(t.Accent)), s.Cursor(s.CursorPointer)).Label(func() string { return prefix + title() }).Tooltip(func() string { return prefix + title() }).OnClick(run).Children(func() { treeIcon(glyph, 13) })
}

func (a *App) convsOf(project string, archived bool) []data.Conversation {
	a.convRev.Get()
	var out []data.Conversation
	for _, c := range a.convs {
		if c.ProjectID == project && c.Archived == archived {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Pinned && !out[j].Pinned })
	return out
}
func (a *App) convByID(id string) *data.Conversation {
	a.convRev.Get()
	for i := range a.convs {
		if a.convs[i].ID == id {
			return &a.convs[i]
		}
	}
	return nil
}
func (a *App) enabledAgents() []data.Agent {
	a.agentRev.Get()
	var out []data.Agent
	for _, ag := range a.agents {
		if ag.Enabled {
			out = append(out, ag)
		}
	}
	return out
}
func (a *App) projectByID(id string) data.Project {
	a.projRev.Get()
	for _, p := range a.projects {
		if p.ID == id && !p.Hidden {
			return p
		}
	}
	return data.Project{}
}
func (a *App) setProjectExpanded(id string, v bool) {
	for i := range a.projects {
		if a.projects[i].ID == id && a.projects[i].Expanded != v {
			a.projects[i].Expanded = v
			a.bump(a.projRev)
			a.saveLocal()
			return
		}
	}
}
func (a *App) toggleProject(id string) { p := a.projectByID(id); a.setProjectExpanded(id, !p.Expanded) }
func (a *App) selectConversation(id string) {
	a.closeLibrary()
	if id == a.activeConv.Peek() {
		a.syncNativeHistory(true)
		return
	}
	c := a.convByID(id)
	if c == nil || a.projectByID(c.ProjectID).ID == "" {
		return
	}
	a.leaveComposer()
	a.activeConv.Set(id)
	if edit := a.edits[id]; edit != nil {
		a.editMessage.Set(edit.tail[len(edit.tail)-1].ID)
	}
	a.restoreComposer()
	a.syncNativeHistory(false)
}
func (a *App) archiveConversation(id string, archived bool) {
	c := a.convByID(id)
	if c == nil || c.Archived == archived {
		return
	}
	if archived && runningTurnFor(c) != nil {
		a.pushToast("请先停止当前回合，再归档会话", "warn")
		return
	}
	if archived {
		a.clearCampDrafts(id)
		delete(a.handoffs, id)
	} else {
		// A removed workspace stays hidden until an explicit restore.
		for i := range a.projects {
			if p := &a.projects[i]; p.ID == c.ProjectID {
				p.Hidden, p.Expanded = false, true
				a.bump(a.projRev)
				break
			}
		}
	}
	project := c.ProjectID
	a.mutateConv(id, func(c *data.Conversation) { c.Archived = archived })
	if archived && a.activeConv.Peek() == id {
		a.startNewSession(project)
	}
	if archived {
		a.pushToast("会话已归档，可在设置 → 归档中查看", "neutral")
	} else {
		a.pushToast("会话已恢复", "success")
	}
}
