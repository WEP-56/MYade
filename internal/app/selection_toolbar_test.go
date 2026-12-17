package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/design"
)

const quoteAction = "引用所选文本"

func TestSelectionToolbar(t *testing.T) {
	a := NewTimelinePreview()
	entries := a.convs[0].Messages[0].Turn.Entries
	first, last := entries[2].Text, entries[len(entries)-1].Text
	v := ui.NewTester(a.View, 1440, 900)
	defer v.Close()
	frame := func() { v.Advance(220 * time.Millisecond) }
	find := func(label string) ui.Rect {
		t.Helper()
		if r, ok := v.Find(label); ok {
			return r
		}
		t.Fatalf("%q not found", label)
		return ui.Rect{}
	}
	frame()
	openPreviewTurnProcess(t, v)
	before, after := find(first), find(last)
	start, end := ui.Point{X: before.X + 2, Y: before.Y + 10}, ui.Point{X: before.X + 100, Y: before.Y + 10}
	v.PressButton(start, 0, 1)
	v.MoveTo(end)
	frame()
	if _, ok := v.Find(quoteAction); ok {
		t.Error("showing while selecting")
	}
	v.ReleaseButton(end, 0)
	frame()
	bar := find(quoteAction)
	if find(first) != before || find(last) != after {
		t.Error("selection changed layout")
	}
	mid := (start.X + end.X) / 2
	if c := bar.Center(); c.X > mid+4 || c.X < mid-4 || bar.Y+bar.H > before.Y || bar.Y < before.Y-60 {
		t.Fatalf("action %v not over selection %v..%v", bar, start, end)
	}
	v.MoveTo(bar.Center())
	v.Key(ui.Ctrl, ui.KeyC)
	selected := v.Clipboard()
	if !strings.HasPrefix(selected, "我先检查") {
		t.Fatalf("lost copy: %q", selected)
	}
	if err := v.Click(quoteAction); err != nil {
		t.Fatal(err)
	}
	frame()
	if got := a.draft.Peek(); got != quotePassage(selected)+"\n\n" || !v.Focused("会话内容") {
		t.Fatalf("draft=%q, focus=%v", got, v.Focused("会话内容"))
	}
	if _, ok := v.Find(quoteAction); ok {
		t.Error("still showing after quote")
	}
	if len(v.Untracked())+len(v.StaticEffects()) > 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
}

func TestSelectionToolbarDismiss(t *testing.T) {
	a := NewTimelinePreview()
	entries := a.convs[0].Messages[0].Turn.Entries
	first, last := entries[2].Text, entries[len(entries)-1].Text
	a.convs[0].Messages = append(a.convs[0].Messages, data.Message{ID: "second-turn", Role: "user", Content: "第二轮", Turn: &data.Turn{State: data.TurnDone, Entries: []data.TimelineEntry{{ID: "next-answer", Kind: data.EntryText, Text: "这是另外一轮的回答。"}}}})
	ap := a.appearance.Peek()
	ap.Theme = design.SlateDark
	a.appearance.Set(ap)
	v := ui.NewTester(a.View, 960, 940)
	defer v.Close()
	frame := func() { v.Advance(220 * time.Millisecond) }
	visible := func(want bool) ui.Rect {
		t.Helper()
		frame()
		r, ok := v.Find(quoteAction)
		if ok != want {
			t.Fatalf("expected toolbar: %v, got %v", want, ok)
		}
		return r
	}
	drag := func(text string) ui.Rect {
		t.Helper()
		r, ok := v.Find(text)
		if !ok {
			t.Fatal(text)
		}
		v.Drag(ui.Point{X: r.X + 80, Y: r.Y + 10}, ui.Point{X: r.X + 1, Y: r.Y + 10})
		return visible(true)
	}
	frame()
	openPreviewTurnProcess(t, v)
	drag(first)
	v.Key(0, ui.KeyEscape)
	visible(false)
	v.Key(ui.Ctrl, ui.KeyEnter)
	if a.draft.Peek() != "" {
		t.Error("escape left action available")
	}
	drag(last)
	drag("这是另外一轮的回答。")
	v.Key(ui.Ctrl, ui.KeyEnter)
	visible(false)
	if got := a.draft.Peek(); !strings.HasPrefix(got, "> 这是另外") {
		t.Fatalf("wrong quote: %q", got)
	}
	drag(last)
	r, _ := v.Find(last)
	v.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + 10})
	visible(false)
	drag(last)
	v.Resize(740, 700)
	visible(false)
	if len(v.Untracked())+len(v.StaticEffects()) > 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
}

func TestSelectionToolbarScroll(t *testing.T) {
	a := NewTimelinePreview()
	entries := a.convs[0].Messages[0].Turn.Entries
	last := entries[len(entries)-1].Text
	entries[2].Text = strings.Repeat("前文足够长，可以验证滚动。\n\n", 25)
	v := ui.NewTester(a.View, 940, 700)
	defer v.Close()
	frame := func() { v.Advance(220 * time.Millisecond) }
	frame()
	openPreviewTurnProcess(t, v)
	if err := v.Click("跳到最新消息"); err != nil {
		t.Fatal(err)
	}
	frame()
	r, _ := v.Find(last)
	at := ui.Point{X: r.X + 10, Y: r.Y + 10}
	v.Drag(at, ui.Point{X: r.X + 110, Y: at.Y})
	frame()
	before, ok := v.Find(quoteAction)
	if !ok {
		t.Fatalf("no initial action at %v", r)
	}
	at.Y -= 145
	v.Scroll(at, 0, -42)
	frame()
	after, ok := v.Find(quoteAction)
	next, _ := v.Find(last)
	if !ok || next.Y == r.Y || after.Y-before.Y != next.Y-r.Y {
		t.Fatalf("action failed to follow selection: %v -> %v, text %v -> %v", before, after, r, next)
	}
	v.Scroll(at, 0, -370)
	frame()
	if _, ok := v.Find(quoteAction); ok {
		t.Error("action still visible after scrolling offscreen")
	}
	v.Scroll(at, 0, 412)
	frame()
	a.activeConv.Set("")
	frame()
	if _, ok := v.Find(quoteAction); ok {
		t.Error("action still visible in a different session")
	}
}
