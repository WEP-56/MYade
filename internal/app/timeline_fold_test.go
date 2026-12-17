package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/data"
)

func TestTurnFoldSafety(t *testing.T) {
	for _, tc := range []struct {
		name       string
		state      data.TurnState
		additional *data.TimelineEntry
		fold       bool
	}{
		{"success", data.TurnDone, nil, true},
		{"streaming", data.TurnRunning, nil, false},
		{"429", data.TurnFailed, nil, false},
		{"cancelled", data.TurnStopped, nil, false},
		{"not recorded", "", nil, false},
		{"unknown", "completed", nil, false},
		{"pending approval", data.TurnDone, &data.TimelineEntry{Kind: data.EntryApproval, Request: data.RequestPending}, false},
		{"sending question", data.TurnDone, &data.TimelineEntry{Kind: data.EntryQuestion, Request: data.RequestSending}, false},
		{"expired question", data.TurnDone, &data.TimelineEntry{Kind: data.EntryQuestion, Request: data.RequestExpired}, false},
		{"unresolved legacy", data.TurnDone, &data.TimelineEntry{Kind: data.EntryQuestion}, false},
		{"resolved question", data.TurnDone, &data.TimelineEntry{Kind: data.EntryQuestion, Request: data.RequestAnswered}, true},
		{"error notice despite success", data.TurnDone, &data.TimelineEntry{Kind: data.EntryNotice, Card: &data.CardDetail{Kind: "error"}}, false},
		{"incomplete tool", data.TurnDone, &data.TimelineEntry{Kind: data.EntryActivity, ActivityStatus: "incomplete"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries := []data.TimelineEntry{{Kind: data.EntryText, ID: "progress", Text: "中间说明"}, {Kind: data.EntrySteer, ID: "steer", Text: "插话"}, {Kind: data.EntryText, ID: "final", Text: "最终回复"}, {Kind: data.EntryCard, ID: "diff"}}
			if tc.additional != nil {
				e := *tc.additional
				e.ID = "additional"
				entries = append(entries[:2:2], append([]data.TimelineEntry{e}, entries[2:]...)...)
			}
			got := projectTurnFold(&data.Turn{State: tc.state, Entries: entries})
			if got.available != tc.fold || got.hidden["final"] || got.hidden["diff"] {
				t.Fatalf("%+v", got)
			}
		})
	}
}

func TestTurnFoldTransition(t *testing.T) {
	a := NewTimelinePreview()
	a.convs[0].Messages[0].Turn.State = data.TurnRunning
	a.convs[0].Messages[0].Turn.Entries = append([]data.TimelineEntry{{ID: "steered", Kind: data.EntrySteer, Text: "过程里用户插话"}}, a.convs[0].Messages[0].Turn.Entries...)
	v := ui.NewTester(a.View, 1440, 920)
	advance := func() { v.Advance(250 * time.Millisecond) }
	visible := func(text string, want bool) {
		t.Helper()
		if v.HasText(text) != want {
			t.Fatalf("%q visibility != %v; %q", text, want, v.Texts())
		}
	}
	advance()
	visible("过程里用户插话", true)
	visible("展开本轮过程", false)
	a.changePreviewTurn("preview-opening", func(turn *data.Turn) bool { turn.State = data.TurnDone; return true })
	advance()
	visible("过程里用户插话", false)
	visible("展开本轮过程：用时 1 分 24 秒", true)
	visible("下一步可以演练审批、询问和工作途中调整方向。", true)
	if err := v.Click("展开本轮过程：用时 1 分 24 秒"); err != nil {
		t.Fatal(err)
	}
	advance()
	visible("过程里用户插话", true)
	visible("展开活动：读取文件 · 运行命令", true)
	visible("查看布局、主题和现有组件的组织方式。", false)
	if err := v.Click("展开活动：读取文件 · 运行命令"); err != nil {
		t.Fatal(err)
	}
	advance()
	visible("展开详情：读取界面结构", true)
	if err := v.Click("展开详情：读取界面结构"); err != nil {
		t.Fatal(err)
	}
	advance()
	visible("查看布局、主题和现有组件的组织方式。", true)
	if got := v.Untracked(); len(got) > 0 {
		t.Fatal(got)
	}
}

// The shared preview hides successful process prose by default. Tests that
// exercise links/selection inside that prose must use its public disclosure.
func openPreviewTurnProcess(t *testing.T, v *ui.Tester) {
	t.Helper()
	if err := v.Click("展开本轮过程：用时 1 分 24 秒"); err != nil {
		t.Fatal(err)
	}
	v.Advance(300 * time.Millisecond)
}
