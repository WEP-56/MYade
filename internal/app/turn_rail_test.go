package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/data"
)

func railFixture(n int) []data.Message {
	var messages []data.Message
	for i := 1; i <= n; i++ {
		text := fmt.Sprintf("第 %d 次讨论：如何让界面更安静？", i)
		reply := fmt.Sprintf("建议 %d：让预览浮在对话上方，只展示用户问题和本轮最后的回答。", i)
		if i == 6 {
			reply += strings.Repeat("滚动时标出当前阅读位置，移开鼠标后恢复为短线。", 14)
		}
		messages = append(messages, data.Message{ID: fmt.Sprintf("turn-%d", i), Role: "user", AgentID: "codex", Content: text, Timestamp: "12:30", Turn: &data.Turn{State: data.TurnDone, Entries: []data.TimelineEntry{{ID: "answer", Kind: data.EntryText, Text: reply}}}})
	}
	return messages
}

func TestTurnRailJumpAndPreview(t *testing.T) {
	a := NewTimelinePreview()
	a.timelinePreview = false
	c := a.activeConversation()
	c.Messages = railFixture(4)
	a.draft.Set("未发草稿")
	tt := ui.NewTester(a.View, 1280, 850)
	defer tt.Close()
	frame := func() { tt.Advance(440 * time.Millisecond) }
	capture := func(name string) {
		if dir := os.Getenv("MYADE_QA_DIR"); dir != "" {
			f, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
	}
	find := func(label string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %s", label)
		}
		return r
	}
	frame()
	if _, ok := tt.Find("会话时间线"); ok {
		t.Fatal("not enough turns")
	}
	c.Messages = railFixture(5)
	a.bump(a.convRev)
	frame()
	find("会话时间线")
	c.Messages = append(c.Messages, railFixture(15)[5:]...)
	a.bump(a.convRev)
	frame()
	rail := find("会话时间线")
	last := find(c.Messages[len(c.Messages)-1].Content)
	point := func(i int) ui.Point { return ui.Point{X: rail.X + 7, Y: rail.Y + rail.H*(float32(i)+.5)/15} }
	capture("rail-idle")
	tt.MoveTo(point(5))
	frame()
	card := find("回合预览")
	if card.X < rail.X+rail.W || card.W > 320 || card.H > 164 || last != find(c.Messages[len(c.Messages)-1].Content) {
		t.Fatalf("shifted: %v %v", rail, card)
	}
	capture("rail-open")
	tt.MoveTo(point(0))
	frame()
	tt.ClickAt(point(0))
	frame()
	first := find(c.Messages[0].Content)
	if first.Y < 0 || first.Y > rail.Y {
		t.Fatalf("first prompt did not enter viewport: %v, %v", first, rail)
	}
	tt.MoveTo(ui.Point{X: 500, Y: 200})
	frame()
	if _, ok := tt.Find("回合预览"); ok {
		t.Fatal("lingering preview")
	}
	if err := tt.Focus("会话时间线"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnd)
	frame()
	find("回合预览")
	tt.Key(0, ui.KeyEnter)
	frame()
	if got := find(c.Messages[len(c.Messages)-1].Content); got.Y <= 0 || got.Y > 700 {
		t.Fatal("jump to end failed", got)
	}
	tt.SetReduceMotion(true)
	tt.Key(0, ui.KeyHome)
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	frame()
	if got := find(c.Messages[1].Content); got.Y <= 0 || got.Y > rail.Y {
		t.Fatal("keyboard failed", got)
	}
	tt.Key(0, ui.KeyUp)
	tt.Key(0, ui.KeyEscape)
	frame()
	if _, ok := tt.Find("回合预览"); ok {
		t.Fatal("escape")
	}
	tt.Resize(600, 550)
	frame()
	rail = find("会话时间线")
	tt.MoveTo(point(5))
	frame()
	card = find("回合预览")
	if card.X+card.W > 600 || card.Y < 0 || card.Y+card.H > 550 {
		t.Fatal("narrow window overflow", card)
	}
	capture("rail-narrow")
	c.Messages = c.Messages[:4]
	a.bump(a.convRev)
	frame()
	if _, ok := tt.Find("会话时间线"); ok {
		t.Fatal("rail not removed")
	}
	if a.draft.Peek() != "未发草稿" || len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 || len(tt.OwnedWrites()) != 0 {
		t.Fatal(a.draft.Peek(), tt.Untracked(), tt.StaticEffects(), tt.OwnedWrites())
	}
}

func TestTurnRailProjection(t *testing.T) {
	list := railFixture(7)
	list[4].Unsent = true
	list[5].RetryOf = list[3].ID
	list[6].Role = "system"
	rows := railRows(list)
	if len(rows) != 4 || rows[3].id != list[5].ID {
		t.Fatal(rows)
	}
	m := data.Message{Turn: &data.Turn{State: data.TurnRunning}, Attachments: []data.Attachment{{Path: "not-allowed", Label: "secret"}}}
	if title, reply := railPreview(m); title != "1 个附件" || reply != "正在回复…" {
		t.Fatal(title, reply)
	}
	m.Turn = &data.Turn{State: data.TurnDone, Entries: []data.TimelineEntry{{Kind: data.EntryApproval, Text: "secret"}, {Kind: data.EntryText, Text: "  答复\n内容 "}, {Kind: data.EntryNotice, Title: "secret"}}}
	if _, reply := railPreview(m); reply != "答复 内容" {
		t.Fatal(reply)
	}
	if got := railText("你好世界", 2); got != "你好…" {
		t.Fatal(got)
	}
	geo := railGeometry(ui.Size{Width: 300, Height: 200}, 1000)
	if geo.width > 20 || geo.height > 150 || geo.dash(999, 1000) != geo.count-1 {
		t.Fatal(geo)
	}
}
