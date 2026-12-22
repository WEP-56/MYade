package app

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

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
			if c.Archived {
				return a.committedMessages(c)
			}
			return slices.Clone(c.Messages)
		}, nil)
		scroll := ui.NewScrollState()
		scroll.ScrollTo(0, math.MaxFloat32)
		ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.MinWidth(0)).Children(func() {
			anchors := make(map[string]ui.Element)
			viewport := ui.Column().TrackScroll(scroll).Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Overflow(s.Scroll))
			viewport.Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(700), s.MarginX(s.AutoMargin), s.Padding(16, 20, 24), s.Gap(20), s.NoShrink(true)).Children(func() {
					ui.Show(func() bool { return len(messages.Get()) == 0 && a.editMessage.Get() == "" }, func() {
						ui.Text("还没有消息").Style(s.AlignSelf(s.Center), s.FontSize(12), s.TextColor(t.TextMuted))
					})
					ui.ForStore(messages.Get, func(m data.Message) string { return m.ID }, func(m *ui.Store[data.Message]) {
						key := m.Peek().ID
						anchors[key] = a.timelineMessage(t, m)
						ui.OnCleanup(func() { delete(anchors, key) })
					})
				})
			})
			// Like Paseo's tail anchor, follow incremental work only while reading the tail.
			followTail := func() {
				if !scroll.Scrolling() && scroll.MaxY()-scroll.Y() < 36 {
					scroll.ScrollTo(0, math.MaxFloat32)
				}
			}
			ui.WatchFunc(messages.Get, func(_, _ []data.Message) { followTail() }, nil)
			ui.Watch(viewport.Size().Get, func(_, _ ui.Size) { followTail() })
			turnRail(t, viewport, scroll, messages.Get, anchors)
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
		align, background = s.End, t.UserBubble
	}
	ui.Column().Style(s.AlignSelf(align), s.MaxWidth(s.Percent(80)), s.MinWidth(0), s.Gap(4)).Children(func() {
		ui.Column().Style(s.Padding(8, 14), s.Gap(5), s.MinWidth(0), s.Background(background), s.Radius(12)).Children(body)
		ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(3), s.Height(25)).Children(footer)
	})
}

func (a *App) timelineMessage(t design.Tokens, m *ui.Store[data.Message]) ui.Element {
	id := m.Peek().ID
	isUser := m.Peek().Role == "user"
	return ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(10)).Children(func() {
		ui.Show(func() bool { return m.Get().HandoffFrom != "" }, func() {
			ui.Text(func() string {
				v := m.Get()
				return a.agentName(v.HandoffFrom) + " → " + a.agentName(v.AgentID) + " · 已交接"
			}).Style(s.AlignSelf(s.Center), s.TextColor(t.Accent), s.FontSize(11))
		})
		messageBubble(t, isUser, func() {
			ui.Show(func() bool { return m.Get().Content != "" }, func() {
				if isUser {
					a.sentText(t, func() string { return m.Get().Content })
				} else {
					ui.Dynamic(func() {
						a.timelineMarkdown(t, func() string { return m.Get().Content }, func() bool { turn := m.Get().Turn; return turn == nil || turn.State != data.TurnRunning }).Style(s.Width(s.Fill), s.MinWidth(0))
					})
				}
			})
			a.sentAttachments(t, func() []data.Attachment { return m.Get().Attachments })
		}, func() {
			ui.Text(func() string { return m.Get().Timestamp }).Style(s.FontSize(10), s.TextColor(t.TextMuted), s.MarginRight(3))
			ui.Show(func() bool { return m.Get().Content != "" }, func() { copyTimeline(t, "复制消息", func() string { return m.Get().Content }) })
			ui.Show(func() bool { return a.canBeginEdit(id) }, func() {
				iconButton(t, BtnGhost, BtnIconSM, icons.Pencil, 13, "撤回并编辑消息", "从这里重新编辑", func() { a.requestMessageEdit(id) })
			})
		})
		ui.Show(func() bool { return m.Get().Turn != nil }, func() { a.timelineTurn(t, m) })
	})
}

func (a *App) sentAttachments(t design.Tokens, files func() []data.Attachment) {
	ui.ForStore(files, func(att data.Attachment) string { return att.ID }, func(att *ui.Store[data.Attachment]) {
		if att.Peek().Kind == "image" {
			ui.ButtonBase().Label("预览附件 "+att.Peek().Label).Style(s.Padding(2), s.Gap(5), s.MinWidth(0), s.Radius(5), s.Hover(s.Background(t.SurfaceHover))).OnClick(func() { a.openInputImage(att.Peek()) }).ContextMenu(func(m *ui.Menu) { a.chatAttachmentMenu(m, att.Get()) }).Children(func() {
				treeIcon(icons.Eye, 13)
				ui.Text(func() string { return "附件 · " + att.Get().Label }).Style(s.MinWidth(0), s.SingleLine(true), s.FontSize(12), s.TextColor(t.TextSecondary))
			})
			return
		}
		ui.Text(func() string { return "附件 · " + att.Get().Label }).Selectable().
			ContextMenu(func(m *ui.Menu) { a.chatAttachmentMenu(m, att.Get()) }).Style(s.FontSize(12), s.TextColor(t.TextSecondary), s.MinWidth(0))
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
	fold := ui.NewMemoFunc(func() turnFold {
		return projectTurnFold(m.Get().Turn)
	}, nil)
	details := ui.NewSignal(false)
	visibleRows := ui.NewMemoFunc(func() []timelineRow {
		return foldedTimelineRows(rows.Get(), fold.Get(), details.Get())
	}, nil)
	// The anchor uses canonical entry IDs, even when its row isn't mounted yet.
	type location struct {
		row, entry string
		visit      int
	}
	target := ui.NewSignal(location{})
	context := ui.Current()
	var reset func()
	ui.OnCleanup(func() {
		if reset != nil {
			reset()
		}
	})
	jump := func(entry string) {
		for _, row := range rows.Peek() {
			if slices.ContainsFunc(row.entries, func(e data.TimelineEntry) bool { return e.ID == entry }) {
				if f := fold.Peek(); f.available && f.hidden[row.id] {
					details.Set(true)
				}
				target.Set(location{row.id, entry, target.Peek().visit + 1})
				if reset != nil {
					reset()
				}
				reset = context.After(1800*time.Millisecond, func() { target.Set(location{}) })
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
		ui.DynamicOn(func() string {
			if agentID := m.Get().AgentID; agentID != "" {
				return agentID
			}
			if c := a.activeConversation(); c != nil {
				return c.AgentID
			}
			return ""
		}, func(id string) {
			if id == "" {
				return
			}
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				if ag := a.agent(id); ag != nil {
					agentIcon(ag.Icon, ag.Color, 17)
				}
				ui.Text(a.agentName(id)).Style(s.TextColor(t.TextSecondary), s.FontSize(12), s.FontWeight(s.Semibold))
				ui.Show(func() bool { return m.Get().RetryOf != "" }, func() { ui.Text("重试").Style(s.FontSize(11), s.TextColor(t.TextMuted)) })
			})
		})
		ui.ForStore(visibleRows.Get, func(row timelineRow) string { return row.id }, func(row *ui.Store[timelineRow]) {
			if len(row.Peek().entries) == 0 {
				timelineFoldButton(t, func() int { return m.Get().Turn.ElapsedSeconds }, details)
				return
			}
			first := row.Peek().entries[0]
			if isWork(first) {
				timelineWork(t, row, func() string {
					loc := target.Get()
					if loc.row == first.ID {
						return loc.entry
					}
					return ""
				}, func() bool { return target.Get().row == first.ID }, trackAnchor)
				return
			}
			el := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
				a.timelineEntry(t, id, first, func() bool {
					turn := m.Get().Turn
					return turn.State != data.TurnRunning || len(turn.Entries) == 0 || turn.Entries[len(turn.Entries)-1].ID != first.ID
				}, func() data.TimelineEntry { return row.Get().entries[0] }, func(entry string) string {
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
		ui.Show(func() bool { return m.Get().Turn.State == data.TurnRunning }, func() { a.timelinePhase(t, m) }, func() { a.timelineEnd(t, m, func() bool { return fold.Get().available }) })
	})
}

func (a *App) timelineEntry(t design.Tokens, messageID string, first data.TimelineEntry, done func() bool, entry func() data.TimelineEntry, jumpTitle func(string) string, jump func(string)) {
	kind := first.Kind
	text := func() string { return entry().Text }
	if kind == data.EntryIntelligentUI {
		a.intelligentCard(t, messageID, entry)
		return
	}
	if kind == data.EntryMedia && first.Media != nil {
		a.outputCard(t, *first.Media)
		return
	}
	if kind == data.EntryCard && first.Card != nil && first.Card.Diff != nil {
		a.turnDiffCard(t, messageID, first.ID, first.Card.Diff)
		return
	}
	if kind == data.EntrySteer {
		messageBubble(t, true, func() {
			if first.Text != "" {
				a.sentText(t, text)
			}
			a.sentAttachments(t, func() []data.Attachment { return entry().Attachments })
		}, func() {
			ui.Text(func() string { return entry().Timestamp }).Style(s.FontSize(10), s.TextColor(t.TextMuted), s.MarginRight(3))
			if first.Text != "" {
				copyTimeline(t, "复制补充消息", text)
			}
		})
		ui.Show(func() bool { e := entry(); return e.Request == data.RequestSending || e.Request == data.RequestExpired }, func() {
			ui.Text(func() string { return entry().Title }).Selectable().Style(s.AlignSelf(s.End), s.MaxWidth(s.Percent(90)), s.MinWidth(0), s.FontSize(11), s.TextColor(t.TextSecondary))
		})
		return
	}
	if kind == data.EntryText {
		a.replyText(t, text, done)
		return
	}
	if kind == data.EntryNotice {
		timelineNotice(t, entry)
		return
	}
	if kind == data.EntryActivity {
		timelinePlan(t, entry)
		return
	}
	renderDetails := func() {
		a.timelineCard(t, entry, func() {
			if kind == data.EntryApproval || kind == data.EntryQuestion {
				a.timelineRequest(t, messageID, first, entry)
			}
			ui.Show(func() bool { return entry().JumpTo != "" && jumpTitle(entry().JumpTo) != "" }, func() {
				button(t, BtnGhost, BtnSM, func() { jump(entry().JumpTo) }, func() {
					treeIcon(icons.ArrowUp, 13)
					ui.Text(func() string { return "跳转：" + jumpTitle(entry().JumpTo) }).Style(s.SingleLine(true), s.MinWidth(0))
				}).Style(s.AlignSelf(s.Start), s.MaxWidth(s.Fill)).Label(func() string { return "跳转到 " + jumpTitle(entry().JumpTo) })
			})
			ui.DynamicOn(func() previewTarget { return previewOf(entry().PreviewTarget) }, func(preview previewTarget) {
				if preview.kind == "" {
					return
				}
				activate := func() { a.activatePreview(preview.address) }
				ui.ButtonBase().Label(preview.hint()).Tooltip(preview.hint()).OnClick(activate).
					ContextMenu(func(m *ui.Menu) { a.chatLinkMenu(m, preview.address) }).Style(s.AlignSelf(s.Start), s.Padding(4, 6), s.Gap(5), s.Radius(6), s.TextColor(t.Accent), s.Hover(s.Background(t.AccentSoft))).Children(func() {
					treeIcon(icons.ArrowUpRight, 13)
					ui.Text(preview.kind + "预览").Style(s.FontSize(11.5))
				})
			})
		})
	}
	if kind == data.EntryApproval || kind == data.EntryQuestion {
		ui.Show(func() bool { return settledRequest(entry()) }, func() {
			timelineRequestSummary(t, entry, renderDetails)
		}, renderDetails)
		return
	}
	renderDetails()
}

func (a *App) timelineRequest(t design.Tokens, messageID string, first data.TimelineEntry, entry func() data.TimelineEntry) {
	respond := func(value string) { a.respondTurn(messageID, entry().ID, value) }
	paused := func() bool {
		c := a.activeConversation()
		return c == nil || c.Archived || (first.FollowUp != "" && a.handoffPending())
	}
	a.requestControls(t, first, entry, respond, paused, a.handoffPending)
}

func (a *App) requestControls(t design.Tokens, first data.TimelineEntry, entry func() data.TimelineEntry, respond func(string), paused, switching func() bool) {
	ui.Show(func() bool { return entry().Request == data.RequestPending }, func() {
		selected := ui.NewStore([]string(nil))
		answer := ui.NewSignal(first.Prefill)
		if !first.MultiSelect && first.FreeText && len(first.Choices) > 0 {
			ui.Watch(answer.Get, func(value, _ string) {
				if strings.TrimSpace(value) != "" {
					selected.Set(nil)
				}
			})
		}
		if first.FollowUp != "" {
			ui.Show(switching, func() {
				ui.Text("取消交接后可继续回答原 Agent").Style(s.FontSize(11), s.TextColor(t.TextMuted))
			})
		}
		ui.Show(func() bool { return len(entry().Choices) > 0 }, func() {
			makeGroup := ui.Row
			if first.Kind == data.EntryQuestion {
				makeGroup = ui.Column
			}
			group := makeGroup().Style(s.Gap(6), s.Wrap(first.Kind != data.EntryQuestion))
			group.Children(func() {
				ui.ForStore(func() []data.TimelineChoice { return entry().Choices }, func(c data.TimelineChoice) string { return c.ID }, func(c *ui.Store[data.TimelineChoice]) {
					variant := BtnSurface
					if c.Peek().Allow {
						variant = BtnPrimary
					}
					choice := button(t, variant, BtnSM, func() {
						if first.Kind != data.EntryQuestion {
							respond(c.Peek().ID)
							return
						}
						ids := slices.Clone(selected.Peek())
						id := c.Peek().ID
						if !first.MultiSelect {
							answer.Set("")
							selected.Set([]string{id})
							return
						}
						if i := slices.Index(ids, id); i >= 0 {
							ids = slices.Delete(ids, i, i+1)
						} else {
							ids = append(ids, id)
						}
						selected.Set(ids)
					}, func() {
						if first.Kind == data.EntryQuestion {
							ui.Show(func() bool { return slices.Contains(selected.Get(), c.Get().ID) }, func() { treeIcon(icons.Check, 12) })
						}
						ui.Text(func() string { return c.Get().Label }).Style(s.MinWidth(0))
					}).Label(func() string { return c.Get().Label }).Disabled(paused).Style(s.MaxWidth(s.Fill), s.Height(s.Auto), s.MinHeight(32), s.Padding(7, 11))
					if first.Kind == data.EntryQuestion {
						choice.Style(s.Width(s.Fill), s.Justify(s.Start), s.Background(func() s.Color {
							if slices.Contains(selected.Get(), c.Get().ID) {
								return t.AccentSoft
							}
							return t.Sunken
						}), s.TextColor(func() s.Color {
							if slices.Contains(selected.Get(), c.Get().ID) {
								return t.Accent
							}
							return t.TextPrimary
						}))
					}
				})
			})
		})
		ui.Show(func() bool {
			return first.Kind == data.EntryQuestion || first.MultiSelect || len(entry().Choices) == 0 || entry().FreeText
		}, func() {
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
				if first.Kind == data.EntryQuestion && len(first.Choices) > 0 {
					if len(selected.Peek()) > 0 {
						respond(selected.Peek()[0])
						return
					}
					if strings.TrimSpace(answer.Peek()) == "" {
						return
					}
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
			if first.Multiline && !first.Secret {
				ui.TextArea(answer).Placeholder(placeholder).Label("编辑回答").Disabled(paused).Style(s.Width(s.Fill), s.MinWidth(0), s.Height(104), s.Padding(8), s.Background(t.Surface), s.Radius(6), s.TextColor(t.TextPrimary))
			}
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				if (!first.Multiline || first.Secret) && (first.FreeText || len(first.Choices) == 0) {
					ui.TextInput(answer).Password(first.Secret).Placeholder(placeholder).OnSubmit(submit).Label("回答 Agent").Disabled(paused).Style(s.Grow(1), s.MinWidth(0), s.Height(31), s.Padding(0, 8), s.Background(t.Surface), s.Radius(6), s.TextColor(t.TextPrimary))
				}
				button(t, BtnPrimary, BtnXS, submit, func() { ui.Text("提交回答") }).Label("提交回答").Disabled(func() bool {
					if paused() {
						return true
					}
					if len(selected.Get()) > 0 {
						return false
					}
					return (a.host == nil || len(first.Choices) > 0 || first.FollowUp != "") && strings.TrimSpace(answer.Get()) == ""
				}).Style(s.NoShrink(true))
				if a.host != nil {
					button(t, BtnGhost, BtnXS, func() { respond("cancel") }, func() { ui.Text("取消") }).Label("取消回答").Disabled(paused)
				}
			})
		})
	}, func() {
		ui.Text(func() string {
			if entry().Request == data.RequestSending {
				return "正在提交…"
			}
			if entry().Request == data.RequestAnswered {
				if entry().Secret {
					return "已回答（内容已隐藏）"
				}
				return "已回应：" + entry().Answer
			}
			return "请求已失效"
		}).Selectable().Style(s.FontSize(12), s.TextColor(t.TextSecondary), s.MinWidth(0))
	})
}

func copyTimeline(t design.Tokens, label string, text func() string) ui.Element {
	c := ui.Current()
	copied := ui.NewSignal(false)
	var cancel func()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	return button(t, BtnGhost, BtnIconSM, func() {
		c.WriteClipboard(text())
		copied.Set(true)
		if cancel != nil {
			cancel()
		}
		cancel = c.After(1500*time.Millisecond, func() { copied.Set(false) })
	}, func() { ui.Show(copied.Get, func() { treeIcon(icons.Check, 14) }, func() { treeIcon(icons.Copy, 13) }) }).Label(label).Tooltip(label).Style(s.Width(24), s.Height(24))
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
	case data.ActivityThought, data.ActivityImageGen:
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
	case data.TurnDone:
		if turn.ElapsedSeconds >= 60 {
			return fmt.Sprintf("用时 %d 分 %d 秒", turn.ElapsedSeconds/60, turn.ElapsedSeconds%60)
		}
		if turn.ElapsedSeconds > 0 {
			return fmt.Sprintf("用时 %d 秒", turn.ElapsedSeconds)
		}
		return "已完成"
	default:
		return "完成状态未知"
	}
}
