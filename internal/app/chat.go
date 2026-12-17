package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
	"myade/internal/scenes"
	"slices"
	"strings"
	"time"
)

type choice struct{ id, name string }

var effortChoices = []choice{{"default", "默认"}, {"low", "低"}, {"medium", "中"}, {"high", "高"}}
var permissionChoices = []choice{{string(data.PermissionSupervised), "默认审批"}, {string(data.PermissionPlan), "仅规划"}, {string(data.PermissionAuto), "完全访问"}}

func modelChoices(id string) []choice {
	models := []choice{{"default", "Agent 默认"}}
	switch id {
	case "codex":
		models = append(models, choice{"codex-family", "Codex 系列"}, choice{"general-family", "通用系列"})
	case "claude-code":
		models = append(models, choice{"sonnet", "Sonnet"}, choice{"opus", "Opus"}, choice{"haiku", "Haiku"})
	}
	return models
}
func choiceName(choices []choice, id string) string {
	for _, x := range choices {
		if x.id == id {
			return x.name
		}
	}
	if len(choices) == 0 {
		return ""
	}
	return choices[0].name
}

func (a *App) chat(t design.Tokens) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.MinWidth(0), s.Background(t.PaneMain), s.Radius(design.RadiusPane), s.Overflow(s.Clip)).Children(func() {
		ui.Row().Style(s.Height(50), s.NoShrink(true), s.Padding(0, 16), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Gap(2), s.MinWidth(0), s.Grow(1)).Children(func() {
				ui.Text(func() string {
					if c := a.activeConversation(); c != nil {
						return c.Title
					}
					return "新建会话"
				}).Style(s.FontWeight(s.Semibold), s.FontSize(13), s.TextColor(t.TextPrimary), s.SingleLine(true))
				ui.Show(func() bool { return a.activeConv.Get() != "" }, func() {
					ui.Text(func() string { return a.activeProject().Name }).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true))
				})
			})
			a.chatToolbar(t)
		})
		if a.timelinePreview {
			a.timelinePreviewBar(t)
		}
		ui.Show(func() bool { return a.activeConv.Get() == "" }, func() { a.welcome(t) }, func() { a.sessionBody(t) })
		ui.Show(func() bool { return !a.viewingChatImage() }, func() { a.composer(t) })
	})
}

func (a *App) welcome(t design.Tokens) {
	body := ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(16), s.Overflow(s.Clip))
	id := scenes.Select(a.appearance.Peek().Scene, time.Now(), t.IsDark)
	show := id != "" && sceneBackdrop(body, t, id, false, func() bool { return !a.settingsOpen.Get() })
	body.Children(func() {
		if show {
			ui.Box().Style(s.Height(func() float32 { r := body.Size().Get(); return max(0, sceneWidth(r.Width, r.Height)*.48-22) }))
		} else {
			ui.Box().Style(s.Width(50), s.Height(50), s.Radius(15), s.Background(t.AccentSoft), s.TextColor(t.Accent), s.Align(s.Center), s.Justify(s.Center)).Children(func() { treeIcon(icons.SquareTerminal, 24) })
		}
		ui.Text("我们要构建什么？").Style(s.TextColor(t.TextPrimary), s.FontSize(27), s.FontWeight(s.Semibold))
		ui.Text("选择工作区和 Agent，开始一段新会话。").Style(s.TextColor(t.TextSecondary), s.FontSize(13))
	})
}
func (a *App) composer(t design.Tokens) {
	motion := a.voice.motion()
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(700), s.MarginX(s.AutoMargin), s.Padding(0, 16, 22), s.NoShrink(true)).Children(func() {
		ui.Show(func() bool { return a.activeConv.Get() == "" }, func() {
			ui.Row().Disabled(a.voice.held).DimDisabled(false).Style(s.Opacity(motion.content), s.MarginX(10), s.MarginBottom(4), s.Padding(4, 9), s.MinHeight(36), s.Align(s.Center), s.Gap(8), s.Background(t.Sunken), s.Radius(design.RadiusControl)).Children(func() {
				a.workspacePicker(t)
				ui.Text(func() string { return a.projectByID(a.draftProject.Get()).Path }).Style(s.SingleLine(true), s.FontSize(11), s.TextColor(t.TextMuted), s.MinWidth(0), s.Grow(1))
			})
		})
		a.composerCard(t, motion, func() {
			ui.Show(func() bool { c := a.activeConversation(); return c != nil && c.Archived }, func() {
				ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text("此会话已归档。恢复后可继续记录内容。").Style(s.FontSize(12), s.TextColor(t.TextSecondary), s.Grow(1), s.MinWidth(0))
					button(t, BtnSoft, BtnSM, func() { a.archiveConversation(a.activeConv.Peek(), false) }, func() { ui.Text("恢复会话") }).Label("恢复当前会话")
				})
			}, func() {
				if a.host != nil {
					ui.Show(a.composerUnavailable, func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(2, 6)).Children(func() {
							ui.Text(func() string {
								if a.runningTurn() != nil {
									return "此 Agent 已停用，本轮仍会完成"
								}
								if len(a.enabledAgents()) == 0 {
									return "启用 Agent 后即可发送消息"
								}
								return "此 Agent 已停用，请切换或重新启用"
							}).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11.5), s.TextColor(t.TextSecondary))
							button(t, BtnSoft, BtnXS, a.openAgentSettings, func() { ui.Text("管理 Agent") }).Label("管理 Agent")
						})
					})
					ui.Show(a.handoffPending, func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(3, 7), s.Background(t.AccentSoft), s.Radius(7)).Children(func() {
							ui.Text(func() string {
								c := a.activeConversation()
								if c == nil {
									return ""
								}
								target := a.agentName(a.currentComposerConfig().agent)
								if a.runningTurn() != nil {
									if a.runningTurn().Stopping {
										return "正在停止交接…"
									}
									return "正在连接 " + target + "…"
								}
								if a.waitingForModels() {
									return "正在读取 " + target + " 的模型…"
								}
								if a.composerUnavailable() {
									return "待交接给 " + target + "，暂不能发送"
								}
								return "发送时交给 " + target + "，并附上近期对话和工具摘要"
							}).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11.5), s.TextColor(t.Accent))
							button(t, BtnGhost, BtnSM, func() {
								if c := a.activeConversation(); c != nil {
									a.chooseAgent(c.AgentID)
								}
							}, func() { ui.Text("取消交接") }).Label("取消交接").Disabled(a.settingsLocked)
						})
					})
				}
				a.queueBar(t)
				a.editBanner(t)
				a.attachmentTiles(t)
				var editor *ui.TextAreaElement
				slashKey := a.commandSuggestions(t, func() *ui.TextAreaElement { return editor })
				mentionKey, observeCaret := a.mentionSuggestions(t, func() *ui.TextAreaElement { return editor })
				// Let the native editor measure wrapped rows and scroll the caret
				// past the cap. The toolbar stays pinned to the bottom of the chat.
				window := ui.Current().Size()
				editor = ui.TextArea(a.draft).Lines(1, 12).OnPaste(a.pasteAttachments)
				editor.ObserveInput(observeCaret)
				a.voice.editor = editor
				ui.Watch(editor.Composing, func(active, _ bool) {
					if x := a.voice.take; x != nil && x.editor == editor {
						x.send = false
						if !active && a.voice.pending.Peek() {
							// Wait for the subsequent text-commit event to land.
							a.post(func() {
								if !a.closed && a.voice.take == x {
									a.refreshVoice()
								}
							})
						}
					}
				})
				ui.OnCleanup(func() {
					if a.voice.editor == editor {
						a.voice.editor = nil
						a.cancelVoice()
					}
				})
				editor.Placeholder(func() string {
					if a.voice.pending.Get() {
						return "正在本地转写… 按 Esc 取消"
					}
					if a.composerUnavailable() {
						return "可以先写草稿…"
					}
					if a.runningTurn() != nil {
						if a.pendingPrompt() != nil {
							return "可继续写草稿，待发消息不会被覆盖…"
						}
						return "按 Enter 加入待发，再选择发送时机…"
					}
					if ag := a.agent(a.currentComposerConfig().agent); ag != nil {
						return "给 " + ag.Name + " 留个话…"
					}
					return "说说你想做什么…"
				}).OnTextKey(func(k ui.TextKey) bool {
					if slashKey(k) || mentionKey(k) {
						return true
					}
					if k.Key == ui.KeyEnter && k.Mods&ui.Shift == 0 {
						a.submit()
						return true
					}
					return false
				}).Label("会话内容").Ref(&a.composerInput).Style(s.Width(s.Fill), s.MinWidth(0), s.MinHeight(56),
					s.MaxHeight(func() float32 { return max(56, window.Get().Height/3) }),
					s.Padding(3, 4), s.BorderWidth(0), s.Background(s.Transparent), s.FontSize(13.5), s.TextColor(t.TextPrimary), s.PlaceholderColor(t.TextMuted))
				a.composerToolbar(t)
			})
		})
		if a.host == nil {
			caption := "本地原型 · 不会连接或启动 Agent"
			if a.timelinePreview {
				caption = "离线演练 · 不会执行操作或发送消息"
			}
			ui.Text(caption).Style(s.AlignSelf(s.Center), s.MarginTop(9), s.FontSize(11), s.TextColor(t.TextMuted))
		}
	})
}

func (a *App) workspacePicker(t design.Tokens) {
	a.projectPicker(t, a.draftProject.Get, true, func(id string) {
		if a.host != nil && a.draftProject.Peek() != id {
			a.permission.Set(data.PermissionSupervised)
		}
		a.chooseAttachmentProject(id)
	})
}

// A design can be brought to the front without retargeting the chat draft.
func (a *App) projectPicker(t design.Tokens, projectID func() string, composer bool, selectProject func(string)) {
	side := ui.SideTop
	if !composer {
		side = ui.SideBottom
	}
	open := a.composerPopup()
	anchor := ui.ButtonBase().Style(pickerStyle(t), s.MaxWidth(205), s.NoShrink(true)).Label("选择工作区").Tooltip(func() string {
		if p := a.projectByID(projectID()); p.ID != "" {
			return p.Path
		}
		return "选择工作区"
	}).OnClick(func() { open.Update(func(v bool) bool { return !v }) }).Children(func() {
		treeIcon(icons.Folder, 14)
		ui.Text(func() string {
			if p := a.projectByID(projectID()); p.ID != "" {
				return p.Name
			}
			return "选择工作区"
		}).Style(s.SingleLine(true), s.MinWidth(0))
		treeIcon(icons.ChevronDown, 11)
	})
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		panel.Style(menuStyle(t), s.Width(286), s.Gap(5))
		q := ui.NewSignal("")
		ui.TextInput(q).Placeholder("搜索项目名称或路径").Label("搜索工作区").AutoFocus().Style(s.Width(s.Fill), s.Height(32), s.Padding(0, 9), s.FontSize(12), s.Background(t.Sunken), s.TextColor(t.TextPrimary), s.Radius(7))
		rows := ui.NewMemoFunc(func() []data.Project {
			needle := strings.ToLower(strings.TrimSpace(q.Get()))
			var out []data.Project
			for _, p := range a.projectList() {
				if strings.Contains(strings.ToLower(p.Name+" "+p.Path), needle) {
					out = append(out, p)
				}
			}
			return out
		}, slices.Equal)
		ui.Column().Style(s.MaxHeight(202), s.Width(s.Fill), s.Overflow(s.Scroll)).Children(func() {
			ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
				ui.Text(func() string {
					if len(a.projectList()) == 0 {
						return "还没有添加工作区"
					}
					return "没有匹配的工作区"
				}).Style(s.Padding(7, 9), s.FontSize(12), s.TextColor(t.TextMuted))
			})
			ui.ForStore(rows.Get, func(p data.Project) string { return p.ID }, func(p *ui.Store[data.Project]) {
				id := p.Peek().ID
				ui.ButtonBase().Style(treeRowStyle(t, 32, 9)).Label(func() string { return "选择：" + p.Get().Name }).Tooltip(func() string { return p.Get().Path }).OnClick(func() {
					selectProject(id)
					open.Set(false)
				}).Children(func() {
					treeIcon(icons.Folder, 14)
					ui.Text(func() string { return p.Get().Name }).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
					ui.Show(func() bool { return projectID() == id }, func() { treeIcon(icons.Check, 13) })
				})
			})
		})
		if composer && (a.drafts["new:"] != "" || len(a.attachmentDrafts["new:"]) > 0) {
			ui.ButtonBase().Style(treeRowStyle(t, 32, 9)).Label("未选工作区的草稿").OnClick(func() {
				a.permission.Set(data.PermissionSupervised)
				a.chooseAttachmentProject("")
				open.Set(false)
			}).Children(func() { treeIcon(icons.Pencil, 14); ui.Text("未选工作区的草稿") })
		}
		ui.ButtonBase().Style(treeRowStyle(t, 33, 9), s.TextColor(t.Accent)).Label("添加本地项目").OnClick(func() { open.Set(false); a.openProjectDialog() }).Children(func() { treeIcon(icons.FolderPlus, 15); ui.Text("添加本地项目") })
	}, ui.Placement{Side: side, Align: s.Start, Offset: 6})
}

func pickerStyle(t design.Tokens) s.Attr {
	return s.Of(s.Height(29), s.Padding(0, 8), s.Gap(5), s.Align(s.Center), s.Radius(7), s.FontSize(11.5), s.TextColor(t.TextPrimary), s.Hover(s.Background(t.SurfaceHover)), s.FocusVisible(s.BorderWidth(1), s.BorderColor(t.Accent)), s.Cursor(s.CursorPointer))
}
