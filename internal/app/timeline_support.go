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

func workRunning(status string) bool {
	switch status {
	case "running", "inProgress", "in_progress", "pending":
		return true
	}
	return false
}

func isWork(e data.TimelineEntry) bool {
	return e.Kind == data.EntryActivity && e.Activity != data.ActivityPlan
}

func timelineWork(t design.Tokens, row *ui.Store[timelineRow], target func() string, isTarget func() bool, anchor func(ui.Element, string)) {
	open := ui.NewSignal(false)
	live := func() bool {
		return len(row.Get().entries) > 0 && slices.ContainsFunc(row.Get().entries, func(e data.TimelineEntry) bool { return workRunning(e.ActivityStatus) })
	}
	label := func() string { return activitySummary(row.Get().entries) }

	ui.Watch(isTarget, func(next, _ bool) {
		if next {
			open.Set(true)
		}
	})
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(4)).Children(func() {
		ui.ButtonBase().Label(func() string {
			if open.Get() {
				return "收起活动：" + label()
			}
			return "展开活动：" + label()
		}).OnClick(func() { open.Set(!open.Peek()) }).Style(s.Width(s.Fill), s.Padding(4, 7), s.Gap(8), s.Align(s.Center), s.Radius(8), s.Hover(s.Background(t.SurfaceHover)), s.TextColor(t.TextSecondary)).Children(func() {
			ui.Show(live, func() {
				kind := row.Peek().entries[0].Activity
				ui.DynamicOn(func() data.ActivityKind {
					for _, entry := range row.Get().entries {
						if workRunning(entry.ActivityStatus) {
							return entry.Activity
						}
					}
					return kind
				}, func(kind data.ActivityKind) { phaseDots(t, kind) })
			}, func() {
				ui.DynamicOn(func() data.ActivityKind { return row.Get().entries[0].Activity }, func(kind data.ActivityKind) { treeIcon(activityIcon(kind), 13) })
			})
			ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.SingleLine(true))
			ui.Text(func() string {
				n := workCount(row.Get().entries)
				if n > 1 {
					return fmt.Sprint(n)
				}
				return ""
			}).Style(s.FontSize(10), s.TextColor(t.TextMuted))
			ui.Show(func() bool {
				return slices.ContainsFunc(row.Get().entries, func(e data.TimelineEntry) bool { return workFailed(e.ActivityStatus) })
			}, func() {
				ui.Text(func() string {
					n := 0
					for _, e := range row.Get().entries {
						if workFailed(e.ActivityStatus) {
							n++
						}
					}
					return fmt.Sprintf("%d 项未完成", n)
				}).Style(s.FontSize(10.5), s.TextColor(t.StatusDanger))
			})
			ui.Show(live, func() { ui.Text("进行中").Style(s.FontSize(10.5), s.TextColor(t.Accent)) })
			ui.Show(open.Get, func() { treeIcon(icons.ChevronDown, 12) }, func() { treeIcon(icons.ChevronRight, 12) })
		})
		ui.Show(open.Get, func() {
			ui.Column().Style(s.MarginLeft(10), s.PaddingLeft(9), s.BorderWidth(0, 0, 0, 1), s.BorderColor(t.SurfaceHover), s.Gap(4)).Children(func() {
				ui.ForStore(func() []data.TimelineEntry { return row.Get().entries }, func(e data.TimelineEntry) string { return e.ID }, func(e *ui.Store[data.TimelineEntry]) {
					expanded := ui.NewSignal(len(row.Peek().entries) == 1 || ui.Untrack(target) == e.Peek().ID)
					ui.Watch(func() bool { return target() == e.Get().ID }, func(next, _ bool) {
						if next {
							expanded.Set(true)
						}
					})
					line := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(3), s.Padding(5, 7), s.Radius(7), s.When(func() bool { return target() == e.Get().ID }, s.Background(t.AccentSoft))).Children(func() {
						ui.ButtonBase().Label(func() string {
							verb := "展开详情："
							if expanded.Get() {
								verb = "收起详情："
							}
							return verb + workTitle(e.Get())
						}).OnClick(func() { expanded.Set(!expanded.Peek()) }).Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Radius(5), s.Hover(s.Background(t.SurfaceHover))).Children(func() {
							ui.Show(func() bool {
								return workFailed(e.Get().ActivityStatus)
							}, func() {
								ui.Icon(icons.AlertCircle).Style(s.Width(13), s.Height(13), s.TextColor(t.StatusDanger))
							}, func() {
								ui.Show(func() bool { return workRunning(e.Get().ActivityStatus) }, func() {
									phaseDots(t, e.Get().Activity)
								}, func() {
									ui.DynamicOn(func() data.ActivityKind { return e.Get().Activity }, func(kind data.ActivityKind) { treeIcon(activityIcon(kind), 13) })
								})
							})
							ui.Text(func() string { return workTitle(e.Get()) }).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(12), s.TextColor(t.TextPrimary))
							ui.Text(func() string { return workStatus(e.Get()) }).Style(s.FontSize(10.5), s.TextColor(t.TextMuted))
							ui.Show(expanded.Get, func() { treeIcon(icons.ChevronDown, 12) }, func() { treeIcon(icons.ChevronRight, 12) })
						})
						ui.Show(expanded.Get, func() {
							ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.PaddingLeft(19), s.Gap(6)).Children(func() {
								input := func() string { return workInput(e.Get()) }
								output := func() string { return e.Get().ToolOutput }
								detail := func() string { return agent.ToolPreview(e.Get().Text) }
								workPreviewBlock(t, "输入", input)
								workPreviewBlock(t, "输出", output)
								workPreviewBlock(t, "详情", detail)
								ui.Show(func() bool { return input() == "" && output() == "" && detail() == "" }, func() {
									ui.Text("此工具未提供可显示的详情").Style(s.FontSize(11), s.TextColor(t.TextMuted))
								})
							})
						})
					})
					anchor(line, e.Peek().ID)
				})
			})
		})
	})
}

func workFailed(status string) bool {
	switch status {
	case "failed", "error", "incomplete", "cancelled", "canceled", "declined", "rejected", "aborted":
		return true
	}
	return false
}

func workTitle(e data.TimelineEntry) string {
	name := strings.Join(strings.Fields(agent.ToolPreview(e.Title)), " ")
	if name == "" {
		name = activityName(e.Activity)
	}
	if name == "" {
		name = "工具操作"
	}
	if r := []rune(name); len(r) > 120 {
		return string(r[:119]) + "…"
	}
	return name
}

func workStatus(e data.TimelineEntry) string {
	var status string
	switch {
	case workRunning(e.ActivityStatus):
		status = "进行中"
	case workFailed(e.ActivityStatus):
		status = "未完成"
	case e.ActivityStatus != "":
		status = "已完成"
	}
	if e.DurationMS > 0 {
		d := fmt.Sprintf("%.1f 秒", float64(e.DurationMS)/1000)
		if status != "" {
			return status + " · " + d
		}
		return d
	}
	return status
}

func workInput(e data.TimelineEntry) string {
	if e.ToolInput != "" {
		return e.ToolInput
	}
	if e.Activity == data.ActivityCommand {
		return agent.ToolPreview(e.Title)
	}
	return ""
}

func workPreviewBlock(t design.Tokens, label string, text func() string) {
	ui.Show(func() bool { return text() != "" }, func() {
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(5, 8), s.Gap(3), s.Radius(6), s.Background(t.Sunken)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text(label).Style(s.Grow(1), s.FontSize(11), s.TextColor(t.TextSecondary))
				copyTimeline(t, "复制"+label, text)
			})
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.MaxHeight(150), s.Overflow(s.Scroll)).Children(func() {
				ui.Text(text).Selectable().Style(s.Width(s.Fill), s.MinWidth(0), s.FontSize(11.5), s.TextColor(t.TextPrimary))
			})
		})
	})
}

func timelinePlan(t design.Tokens, entry func() data.TimelineEntry) {
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(10, 12), s.Gap(6), s.Background(t.Sunken), s.BorderWidth(1), s.BorderColor(t.SurfaceHover), s.Radius(10)).Children(func() {
		ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
			treeIcon(icons.CheckCircle2, 15)
			ui.Text(func() string { return entry().Title }).Style(s.Grow(1), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary), s.MinWidth(0))
			ui.Show(func() bool { return workRunning(entry().ActivityStatus) }, func() { ui.Text("执行中").Style(s.FontSize(10.5), s.TextColor(t.Accent)) })
		})
		ui.Dynamic(func() {
			for _, line := range strings.Split(entry().Text, "\n") {
				ui.Text(line).Selectable().Style(s.PaddingLeft(21), s.FontSize(12), s.TextColor(t.TextSecondary), s.MinWidth(0))
			}
		})
	})
}

func timelineNotice(t design.Tokens, entry func() data.TimelineEntry) {
	isError := func() bool { e := entry(); return e.Card != nil && e.Card.Kind == "error" }
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(7), s.Padding(5, 2), s.Align(s.Start)).Children(func() {
		ui.Show(isError, func() { treeIcon(icons.AlertCircle, 14) }, func() { treeIcon(icons.Info, 14) })
		ui.Text(func() string { return entry().Title }).Selectable().Style(s.Grow(1), s.FontSize(12), s.TextColor(func() s.Color {
			if isError() {
				return t.StatusDanger
			}
			return t.TextMuted
		}), s.MinWidth(0))
	})
}

func (a *App) replyText(t design.Tokens, text func() string, done func() bool) {
	ui.Box().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
		view := a.timelineMarkdown(t, text, done)
		view.Style(s.Width(s.Fill), s.MinWidth(0))
		selectionToolbar(t, view.Element, a.quoteReply)
	})
}

func (a *App) timelineEnd(t design.Tokens, m *ui.Store[data.Message], hasFold func() bool) {
	turn := m.Peek().Turn
	if turn == nil {
		return
	}
	title, duration, color := turnStatus(turn), turn.ElapsedSeconds, t.TextMuted
	if turn.State == data.TurnFailed {
		color = t.StatusDanger
	}
	if turn.State == data.TurnStopped {
		color = t.StatusWarn
	}
	// Kettu's quiet message actions: keep one stable row, reveal it on
	// proximity or keyboard focus. A mouse click must not pin it on leave.
	near := ui.NewSignal(false)
	var copyButton, forkButton ui.Element
	row := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(5), s.Align(s.Center), s.Padding(1), s.TextColor(t.TextMuted)).Children(func() {
		if text := finalReply(turn); text != "" {
			copyButton = copyTimeline(t, "复制 Agent 正文", func() string { return text }).Style(s.NoShrink(true))
		}
		ui.Show(func() bool { return !hasFold() }, func() {
			if turn.State == data.TurnDone {
				treeIcon(icons.CheckCircle2, 13)
			} else {
				treeIcon(icons.AlertCircle, 13)
			}
			ui.Text(title).Style(s.FontSize(11), s.TextColor(color), s.SingleLine(true), s.NoShrink(true))
		})
		if duration > 0 && turn.State != data.TurnDone {
			ui.Text(fmt.Sprintf("· %d:%02d", duration/60, duration%60)).Style(s.FontSize(10), s.TextColor(t.TextMuted))
		}
		timelineTokens(m)
		if forkPoint(m.Peek()) {
			sourceID, messageID := a.activeConv.Peek(), m.Peek().ID
			forkButton = button(t, BtnGhost, BtnXS, func() { a.forkConversation(sourceID, messageID) }, func() {
				treeIcon(icons.GitBranch, 12)
				ui.Text("从此分支")
			}).Label("从此分支："+forkLabel(m.Peek())).Tooltip("复制到本轮结束的对话和当前画布，另开会话，不改动项目文件").
				Disabled(func() bool { return a.forkSource(sourceID) == nil }).Style(s.Height(24), s.Padding(0, 5), s.NoShrink(true))
		}
		ui.Show(func() bool { return turn.State == data.TurnFailed && a.canRetry(m.Get().ID) }, func() {
			button(t, BtnSoft, BtnXS, func() { a.retryFailed(m.Peek().ID) }, func() { treeIcon(icons.RefreshCw, 12); ui.Text("重试") }).Label("重试本轮")
		})
	})
	if turn.State == data.TurnDone {
		hidden := func() bool { return !near.Get() && !copyButton.FocusVisible() && !forkButton.FocusVisible() }
		row.OnHover(near.Set).Style(s.When(hidden, s.Opacity(0)))
		// PassThrough preserves Tab navigation, unlike IgnoreInput.
		copyButton.PassThrough(hidden)
		forkButton.PassThrough(hidden)
	}
}

// An EntryText stops streaming as soon as tool work begins. Only offer
// whole-reply copy for the answer at the end of a successful turn; a notice
// or the generated diff card may follow it.
func finalReply(turn *data.Turn) string {
	if turn == nil || turn.State != data.TurnDone {
		return ""
	}
	for _, entry := range slices.Backward(turn.Entries) {
		switch entry.Kind {
		case data.EntryNotice, data.EntryCard:
			continue
		case data.EntryText:
			if strings.TrimSpace(entry.Text) != "" {
				return entry.Text
			}
		}
		break
	}
	return ""
}

func (a *App) timelineCard(t design.Tokens, entry func() data.TimelineEntry, children func()) {
	isError := func() bool { e := entry(); return e.Card != nil && e.Card.Kind == "error" }
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(11, 12), s.Gap(8), s.Background(t.Surface), s.BorderWidth(1), s.BorderColor(func() s.Color {
		if isError() {
			return t.StatusDanger
		}
		return t.SurfaceHover
	}), s.Radius(11)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Show(func() bool { return entry().Kind == data.EntryApproval }, func() { treeIcon(icons.ShieldCheck, 15) }, func() {
				ui.Show(func() bool { return entry().Kind == data.EntryQuestion }, func() { treeIcon(icons.HelpCircle, 15) }, func() {
					ui.Show(isError, func() { treeIcon(icons.AlertCircle, 15) }, func() { treeIcon(icons.FileText, 15) })
				})
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(func() string { return entry().Title }).Selectable().Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary), s.MinWidth(0))
				ui.Show(func() bool { e := entry(); return e.Card != nil && e.Card.Subtitle != "" }, func() {
					ui.Text(func() string { return entry().Card.Subtitle }).Style(s.FontSize(10.5), s.TextColor(t.TextMuted))
				})
			})
		})
		ui.Show(func() bool { return entry().Text != "" }, func() {
			ui.Show(func() bool { return strings.HasPrefix(entry().ID, "myade:consult:") }, func() {
				// Approval must show the entire literal task, not rendered links or HTML.
				ui.Text(func() string { return entry().Text }).Selectable().Style(s.MinWidth(0), s.FontSize(12), s.TextColor(t.TextPrimary))
			}, func() { a.timelineMarkdown(t, func() string { return entry().Text }, nil) })
		})
		ui.Show(func() bool { e := entry(); return e.Card != nil && len(e.Card.Items) > 0 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(5), s.PaddingLeft(22)).Children(func() {
				ui.ForStore(func() []data.CardItem { return entry().Card.Items }, func(item data.CardItem) string { return item.Label + "\x00" + item.Value + "\x00" + item.Target }, func(item *ui.Store[data.CardItem]) {
					ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text(func() string { return item.Get().Label }).Style(s.FontSize(11.5), s.TextColor(t.TextMuted), s.MinWidth(0))
						ui.Text(func() string { return item.Get().Value }).Selectable().Style(s.Grow(1), s.FontSize(12), s.TextColor(t.TextPrimary), s.MinWidth(0))
						ui.DynamicOn(func() previewTarget { return previewOf(item.Get().Target) }, func(target previewTarget) {
							if target.kind == "" {
								return
							}
							activate := func() { a.activatePreview(target.address) }
							ui.ButtonBase().Label(target.hint()).Tooltip(target.hint()).OnClick(activate).
								ContextMenu(func(m *ui.Menu) { a.chatLinkMenu(m, target.address) }).Style(s.Padding(3, 5), s.Radius(5), s.TextColor(t.Accent)).Children(func() { ui.Text(target.kind + "预览").Style(s.FontSize(10.5)) })
						})
					})
				})
			})
		})
		children()
	})
}
