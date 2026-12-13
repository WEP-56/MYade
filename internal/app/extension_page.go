package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/extensions"
	"myade/internal/icons"
)

func (a *App) libraryOpen() bool { return a.usageOpen.Get() || a.extensionTab.Get() != "" }
func (a *App) closeLibrary() {
	a.usageOpen.Set(false)
	a.extensionTab.Set("")
}

func (a *App) extensionButton(t design.Tokens, name string, icon *ui.SVG) {
	selected := func() bool { return a.extensionTab.Get() == name }
	ui.ButtonBase().Label(name).Style(treeRowStyle(t, 36, 10), s.Justify(s.Start), s.Gap(8),
		s.When(selected, s.Background(t.AccentSoft), s.TextColor(t.Accent))).OnClick(func() {
		if a.extensionTab.Peek() == name {
			a.closeLibrary()
			return
		}
		a.extensionTab.Set(name)
		a.usageOpen.Set(false)
	}).Children(func() { treeIcon(icon, 15); ui.Text(name).Style(s.FontWeight(s.Medium)) })
}

// The page owns its snapshot. Leaving it cancels network reads; an already
// confirmed local write may finish, but cannot repopulate a different page.
type extensionLibrary struct {
	app                              *App
	t                                design.Tokens
	tab, dir, cwd                    string
	ctx                              context.Context
	busy                             *ui.Signal[bool]
	problem, notice, query, provider *ui.Signal[string]
	revision, limit                  *ui.Signal[int]
	dialog                           *ui.Signal[*extensionDialog]
	mcp                              []extensions.MCPEntry
	skills                           []extensions.Skill
	warnings                         []string
	builtin                          bool
}

type extensionDialog struct {
	title string
	body  func()
}

func (a *App) extensionPage(t design.Tokens, tab string) {
	ui.DynamicOn(func() string { return a.activeProject().Path }, func(cwd string) {
		ctx, cancel := context.WithCancel(context.Background())
		ui.OnCleanup(cancel)
		l := &extensionLibrary{app: a, t: t, tab: tab, dir: a.extensionStoreDir(), cwd: cwd, ctx: ctx,
			busy: ui.NewSignal(false), problem: ui.NewSignal(""), notice: ui.NewSignal(""),
			query: ui.NewSignal(""), provider: ui.NewSignal(""), revision: ui.NewSignal(0),
			limit: ui.NewSignal(40), dialog: ui.NewSignal[*extensionDialog](nil)}
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1200), s.MarginX(s.AutoMargin), s.Padding(18, 22, 12), s.Gap(12), s.NoShrink(true)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Text(tab).Style(s.FontSize(23), s.FontWeight(s.Bold))
					where := "用户目录"
					if cwd != "" {
						where = "用户目录与当前项目"
					}
					ui.Text(where).Style(s.FontSize(12), s.TextColor(t.TextMuted), s.Grow(1)).Tooltip(cwd)
					if l.dir != "" {
						if tab == "MCP" {
							button(t, BtnSurface, BtnSM, l.registry, func() { treeIcon(icons.Globe, 14); ui.Text("在线查找") }).Label("在线查找 MCP")
							button(t, BtnPrimary, BtnSM, func() { l.mcpEditor("", nil) }, func() { treeIcon(icons.Plus, 14); ui.Text("添加服务") }).Label("添加 MCP 服务").Disabled(l.busy.Get)
						} else {
							button(t, BtnPrimary, BtnSM, l.importSkill, func() { treeIcon(icons.FolderPlus, 14); ui.Text("导入技能") }).Label("导入技能").Disabled(l.busy.Get)
						}
					}
					button(t, BtnGhost, BtnSM, a.closeLibrary, func() { treeIcon(icons.ArrowLeft, 13); ui.Text("返回对话") }).Label("返回对话")
				})
				if l.dir == "" {
					extNote(t, "离线预览不读取或更改本机配置。")
					return
				}
				ui.Row().Style(s.Gap(7), s.Align(s.Center), s.MinWidth(0)).Children(func() {
					ui.TextInput(l.query).Placeholder("搜索名称、说明、来源或 Agent…").Label("搜索本机 "+tab).Style(formInput(t), s.Grow(1), s.MinWidth(0), s.Width(s.Px(0)))
					iconButton(t, BtnGhost, BtnIcon, icons.RefreshCw, 15, "刷新 "+tab, "重新读取本机配置", func() { l.refresh(nil, "") }).Disabled(l.busy.Get)
				})
				ui.Row().Style(s.Gap(3), s.Wrap(true), s.Align(s.Center)).Children(func() {
					usageOption(t, "全部 Agent", func() bool { return l.provider.Get() == "" }, func() { l.provider.Set("") })
					for _, ag := range data.Agents {
						usageOption(t, usageAgent(ag.ID), func() bool { return l.provider.Get() == ag.ID }, func() { l.provider.Set(ag.ID) })
					}
				})
				ui.Show(l.busy.Get, func() { ui.Text("正在读取或同步配置…").Style(formLabel(t)) })
				ui.Show(func() bool { return l.problem.Get() != "" }, func() {
					ui.Text(l.problem).Selectable().Style(s.FontSize(12), s.TextColor(t.StatusDanger), s.MinWidth(0))
				})
				ui.Show(func() bool { return l.notice.Get() != "" }, func() { ui.Text(l.notice).Style(s.FontSize(12), s.TextColor(t.StatusOk), s.MinWidth(0)) })
			})
			if l.dir == "" {
				return
			}
			type filter struct {
				query, id  string
				rev, limit int
			}
			ui.DynamicOn(func() filter {
				return filter{strings.TrimSpace(strings.ToLower(l.query.Get())), l.provider.Get(), l.revision.Get(), l.limit.Get()}
			}, func(f filter) {
				if f.rev == 0 {
					return
				}
				ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Overflow(s.Scroll)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1200), s.MarginX(s.AutoMargin), s.Padding(3, 22, 24), s.Gap(9), s.NoShrink(true)).Children(func() {
						l.rows(f.query, f.id, f.limit)
					})
				})
			})
		})
		ui.DialogFor(l.dialog, func(d *extensionDialog, panel ui.Element) {
			panel.Style(s.Width(640), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(90)), s.Padding(19), s.Gap(12), s.Radius(design.RadiusPane), s.Background(t.Surface), s.Shadow(t.ShadowFloat), s.Overflow(s.Scroll))
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.Text(d.title).Style(s.FontSize(18), s.FontWeight(s.Semibold), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(d.title)
				iconButton(t, BtnGhost, BtnIconSM, icons.X, 13, "关闭配置", "关闭", l.dismiss)
			})
			ui.Show(func() bool { return l.problem.Get() != "" && !l.busy.Get() }, func() { ui.Text(l.problem).Style(s.FontSize(12), s.TextColor(t.StatusDanger), s.MinWidth(0)) })
			d.body()
		})
		if l.dir != "" {
			l.refresh(nil, "")
		}
	})
}

func (l *extensionLibrary) refresh(change func() error, success string) {
	if l.busy.Peek() || l.dir == "" {
		return
	}
	l.busy.Set(true)
	l.problem.Set("")
	l.notice.Set("")
	pending := l.dialog.Peek()
	post := l.app.post
	go func() {
		var err error
		if change != nil {
			err = change()
		}
		if l.ctx.Err() != nil {
			return
		}
		var servers []extensions.MCPEntry
		var skills []extensions.Skill
		var warnings []string
		if l.tab == "MCP" {
			servers, warnings = extensions.ListMCP(l.dir, l.cwd)
		} else {
			skills, warnings = extensions.DiscoverSkills(l.cwd)
		}
		post(func() {
			if l.app.closed || l.ctx.Err() != nil {
				return
			}
			l.mcp, l.skills, l.warnings = servers, skills, warnings
			if l.tab == "MCP" {
				l.builtin = l.app.builtInMCPEnabled()
			}
			if err != nil {
				l.problem.Set(err.Error())
			} else {
				if change != nil {
					// A failed write leaves the reviewed selection and input
					// in place. Never dismiss an unrelated dialog opened later.
					if l.dialog.Peek() == pending {
						l.dismiss()
					}
					l.query.Set("")
					l.provider.Set("")
				}
				l.notice.Set(success)
			}
			l.busy.Set(false)
			l.app.bump(l.revision)
		})
	}()
}

func (l *extensionLibrary) dismiss() { l.dialog.Set(nil) }
func (l *extensionLibrary) modal(title string, body func()) {
	l.problem.Set("")
	l.dialog.Set(&extensionDialog{title, body})
}
func extNote(t design.Tokens, text string) {
	ui.Text(text).Style(s.MinWidth(0), s.FontSize(12), s.LineHeight(1.5), s.TextColor(t.TextSecondary), s.NoShrink(true))
}

func (l *extensionLibrary) actions(label string, variant BtnVariant, confirm func()) ui.Element {
	var action ui.Element
	ui.Row().Style(s.Justify(s.End), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
		button(l.t, BtnGhost, BtnSM, l.dismiss, func() { ui.Text("取消") }).Label("取消配置")
		action = button(l.t, variant, BtnSM, confirm, func() {
			ui.Text(func() string {
				if l.busy.Get() {
					return "处理中…"
				}
				return label
			})
		}).Label(label).Disabled(l.busy.Get).Style(s.Disabled(s.Opacity(.45)))
	})
	return action
}

func (l *extensionLibrary) save(change func() error, success string) {
	if l.busy.Peek() {
		return
	}
	l.refresh(change, success)
}

func extMatches(query, id string, agents []string, text ...string) bool {
	if id != "" && !slices.Contains(agents, id) {
		return false
	}
	if query == "" {
		return true
	}
	for _, a := range agents {
		text = append(text, usageAgent(a), a)
	}
	return strings.Contains(strings.ToLower(strings.Join(text, " ")), query)
}

func (l *extensionLibrary) rows(query, id string, limit int) {
	t := l.t
	if len(l.warnings) > 0 {
		button(t, BtnGhost, BtnXS, func() {
			l.modal("发现配置问题", func() {
				for _, w := range l.warnings {
					extNote(t, w)
				}
			})
		}, func() {
			treeIcon(icons.AlertCircle, 13)
			ui.Text(fmt.Sprintf("有 %d 条读取提示，查看详情", len(l.warnings)))
		}).Label("查看读取提示")
	}
	if l.tab == "MCP" && id == "" && (query == "" || strings.Contains("myade subagent 设计画布 子代理", query)) {
		l.builtins()
	}
	shown := 0
	for _, managed := range []bool{true, false} {
		var rows []func()
		for _, e := range l.mcp {
			if managed != e.Native && extMatches(query, id, e.Agents, e.Name, e.Type, e.Command, e.URL, e.Source, e.Project) {
				rows = append(rows, func() { l.mcpRow(e) })
			}
		}
		for _, skill := range l.skills {
			if managed == (skill.Scope == "myade") && extMatches(query, id, skill.Agents, skill.Name, skill.Description, skill.Path) {
				rows = append(rows, func() { l.skillRow(skill) })
			}
		}
		if len(rows) == 0 {
			continue
		}
		if shown < limit {
			heading := "Agent 原生配置"
			if managed {
				heading = "MYade 管理"
			}
			ui.Text(fmt.Sprintf("%s · %d", heading, len(rows))).Style(formLabel(t), s.MarginTop(5))
			for _, row := range rows[:min(limit-shown, len(rows))] {
				row()
			}
		}
		shown += len(rows)
	}
	if shown == 0 {
		note := "没有匹配的条目，试试其他关键词或 Agent。"
		if query == "" && id == "" {
			note = "还没有外部服务。可添加本地命令、远程地址或粘贴 MCP 配置。"
			if l.tab == "Skills" {
				note = "还没有本机技能。导入含 SKILL.md 的目录，然后选择目标 Agent。"
			}
		}
		ui.Column().Style(usageSurface(t), s.Width(s.Fill), s.Align(s.Center), s.Padding(24)).Children(func() { treeIcon(icons.Search, 18); extNote(t, note) })
	}
	if shown > limit {
		button(t, BtnSoft, BtnSM, func() { l.limit.Set(limit + 40) }, func() { ui.Text(fmt.Sprintf("再显示 %d 项", min(40, shown-limit))) }).Label("加载更多")
	}
}

func (l *extensionLibrary) row(icon *ui.SVG, name, hint, scope string, ids []string, actions func()) {
	t := l.t
	ui.Row().Style(usageSurface(t), s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.Width(36), s.Height(36), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(t.AccentSoft), s.TextColor(t.Accent), s.NoShrink(true)).Children(func() { treeIcon(icon, 18) })
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.MinWidth(0), s.Gap(7)).Children(func() {
				ui.Text(name).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.MinWidth(0), s.SingleLine(true)).Tooltip(name)
				if scope != "" {
					badge(t, "", func() { ui.Text(scope) })
				}
			})
			if hint != "" {
				ui.Text(hint).Tooltip(hint).Style(s.FontSize(12), s.TextColor(t.TextMuted), s.SingleLine(true), s.MinWidth(0))
			}
			if len(ids) > 0 {
				ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(5)).Children(func() {
					for _, ag := range data.Agents {
						if slices.Contains(ids, ag.ID) {
							agentIcon(ag.Icon, ag.Color, 17).Tooltip(ag.Name)
						}
					}
				})
			}
		})
		ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(actions)
	})
}

func (l *extensionLibrary) targetPicker(selected *ui.Set[string], allow func(string) bool) {
	ui.Row().Style(s.Wrap(true), s.Gap(5), s.NoShrink(true)).Children(func() {
		for _, a := range data.Agents {
			if !allow(a.ID) {
				ui.Text(a.ShortName+" · 不可用").Style(s.Padding(7, 8), s.FontSize(11), s.TextColor(l.t.TextMuted))
				continue
			}
			usageOption(l.t, a.ShortName, func() bool { return selected.Has(a.ID) }, func() { selected.Toggle(a.ID) })
		}
	})
}

func (l *extensionLibrary) scopePicker(scope *ui.Signal[string]) {
	ui.Row().Style(s.Wrap(true), s.Gap(3), s.NoShrink(true)).Children(func() {
		usageOption(l.t, "全局", func() bool { return scope.Get() == "" }, func() { scope.Set("") })
		if l.cwd != "" {
			usageOption(l.t, "仅当前项目", func() bool { return scope.Get() == l.cwd }, func() { scope.Set(l.cwd) })
			ui.Text(l.cwd).Style(s.MinWidth(0), s.FontSize(11), s.SingleLine(true), s.TextColor(l.t.TextMuted)).Tooltip(l.cwd)
		}
	})
}
