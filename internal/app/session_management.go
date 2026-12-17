package app

import (
	"fmt"
	"slices"
	"strings"

	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Use stable IDs, not a pointer into a slice that can move while a dialog is open.
type removalTarget struct {
	conversation, project string
	name                  string
}

func (a *App) requestConversationDeletion(id string) {
	c := a.convByID(id)
	if c == nil {
		return
	}
	if runningTurnFor(c) != nil {
		a.pushToast("请先停止当前回合，再删除会话", "warn")
		return
	}
	a.removal.Set(removalTarget{conversation: id, name: c.Title})
}

func (a *App) deleteConversation(id string) {
	i := slices.IndexFunc(a.convs, func(c data.Conversation) bool { return c.ID == id })
	if i < 0 {
		return
	}
	c := &a.convs[i]
	if runningTurnFor(c) != nil {
		a.pushToast("请先停止当前回合，再删除会话", "warn")
		return
	}
	if a.activeConv.Peek() == id {
		a.startNewSession(c.ProjectID)
	}
	if a.host != nil {
		a.host.Drop(id)
	}
	delete(a.drafts, id)
	a.clearCampDrafts(id)
	delete(a.queued, id)
	delete(a.openPanes, id)
	delete(a.edits, id)
	delete(a.handoffs, id)
	delete(a.historyBusy, id)
	delete(a.catalogs, id)
	delete(a.usage, id)
	a.unread.Delete(id)
	a.convs = slices.Delete(a.convs, i, i+1)
	a.bump(a.usageRev)
	a.forgetAttachmentDraft(id)
	a.savePreferences()
	a.bump(a.convRev)
	a.saveLocal()
	a.pushToast("已删除本地会话", "neutral")
}

// Never conceal a running session, interrupt a terminal or race a Git operation.
func (a *App) projectRemovalBlocked(id string) bool {
	for i := range a.convs {
		c := &a.convs[i]
		if c.ProjectID == id && runningTurnFor(c) != nil {
			a.pushToast("此工作区仍有会话在运行，请先停止或等待完成", "warn")
			return true
		}
	}
	if p := a.panelStates[id]; p != nil {
		if p.hasTerminal() {
			a.pushToast("请先关闭此工作区的终端标签", "warn")
			return true
		}
		if p.gitBusy.Peek() {
			a.pushToast("请等待此工作区的 Git 操作完成", "warn")
			return true
		}
	}
	return false
}

func (a *App) requestProjectRemoval(id string) {
	p := a.projectByID(id)
	if p.ID != "" && !a.projectRemovalBlocked(id) {
		a.removal.Set(removalTarget{project: id, name: p.Name})
	}
}

func (a *App) removeProject(id string) {
	i := slices.IndexFunc(a.projects, func(p data.Project) bool { return p.ID == id && !p.Hidden })
	if i < 0 || a.projectRemovalBlocked(id) {
		return
	}
	// Detach the workspace without discarding a draft or redirecting it
	// to another project. Re-importing the same folder reuses its ID.
	if c := a.activeConversation(); c != nil && c.ProjectID == id {
		a.startNewSession("")
	} else if a.draftProject.Peek() == id {
		a.chooseAttachmentProject("")
		a.permission.Set(data.PermissionSupervised)
	}
	if p := a.panelStates[id]; p != nil {
		p.closeResources()
		delete(a.panelStates, id)
	}
	a.projects[i].Hidden = true
	a.designs.removeProject(id)
	a.bump(a.projRev)
	a.saveLocal()
	a.pushToast("已从列表移除，重新添加目录即可找回会话", "neutral")
}

func (a *App) removalDialog(t design.Tokens) {
	ui.DialogFor(a.removal, func(target removalTarget, panel ui.Element) {
		title, action := "永久删除会话？", "删除会话"
		note := "将永久删除 MYade 中的本地会话记录和草稿，无法撤销。不会删除项目文件或 Agent 自身的历史。"
		variant := BtnDanger
		if target.project != "" {
			title, action = "从列表移除工作区？", "移除工作区"
			note = "保留本地目录、文件和所有会话。重新添加相同目录后，就能再次看到这些会话。"
			variant = BtnPrimary
		}
		panel.Style(s.Width(430), s.MaxWidth(s.Fill), s.Padding(18), s.Gap(12), s.Radius(design.RadiusPane), s.Background(t.Surface), s.Shadow(t.ShadowFloat))
		ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Semibold))
		ui.Text(target.name).Style(s.FontSize(13), s.FontWeight(s.Medium), s.SingleLine(true), s.MinWidth(0)).Tooltip(target.name)
		ui.Text(note).Style(s.FontSize(12), s.TextColor(t.TextSecondary), s.MinWidth(0))
		closeDialog := func() { a.removal.Set(removalTarget{}) }
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			button(t, BtnGhost, BtnSM, closeDialog, func() { ui.Text("取消") }).Label("取消" + action).AutoFocus()
			button(t, variant, BtnSM, func() {
				closeDialog()
				if target.project != "" {
					a.removeProject(target.project)
				} else {
					a.deleteConversation(target.conversation)
				}
			}, func() { ui.Text(action) }).Label("确认" + action)
		})
	})
}

// Project only the data needed for each settings row. Streaming updates in
// unrelated conversations must not destroy focused buttons in the archive.
type archiveSummary struct {
	ID, Title, AgentID, UpdatedAt string
}

type archiveGroup struct {
	Project data.Project
	Rows    []archiveSummary
}

func (a *App) archiveGroups(query string) []archiveGroup {
	query = strings.ToLower(strings.TrimSpace(query))
	a.projRev.Get()
	byProject := make(map[string][]archiveSummary)
	for _, c := range a.convList() {
		if c.Archived {
			byProject[c.ProjectID] = append(byProject[c.ProjectID], archiveSummary{c.ID, c.Title, c.AgentID, c.UpdatedAt})
		}
	}
	var groups []archiveGroup
	for _, p := range a.projects {
		rows := byProject[p.ID]
		if query != "" && !strings.Contains(strings.ToLower(p.Name+" "+p.Path), query) {
			rows = slices.DeleteFunc(rows, func(c archiveSummary) bool {
				return !strings.Contains(strings.ToLower(c.Title+" "+a.agentName(c.AgentID)), query)
			})
		}
		if len(rows) > 0 {
			groups = append(groups, archiveGroup{p, rows})
		}
	}
	return groups
}

func (a *App) settingsArchive(t design.Tokens) {
	query := ui.NewSignal("")
	results := ui.NewMemoFunc(func() []archiveGroup {
		return a.archiveGroups(query.Get())
	}, func(x, y []archiveGroup) bool {
		return slices.EqualFunc(x, y, func(a, b archiveGroup) bool {
			return a.Project == b.Project && slices.Equal(a.Rows, b.Rows)
		})
	})
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(12)).Children(func() {
		ui.TextInput(query).Placeholder("搜索会话、项目或 Agent").Label("搜索归档会话").Style(formInput(t))
		ui.Dynamic(func() {
			groups := results.Get()
			if len(groups) == 0 {
				hint := "还没有归档会话"
				if strings.TrimSpace(query.Get()) != "" {
					hint = "没有匹配的归档会话"
				}
				ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(32), s.TextColor(t.TextMuted)).Children(func() {
					treeIcon(icons.Archive, 20)
					ui.Text(hint).Style(s.FontSize(12))
				})
				return
			}
			for _, group := range groups {
				p := group.Project
				settingsCard(t, func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Width(s.Fill)).Children(func() {
						treeIcon(icons.Folder, 14)
						ui.Text(p.Name).Style(s.SingleLine(true), s.MinWidth(0), s.FontWeight(s.Semibold), s.FontSize(13)).Tooltip(p.Path)
						ui.Text(fmt.Sprint(len(group.Rows))).Style(s.FontSize(11), s.TextColor(t.TextMuted))
						if p.Hidden {
							ui.Text("工作区已移除").Style(s.FontSize(11), s.TextColor(t.TextMuted))
						}
					})
					for _, c := range group.Rows {
						a.archiveRow(t, p, c)
					}
				})
			}
		})
	})
}

func (a *App) archiveRow(t design.Tokens, p data.Project, c archiveSummary) {
	id := c.ID
	ui.Row().Style(s.Align(s.Center), s.Width(s.Fill), s.MinWidth(0), s.Gap(6)).Children(func() {
		label := "查看归档会话：" + c.Title
		tip := c.Title
		restore := "恢复"
		if p.Hidden {
			tip = "重新添加工作区后可查看会话"
			restore = "恢复并显示工作区"
		}
		ui.ButtonBase().Style(treeRowStyle(t, 36, 5), s.Width(s.Px(0)), s.Grow(1), s.MinWidth(0), s.Disabled(s.Opacity(.65))).Label(label).Tooltip(tip).Disabled(p.Hidden).OnClick(func() {
			a.settingsOpen.Set(false)
			a.selectConversation(id)
		}).Children(func() {
			if ag := a.agent(c.AgentID); ag != nil {
				agentIcon(ag.Icon, ag.Color, 18)
			}
			ui.Text(c.Title).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(12.5))
			ui.Text(c.UpdatedAt).Style(s.FontSize(11), s.TextColor(t.TextMuted))
		})
		button(t, BtnSoft, BtnXS, func() {
			a.archiveConversation(id, false)
		}, func() { ui.Text(restore) }).Label("恢复归档会话：" + c.Title)
		iconButton(t, BtnDanger, BtnIconSM, icons.Trash2, 14, "删除归档会话："+c.Title, "永久删除本地会话", func() { a.requestConversationDeletion(id) })
	})
}
