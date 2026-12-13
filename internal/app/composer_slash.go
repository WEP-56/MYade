package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/design"
	"myade/internal/icons"
)

const slashPage = 5

// Reserve explicit app names so switching agent never turns a local
// shortcut into an unrelated command with the same name.
var localSlash = []agent.Command{
	{Name: "myade:model", Description: "选择 Agent、模型与思考强度"},
	{Name: "myade:usage", Description: "查看本机用量统计"},
}

func localCommand(name string) bool {
	return slices.ContainsFunc(localSlash, func(row agent.Command) bool { return row.Name == name })
}

// Like Kettu, prefer prefixes, then substring matches in the provider's order.
func slashMatches(cat *agent.Catalog, query string) []agent.Command {
	needle := strings.ToLower(query)
	var prefix, contains []agent.Command
	add := func(row agent.Command) {
		name := strings.ToLower(row.Name)
		if strings.HasPrefix(name, needle) {
			prefix = append(prefix, row)
		} else if strings.Contains(name, needle) || strings.Contains(strings.ToLower(row.Description), needle) {
			contains = append(contains, row)
		}
	}
	if cat != nil {
		for _, row := range cat.Commands {
			if !localCommand(row.Name) {
				add(row)
			}
		}
	}
	for _, row := range localSlash {
		add(row)
	}
	return append(prefix, contains...)
}

// Only a separate submit, never selecting an option, performs an action.
// The catalog can change underneath the draft on a handoff or reconnect.
func (a *App) handleSlash() bool {
	text := strings.TrimSpace(a.draft.Peek())
	name, args, command := agent.ParseCommand(text)
	if !command && text != "/" {
		return false
	}
	switch {
	case a.settingsLocked():
		a.pushToast("命令不能作为插话发送，请等本轮结束后再试", "neutral")
	case localCommand(name):
		if args != "" {
			a.pushToast("这条 MYade 命令不接受参数", "neutral")
			break
		}
		a.draft.Set("")
		switch name {
		case "myade:model":
			a.modelOpen.Set(true)
		case "myade:usage":
			a.usageOpen.Set(true)
		}
	default:
		if cat := a.liveCatalog(); cat != nil && slices.ContainsFunc(cat.Commands, func(c agent.Command) bool { return c.Name == name }) {
			return false
		}
		a.pushToast("当前 Agent 未提供此命令，未发送。输入 / 查看可用命令", "warn")
	}
	return true
}

func (a *App) commandSuggestions(t design.Tokens, editor func() *ui.TextAreaElement) func(ui.TextKey) bool {
	if a.host == nil {
		return func(ui.TextKey) bool { return false }
	}
	selected := ui.NewSignal(0)
	dismissed := ui.NewSignal(false)
	type trigger struct{ draft, agent, id string }
	active := ui.NewMemo(func() trigger {
		text := a.draft.Get()
		if !strings.HasPrefix(text, "/") || strings.ContainsAny(text[1:], "/@＠\\") || strings.IndexFunc(text, unicode.IsSpace) >= 0 || a.settingsLocked() {
			return trigger{}
		}
		if ed := editor(); ed != nil && (!ed.Focused() || ed.Composing()) {
			return trigger{}
		}
		return trigger{text, a.currentComposerConfig().agent, a.activeConv.Get()}
	})
	ui.Watch(active.Get, func(_, _ trigger) { selected.Set(0); dismissed.Set(false) })
	show := func() bool { return active.Get().draft != "" && !dismissed.Get() }
	// Fresh drafts can reach the composer without ever opening the model
	// picker. One existing neutral probe per opening; never per keystroke.
	waiting := ui.NewSignal(false)
	type scope struct{ agent, id string }
	ui.Watch(func() scope {
		if !show() || a.composerUnavailable() {
			return scope{}
		}
		t := active.Get()
		return scope{t.agent, t.id}
	}, func(key, _ scope) {
		waiting.Set(false)
		if key.agent == "" {
			return
		}
		cat := a.catalogs[key.id]
		if cat == nil || a.handoffPending() {
			a.probeCatalog(true)
			return
		}
		if key.agent != agent.Antigravity {
			return
		}
		// AGY can replace commands after a turn finishes. Read the active
		// session's latest list, never a different directory's probe.
		ctx, cancel := context.WithCancel(context.Background())
		ui.OnCleanup(cancel)
		waiting.Set(cat.Commands == nil)
		host, post := a.host, a.post
		go func() {
			rows := host.ReadSessionCommands(ctx, key.id)
			post(func() {
				if ctx.Err() != nil || a.closed {
					return
				}
				waiting.Set(false)
				if rows == nil || a.catalogs[key.id] != cat || a.handoffPending() || a.settingsLocked() {
					return
				}
				next := *cat
				next.Commands = rows
				a.catalogs[key.id] = &next
				a.bump(a.convRev)
			})
		}()
	})
	matches := ui.NewMemoFunc(func() []agent.Command {
		if !show() {
			return nil
		}
		return slashMatches(a.liveCatalog(), active.Get().draft[1:])
	}, slices.Equal)
	index := func() int { return max(0, min(selected.Get(), len(matches.Get())-1)) }
	choose := func(row agent.Command) {
		if !show() || !slices.Contains(matches.Get(), row) || editor() == nil {
			return
		}
		editor().ReplaceText(0, utf8.RuneCountInString(a.draft.Peek()), "/"+row.Name+" ")
		editor().Focus()
	}
	ui.Show(show, func() {
		ui.Column().KeepFocus().Style(s.Width(s.Fill), s.MinWidth(0), s.Background(t.Sunken), s.Gap(2), s.Padding(5), s.Radius(9)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, 5), s.Height(24), s.Gap(5)).Children(func() {
				ui.Text(func() string {
					label := a.agentName(active.Get().agent)
					if a.modelProbe().loading || waiting.Get() {
						return label + " · 读取中…"
					}
					n := len(matches.Get())
					if n == 0 {
						return label + " · 无匹配命令"
					}
					return fmt.Sprintf("%s · %d/%d", label, index()+1, n)
				}).Style(s.MinWidth(0), s.Grow(1), s.SingleLine(true), s.FontSize(11), s.TextColor(t.TextSecondary))
				ui.Text("↑ ↓ 选择   Tab / Enter 插入   Esc 关闭").Style(s.SingleLine(true), s.MinWidth(0), s.FontSize(10.5), s.TextColor(t.TextMuted))
				ui.Show(func() bool { return len(matches.Get()) > slashPage }, func() {
					page := func(delta int) {
						pages := (len(matches.Get()) + slashPage - 1) / slashPage
						if pages > 0 {
							selected.Set((index()/slashPage + delta + pages) % pages * slashPage)
						}
						editor().Focus()
					}
					iconButton(t, BtnGhost, BtnIconSM, icons.ArrowLeft, 12, "上一页命令", "上一页命令", func() { page(-1) })
					iconButton(t, BtnGhost, BtnIconSM, icons.ArrowRight, 12, "下一页命令", "下一页命令", func() { page(1) })
				})
			})
			ui.Show(func() bool {
				return !a.modelProbe().loading && !waiting.Get() && active.Get().draft == "/" && (a.liveCatalog() == nil || len(a.liveCatalog().Commands) == 0)
			}, func() {
				ui.Text(func() string {
					if active.Get().agent == agent.Antigravity {
						if a.modelProbe().problem != "" && (a.catalogs[a.activeConv.Get()] == nil || a.handoffPending()) {
							return "Antigravity 目录读取失败，请重新输入 / 重试"
						}
						if cat := a.liveCatalog(); cat == nil || cat.Commands == nil {
							return "Antigravity 暂未返回命令列表，请重新输入 / 重试"
						}
						return "Antigravity 返回了空命令列表，仅显示 MYade 本地操作"
					}
					return "Agent 暂未提供命令，仅显示 MYade 本地操作"
				}).Style(s.MinWidth(0), s.SingleLine(true), s.Padding(3, 6), s.FontSize(11), s.TextColor(t.TextMuted))
			})
			pageRows := func() []agent.Command {
				rows := matches.Get()
				start := index() / slashPage * slashPage
				return rows[start:min(start+slashPage, len(rows))]
			}
			ui.ForStore(pageRows, func(c agent.Command) string { return c.Name }, func(row *ui.Store[agent.Command]) {
				name := row.Peek().Name
				highlighted := func() bool { rows := matches.Get(); return len(rows) > 0 && rows[index()].Name == name }
				ui.ButtonBase().Label("插入命令 /"+name).Style(treeRowStyle(t, 30, 7), s.Width(s.Fill), s.MinWidth(0), s.Gap(8), s.When(highlighted, s.Background(t.AccentSoft))).Tooltip(func() string {
					cmd := row.Get()
					return strings.TrimSpace("/" + name + " " + cmd.Hint + "\n" + cmd.Description)
				}).OnClick(func() { choose(row.Peek()) }).Children(func() {
					ui.Text("/"+name).Style(s.TextColor(t.Accent), s.SingleLine(true), s.MinWidth(0), s.FontWeight(s.Medium), s.FontSize(12))
					ui.Text(func() string { cmd := row.Get(); return strings.TrimSpace(cmd.Hint + " " + cmd.Description) }).Style(s.TextColor(t.TextSecondary), s.MinWidth(0), s.Grow(1), s.SingleLine(true), s.FontSize(11.5))
					ui.Text(func() string {
						if localCommand(name) {
							return "MYade 本地"
						}
						if active.Get().agent == agent.Codex {
							return "Codex 技能"
						}
						return a.agentName(active.Get().agent)
					}).Style(s.TextColor(t.TextMuted), s.FontSize(10.5), s.NoShrink(true))
				})
			})
		})
	})
	return func(k ui.TextKey) bool {
		if !show() || k.Mods != 0 && (k.Key != ui.KeyEnter || k.Mods&ui.Shift != 0) {
			return false
		}
		if editor().Composing() {
			return k.Key == ui.KeyEnter
		}
		if lo, hi := editor().TextSelection(); lo != hi || hi != utf8.RuneCountInString(k.Text()) {
			dismissed.Set(true)
			return k.Key == ui.KeyEnter
		}
		if k.Key == ui.KeyHome || k.Key == ui.KeyLeft {
			dismissed.Set(true)
			return false
		}
		if k.Key == ui.KeyEscape {
			dismissed.Set(true)
			return true
		}
		rows := matches.Get()
		if len(rows) == 0 {
			return false
		}
		switch k.Key {
		case ui.KeyUp:
			selected.Set((index() + len(rows) - 1) % len(rows))
		case ui.KeyDown:
			selected.Set((index() + 1) % len(rows))
		case ui.KeyTab, ui.KeyEnter:
			choose(rows[index()])
		default:
			return false
		}
		return true
	}
}
