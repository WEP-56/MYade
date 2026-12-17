package app

import (
	"strings"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
)

// Only display recognized outcomes here: provider/user answer strings often
// contain long form data, and are never copied into the collapsed row.
func requestOutcome(e data.TimelineEntry) (text string, allowed, denied bool) {
	answer := strings.TrimSpace(e.Answer)
	lower := strings.ToLower(answer)
	switch {
	case lower == "cancel" || strings.HasPrefix(answer, "已取消") || strings.HasPrefix(answer, "取消操作"):
		return "已取消", false, false
	case e.Kind == data.EntryQuestion:
		return "已回答", false, false
	case strings.Contains(answer, "拒绝") || lower == "denied" || lower == "reject":
		return "已拒绝", false, true
	case strings.HasPrefix(answer, "始终允许"):
		return "始终允许", true, false
	case strings.HasPrefix(answer, "仅允许") || strings.HasPrefix(answer, "允许本次") || strings.HasPrefix(answer, "允许一次"):
		return "仅允许这次", true, false
	}
	for _, choice := range e.Choices {
		if answer != "" && choice.Label == answer {
			if choice.Allow {
				return "已允许", true, false
			}
			return "已拒绝", false, true
		}
	}
	if answer == "已允许" || answer == "允许" {
		return "已允许", true, false
	}
	return "已回应", false, false
}

func requestSummary(e data.TimelineEntry) string {
	fallback := "权限审批"
	if e.Kind == data.EntryQuestion {
		fallback = "Agent 提问"
	}
	if e.Secret {
		return fallback
	}
	title := strings.Join(strings.Fields(e.Title), " ")
	if title == "" {
		return fallback
	}
	lower := strings.ToLower(title)
	for _, marker := range []string{"password", "passwd", "token", "api_key", "api-key", "apikey", "secret", "credential", "bearer ", "密码", "密钥", "凭据", "令牌"} {
		if strings.Contains(lower, marker) {
			return fallback
		}
	}
	// Commands/details stay behind disclosure even if an adapter puts
	// command syntax in the title instead of in the body.
	if strings.ContainsAny(title, "`=\"'<>/\\") || strings.IndexFunc(title, unicode.IsControl) >= 0 {
		return fallback
	}
	return title
}

func settledRequest(e data.TimelineEntry) bool {
	return (e.Kind == data.EntryApproval || e.Kind == data.EntryQuestion) && e.Request == data.RequestAnswered
}

func timelineRequestSummary(t design.Tokens, entry func() data.TimelineEntry, details func()) {
	type outcome struct {
		kind            data.EntryKind
		status          string
		allowed, denied bool
	}
	ui.DynamicOn(func() outcome {
		e := entry()
		status, allowed, denied := requestOutcome(e)
		return outcome{e.Kind, status, allowed, denied}
	}, func(result outcome) {
		open := ui.NewSignal(false)
		status, allowed, denied := result.status, result.allowed, result.denied
		svg, color := icons.CheckCircle2, t.TextSecondary
		if allowed {
			color = t.StatusOk
		} else if denied {
			svg, color = icons.X, t.StatusDanger
		} else if result.kind == data.EntryApproval {
			svg = icons.ShieldCheck
		}
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.ButtonBase().Label(func() string {
				if open.Get() {
					return "收起详情：" + status
				}
				return "查看详情：" + status
			}).OnClick(func() { open.Set(!open.Peek()) }).
				Style(s.Width(s.Fill), s.MinWidth(0), s.Height(29), s.Padding(0, 8), s.Gap(6),
					s.Align(s.Center), s.Radius(7), s.Background(t.Sunken.Alpha(.48)), s.TextColor(color),
					s.Hover(s.Background(t.SurfaceHover)), s.Cursor(s.CursorPointer)).
				Children(func() {
					ui.Box().Style(s.NoShrink(true), s.TextColor(color)).Children(func() { treeIcon(svg, 13) })
					ui.Text(func() string { return requestSummary(entry()) }).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(11.5), s.TextColor(t.TextMuted))
					ui.Text(status).Style(s.NoShrink(true), s.FontSize(11.5), s.TextColor(color))
					ui.Box().Style(s.NoShrink(true), s.TextColor(t.TextMuted)).Children(func() {
						ui.Show(open.Get, func() { treeIcon(icons.ChevronDown, 12) }, func() { treeIcon(icons.ChevronRight, 12) })
					})
				})
			ui.Show(open.Get, details)
		})
	})
}
