package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
)

type turnFold struct {
	available bool
	hidden    map[string]bool
}

const foldMarker = "\x00myade:turn-process"

func projectTurnFold(turn *data.Turn) turnFold {
	if turn == nil || turn.State != data.TurnDone || turn.Stopping {
		return turnFold{}
	}
	lastText := -1
	for i, e := range turn.Entries {
		switch e.Kind {
		case data.EntryApproval, data.EntryQuestion:
			if e.Request != data.RequestAnswered {
				return turnFold{}
			}
		case data.EntrySteer:
			if e.Request == data.RequestSending {
				return turnFold{}
			}
		case data.EntryText:
			if strings.TrimSpace(e.Text) != "" {
				lastText = i
			}
		}
		if e.Card != nil && e.Card.Kind == "error" {
			return turnFold{}
		}
	}
	if lastText < 0 {
		return turnFold{}
	}
	hidden := make(map[string]bool)
	for i, e := range turn.Entries {
		switch e.Kind {
		case data.EntryText, data.EntryActivity, data.EntrySteer, data.EntryApproval, data.EntryQuestion:
			if i > lastText {
				// No reliably final reply after the last operation or interjection.
				// Older and incomplete histories stay open rather than guessing.
				return turnFold{}
			}
		case data.EntryNotice: // Non-error status notices are process context.
		default: // Preserve final cards, diff and media without requiring disclosure.
			continue
		}
		if i != lastText {
			hidden[e.ID] = true
		}
	}
	return turnFold{available: len(hidden) > 0, hidden: hidden}
}

func foldedTimelineRows(rows []timelineRow, fold turnFold, expanded bool) []timelineRow {
	if !fold.available {
		return rows
	}
	out := make([]timelineRow, 0, len(rows)+1)
	inserted := false
	for _, row := range rows {
		if fold.hidden[row.id] {
			if !inserted {
				out = append(out, timelineRow{id: foldMarker})
				inserted = true
			}
			if !expanded {
				continue
			}
		}
		out = append(out, row)
	}
	return out
}

func timelineFoldButton(t design.Tokens, seconds func() int, expanded *ui.Signal[bool]) {
	elapsed := func() string {
		n := max(0, seconds())
		if n >= 60 {
			return fmt.Sprintf("用时 %d 分 %d 秒", n/60, n%60)
		}
		if n > 0 {
			return fmt.Sprintf("用时 %d 秒", n)
		}
		return "用时不足 1 秒"
	}
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.ButtonBase().Label(func() string {
			if expanded.Get() {
				return "收起本轮过程：" + elapsed()
			}
			return "展开本轮过程：" + elapsed()
		}).OnClick(func() { expanded.Set(!expanded.Peek()) }).
			Style(s.Padding(3, 4), s.Gap(5), s.Align(s.Center), s.Radius(5), s.TextColor(t.TextMuted), s.Hover(s.Background(t.SurfaceHover))).Children(func() {
			ui.Text(elapsed).Style(s.FontSize(11))
			ui.Show(expanded.Get, func() { treeIcon(icons.ChevronDown, 11) }, func() { treeIcon(icons.ChevronRight, 11) })
		})
		ui.Box().Style(s.Grow(1), s.Height(1), s.Background(t.SurfaceHover))
	})
}
