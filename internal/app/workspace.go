package app

import (
	"fmt"
	"slices"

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

var workspaceTabs = map[string]tabMeta{
	"browser":  {"浏览器", icons.Globe, "实时预览本地 dev server"},
	"design":   {"设计", icons.PenTool, "画框、便签与草图"},
	"files":    {"文件", icons.FileText, "浏览项目文件并引用"},
	"git":      {"变更", icons.GitBranch, "审查 Diff 并提交"},
	"terminal": {"终端", icons.SquareTerminal, "本机 Shell 与协议流"},
}

var workspaceTabOrder = []string{"browser", "design", "files", "git", "terminal"}

// pendingDiffs counts the changes still waiting for a word from the user.
func (a *App) pendingDiffs() int {
	n := 0
	for _, d := range a.diffs() {
		if d.Status == "modified" {
			n++
		}
	}
	return n
}

// workspace is the tabbed side of the main pane: a strip of tabs fused
// with the card that holds the one on top.
func (a *App) workspace(t design.Tokens) {
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0),
	).Children(func() {
		a.workspaceStrip(t)
		a.workspaceCard(t)
	})
}

// workspaceStrip is the row of tabs, the button that opens more and the
// one that folds the workspace away.
func (a *App) workspaceStrip(t design.Tokens) {
	ui.Box().Style(
		s.Height(44), s.NoShrink(true),
		s.Direction(s.Horizontal), s.Align(s.End),
		s.Padding(0, 8, 0, 18),
	).Children(func() {
		ui.Row().Style(
			s.Padding(0, 10), s.MinWidth(0),
			s.Align(s.End),
			s.Overflow(s.ScrollX),
		).Scrollbars(false).Children(func() {
			ui.For(func() []string { return a.tabList() }, func(kind string) string { return kind }, func(kind string) {
				a.workspaceTab(t, kind)
			})
		})

		ui.Spacer()
		a.addTabButton(t)
		a.collapseButton(t)
	})
}

// workspaceTab is one tab: its mark, its name, what waits in it and the
// button that closes it. The open one is a block fused with the card
// below; the others sit a little lower.
func (a *App) workspaceTab(t design.Tokens, kind string) {
	meta := workspaceTabs[kind]
	active := func() bool { return a.activeTab.Get() == kind }

	ui.ButtonBase().Group().Style(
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
		s.Padding(0, 6, 0, 12), s.Gap(6),
		s.NoShrink(true),
		s.Cursor(s.CursorPointer),
	).Label(meta.Label).
		OnClick(func() { a.activeTab.Set(kind) }).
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
			ui.Text(meta.Label).Style(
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
				ui.Show(func() bool { return a.pendingDiffs() > 0 }, func() {
					ui.Text(func() string { return fmt.Sprint(a.pendingDiffs()) }).Style(
						s.Padding(1, 6),
						s.Radius(999),
						s.FontSize(10), s.Font(t.MonoFont),
						s.Background(t.StatusWarnSoft), s.TextColor(t.StatusWarn),
						s.NoShrink(true),
					)
				})
			}

			ui.ButtonBase().Style(
				s.Width(20), s.Height(20), s.MarginLeft(2),
				s.Radius(5),
				s.TextColor(t.TextMuted),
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
}

// addTabButton opens a panel that is not in the strip yet.
func (a *App) addTabButton(t design.Tokens) {
	anchor := ui.ButtonBase().Style(
		s.Width(28), s.Height(28), s.MarginBottom(5),
		s.Radius(design.RadiusSm),
		s.TextColor(t.TextSecondary),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(t.SurfaceHover)),
		ui.Animate(&ui.Transition{Animation: fade}),
	).Label("再开一个面板").Tooltip("再开一个面板").
		OnClick(func() { a.addTabOpen.Update(func(v bool) bool { return !v }) }).
		Children(func() {
			ui.Icon(icons.Plus).Style(s.Width(15), s.Height(15))
		})

	ui.PopoverBase(anchor, a.addTabOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(216), s.Padding(6),
			s.Radius(design.RadiusCard),
			s.Background(t.Surface), s.Shadow(t.ShadowFloat),
			s.Enter(s.Opacity(0), s.Scale(0.94), s.Y(-6)),
			s.Exit(s.Opacity(0), s.Scale(0.95), s.Y(-4)),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Stiffness: 520, Damping: 30}}}),
		).Children(func() {
			ui.Text("工作区面板").Style(
				s.Padding(6, 10),
				s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(t.TextMuted),
			)
			for _, kind := range workspaceTabOrder {
				kind := kind
				meta := workspaceTabs[kind]
				opened := func() bool { return slices.Contains(a.tabList(), kind) }
				ui.ButtonBase().Style(
					s.Width(s.Fill), s.Padding(6, 10), s.Gap(10),
					s.Justify(s.SpaceBetween),
					s.Radius(design.RadiusControl),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(t.SurfaceHover)),
					ui.Animate(&ui.Transition{Animation: fade}),
				).Label("打开 " + meta.Label).OnClick(func() {
					a.openWorkspaceTab(kind)
					a.addTabOpen.Set(false)
				}).Children(func() {
					ui.Box().Style(
						s.Width(24), s.Height(24), s.NoShrink(true),
						s.Radius(7),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(t.AccentSoft), s.TextColor(t.Accent),
					).Children(func() {
						ui.Icon(meta.Icon).Style(s.Width(13.5), s.Height(13.5))
					})
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text(meta.Label).Style(
							s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary),
						)
						ui.Text(meta.Hint).Style(
							s.MinWidth(0), s.SingleLine(true),
							s.FontSize(10.5), s.TextColor(t.TextMuted),
						)
					})
					ui.Show(opened, func() {
						ui.Icon(icons.Check).Style(s.Width(13), s.Height(13), s.TextColor(t.Accent), s.NoShrink(true))
					})
				})
			}
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 6})
}

// collapseButton folds the workspace away.
func (a *App) collapseButton(t design.Tokens) {
	ui.ButtonBase().Style(
		s.Width(28), s.Height(28), s.MarginBottom(5), s.MarginLeft(2),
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
func (a *App) workspaceCard(t design.Tokens) {
	ui.Box().Style(
		s.Grow(1), s.MinHeight(0),
		s.MarginX(8), s.MarginBottom(8),
		s.Background(t.Sunken),
		s.Radius(design.RadiusCard),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.DynamicOn(a.activeTab.Get, func(kind string) {
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
				s.Enter(s.Opacity(0), s.Scale(0.992)),
				s.Exit(s.Opacity(0), s.Scale(0.992)),
				ui.Animate(&ui.Transition{Animation: fade}),
			).Children(func() {
				a.workspaceBody(t, kind)
			})
		})
	})
}

// workspaceBody is the panel of a tab.
func (a *App) workspaceBody(t design.Tokens, kind string) {
	switch kind {
	case "browser":
		a.browserTab(t)
	case "design":
		a.designTab(t)
	case "files":
		a.filesTab(t)
	case "git":
		a.gitTab(t)
	case "terminal":
		a.terminalTab(t)
	}
}
