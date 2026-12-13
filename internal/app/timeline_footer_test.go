package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
)

func (v liveTestUI) clickReplyAction(t *testing.T, label string) {
	t.Helper()
	if err := v.Hover(label); err != nil {
		t.Fatal(err)
	}
	v.click(t, label)
}

func TestFinalReply(t *testing.T) {
	progress := data.TimelineEntry{Kind: data.EntryText, Text: "正在检查"}
	tool := data.TimelineEntry{Kind: data.EntryActivity}
	answer := data.TimelineEntry{Kind: data.EntryText, Text: "  结果\n"}
	notice := data.TimelineEntry{Kind: data.EntryNotice}
	diff := data.TimelineEntry{Kind: data.EntryCard, Card: &data.CardDetail{Kind: "diff"}}
	turn := &data.Turn{Entries: []data.TimelineEntry{progress, tool, answer, notice, diff}}
	for _, state := range []data.TurnState{data.TurnRunning, data.TurnFailed, data.TurnStopped} {
		turn.State = state
		if got := finalReply(turn); got != "" {
			t.Errorf("unexpected copy in %s: %q", state, got)
		}
	}
	turn.State = data.TurnDone
	if got := finalReply(turn); got != answer.Text {
		t.Errorf("expected exact final reply, got %q", got)
	}
	turn.Entries = []data.TimelineEntry{progress, tool, diff}
	if got := finalReply(turn); got != "" {
		t.Errorf("exposed progress as answer: %q", got)
	}
}

func TestTimelineReplyActions(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	const copyLabel, forkLabel = "复制 Agent 正文", "从此分支：检查文件"
	const answer = "**已完成**，文件可用。"
	run := v.send(t, "检查文件")
	run.sink(agent.Event{Text: "我先检查文件。"})
	run.sink(agent.Event{Activity: &agent.Activity{ID: "read", Kind: "read", Status: "completed", Title: "读取文件"}})
	run.sink(agent.Event{Text: answer})
	run.sink(agent.Event{Usage: &agent.Usage{ContextUsed: 39033, ContextWindow: 258400, Total: 852179}})
	v.Frame()
	if _, ok := v.Find(copyLabel); ok {
		t.Fatal("copy shown before turn completed")
	}
	run.finish(nil)
	v.Frame()
	v.MoveTo(ui.Point{X: 2, Y: 2})
	v.Advance(300 * time.Millisecond)
	copyRect, ok := v.Find(copyLabel)
	if !ok {
		t.Fatal("no final copy button")
	}
	forkRect, ok := v.Find(forkLabel)
	if !ok || forkRect.Center().Y != copyRect.Center().Y {
		t.Fatalf("actions not in a single row: %v %v", copyRect, forkRect)
	}
	copies := 0
	for _, info := range v.AccessAll() {
		if info.Name == copyLabel && info.Role == ui.RoleButton {
			copies++
		}
	}
	if copies != 1 {
		t.Fatalf("expected exactly one accessible copy, got %d", copies)
	}
	// Read local pixels, not the rest of the screen (caret etc.).
	painted := func() bool {
		img := v.Image()
		x, y := int(copyRect.X), int(copyRect.Y)
		bg := img.RGBAAt(x, y)
		for i := 2; i < int(copyRect.W)-2; i++ {
			for j := 2; j < int(copyRect.H)-2; j++ {
				if img.RGBAAt(x+i, y+j) != bg {
					return true
				}
			}
		}
		return false
	}
	if painted() || v.Click(copyLabel) == nil || v.Click(forkLabel) == nil {
		t.Fatal("hidden actions are painted or clickable")
	}
	v.capture(t, "timeline-actions-away")
	v.MoveTo(ui.Point{X: copyRect.X + copyRect.W + 3, Y: copyRect.Center().Y})
	if !painted() {
		t.Fatal("nearby pointer did not reveal actions")
	}
	v.capture(t, "timeline-actions-near")
	v.click(t, copyLabel)
	if got := v.Clipboard(); got != answer {
		t.Fatalf("copied %q", got)
	}
	v.MoveTo(ui.Point{X: 2, Y: 2})
	v.Advance(300 * time.Millisecond)
	if painted() {
		t.Fatal("mouse click pinned actions on leave")
	}
	if err := v.Focus(copyLabel); err != nil {
		t.Fatal(err)
	}
	if !painted() {
		t.Fatal("keyboard focus did not reveal actions")
	}
	v.Key(0, ui.KeyTab)
	if !v.Focused(forkLabel) || !painted() {
		t.Fatal("Tab failed to reach fork with actions visible")
	}
	v.Key(0, ui.KeyTab)
	if painted() || v.Focused(forkLabel) {
		t.Fatal("keyboard focus trapped")
	}
	if rect, _ := v.Find(copyLabel); rect != copyRect {
		t.Fatalf("action row moved from %v to %v", copyRect, rect)
	}
}
