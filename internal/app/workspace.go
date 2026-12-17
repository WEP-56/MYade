package app

import (
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"myade/internal/design"
	"myade/internal/icons"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tabMeta is what a workspace tab is called and what it is for.
type tabMeta struct {
	Label string
	Icon  *ui.SVG
	Hint  string
}

const newTab = "new"

var workspaceTabs = map[string]tabMeta{
	newTab:     {"新标签页", icons.Layout, ""},
	"files":    {"文件", icons.FolderOpen, "浏览、搜索和引用项目文件"},
	"git":      {"变更", icons.GitBranch, "查看差异、暂存和提交更改"},
	"terminal": {"终端", icons.SquareTerminal, "在项目目录中运行命令"},
	"browser":  {"浏览器", icons.Globe, "预览本地服务和对话中的网页"},
	"diff":     {"本轮差异", icons.FileText, ""},
	"liveDiff": {"文件差异", icons.FileText, ""},
	"design":   {"设计画布", icons.Frame, "新建、导入或编辑 .vetd 设计"},
	"sketch":   {"会话草图", icons.PenTool, "查看此会话中保留的旧版草图"},
}

var workspaceTabOrder = []string{"files", "git", "terminal", "browser", "design"}

// A launcher is a real tab. Choosing a tool consumes the active launcher,
// while a direct jump from another tool leaves its neighbours alone.
func dockKind(id string) string { kind, _, _ := strings.Cut(id, ":"); return kind }
func repeatDockTab(kind string) bool {
	switch kind {
	case "files", "terminal", "browser", "diff", "liveDiff":
		return true
	}
	return false
}
func (p *panelProjectState) dockPanel(id string) *panelProjectState {
	if child := p.instances[id]; child != nil {
		return child
	}
	return p
}
func (a *App) newDockInstance(kind string) string {
	p := a.panelProject()
	if kind != "diff" && kind != "liveDiff" && !slices.Contains(p.tabs.Peek(), kind) {
		a.openWorkspaceTab(kind)
		return kind
	}
	p.nextTab++
	id := fmt.Sprintf("%s:%d", kind, p.nextTab)
	if p.instances == nil {
		p.instances = make(map[string]*panelProjectState)
	}
	child := newPanelProjectState(p.root)
	child.tabID = id
	p.instances[id] = child
	a.openWorkspaceTab(id)
	return id
}
func (a *App) openWorkspaceTab(kind string) {
	if _, ok := workspaceTabs[dockKind(kind)]; !ok {
		return
	}
	p := a.panelProject()
	tabs := p.tabs.Peek()
	exists := slices.Contains(tabs, kind)
	if kind != newTab && p.activeTab.Peek() == newTab {
		i := slices.Index(tabs, newTab)
		next := slices.Clone(tabs)
		if exists {
			next = slices.Delete(next, i, i+1)
		} else {
			next[i] = kind
		}
		p.tabs.Set(next)
	} else if !exists {
		p.tabs.Set(append(slices.Clone(tabs), kind))
	}
	p.activeTab.Set(kind)
	a.workspaceOpen.Set(true)
	if kind == "design" && a.host != nil && !exists {
		a.designs.inspectDock()
	}
}

func (a *App) closeWorkspaceTab(kind string) {
	p := a.panelProject()
	tabs := p.tabs.Peek()
	i := slices.Index(tabs, kind)
	if i < 0 {
		return
	}
	if kind == "design" && a.designs.project.Peek() == a.activeProjectID() {
		a.designs.close()
	}
	tab := p.dockPanel(kind)
	if tab != p {
		tab.closeResources()
		delete(p.instances, kind)
	}
	if kind == "files" {
		if p.chatImage.Peek() != nil {
			p.chatImage.Set(nil)
		} else {
			p.clearFilePreview()
		}
	}
	if kind == "terminal" {
		p.closeTerminal()
	}
	if kind == "browser" {
		p.closeBrowser()
	}
	if kind == "git" {
		p.review.Set(turnReview{})
		p.confirmDiscard.Set("")
	}
	if len(tabs) == 1 {
		if kind == newTab {
			a.workspaceOpen.Set(false)
		} else {
			p.tabs.Set([]string{newTab})
			p.activeTab.Set(newTab)
		}
		return
	}
	next := slices.Delete(slices.Clone(tabs), i, i+1)
	p.tabs.Set(next)
	if p.activeTab.Peek() == kind {
		p.activeTab.Set(next[max(0, i-1)])
	}
}

// workspace is the tabbed side of the main pane: a strip of tabs fused
// with the card that holds the one on top.
func (a *App) workspace(t design.Tokens) {
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0),
	).Children(func() {
		ui.DynamicOn(a.panelProject, func(p *panelProjectState) {
			a.workspaceStrip(t, p)
			a.workspaceCard(t, p)
		})
	})
}

// workspaceStrip is the row of tabs, the button that opens more and the
// one that folds the workspace away.
func (a *App) workspaceStrip(t design.Tokens, p *panelProjectState) {
	ui.Box().Style(
		s.Height(44), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.End),
		s.Padding(0, 8, 0, 18-workspaceInset),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Grow(1), s.Padding(0, 10), s.MinWidth(0),
			s.Align(s.End),
			s.Overflow(s.ScrollX),
		).Scrollbars(false).Children(func() {
			ui.For(p.tabs.Get, func(kind string) string { return kind }, func(kind string) {
				a.workspaceTab(t, p, kind)
			})
		})

		a.workspaceTabPicker(t, p)
		a.addTabButton(t)
		a.collapseButton(t)
	})
}

// workspaceTab is one tab: its mark, its name, what waits in it and the
// button that closes it. The open one is a block fused with the card
// below; the others sit a little lower.
func dockTabTitle(p *panelProjectState, id, label string) string {
	pane := p.dockPanel(id)
	switch dockKind(id) {
	case "files":
		if f := pane.selected.Get(); f != "" {
			return filepath.Base(f)
		}
	case "browser":
		if u, err := url.Parse(pane.browser.current.Get()); err == nil && u.Host != "" {
			return u.Host + u.EscapedPath()
		}
	case "liveDiff":
		if f := pane.liveDiff.Get(); f != nil {
			if f.Staged {
				return filepath.Base(f.Path) + " · 已暂存"
			}
			return filepath.Base(f.Path) + " · 未暂存"
		}
	}
	return label
}

func (a *App) workspaceTab(t design.Tokens, p *panelProjectState, kind string) {
	meta := workspaceTabs[dockKind(kind)]
	if _, n, ok := strings.Cut(kind, ":"); ok {
		meta.Label += " " + n
	}
	active := func() bool { return p.activeTab.Get() == kind }
	compact := func() bool {
		return !active() && float32(len(p.tabs.Get())*105+100) > a.effectiveWorkspaceWidth()
	}

	tab := ui.ButtonBase().Group().Style(
		s.Position(s.Relative),
		s.Height(func() s.Length {
			if active() {
				return s.Px(32)
			}
			return s.Px(28)
		}),
		s.MarginX(func() float32 {
			if active() {
				return 0
			}
			return 1
		}),
		s.MarginBottom(func() float32 {
			if active() {
				return 0
			}
			return 3
		}),
		s.Padding(0, 6, 0, 12), s.Gap(6), s.When(compact, s.Padding(0, 7)),
		s.NoShrink(true),
		s.Cursor(s.CursorPointer),
	).Label(meta.Label).Tooltip(func() string { return dockTabTitle(p, kind, meta.Label) }).
		OnClick(func() { p.activeTab.Set(kind) }).
		OnPointer(func(ev ui.PointerEvent) {
			// The middle button closes a tab, as in a browser.
			if ev.Kind == ui.PointerPress && ev.Button == 2 {
				a.closeWorkspaceTab(kind)
			}
		}).
		Children(func() {
			// The block behind the tab: the open one melts into the card
			// under it, the others show only under the pointer.
			ui.Show(active, func() {
				ui.Box().Style(
					s.Position(s.Absolute),
					s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
					s.Radius(10, 10, 0, 0),
					s.Background(t.Sunken),
					s.Enter(s.Opacity(0)),
					ui.Animate(&ui.Transition{Animation: fade}),
				)
			}, func() {
				ui.Box().Style(
					s.Position(s.Absolute),
					s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
					s.Radius(design.RadiusControl),
					s.Background(s.Transparent),
					s.Hover(s.Background(t.SurfaceHover)),
					s.Enter(s.Opacity(0)),
					ui.Animate(&ui.Transition{Animation: fade}),
				)
			})

			ui.Icon(meta.Icon).Style(
				s.Width(13.5), s.Height(13.5), s.NoShrink(true),
				s.TextColor(func() s.Color {
					if active() {
						return t.Accent
					}
					return t.TextMuted
				}),
			)
			ui.Show(func() bool { return !compact() }, func() {
				ui.Text(func() string { return dockTabTitle(p, kind, meta.Label) }).Style(
					s.MaxWidth(126), s.SingleLine(true),
					s.FontSize(12.5),
					s.FontWeight(func() s.Weight {
						if active() {
							return s.Medium
						}
						return s.Regular
					}),
					s.TextColor(func() s.Color {
						if active() {
							return t.TextPrimary
						}
						return t.TextSecondary
					}),
				)
				if kind == "git" {
					ui.Show(func() bool { return p.git.Get().Files > 0 }, func() {
						ui.Text(func() string { return fmt.Sprint(p.git.Get().Files) }).Style(
							s.Padding(1, 6),
							s.Radius(999),
							s.FontSize(10), s.Font(t.MonoFont),
							s.Background(t.StatusWarnSoft), s.TextColor(t.StatusWarn),
							s.NoShrink(true),
						)
					})
				}

			})
			if kind == "git" {
				ui.Show(func() bool { return compact() && p.git.Get().Files > 0 }, func() {
					ui.Text(func() string { return fmt.Sprint(p.git.Get().Files) }).Style(
						s.Padding(1, 5), s.Radius(999), s.FontSize(9), s.Font(t.MonoFont),
						s.Background(t.StatusWarnSoft), s.TextColor(t.StatusWarn), s.NoShrink(true),
					)
				})
			}
			ui.ButtonBase().Style(
				s.Width(20), s.Height(20), s.MarginLeft(2), s.NoShrink(true),
				s.Radius(5), s.TextColor(t.TextMuted),
				s.Opacity(func() float32 {
					if active() {
						return 0.7
					}
					return 0
				}),
				s.GroupHover(s.Opacity(0.7)),
				s.Hover(s.Background(t.SurfaceHover), s.Opacity(1)),
				s.Cursor(s.CursorPointer),
				ui.Animate(&ui.Transition{Animation: fade}),
			).Label("关闭" + meta.Label).OnClick(func() { a.closeWorkspaceTab(kind) }).Children(func() {
				ui.Icon(icons.X).Style(s.Width(12), s.Height(12))
			})
		})
	ui.Watch(active, func(on, _ bool) {
		if on {
			tab.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	})
}

func (a *App) workspaceTabPicker(t design.Tokens, p *panelProjectState) {
	ui.Show(func() bool { return len(p.tabs.Get()) > 2 }, func() {
		menu := ui.MenuBase(ui.NewSignal(false))
		menu.Trigger.Label("切换标签页").Tooltip("切换标签页").Style(s.Width(27), s.Height(28), s.MarginBottom(5), s.NoShrink(true), s.Radius(5), s.TextColor(t.TextSecondary), s.Hover(s.Background(t.SurfaceHover)), s.Cursor(s.CursorPointer)).Children(func() { treeIcon(icons.ChevronDown, 14) })
		menu.Popup(func(panel ui.Element) {
			panel.Style(menuStyle(t), s.Width(198), s.MaxHeight(380), s.Overflow(s.Scroll))
			ui.For(p.tabs.Get, func(id string) string { return id }, func(id string) {
				meta := workspaceTabs[dockKind(id)]
				if _, n, ok := strings.Cut(id, ":"); ok {
					meta.Label += " " + n
				}
				menuAction(t, menu, meta.Icon, dockTabTitle(p, id, meta.Label), func() { p.activeTab.Set(id) })
			})
		})
	})
}

func (a *App) addTabButton(t design.Tokens) {
	ui.ButtonBase().Style(
		s.Width(28), s.Height(28), s.MarginBottom(5), s.NoShrink(true),
		s.Radius(design.RadiusSm), s.TextColor(t.TextSecondary),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(t.SurfaceHover)),
		s.Pressed(s.Scale(0.92)), ui.Animate(&ui.Transition{Animation: press}),
	).Label("新建标签页").Tooltip("新建标签页").
		OnClick(func() { a.openWorkspaceTab(newTab) }).
		Children(func() {
			ui.Icon(icons.Plus).Style(s.Width(15), s.Height(15))
		})
}

func (a *App) newWorkspaceTab(t design.Tokens, p *panelProjectState) {
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Overflow(s.Scroll),
		s.Align(s.Center), s.Padding(18),
	).Children(func() {
		ui.Spacer()
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(410), s.NoShrink(true), s.Gap(8)).Children(func() {
			ui.Text("打开面板").Style(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary), s.MarginBottom(6))
			for _, kind := range workspaceTabOrder {
				meta := workspaceTabs[kind]
				opened := func() bool { return slices.Contains(p.tabs.Get(), kind) }
				ui.ButtonBase().Group().Style(
					s.Width(s.Fill), s.Height(62), s.Padding(0, 14), s.Gap(12),
					s.Radius(design.RadiusCard), s.Background(t.Surface),
					s.Cursor(s.CursorPointer), s.BorderWidth(1), s.BorderColor(s.Transparent),
					s.Hover(s.BorderColor(t.Accent)), s.Focused(s.BorderColor(t.Accent)),
					s.Pressed(s.Background(t.SurfaceAlt)), ui.Animate(&ui.Transition{Animation: fade}),
				).Label("打开 " + meta.Label).OnClick(func() {
					if repeatDockTab(kind) {
						a.newDockInstance(kind)
					} else {
						a.openWorkspaceTab(kind)
					}
				}).Children(func() {
					ui.Box().Style(
						s.Width(34), s.Height(34), s.NoShrink(true), s.Radius(9),
						s.Align(s.Center), s.Justify(s.Center), s.Background(t.AccentSoft), s.TextColor(t.Accent),
						s.GroupHover(s.Background(t.Accent), s.TextColor(t.Surface)),
					).Children(func() { ui.Icon(meta.Icon).Style(s.Width(17), s.Height(17)) })
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
						ui.Text(meta.Label).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary))
						ui.Text(meta.Hint).Style(s.SingleLine(true), s.FontSize(11), s.TextColor(t.TextSecondary))
					})
					ui.Show(opened, func() {
						ui.Text(func() string {
							if repeatDockTab(kind) {
								return "新开一个"
							}
							return "已打开"
						}).Style(s.FontSize(10.5), s.TextColor(t.Accent), s.NoShrink(true))
					})
					ui.Icon(icons.ChevronRight).Style(s.Width(14), s.Height(14), s.TextColor(t.TextMuted), s.GroupHover(s.TextColor(t.Accent)), s.NoShrink(true))
				})
			}
		})
		ui.Spacer()
	})
}

// collapseButton folds the workspace away.
func (a *App) collapseButton(t design.Tokens) {
	ui.ButtonBase().Style(
		s.Width(28), s.Height(28), s.MarginBottom(5), s.MarginLeft(2), s.NoShrink(true),
		s.Radius(design.RadiusSm),
		s.TextColor(t.Accent),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(t.SurfaceHover)),
		s.Pressed(s.Scale(0.92)),
		ui.Animate(&ui.Transition{Animation: press}),
	).Label("收起工作区").Tooltip("收起工作区 (Ctrl+.)").OnClick(a.toggleWorkspace).Children(func() {
		ui.Icon(icons.PanelRight).Style(s.Width(15), s.Height(15))
	})
}

// workspaceCard holds the panel on top; the others fade as it changes.
func (a *App) workspaceCard(t design.Tokens, p *panelProjectState) {
	ui.Box().Style(
		s.Grow(1), s.MinHeight(0),
		s.MarginRight(8), s.MarginBottom(8),
		s.Background(t.Sunken),
		s.Radius(design.RadiusCard),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.DynamicOn(p.activeTab.Get, func(kind string) {
			if kind == "design" && a.host != nil {
				// Never keep an outgoing second placement of the native page
				// alive while expanding the dock into the full-width surface.
				a.designs.dock(t)
				return
			}
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
				s.Enter(s.Opacity(0), s.Scale(0.992)),
				ui.Animate(&ui.Transition{Animation: fade}),
			).Children(func() {
				a.workspaceBody(t, p.dockPanel(kind), dockKind(kind))
			})
		})
	})
}

// workspaceBody is the panel of a tab.
func (a *App) workspaceBody(t design.Tokens, p *panelProjectState, kind string) {
	switch kind {
	case newTab:
		a.newWorkspaceTab(t, p)
	case "browser":
		a.browserTab(t, p)
	case "design", "sketch":
		// Offline prototypes have no Vetta host. Existing live sketches
		// remain accessible explicitly; never reinterpret them as .vetd.
		a.sketchTab(t)
	case "files":
		a.filesTab(t, p)
	case "liveDiff":
		a.liveDiffTab(t, p)
	case "diff":
		ui.DynamicOn(func() reviewChoice { return a.reviewedDiff(p) }, func(choice reviewChoice) {
			if choice.diff != nil {
				a.turnDiffPanel(t, p, choice)
			} else {
				panelEmpty(t, "差异预览", "回到对应会话查看本轮变更。")
			}
		})
	case "git":
		ui.DynamicOn(func() reviewChoice { return a.reviewedDiff(p) }, func(choice reviewChoice) {
			if choice.diff == nil {
				a.gitTab(t, p)
				return
			}
			a.turnDiffPanel(t, p, choice)
		})
	case "terminal":
		a.terminalTab(t, p)
	}
}
