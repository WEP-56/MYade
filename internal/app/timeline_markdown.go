package app

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"myade/internal/design"
	"myade/internal/icons"
)

// Only describe a destination here. The workspace panel owns navigation.
type previewTarget struct{ kind, address string }

var codePath = regexp.MustCompile("^(?:[A-Za-z]:)?(?:[./\\\\~]|[[:alnum:]_\\p{Han}-]|%[[:xdigit:]]{2})+[.][[:alnum:]_+-]{1,16}(?::[0-9]+(?::[0-9]+)?|#L[0-9]+(?:-L?[0-9]+)?)?$")

func previewOf(dest string) previewTarget {
	lower := strings.ToLower(dest)
	switch {
	case strings.HasPrefix(lower, "https://"), strings.HasPrefix(lower, "http://"):
		if address := webAddress(dest); address != "" {
			return previewTarget{"网页", address}
		}
	case strings.HasPrefix(lower, "file:"), codePath.MatchString(dest), designPath(dest) && !strings.Contains(dest, "://"), strings.HasPrefix(dest, "/"), strings.HasPrefix(dest, "./"), strings.HasPrefix(dest, "../"), strings.Contains(dest, ":\\"):
		return previewTarget{"文件", dest}
	}
	return previewTarget{}
}
func (p previewTarget) hint() string {
	if p.kind == "" {
		return "暂不支持此链接"
	}
	if p.kind == "文件" && designPath(p.address) {
		return p.address + "\n点击后在设计画布中打开"
	}
	if p.kind == "文件" {
		return p.address + "\n点击后在右侧栏文件面板预览"
	}
	return p.address + "\n点击后定位到右侧栏网页面板"
}

func (a *App) timelineMarkdown(t design.Tokens, text func() string, done func() bool) *markdown.ViewElement {
	th := &markdown.Theme{FontSize: 14, LineHeight: 1.55, CodeLineHeight: 1.45, BlockSpacing: .78, ItemSpacing: .26,
		Text: t.TextPrimary, Strong: t.TextPrimary, Muted: t.TextMuted, Link: t.Accent, Code: t.TextPrimary, CodeBackground: t.Sunken,
		CodeBlockBackground: t.CodeBg, CodeBlockBorder: t.SurfaceHover, CodeBlockRadius: 11, QuoteBar: t.TextMuted, QuoteText: t.TextSecondary,
		Rule: t.SurfaceHover, TableHeader: t.Sunken, TableBorder: t.SurfaceHover, Checkbox: t.Accent}
	for i, size := range []float32{1.36, 1.22, 1.1, 1, .97, .94} {
		th.Headings[i] = markdown.HeadingStyle{Size: size, Weight: s.Semibold, Color: t.TextPrimary, Top: 1, Bottom: .5}
	}
	o := &markdown.Options{Theme: th, WrapCode: true, Reveal: &markdown.Reveal{Unit: markdown.AtOnce, Fade: 120 * time.Millisecond},
		CodeLink: func(code string) (string, bool) {
			return code, previewOf(code).kind != "" && !strings.ContainsAny(code, "\r\n\t")
		},
		OnLink: func(dest string) {
			if previewOf(dest).kind != "" {
				a.activatePreview(dest)
			}
		},
		Preview: func(dest string) func(ui.Element) {
			p := previewOf(dest)
			return func(tip ui.Element) {
				tip.Style(s.Padding(7, 10), s.MaxWidth(340))
				ui.Text(p.hint()).Style(s.FontSize(12), s.MinWidth(0))
			}
		},
		LinkMenu:  a.chatLinkMenu,
		CodeBlock: func(b *markdown.CodeBlockView) { timelineCode(t, b) },
	}
	if done != nil {
		return markdown.Stream(text, done, o)
	}
	return markdown.View(text, o)
}

func timelineCode(t design.Tokens, b *markdown.CodeBlockView) {
	expanded := ui.NewSignal(false)
	lines := ui.NewMemo(func() int { return strings.Count(strings.TrimSuffix(b.Code(), "\n"), "\n") + 1 })
	foldable := func() bool { return lines.Get() > 20 }
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Overflow(s.Clip), s.Background(t.CodeBg), s.Radius(11), s.BorderWidth(1), s.BorderColor(t.SurfaceHover)).Children(func() {
		ui.Row().Unselectable().Style(s.Padding(4, 7, 4, 12), s.Gap(6), s.Align(s.Center), s.TextColor(t.TextMuted)).Children(func() {
			treeIcon(icons.FileCode2, 13)
			ui.Text(b.Info).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(11.5))
			ui.Show(b.Open, func() { workDots(t) })
			copyTimeline(t, "复制代码", b.Code)
		})
		ui.Show(func() bool { return foldable() && !expanded.Get() }, func() {
			ui.Text(func() string { return strings.Join(strings.SplitN(b.Code(), "\n", 8)[:7], "\n") }).Style(s.Font("monospace"), s.FontSize(12.25), s.LineHeight(1.45), s.Padding(3, 12, 8), s.MinWidth(0), s.TextColor(t.TextPrimary))
		}, func() { b.Body() })
		ui.Show(foldable, func() {
			title := func() string {
				if expanded.Get() {
					return "收起代码"
				}
				return fmt.Sprintf("展开剩余 %d 行", lines.Get()-7)
			}
			button(t, BtnGhost, BtnXS, func() { expanded.Set(!expanded.Peek()) }, func() { ui.Text(title) }).Label(title).Style(s.Width(s.Fill))
		})
	})
}

// User input is literal, including shell output, numbered lines and stars.
// Only quoted passages and complete fenced blocks get their own surface.
type sentPart struct{ kind, text string }

func sentParts(src string) []sentPart {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var parts []sentPart
	plain := 0
	flush := func(end int) {
		if end > plain {
			if p := strings.Trim(strings.Join(lines[plain:end], "\n"), "\n"); p != "" {
				parts = append(parts, sentPart{"text", p})
			}
		}
	}
	for i := 0; i < len(lines); {
		line := lines[i]
		if strings.HasPrefix(line, "> ") || line == ">" {
			flush(i)
			var quote []string
			for i < len(lines) && (strings.HasPrefix(lines[i], "> ") || lines[i] == ">") {
				q := strings.TrimPrefix(strings.TrimPrefix(lines[i], ">"), " ")
				quote = append(quote, strings.Replace(q, "\\>", ">", 1))
				i++
			}
			parts = append(parts, sentPart{"quote", strings.Join(quote, "\n")})
			plain = i
			continue
		}
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			fence := line[:len(line)-len(strings.TrimLeft(line, line[:1]))]
			j := i + 1
			for ; j < len(lines); j++ {
				end := strings.TrimSpace(lines[j])
				if len(end) >= len(fence) && strings.Trim(end, fence[:1]) == "" {
					break
				}
			}
			if j == len(lines) {
				break
			}
			flush(i)
			parts = append(parts, sentPart{"code", strings.Join(lines[i:j+1], "\n")})
			i = j + 1
			plain = i
			continue
		}
		i++
	}
	flush(len(lines))
	return parts
}
func (a *App) sentText(t design.Tokens, text func() string) {
	ui.DynamicOn(text, func(src string) {
		for _, part := range sentParts(src) {
			switch part.kind {
			case "code":
				a.timelineMarkdown(t, func() string { return part.text }, nil)
			case "quote":
				expanded := ui.NewSignal(false)
				ui.Column().Style(s.MinWidth(0), s.PaddingLeft(10), s.BorderWidth(0, 0, 0, 2), s.BorderColor(t.TextMuted)).Children(func() {
					q := ui.Text(part.text).Selectable().Style(s.MinWidth(0), s.FontSize(13), s.TextColor(t.TextSecondary), s.LineHeight(1.45), s.When(func() bool { return !expanded.Get() }, s.MaxLines(4)))
					truncated := q.Truncated()
					ui.Show(func() bool { return expanded.Get() || truncated.Get() }, func() {
						label := func() string {
							if expanded.Get() {
								return "收起引用"
							}
							return "展开引用"
						}
						ui.ButtonBase().Label(label).OnClick(func() { expanded.Set(!expanded.Peek()) }).Style(s.AlignSelf(s.Start), s.TextColor(t.Accent), s.FontSize(11), s.PaddingY(3)).Children(func() { ui.Text(label) })
					})
				})
			default:
				style := s.Of(s.MinWidth(0), s.LineHeight(1.55), s.FontSize(14), s.TextColor(t.TextPrimary))
				if !sentURL.MatchString(part.text) {
					ui.Text(part.text).Selectable().Style(style)
					continue
				}
				// A Selectable directly on MyGo's RichText replaces its run
				// menus. Give the paragraph its own selection scope instead.
				ui.Column().Selectable().Style(s.MinWidth(0)).Children(func() {
					a.sentParagraph(t, part.text).Style(style)
				})
			}
		}
	})
}

// Sent prose is deliberately not Markdown. Only the actual URL becomes
// clickable; punctuation and surrounding text keep their literal spelling.
var sentURL = regexp.MustCompile("(?i)https?://[^\\s<>\"'`，。！？；：（）【】《》“”‘’]+")

func (a *App) sentParagraph(t design.Tokens, text string) ui.Element {
	return ui.RichText(func() {
		start := 0
		for _, match := range sentURL.FindAllStringIndex(text, -1) {
			raw := strings.TrimRight(text[match[0]:match[1]], ".,!?;:")
			for _, pair := range []string{"()", "[]", "{}"} {
				extra := strings.Count(raw, pair[1:]) - strings.Count(raw, pair[:1])
				for extra > 0 && strings.HasSuffix(raw, pair[1:]) {
					raw = raw[:len(raw)-1]
					extra--
				}
			}
			dest := webAddress(raw)
			if dest == "" {
				continue
			}
			if match[0] > start {
				ui.Text(text[start:match[0]])
			}
			ui.Text(raw).Style(s.TextColor(t.Accent), s.Hover(s.Underline(true))).Tooltip(previewOf(dest).hint()).OnClick(func() { a.activatePreview(dest) }).
				ContextMenu(func(m *ui.Menu) { a.chatLinkMenu(m, dest) })
			start = match[0] + len(raw)
		}
		if start < len(text) {
			ui.Text(text[start:])
		}
	})
}

func quotePassage(src string) string {
	src = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n"))
	if src == "" {
		return ""
	}
	if chars := []rune(src); len(chars) > 2000 {
		src = strings.TrimSpace(string(chars[:2000])) + "…"
	}
	var out []string
	for _, line := range strings.Split(src, "\n") {
		if line == "" {
			if len(out) > 0 && out[len(out)-1] != ">" {
				out = append(out, ">")
			}
			continue
		}
		if rest := strings.TrimLeft(line, " "); strings.HasPrefix(rest, ">") && len(line)-len(rest) <= 3 {
			line = line[:len(line)-len(rest)] + "\\" + rest
		}
		out = append(out, "> "+line)
	}
	return strings.Join(out, "\n")
}
func selectedPassage(parts []ui.SelectedText) string {
	var words []string
	for _, p := range parts {
		text := []rune(p.Text)
		if p.Start < 0 || p.End < p.Start || p.End > len(text) {
			return "" // The stream replaced the text before selection cleanup.
		}
		words = append(words, string(text[p.Start:p.End]))
	}
	return strings.Join(words, "\n")
}
func (a *App) quoteReply(src string) {
	c := a.activeConversation()
	if c == nil || c.Archived {
		return
	}
	q := quotePassage(src)
	if q == "" {
		return
	}
	draft := a.draft.Peek()
	if draft != "" {
		draft = strings.TrimRight(draft, "\r\n") + "\n\n"
	}
	a.draft.Set(draft + q + "\n\n")
	a.composerInput.Focus()
}
