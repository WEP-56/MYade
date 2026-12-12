package app

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
)

// Breakpoints are measured inside the composer, after side panels and padding.
const (
	composerRingWidth            = 300
	composerPermissionWidth      = 360
	composerPermissionLabelWidth = 440
	composerFullLabelWidth       = 520
)

type composerConfig struct {
	agent, model, effort string
	permission           data.PermissionMode
}

// currentComposerConfig reads either the new-session draft or the saved session.
func (a *App) currentComposerConfig() composerConfig {
	if c := a.activeConversation(); c != nil {
		return composerConfig{c.AgentID, c.Model, c.Effort, c.PermissionMode}
	}
	return composerConfig{a.draftAgent.Get(), a.draftModel.Get(), a.draftEffort.Get(), a.permission.Get()}
}

func (a *App) composerHasPermissions() bool {
	return a.host == nil || len(a.providers[a.currentComposerConfig().agent].Permissions) > 0
}

func (a *App) composerPermissions() []choice {
	if a.host == nil {
		return permissionChoices
	}
	var out []choice
	for _, p := range a.providers[a.currentComposerConfig().agent].Permissions {
		opt := permissionOptions[p]
		out = append(out, opt)
	}
	return out
}

var permissionOptions = map[agent.Permission]choice{
	agent.PermissionAsk:    {string(data.PermissionSupervised), "请求批准"},
	agent.PermissionReview: {string(data.PermissionReview), "帮我批准"},
	agent.PermissionFull:   {string(data.PermissionAuto), "完全访问"},
	agent.PermissionPlan:   {string(data.PermissionPlan), "仅规划"},
}

func permissionValue(mode data.PermissionMode) agent.Permission {
	for value, opt := range permissionOptions {
		if opt.id == string(mode) {
			return value
		}
	}
	return agent.PermissionAsk
}

func (a *App) chooseComposerPermission(mode data.PermissionMode) {
	if a.host == nil || mode != data.PermissionAuto || a.currentComposerConfig().permission == mode {
		a.setComposerPermission(mode)
		return
	}
	id, project, provider := a.activeConv.Peek(), a.activeProjectID(), a.currentComposerConfig().agent
	a.confirmAccess = func() {
		if id == a.activeConv.Peek() && project == a.activeProjectID() && a.currentComposerConfig().agent == provider {
			a.setComposerPermission(mode)
		}
	}
	a.fullAccessOpen.Set(true)
}

func (a *App) setComposerPermission(mode data.PermissionMode) {
	if c := a.activeConversation(); c != nil {
		if !c.Archived && c.PermissionMode != mode {
			a.mutateConv(c.ID, func(c *data.Conversation) { c.PermissionMode = mode })
		}
		return
	}
	a.permission.Set(mode)
}

func (a *App) composerModelChoices() []choice {
	if a.host != nil {
		return a.liveModelChoices()
	}
	return modelChoices(a.currentComposerConfig().agent)
}

func (a *App) composerEffortChoices() []choice {
	if a.host != nil {
		return a.liveEffortChoices()
	}
	return effortChoices
}

func (a *App) setComposerModel(value string) {
	validEffort := func(id string) bool {
		return slices.ContainsFunc(a.composerEffortChoices(), func(item choice) bool { return item.id == id })
	}
	if c := a.activeConversation(); c != nil {
		if !c.Archived && c.Model != value {
			a.mutateConv(c.ID, func(c *data.Conversation) {
				c.Model = value
				if a.host != nil && !validEffort(c.Effort) {
					c.Effort = "default"
				}
			})
		}
		return
	}
	a.draftModel.Set(value)
	if a.host != nil && !validEffort(a.draftEffort.Peek()) {
		a.draftEffort.Set("default")
	}
}

func (a *App) setComposerEffort(value string) {
	if c := a.activeConversation(); c != nil {
		if !c.Archived && c.Effort != value {
			a.mutateConv(c.ID, func(c *data.Conversation) { c.Effort = value })
		}
		return
	}
	a.draftEffort.Set(value)
}

func (a *App) composerToolbar(t design.Tokens) {
	row := ui.Row().Label("聊天工具栏").Style(s.Width(s.Fill), s.Height(32), s.NoShrink(true), s.Gap(4), s.Align(s.Center))
	size := row.Size()
	row.Children(func() {
		if a.host == nil {
			attachments := ui.MenuBase(ui.NewSignal(false))
			attachments.Trigger.Style(pickerStyle(t), s.Width(29), s.Padding(0), s.NoShrink(true), s.Justify(s.Center)).Label("添加附件").Tooltip("添加附件").Children(func() { treeIcon(icons.Plus, 16) })
			attachments.Popup(func(panel ui.Element) {
				panel.Style(menuStyle(t), s.Width(180))
				menuAction(t, attachments, icons.Paperclip, "选择本地文件", a.attachLocalFiles)
				menuAction(t, attachments, icons.PenTool, "引用设计画布", a.attachCanvas)
			}, ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 6})
		}
		a.modelPicker(t, size)
		ui.Show(func() bool { return a.composerHasPermissions() && size.Get().Width >= composerPermissionWidth }, func() {
			a.permissionPicker(t, func() bool { return size.Get().Width >= composerPermissionLabelWidth })
		})
		ui.Spacer().Style(s.MinWidth(0))
		ui.Show(func() bool { return size.Get().Width >= composerRingWidth }, func() { a.contextMeter(t) })
		a.composerSend(t)
	})
}

func (a *App) permissionPicker(t design.Tokens, showLabel func() bool) {
	menu := ui.MenuBase(ui.NewSignal(false))
	menu.Trigger.Style(pickerStyle(t), s.NoShrink(true)).Label("选择权限").Tooltip(func() string {
		return "权限 · " + choiceName(a.composerPermissions(), string(a.currentComposerConfig().permission))
	}).Children(func() {
		treeIcon(icons.ShieldCheck, 14)
		ui.Show(showLabel, func() {
			ui.Text(func() string {
				return choiceName(a.composerPermissions(), string(a.currentComposerConfig().permission))
			})
			treeIcon(icons.ChevronDown, 10)
		})
	})
	menu.Popup(func(panel ui.Element) {
		panel.Style(menuStyle(t), s.Width(162))
		ui.For(a.composerPermissions, func(item choice) string { return item.id }, func(item choice) {
			selected := func() bool { return a.currentComposerConfig().permission == data.PermissionMode(item.id) }
			pickerItem(t, menu, item.name, item.name, selected, func() { a.chooseComposerPermission(data.PermissionMode(item.id)) }, false)
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 6})
}

func (a *App) modelPicker(t design.Tokens, size ui.Reader[ui.Size]) {
	open := ui.NewSignal(false)
	menu := ui.MenuBase(open)
	if a.host != nil {
		ui.Watch(func() bool { return open.Get() }, func(show, _ bool) {
			if show {
				a.probeModels(false)
			}
		})
	}
	agentID := ui.NewMemo(func() string { return a.currentComposerConfig().agent })
	menu.Trigger.Style(pickerStyle(t), s.MinWidth(0), s.Justify(s.Start), s.Background(t.Sunken), s.Radius(999)).Label("选择 Agent、模型与思考强度").Tooltip(func() string {
		cfg := a.currentComposerConfig()
		ag := a.agent(cfg.agent)
		if ag == nil {
			return "选择 Agent、模型与思考强度"
		}
		return ag.Name + " · " + choiceName(a.composerModelChoices(), cfg.model) + " · 思考 " + choiceName(a.composerEffortChoices(), cfg.effort)
	}).Children(func() {
		ui.Dynamic(func() {
			if ag := a.agent(agentID.Get()); ag != nil {
				agentIcon(ag.Icon, ag.Color, 18)
			}
		})
		ui.Text(func() string {
			cfg := a.currentComposerConfig()
			name := choiceName(a.composerModelChoices(), cfg.model)
			ag := a.agent(cfg.agent)
			if ag == nil {
				return name
			}
			if cfg.model == "default" {
				return ag.ShortName + " 默认"
			}
			if size.Get().Width >= composerFullLabelWidth {
				return ag.ShortName + " · " + name
			}
			return name
		}).Style(s.MinWidth(0), s.SingleLine(true))
		ui.Show(func() bool { return size.Get().Width >= composerFullLabelWidth }, func() {
			ui.Text(func() string {
				return "· 思考 " + choiceName(a.composerEffortChoices(), a.currentComposerConfig().effort)
			}).Style(s.TextColor(t.TextMuted), s.NoShrink(true))
		})
		ui.Icon(icons.ChevronDown).Style(s.Width(10), s.Height(10), s.NoShrink(true))
	})
	menu.Popup(func(panel ui.Element) {
		window := ui.Current().Size()
		panel.Style(menuStyle(t), s.Padding(8), s.Gap(8), s.Width(func() float32 { return min(556, max(424, size.Get().Width), window.Get().Width-32) }))
		query := ui.NewSignal("")
		ui.TextInput(query).Placeholder("搜索模型…").AutoFocus().Label("搜索模型").Style(s.Width(s.Fill), s.Height(32), s.Padding(0, 9), s.Radius(7), s.Background(t.Sunken), s.TextColor(t.TextPrimary), s.FontSize(12))
		ui.Row().Style(s.Width(s.Fill), s.Height(173), s.Align(s.Stretch), s.Gap(6)).Children(func() {
			ui.Column().Style(s.Width(s.Percent(29)), s.MinWidth(0), s.Gap(3)).Children(func() {
				pickerHeading(t, "Agent 类型")
				ui.For(a.enabledAgents, func(ag data.Agent) string { return ag.ID }, func(ag data.Agent) {
					selected := func() bool { return agentID.Get() == ag.ID }
					menu.Item().KeepOpen().Checked(selected).Disabled(func() bool { c := a.activeConversation(); return c != nil && c.AgentID != ag.ID }).Style(pickerRowStyle(t), s.When(selected, s.Background(t.AccentSoft), s.TextColor(t.Accent)), s.Disabled(s.Opacity(.4))).Label("选择 Agent：" + ag.Name).Tooltip(func() string {
						if c := a.activeConversation(); c != nil && c.AgentID != ag.ID {
							return "已有会话的 Agent 已锁定"
						}
						return ag.Name
					}).OnClick(func() {
						if a.activeConv.Peek() == "" {
							a.changeDraftAgent(ag.ID)
						}
					}).Children(func() {
						agentIcon(ag.Icon, ag.Color, 18)
						ui.Text(ag.ShortName).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
						ui.Show(selected, func() { treeIcon(icons.Check, 12) })
					})
				})
				ui.Show(func() bool { return a.activeConv.Get() != "" }, func() {
					ui.Text("当前会话已锁定").Style(s.FontSize(10.5), s.TextColor(t.TextMuted), s.Padding(4, 8))
				})
			})
			pickerDivider(t)
			ui.Column().Style(s.Width(s.Percent(37)), s.MinWidth(0), s.Gap(3)).Children(func() {
				pickerHeading(t, "模型")
				if a.host != nil {
					ui.Show(func() bool {
						return a.providers[agentID.Get()].Catalog && (a.modelProbe().loading || a.liveCatalog() == nil)
					}, func() {
						ui.Text(func() string {
							probe := a.modelProbe()
							if probe.loading {
								return "正在读取模型…"
							}
							if probe.problem != "" {
								return "未能读取模型，重新打开可重试"
							}
							return "正在准备读取模型…"
						}).Tooltip(func() string { return a.modelProbe().problem }).Style(s.FontSize(10.5), s.TextColor(t.TextMuted), s.Padding(0, 8), s.MinWidth(0))
					})
				}
				choices := ui.NewMemoFunc(func() []choice {
					needle := strings.ToLower(strings.TrimSpace(query.Get()))
					var matches []choice
					for _, item := range a.composerModelChoices() {
						if strings.Contains(strings.ToLower(item.name+" "+item.id), needle) {
							matches = append(matches, item)
						}
					}
					return matches
				}, slices.Equal)
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Scroll), s.Gap(3)).Children(func() {
					ui.For(choices.Get, func(item choice) string { return item.id }, func(item choice) {
						pickerItem(t, menu, item.name, item.name, func() bool { return a.currentComposerConfig().model == item.id }, func() { a.setComposerModel(item.id) }, true)
					})
					ui.Show(func() bool { return len(choices.Get()) == 0 }, func() { ui.Text("没有匹配的模型").Style(s.FontSize(11), s.TextColor(t.TextMuted), s.Padding(8)) })
				})
			})
			pickerDivider(t)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				pickerHeading(t, "思考强度")
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Scroll), s.Gap(3)).Children(func() {
					ui.For(a.composerEffortChoices, func(item choice) string { return item.id }, func(item choice) {
						pickerItem(t, menu, "思考强度："+item.name, item.name, func() bool { return a.currentComposerConfig().effort == item.id }, func() { a.setComposerEffort(item.id) }, true)
					})
				})
			})
		})
		ui.Show(func() bool { return a.composerHasPermissions() && size.Get().Width < composerPermissionWidth }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(34), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("权限").Style(s.FontSize(11), s.TextColor(t.TextMuted), s.Padding(0, 8))
				a.permissionPicker(t, func() bool { return true })
			})
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 8})
}

func pickerItem(t design.Tokens, menu *ui.MenuParts, label, text string, selected func() bool, choose func(), keepOpen bool) {
	item := menu.Item().Checked(selected).Style(pickerRowStyle(t), s.When(selected, s.Background(t.AccentSoft), s.TextColor(t.Accent))).Label(label).OnClick(choose)
	if keepOpen {
		item.KeepOpen()
	}
	item.Children(func() {
		ui.Text(text).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		ui.Show(selected, func() { treeIcon(icons.Check, 12) })
	})
}

func pickerDivider(t design.Tokens) {
	ui.Box().Style(s.Width(1), s.NoShrink(true), s.Background(t.SurfaceHover))
}

func pickerHeading(t design.Tokens, text string) {
	ui.Text(text).Style(s.FontSize(10.5), s.TextColor(t.TextMuted), s.Padding(3, 8, 6))
}

func pickerRowStyle(t design.Tokens) s.Attr {
	return s.Of(treeRowStyle(t, 32, 8), s.FontSize(12), s.NoShrink(true), s.Focused(s.Background(t.SurfaceHover)))
}

func (a *App) contextMeter(t design.Tokens) {
	open := ui.NewSignal(false)
	usage := func() agent.Usage { a.convRev.Get(); return a.usage[a.activeConv.Get()] }
	summary := func() string {
		u := usage()
		if u.ContextWindow > 0 {
			return fmt.Sprintf("%d / %d tokens · %.1f%%", u.ContextUsed, u.ContextWindow, 100*float64(u.ContextUsed)/float64(u.ContextWindow))
		}
		if u.ContextUsed > 0 {
			return fmt.Sprintf("已使用 %d tokens", u.ContextUsed)
		}
		return "暂无统计"
	}
	anchor := ui.ButtonBase().Style(pickerStyle(t), s.Width(29), s.Padding(0), s.NoShrink(true), s.Justify(s.Center)).Label("上下文用量").Tooltip(func() string { return "上下文 · " + summary() }).OnClick(func() { open.Update(func(v bool) bool { return !v }) }).Children(func() {
		ui.Box().Style(s.Width(15), s.Height(15), s.Radius(999), s.BorderWidth(2), s.BorderColor(t.TextMuted.Alpha(.45)))
	})
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		panel.Style(menuStyle(t), s.Width(220), s.Padding(14), s.Gap(7))
		ui.Text("上下文窗口").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary))
		ui.Text(summary).Style(s.FontSize(12), s.TextColor(t.TextSecondary))
		ui.Show(func() bool { return usage().Total > 0 }, func() {
			ui.Text(func() string { return fmt.Sprintf("会话累计 %d tokens", usage().Total) }).Style(s.FontSize(11), s.TextColor(t.TextMuted))
		})
		if a.host == nil {
			ui.Text("连接 Agent 后显示上下文用量。\n当前会话仅保存在本地。").Style(s.FontSize(11), s.TextColor(t.TextMuted))
		}
	}, ui.Placement{Side: ui.SideTop, Align: s.End, Offset: 8})
}

func (a *App) composerCanSteer() bool {
	if a.host != nil {
		return false
	}
	return strings.TrimSpace(a.draft.Get()) != "" && len(a.attachmentList()) == 0
}

func (a *App) composerIntent(t design.Tokens) {
	ui.Show(func() bool { return a.editMessage.Get() != "" }, func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(3, 7), s.Background(t.AccentSoft), s.Radius(7)).Children(func() {
			ui.Text("正在编辑 · 重发后替换上一轮").Style(s.FontSize(11), s.TextColor(t.Accent), s.Grow(1), s.MinWidth(0))
			iconButton(t, BtnGhost, BtnIconSM, icons.X, 13, "取消重编", "取消重编", func() { a.clearDraft(); a.composerInput.Focus() })
		})
	})
	ui.Show(func() bool { return a.runningTurn() != nil }, func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(3, 7), s.Height(32), s.Background(t.Sunken), s.Radius(7)).Children(func() {
			ui.Text(func() string {
				if a.host != nil {
					return "Agent 正在工作 · 可停止本轮"
				}
				if len(a.attachmentList()) > 0 {
					return "调整方向只支持文字；附件保留在草稿中"
				}
				return "调整方向 · 补充内容会发给当前回合"
			}).Style(s.FontSize(11), s.TextColor(t.TextSecondary), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			ui.Show(a.composerCanSteer, func() {
				iconButton(t, BtnGhost, BtnIconSM, icons.Square, 13, "停止本轮", "停止本轮", a.stopTurn)
			})
		})
	})
}

func (a *App) composerSend(t design.Tokens) {
	stopping := func() bool { return a.runningTurn() != nil && !a.composerCanSteer() }
	button(t, BtnPrimary, BtnIcon, func() {
		if stopping() {
			a.stopTurn()
			return
		}
		a.submit()
	}, func() {
		ui.Show(stopping, func() { treeIcon(icons.Square, 13) }, func() { treeIcon(icons.ArrowUp, 16) })
	}).Label(func() string {
		switch {
		case a.activeConv.Get() == "":
			return "创建会话"
		case stopping():
			return "停止本轮"
		case a.runningTurn() != nil:
			return "调整本轮方向"
		case a.editMessage.Get() != "":
			return "重发消息"
		case a.timelinePreview:
			return "发送演练消息"
		case a.host != nil:
			return "发送消息"
		default:
			return "保存消息"
		}
	}).Tooltip(func() string {
		switch {
		case a.activeConv.Get() == "":
			return "创建本地会话 · Enter 确认"
		case stopping():
			return "停止本轮"
		case a.runningTurn() != nil:
			return "Enter 调整本轮方向 · Shift+Enter 换行"
		default:
			return "Enter 提交 · Shift+Enter 换行"
		}
	}).Disabled(func() bool {
		if a.activeConv.Get() == "" {
			return !a.canCreateSession()
		}
		if a.runningTurn() != nil {
			return false
		}
		return a.historyOnly(a.activeConversation()) || (strings.TrimSpace(a.draft.Get()) == "" && len(a.attachmentList()) == 0)
	}).Style(s.NoShrink(true), s.Radius(999), s.Disabled(s.Opacity(.5)))
}
