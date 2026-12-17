package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/design"
	"myade/internal/icons"
	"myade/internal/workspace"
)

// Retain only IDs in the panel, so removing or re-editing the source message
// cannot leave a detached snapshot on screen in another conversation.
type turnReview struct {
	conversation, message, entry string
	file                         int
}
type reviewChoice struct {
	diff *workspace.TurnDiff
	file int
}

func (a *App) reviewedDiff(p *panelProjectState) reviewChoice {
	key := p.review.Get()
	if key.message == "" {
		return reviewChoice{}
	}
	c := a.activeConversation()
	if c == nil || c.ID != key.conversation {
		return reviewChoice{}
	}
	for _, m := range c.Messages {
		if m.ID != key.message || m.Turn == nil {
			continue
		}
		for _, e := range m.Turn.Entries {
			if e.ID == key.entry && e.Card != nil {
				return reviewChoice{e.Card.Diff, key.file}
			}
		}
	}
	return reviewChoice{}
}

func turnCounts(t design.Tokens, added, deleted int) {
	ui.Text(fmt.Sprintf("+%d", added)).Style(s.FontSize(12.5), s.TextColor(t.StatusOk), s.NoShrink(true))
	ui.Text(fmt.Sprintf("−%d", deleted)).Style(s.FontSize(12.5), s.TextColor(t.StatusDanger), s.NoShrink(true))
}

func (a *App) turnDiffCard(t design.Tokens, message, entry string, diff *workspace.TurnDiff) {
	if len(diff.Files) == 0 {
		return
	}
	added, deleted := 0, 0
	for _, f := range diff.Files {
		added += f.Added
		deleted += f.Deleted
	}
	label := fmt.Sprintf("已更改 %d 个文件", len(diff.Files))
	if diff.Partial {
		label += "（部分）"
	}
	open := func(index int) {
		p := a.panelProject()
		wanted := turnReview{a.activeConv.Peek(), message, entry, index}
		for _, id := range p.tabs.Peek() {
			if dockKind(id) == "diff" && p.dockPanel(id).review.Peek() == wanted {
				a.openWorkspaceTab(id)
				return
			}
		}
		p.dockPanel(a.newDockInstance("diff")).review.Set(wanted)
	}
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Background(t.Surface), s.BorderWidth(1), s.BorderColor(t.SurfaceHover), s.Radius(10), s.Padding(4)).Children(func() {
		ui.ButtonBase().Label("查看变更").Tooltip("查看本轮变更快照").OnClick(func() { open(0) }).Style(
			s.Width(s.Fill), s.MinWidth(0), s.Height(34), s.Padding(0, 8), s.Gap(8), s.Radius(6), s.Cursor(s.CursorPointer), s.Hover(s.Background(t.SurfaceHover)),
		).Children(func() {
			treeIcon(icons.GitBranch, 15)
			ui.Text(label).Style(s.MinWidth(0), s.SingleLine(true), s.FontWeight(s.Medium), s.FontSize(13), s.TextColor(t.TextPrimary))
			turnCounts(t, added, deleted)
			ui.Box().Style(s.Grow(1))
			ui.Text("查看变更").Style(s.FontSize(12), s.TextColor(t.TextSecondary), s.NoShrink(true))
			treeIcon(icons.ChevronRight, 13)
		})
		for i, f := range diff.Files[:min(3, len(diff.Files))] {
			ui.ButtonBase().Label("查看本轮差异 "+f.Path).Tooltip(f.Path).OnClick(func() { open(i) }).Style(
				s.Width(s.Fill), s.MinWidth(0), s.Height(28), s.Padding(0, 8), s.Gap(8), s.Radius(6), s.Cursor(s.CursorPointer), s.Hover(s.Background(t.SurfaceHover)),
			).Children(func() {
				treeIcon(icons.FileText, 14)
				ui.Text(f.Path).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(12.5), s.TextColor(t.TextSecondary))
				turnCounts(t, f.Added, f.Deleted)
			})
		}
		if extra := len(diff.Files) - 3; extra > 0 {
			ui.ButtonBase().Label("查看全部本轮差异").OnClick(func() { open(0) }).Style(
				s.Width(s.Fill), s.Height(25), s.Padding(0, 8), s.Radius(6), s.Cursor(s.CursorPointer), s.Hover(s.Background(t.SurfaceHover)),
			).Children(func() {
				ui.Text(fmt.Sprintf("另有 %d 个文件", extra)).Style(s.FontSize(12), s.TextColor(t.TextMuted))
			})
		}
	})
}

// Reuse the Git tab's diff renderer but never its live index, controls or
// mutable selection state. The historical view needs no filesystem access.
func (a *App) turnDiffPanel(t design.Tokens, p *panelProjectState, choice reviewChoice) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Padding(7), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(30), s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			treeIcon(icons.GitBranch, 14)
			ui.Text("本轮变更 · 只读快照").Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(13), s.TextColor(t.TextPrimary))
			button(t, BtnSoft, BtnXS, func() { a.openWorkspaceTab("git") }, func() { ui.Text("工作区变更") }).Label("工作区变更")
		})
		diff := choice.diff
		if diff.Partial {
			ui.Text("仅显示本轮可统计的部分文本变更。").Style(s.FontSize(12), s.TextColor(t.TextMuted))
		}
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Background(t.Surface), s.Radius(8), s.Overflow(s.Scroll)).Children(func() {
			for i, f := range diff.Files {
				expanded := ui.NewSignal(i == choice.file)
				ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.BorderWidth(0, 0, 1, 0), s.BorderColor(t.SurfaceHover)).Children(func() {
					ui.ButtonBase().Label(func() string {
						if expanded.Get() {
							return "收起本轮差异 " + f.Path
						}
						return "展开本轮差异 " + f.Path
					}).Tooltip(f.Path).OnClick(func() { expanded.Set(!expanded.Peek()) }).Style(s.Width(s.Fill), s.MinWidth(0), s.Height(39), s.Gap(7), s.Padding(0, 8), s.Hover(s.Background(t.SurfaceHover)), s.Cursor(s.CursorPointer)).Children(func() {
						ui.Show(expanded.Get, func() { treeIcon(icons.ChevronDown, 14) }, func() { treeIcon(icons.ChevronRight, 14) })
						ui.Text(f.Path).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(13), s.TextColor(t.TextPrimary))
						turnCounts(t, f.Added, f.Deleted)
					})
					ui.Show(expanded.Get, func() {
						if f.Code != "" {
							gitDiff(t, f.Code)
						}
						if f.Truncated {
							ui.Text("差异较长，未保留完整预览。").Style(s.FontSize(12), s.Padding(8), s.TextColor(t.TextMuted))
						}
					})
				})
			}
		})
	})
}
