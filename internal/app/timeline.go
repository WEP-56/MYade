package app

import (
	"fmt"
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
)

func (a *App) timelinePreviewBar(t design.Tokens) {
	ui.Text("离线时间线演练 · 发一条消息，体验审批、询问和调整方向").Style(s.Margin(0, 16, 5), s.Padding(5, 8), s.Background(t.AccentSoft), s.Radius(7), s.FontSize(11), s.TextColor(t.Accent))
}

func (a *App) sessionBody(t design.Tokens) {
	// Scope scroll and row disclosure to the selected session, not the global revision.
	ui.For(func() []string { return []string{a.activeConv.Get()} }, func(id string) string { return id }, func(id string) {
		messages := ui.NewMemoFunc(func() []data.Message {
			c := a.activeConversation()
			if c == nil || c.ID != id {
				return nil
			}
			return slices.Clone(c.Messages)
		}, nil)
		scroll := ui.NewScrollState()
		scroll.ScrollTo(0, math.MaxFloat32)
		ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.MinWidth(0)).Children(func() {
			viewport := ui.Column().TrackScroll(scroll).Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Overflow(s.Scroll))
			viewport.Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(700), s.MarginX(s.AutoMargin), s.Padding(16, 20, 24), s.Gap(20), s.NoShrink(true)).Children(func() {
					ui.Show(func() bool { return len(messages.Get()) == 0 }, func() {
						ui.Text("还没有消息").Style(s.AlignSelf(s.Center), s.FontSize(12), s.TextColor(t.TextMuted))
					})
					ui.ForStore(messages.Get, func(m data.Message) string { return m.ID }, func(m *ui.Store[data.Message]) { a.timelineMessage(t, m) })
				})
			})
			// Like Paseo's tail anchor, follow incremental work only while reading the tail.
			followTail := func() {
				if scroll.MaxY()-scroll.Y() < 36 {
					scroll.ScrollTo(0, math.MaxFloat32)
				}
			}
			ui.WatchFunc(messages.Get, func(_, _ []data.Message) { followTail() }, nil)
			ui.Watch(viewport.Size().Get, func(_, _ ui.Size) { followTail() })
			ui.Show(func() bool { return scroll.MaxY()-scroll.Y() >= 36 }, func() {
				ui.Row().Style(s.Position(s.Absolute), s.Bottom(6), s.Left(0), s.Right(0), s.Justify(s.Center)).Children(func() {
					iconButton(t, BtnSoft, BtnIconSM, icons.ChevronDown, 14, "跳到最新消息", "跳到最新消息", func() { scroll.ScrollTo(0, math.MaxFloat32) }).Style(s.Radius(99))
				})
			})
		})
	})
}

func messageBubble(t design.Tokens, isUser bool, body, footer func()) {
	align, background := s.Start, s.Transparent
	if isUser {
		align, background = s.End, t.Sunken
	}
	ui.Column().Style(s.AlignSelf(align), s.MaxWidth(s.Percent(90)), s.MinWidth(0), s.Gap(4)).Children(func() {
		ui.Column().Style(s.Padding(9, 12), s.Gap(5), s.MinWidth(0), s.Background(background), s.Radius(12)).Children(body)
		ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(3), s.Height(25)).Children(footer)
	})
}

func (a *App) timelineMessage(t design.Tokens, m *ui.Store[data.Message]) {
	id := m.Peek().ID
	isUser := m.Peek().Role == "user"
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(10)).Children(func() {
		ui.Show(func() bool { return m.Get().HandoffFrom != "" }, func() {
			ui.Text(func() string {
				v := m.Get()
				return a.agentName(v.HandoffFrom) + " → " + a.agentName(v.AgentID) + " · 已交接"
			}).Style(s.AlignSelf(s.Center), s.TextColor(t.Accent), s.FontSize(11))
		})
		messageBubble(t, isUser, func() {
			ui.Show(func() bool { return m.Get().Content != "" }, func() {
				timelineText(t, func() string { return m.Get().Content })
			})
			ui.ForStore(func() []data.Attachment { return m.Get().Attachments }, func(att data.Attachment) string { return att.ID }, func(att *ui.Store[data.Attachment]) {
				ui.Text(func() string { return "附件 · " + att.Get().Label }).Selectable().Style(s.FontSize(12), s.TextColor(t.TextSecondary), s.MinWidth(0))
			})
		}, func() {
			ui.Text(func() string { return m.Get().Timestamp }).Style(s.FontSize(10), s.TextColor(t.TextMuted), s.MarginRight(3))
			ui.Show(func() bool { return m.Get().Content != "" }, func() { copyTimeline(t, "复制消息", func() string { return m.Get().Content }) })
			ui.Show(func() bool { return a.host == nil && canEditLastMessage(a.activeConversation(), id) }, func() {
				iconButton(t, BtnGhost, BtnIconSM, icons.RotateCcw, 13, "撤回并编辑消息", "撤回并编辑消息", func() { a.beginMessageEdit(id) })
			})
		})
		ui.Show(func() bool { return m.Get().Turn != nil }, func() { a.timelineTurn(t, m) })
	})
}

func (a *App) timelineTurn(t design.Tokens, m *ui.Store[data.Message]) {
	id := m.Peek().ID
	rows := ui.NewMemoFunc(func() []timelineRow {
		if turn := m.Get().Turn; turn != nil {
			return timelineRows(turn.Entries)
		}
		return nil
	}, nil)
	// The anchor uses canonical entry IDs, even when its row isn't mounted yet.
	type location struct {
		row, entry string
		visit      int
	}
	target := ui.NewSignal(location{})
	jump := func(entry string) {
		for _, row := range rows.Peek() {
			if slices.ContainsFunc(row.entries, func(e data.TimelineEntry) bool { return e.ID == entry }) {
				target.Set(location{row.id, entry, target.Peek().visit + 1})
				return
			}
		}
	}
	trackAnchor := func(el ui.Element, id string) {
		ui.Effect(func() {
			if target.Get().entry == id {
				el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})
			}
		})
		el.Style(s.When(func() bool { return target.Get().entry == id }, s.Background(t.AccentSoft), s.Radius(6)))
	}
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.PaddingBottom(6), s.BorderWidth(0, 0, 1, 0), s.BorderColor(t.SurfaceHover)).Children(func() {
			if a.host != nil {
				ui.Text(func() string { return a.agentName(m.Get().AgentID) }).Style(s.FontSize(11), s.TextColor(t.TextSecondary))
			}
			ui.Text(func() string { return turnStatus(m.Get().Turn) }).Selectable().Style(s.FontSize(11), s.TextColor(t.TextMuted), s.MinWidth(0))
		})
		ui.ForStore(rows.Get, func(row timelineRow) string { return row.id }, func(row *ui.Store[timelineRow]) {
			first := row.Peek().entries[0]
			if first.Kind == data.EntryActivity {
				open := ui.NewSignal(false)
				ui.Watch(target.Get, func(next, _ location) {
					if next.row == first.ID {
						open.Set(true)
					}
				})
				ui.ButtonBase().Style(treeRowStyle(t, 26, 4), s.Justify(s.Start), s.TextColor(t.TextSecondary)).Label(func() string {
					if open.Get() {
						return "收起活动：" + activitySummary(row.Get().entries)
					}
					return "展开活动：" + activitySummary(row.Get().entries)
				}).OnClick(func() { open.Update(func(v bool) bool { return !v }) }).Children(func() {
					treeIcon(activityIcon(first.Activity), 14)
					ui.Text(func() string { return activitySummary(row.Get().entries) }).Style(s.MinWidth(0), s.SingleLine(true))
					ui.Show(open.Get, func() { treeIcon(icons.ChevronDown, 12) }, func() { treeIcon(icons.ChevronRight, 12) })
				})
				ui.Show(open.Get, func() {
					ui.Column().Style(s.MarginLeft(10), s.PaddingLeft(9), s.BorderWidth(0, 0, 0, 1), s.BorderColor(t.SurfaceHover), s.Gap(5)).Children(func() {
						ui.ForStore(func() []data.TimelineEntry { return row.Get().entries }, func(e data.TimelineEntry) string { return e.ID }, func(e *ui.Store[data.TimelineEntry]) {
							line := ui.Column().Style(s.Width(s.Fill), s.Padding(4, 6), s.Gap(3), s.MinWidth(0)).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(6), s.TextColor(t.TextSecondary)).Children(func() {
									treeIcon(activityIcon(e.Peek().Activity), 13)
									ui.Text(func() string {
										work := e.Get()
										title := work.Title
										if title == "" {
											title = "工具操作"
										}
										switch work.ActivityStatus {
										case "inProgress", "running", "in_progress", "pending":
											return title + " · 进行中"
										case "failed", "declined", "incomplete", "cancelled":
											return title + " · 未完成"
										}
										return title
									}).Selectable().Style(s.FontSize(12), s.MinWidth(0))
								})
								ui.Show(func() bool { return e.Get().Text != "" }, func() {
									ui.Text(func() string { return e.Get().Text }).Selectable().Style(s.MarginLeft(19), s.FontSize(11), s.TextColor(t.TextMuted), s.MinWidth(0))
								})
							})
							trackAnchor(line, e.Peek().ID)
						})
					})
				})
				return
			}
			el := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
				a.timelineEntry(t, id, first, func() data.TimelineEntry { return row.Get().entries[0] }, func(entry string) string {
					for _, r := range rows.Get() {
						for _, e := range r.entries {
							if e.ID == entry {
								return e.Title
							}
						}
					}
					return ""
				}, jump)
			})
			trackAnchor(el, first.ID)
		})
	})
}

func (a *App) timelineEntry(t design.Tokens, messageID string, first data.TimelineEntry, entry func() data.TimelineEntry, jumpTitle func(string) string, jump func(string)) {
	kind := first.Kind
	text := func() string { return entry().Text }
	if kind == data.EntrySteer {
		messageBubble(t, true, func() { timelineText(t, text) }, func() {
			ui.Text(func() string { return entry().Timestamp }).Style(s.FontSize(10), s.TextColor(t.TextMuted), s.MarginRight(3))
			copyTimeline(t, "复制补充消息", text)
		})
		ui.Show(func() bool { e := entry(); return e.Request == data.RequestSending || e.Request == data.RequestExpired }, func() {
			ui.Text(func() string { return entry().Title }).Selectable().Style(s.AlignSelf(s.End), s.MaxWidth(s.Percent(90)), s.MinWidth(0), s.FontSize(11), s.TextColor(t.TextSecondary))
		})
		return
	}
	if kind == data.EntryText {
		ui.Row().Group().Style(s.Align(s.Start), s.Gap(6), s.Padding(2, 4)).Children(func() {
			timelineText(t, text).Style(s.Grow(1), s.PaddingTop(4))
			copyTimeline(t, "复制 Agent 正文", text).Style(s.NoShrink(true), s.Width(24), s.Height(24), s.Opacity(.48), s.GroupHover(s.Opacity(1)), s.FocusVisible(s.Opacity(1)))
		})
		return
	}
	if kind == data.EntryNotice {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(4), s.TextColor(t.TextMuted)).Children(func() {
			treeIcon(icons.Info, 14)
			ui.Text(func() string { return entry().Title }).Selectable().Style(s.FontSize(12), s.MinWidth(0))
		})
		return
	}
	glyph := icons.FileText
	switch kind {
	case data.EntryApproval:
		glyph = icons.ShieldCheck
	case data.EntryQuestion:
		glyph = icons.HelpCircle
	}
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(10, 12), s.Gap(7), s.Background(t.Sunken), s.BorderWidth(1), s.BorderColor(t.SurfaceHover), s.Radius(9)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(7), s.TextColor(t.TextSecondary)).Children(func() {
			treeIcon(glyph, 14)
			ui.Text(func() string { return entry().Title }).Selectable().Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary), s.MinWidth(0))
		})
		ui.Show(func() bool { return text() != "" }, func() { timelineText(t, text) })
		if kind == data.EntryApproval || kind == data.EntryQuestion {
			a.timelineRequest(t, messageID, first, entry)
		}
		ui.Show(func() bool { return entry().JumpTo != "" && jumpTitle(entry().JumpTo) != "" }, func() {
			button(t, BtnGhost, BtnSM, func() { jump(entry().JumpTo) }, func() {
				treeIcon(icons.ArrowUp, 13)
				ui.Text(func() string { return "跳转：" + jumpTitle(entry().JumpTo) }).Style(s.SingleLine(true), s.MinWidth(0))
			}).Style(s.AlignSelf(s.Start), s.MaxWidth(s.Fill)).Label(func() string { return "跳转到 " + jumpTitle(entry().JumpTo) })
		})
	})
}

func (a *App) timelineRequest(t design.Tokens, messageID string, first data.TimelineEntry, entry func() data.TimelineEntry) {
	respond := func(value string) { a.respondTurn(messageID, entry().ID, value) }
	paused := func() bool {
		c := a.activeConversation()
		return c == nil || c.Archived || (first.FollowUp != "" && a.handoffPending())
	}
	ui.Show(func() bool { return entry().Request == data.RequestPending }, func() {
		selected := ui.NewStore([]string(nil))
		if first.FollowUp != "" {
			ui.Show(a.handoffPending, func() {
				ui.Text("取消交接后可继续回答原 Agent").Style(s.FontSize(11), s.TextColor(t.TextMuted))
			})
		}
		ui.Show(func() bool { return len(entry().Choices) > 0 }, func() {
			ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ui.ForStore(func() []data.TimelineChoice { return entry().Choices }, func(c data.TimelineChoice) string { return c.ID }, func(c *ui.Store[data.TimelineChoice]) {
					button(t, BtnSoft, BtnSM, func() {
						if !first.MultiSelect {
							respond(c.Peek().ID)
							return
						}
						ids := slices.Clone(selected.Peek())
						id := c.Peek().ID
						if i := slices.Index(ids, id); i >= 0 {
							ids = slices.Delete(ids, i, i+1)
						} else {
							ids = append(ids, id)
						}
						selected.Set(ids)
					}, func() {
						if first.MultiSelect {
							ui.Show(func() bool { return slices.Contains(selected.Get(), c.Get().ID) }, func() { treeIcon(icons.Check, 12) })
						}
						ui.Text(func() string { return c.Get().Label })
					}).Label(func() string { return c.Get().Label }).Disabled(paused)
				})
			})
		})
		ui.Show(func() bool { return first.MultiSelect || len(entry().Choices) == 0 || entry().FreeText }, func() {
			answer := ui.NewSignal(first.Prefill)
			submit := func() {
				if first.MultiSelect {
					var ids []string
					for _, o := range first.Choices {
						if slices.Contains(selected.Peek(), o.ID) {
							ids = append(ids, o.ID)
						}
					}
					other := strings.TrimSpace(answer.Peek())
					if len(ids) > 0 || other != "" {
						respond(agent.MultiAnswer(ids, other))
					}
					return
				}
				if a.host != nil && (len(first.Choices) == 0 || strings.TrimSpace(answer.Peek()) != "") {
					respond("value:" + answer.Peek())
				} else if strings.TrimSpace(answer.Peek()) != "" {
					respond(answer.Peek())
				}
			}
			placeholder := first.Placeholder
			if placeholder == "" {
				placeholder = "输入回答…"
			}
			if first.Multiline {
				ui.TextArea(answer).Placeholder(placeholder).Label("编辑回答").Disabled(paused).Style(s.Width(s.Fill), s.MinWidth(0), s.Height(104), s.Padding(8), s.Background(t.Surface), s.Radius(6), s.TextColor(t.TextPrimary))
			}
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				if !first.Multiline && (first.FreeText || len(first.Choices) == 0) {
					ui.TextInput(answer).Password(first.Secret).Placeholder(placeholder).OnSubmit(submit).Label("回答 Agent").Disabled(paused).Style(s.Grow(1), s.MinWidth(0), s.Height(31), s.Padding(0, 8), s.Background(t.Surface), s.Radius(6), s.TextColor(t.TextPrimary))
				}
				button(t, BtnSoft, BtnSM, submit, func() { ui.Text("提交回答") }).Label("提交回答").Disabled(func() bool {
					if paused() {
						return true
					}
					if first.MultiSelect && len(selected.Get()) > 0 {
						return false
					}
					return (a.host == nil || len(first.Choices) > 0 || first.FollowUp != "") && strings.TrimSpace(answer.Get()) == ""
				}).Style(s.NoShrink(true))
				if a.host != nil {
					button(t, BtnGhost, BtnSM, func() { respond("cancel") }, func() { ui.Text("取消") }).Label("取消回答").Disabled(paused)
				}
			})
		})
	}, func() {
		ui.Text(func() string {
			if entry().Request == data.RequestSending {
				return "正在提交…"
			}
			if entry().Request == data.RequestAnswered {
				return "已回应：" + entry().Answer
			}
			return "请求已失效"
		}).Selectable().Style(s.FontSize(12), s.TextColor(t.TextSecondary), s.MinWidth(0))
	})
}

func timelineText(t design.Tokens, text func() string) ui.Element {
	return ui.Text(text).Selectable().Style(s.FontSize(13.5), s.TextColor(t.TextPrimary), s.MinWidth(0))
}

func copyTimeline(t design.Tokens, label string, text func() string) ui.Element {
	clipboard := ui.Current().Clipboard()
	return iconButton(t, BtnGhost, BtnIconSM, icons.Copy, 13, label, label, func() { clipboard.SetText(text()) })
}

func activityIcon(kind data.ActivityKind) *ui.SVG {
	switch kind {
	case data.ActivityRead, data.ActivityPlan:
		return icons.FileText
	case data.ActivitySearch:
		return icons.Search
	case data.ActivityEdit:
		return icons.Pencil
	case data.ActivityImage:
		return icons.Eye
	case data.ActivityThought:
		return icons.Sparkles
	default:
		return icons.SquareTerminal
	}
}

func turnStatus(turn *data.Turn) string {
	if turn == nil {
		return ""
	}
	switch turn.State {
	case data.TurnRunning:
		if turn.Stopping {
			return "正在停止…"
		}
		switch {
		case slices.ContainsFunc(turn.Entries, func(e data.TimelineEntry) bool {
			return e.Kind == data.EntryApproval && e.Request == data.RequestPending
		}):
			return "等待审批"
		case slices.ContainsFunc(turn.Entries, func(e data.TimelineEntry) bool {
			return e.Kind == data.EntryQuestion && !e.NonBlocking && e.Request == data.RequestPending
		}):
			return "等待回答"
		case turn.Status != "":
			return turn.Status
		default:
			return "工作中"
		}
	case data.TurnStopped:
		return "已停止"
	case data.TurnFailed:
		return "未完成"
	default:
		if turn.ElapsedSeconds >= 60 {
			return fmt.Sprintf("用时 %d 分 %d 秒", turn.ElapsedSeconds/60, turn.ElapsedSeconds%60)
		}
		if turn.ElapsedSeconds > 0 {
			return fmt.Sprintf("用时 %d 秒", turn.ElapsedSeconds)
		}
		return "已完成"
	}
}
