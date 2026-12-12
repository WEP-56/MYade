package app

import (
	"context"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
	"myade/internal/workspace"
)

type fileMention struct {
	start, end int // rune offsets, like MyGo TextSelection and ReplaceText
	query      string
}

// Kettu's word boundary includes CJK prose without spaces, but not the
// middle of an email address. Only the span up to the caret is consumed.
func mentionAt(text string, start, end int) fileMention {
	if start != end || end <= 0 || !strings.ContainsAny(text, "@＠") {
		return fileMention{}
	}
	rs := []rune(text)
	if end > len(rs) {
		return fileMention{}
	}
	for i := end - 1; i >= 0 && end-i <= 256; i-- {
		r := rs[i]
		if r == '@' || r == '＠' {
			if i == 0 || unicode.IsSpace(rs[i-1]) || rs[i-1] > 127 {
				return fileMention{i, end, string(rs[i+1 : end])}
			}
			break
		}
		if unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune("\"'<>", r) {
			break
		}
	}
	return fileMention{}
}

const mentionLimit = 50

func mentionMatches(paths []string, query string) []string {
	q := strings.ToLower(strings.ReplaceAll(query, "\\", "/"))
	var buckets [3][]string
	for _, name := range paths {
		key := strings.ToLower(name)
		base := path.Base(key)
		var group int
		switch {
		case base == q || key == q:
		case strings.HasPrefix(base, q) || strings.HasPrefix(key, q):
			group = 1
		case strings.Contains(key, q):
			group = 2
		default:
			continue
		}
		if len(buckets[group]) < mentionLimit {
			buckets[group] = append(buckets[group], name)
		}
	}
	all := slices.Concat(buckets[:]...)
	return all[:min(len(all), mentionLimit)]
}

type mentionScope struct{ root, conversation string }

func (a *App) mentionSuggestions(t design.Tokens, editor func() *ui.TextAreaElement) (func(ui.TextKey) bool, func(ui.InputEvent)) {
	// TextSelection reads no signal. Invalidate on caret moves even if no
	// text changed; Read after a movement key was processed.
	movement := ui.NewSignal(0)
	observe := func(e ui.InputEvent) {
		switch e.Kind {
		case ui.InputPointerUp, ui.InputCommand:
			a.bump(movement)
		case ui.InputKeyUp:
			switch e.Key {
			case ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown, ui.KeyHome, ui.KeyEnd, ui.KeyPageUp, ui.KeyPageDown, ui.KeyA:
				a.bump(movement)
			}
		}
	}
	read := func() fileMention {
		movement.Get()
		text := a.draft.Get()
		ed := editor()
		if ed == nil || !ed.Focused() || ed.Composing() {
			return fileMention{}
		}
		start, end := ed.TextSelection()
		return mentionAt(text, start, end)
	}
	token := ui.NewMemo(read)
	dismissed := ui.NewSignal(fileMention{})
	selected := ui.NewSignal(0)
	ui.Watch(token.Get, func(next, prev fileMention) {
		selected.Set(0)
		if next != prev {
			dismissed.Set(fileMention{})
		}
	})
	scope := ui.NewMemo(func() mentionScope {
		m := token.Get()
		if m.end == 0 || m == dismissed.Get() {
			return mentionScope{}
		}
		p := a.activeProject()
		if p.Hidden || p.Path == "" {
			return mentionScope{}
		}
		return mentionScope{p.Path, a.activeConv.Get()}
	})
	var rows *ui.Memo[[]string]
	accept := func(name string) {
		m := token.Peek()
		key := scope.Peek()
		if key.root == "" || key.root != a.projectRoot() || key.conversation != a.activeConv.Peek() || m != read() || rows == nil || !slices.Contains(rows.Peek(), name) {
			return
		}
		full := filepath.Join(key.root, filepath.FromSlash(name))
		if a.addAttachment(data.Attachment{Kind: "reference", Path: full, Label: name}) {
			editor().ReplaceText(m.start, m.end, "")
		}
	}
	ui.DynamicOn(scope.Get, func(key mentionScope) {
		if key.root == "" {
			return
		}
		// One bounded snapshot per opening. Typing only filters it in
		// memory; leaving the token or project cancels unfinished work.
		type snapshot struct {
			workspace.ReferenceList
			failed bool
		}
		files := ui.NewAsync(nil, func(ctx context.Context, _ struct{}) (snapshot, error) {
			list, err := workspace.References(ctx, key.root)
			return snapshot{list, err != nil}, nil
		})
		current := ui.NewMemoFunc(func() []string {
			return mentionMatches(files.Get().Paths, token.Get().query)
		}, slices.Equal)
		rows = current
		ui.OnCleanup(func() { rows = nil })
		hint := func(label string) {
			ui.Text(label).Style(s.Padding(4, 8), s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true), s.MinWidth(0))
		}
		ui.Column().KeepFocus().Style(s.Width(s.Fill), s.MinWidth(0), s.Background(t.Sunken), s.Gap(2), s.Padding(5), s.Radius(9)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, 5), s.Height(24), s.Gap(5)).Children(func() {
				ui.Text("引用文件").Style(s.MinWidth(0), s.Grow(1), s.SingleLine(true), s.FontSize(11), s.TextColor(t.TextSecondary))
				ui.Text("↑ ↓ 选择   Tab / Enter 引用   Esc 关闭").Style(s.MinWidth(0), s.SingleLine(true), s.FontSize(10.5), s.TextColor(t.TextMuted))
			})
			ui.Loading(func() { hint("正在读取工作区文件名…") }, func() {
				ui.Dynamic(func() {
					list := current.Get()
					if files.Get().failed {
						hint("无法读取工作区文件")
						return
					}
					if len(list) == 0 {
						hint("没有匹配的文件")
					}
					if files.Get().Truncated {
						hint("仅列出部分文件，也可以用「+」选择文件")
					}
					ui.Column().Style(s.Width(s.Fill), s.MaxHeight(152), s.Overflow(s.Scroll)).Children(func() {
						for i, name := range list {
							active := func() bool { return selected.Get() == i }
							row := ui.ButtonBase().Label("引用文件："+name).Tooltip(name).Style(treeRowStyle(t, 30, 8), s.Justify(s.Start), s.NoShrink(true), s.MinWidth(0), s.When(active, s.Background(t.AccentSoft), s.TextColor(t.Accent))).OnClick(func() { accept(name) }).Children(func() {
								treeIcon(icons.FileCode2, 14)
								ui.Text(path.Base(name)).Style(s.FontSize(12), s.MinWidth(0), s.SingleLine(true))
								if dir := path.Dir(name); dir != "." {
									ui.Text(dir+"/").Style(s.FontSize(11), s.MinWidth(0), s.SingleLine(true), s.TextColor(t.TextMuted))
								}
							})
							ui.Watch(active, func(on, _ bool) {
								if on {
									row.ScrollIntoView(ui.ScrollIntoViewOptions{})
								}
							})
						}
					})
				})
			})
		})
	})
	return func(k ui.TextKey) bool {
		if k.Mods != 0 || scope.Peek().root == "" || read() != token.Peek() {
			return false
		}
		switch k.Key {
		case ui.KeyEscape:
			dismissed.Set(token.Peek())
			return true
		case ui.KeyUp, ui.KeyDown, ui.KeyEnter, ui.KeyTab:
			if rows == nil {
				return k.Key != ui.KeyTab
			}
			list := rows.Peek()
			if len(list) == 0 {
				return k.Key != ui.KeyTab
			}
			i := selected.Peek() % len(list)
			switch k.Key {
			case ui.KeyUp:
				selected.Set((i + len(list) - 1) % len(list))
			case ui.KeyDown:
				selected.Set((i + 1) % len(list))
			case ui.KeyEnter, ui.KeyTab:
				accept(list[i])
			}
			return true
		}
		return false
	}, observe
}
