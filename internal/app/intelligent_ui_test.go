package app

import (
	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/intelligentui"
	"strings"
	"testing"
)

func TestIntelligentUITimeline(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	run := v.send(t, "Create a dashboard")
	n := intelligentui.Node{Type: "column", Children: []intelligentui.Node{
		{Type: "heading", Text: "Native UI example"},
		{Type: "row", Children: []intelligentui.Node{{Type: "metric", Label: "Completed", Text: "12"}, {Type: "metric", Label: "Live", Bind: "budget"}}},
		{Type: "slider", ID: "budget", Label: "Budget", Min: 0, Max: 100, Value: float64(50)},
		{Type: "checkbox", ID: "flag", Label: "Include details", Value: false},
		{Type: "input", ID: "note", Label: "Visible note", Value: "default"},
		{Type: "input", ID: "hidden", Label: "Hidden note", Value: "not-submitted", When: &intelligentui.Condition{Bind: "flag", Equals: true}},
		{Type: "button", Label: "Stage selection", Action: "submit"},
		{Type: "button", Label: "Reset fields", Action: "reset"},
	}}
	surface := &intelligentui.Surface{ID: "ui-test", Revision: 1, Spec: intelligentui.Spec{Title: "Test dashboard", Root: n}}
	run.sink(agent.Event{IntelligentUI: surface})
	run.finish(nil)
	v.Frame()
	a := v.app
	m := lastMessage(a.activeConversation())
	if len(m.Turn.Entries) != 1 || m.Turn.Entries[0].Kind != data.EntryIntelligentUI {
		t.Fatal(m.Turn.Entries)
	}
	v.click(t, "Include details")
	if got := lastMessage(a.activeConversation()).Turn.Entries[0].IntelligentUI.State["flag"]; got != true {
		t.Fatal("state lost", got)
	}
	v.click(t, "Include details")
	v.click(t, "Stage selection")
	if draft := a.draft.Peek(); !strings.Contains(draft, `"budget":50`) || strings.Contains(draft, "not-submitted") {
		t.Fatal(draft)
	}
	v.click(t, "Include details")
	if len(v.host.starts) != 1 {
		t.Fatal("unexpected agent call")
	}
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.StaticEffects())
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := newLiveTestUI(t, v.root)
	saved := lastMessage(reopened.app.convByID(run.id)).Turn.Entries[0].IntelligentUI
	if saved == nil || saved.State["flag"] != true || saved.State["budget"] != float64(50) {
		t.Fatal(saved)
	}
}

func TestIntelligentUIChartsAndUpdates(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	run := v.send(t, "Visual report")
	panel := intelligentui.Node{Type: "column", Children: []intelligentui.Node{
		{Type: "row", Children: []intelligentui.Node{{Type: "metric", Label: "Passed", Text: "42", Tone: "success"}, {Type: "metric", Label: "Failed", Text: "2", Tone: "warning"}}},
		{Type: "bar", Title: "Build duration (s)", Labels: []string{"A", "B", "C"}, Series: []intelligentui.Series{{Name: "Before", Values: []float64{24, 36, 18}}, {Name: "After", Values: []float64{8, 17, 11}}}},
		{Type: "table", Headers: []string{"Module", "Seconds"}, Rows: [][]string{{"Frontend", "20"}, {"Server", "8"}, {"Tests", "4"}}},
		{Type: "line", Title: "Latency", Labels: []string{"1", "2", "3", "4"}, Series: []intelligentui.Series{{Name: "ms", Values: []float64{31, 24, 20, 11}}}},
	}}
	s := intelligentui.Surface{ID: "ui-chart", Revision: 1, Spec: intelligentui.Spec{Title: "Performance report", Root: panel}}
	run.sink(agent.Event{IntelligentUI: &s})
	v.Frame()
	if !v.HasText("Performance report") {
		t.Fatal(v.Texts())
	}
	s2 := s
	s2.Revision = 2
	s2.Spec.Title = "Updated performance report"
	run.sink(agent.Event{IntelligentUI: &s2})
	run.finish(nil)
	v.Frame()
	if !v.HasText("Updated performance report") {
		t.Fatal(v.Texts())
	}
	if got := lastMessage(v.app.activeConversation()).Turn.Entries; len(got) != 1 || got[0].IntelligentUI.Revision != 2 {
		t.Fatal(got)
	}
	v.click(t, "排序 Seconds")
	v.capture(t, "intelligent-ui-native")
	if !v.HasText("A") || !v.HasText("B") {
		t.Fatal("missing chart category labels")
	}
}

func TestIntelligentUIPreviewCalculator(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	run := v.send(t, "Estimate a project cost")
	thirty := 30.0
	spec := intelligentui.Spec{Title: "Project cost estimator", Root: intelligentui.Node{Type: "column", Children: []intelligentui.Node{
		{Type: "text", Text: "Adjust hours to calculate the estimate locally."},
		{Type: "row", Children: []intelligentui.Node{
			{Type: "card", Children: []intelligentui.Node{{Type: "metric", Label: "Estimated cost", Text: "$", Tone: "accent", Calc: &intelligentui.Expression{Op: "mul", Args: []intelligentui.Expression{{Ref: "hours"}, {Number: &thirty}}}}}},
			{Type: "card", Children: []intelligentui.Node{{Type: "metric", Label: "Hourly rate", Text: "$30"}, {Type: "badge", Text: "No model call", Tone: "success"}}},
		}},
		{Type: "slider", ID: "hours", Label: "Hours", Min: 0, Max: 40, Value: float64(12)},
		{Type: "bar", Title: "Previous projects · hours", Labels: []string{"Alpha", "Beta", "Gamma"}, Series: []intelligentui.Series{{Name: "Estimated", Values: []float64{9, 18, 13}}, {Name: "Actual", Values: []float64{8, 15, 11}}}},
		{Type: "row", Children: []intelligentui.Node{{Type: "button", Label: "Use selection", Action: "submit"}, {Type: "button", Label: "Reset", Action: "reset"}}},
	}}}
	run.sink(agent.Event{IntelligentUI: &intelligentui.Surface{ID: "ui-calculator", Revision: 1, Spec: spec}})
	run.finish(nil)
	v.Frame()
	if !v.HasText("$360") {
		t.Fatal(v.Texts())
	}
	v.capture(t, "intelligent-ui-calculator")
	slider, ok := v.AccessByRole(ui.RoleSlider, "Hours")
	if !ok || slider.Disabled || slider.Bounds.W == 0 {
		t.Fatal("slider unavailable")
	}
	v.ClickAt(slider.Bounds.Center())
	v.Key(0, ui.KeyEnd)
	v.Frame()
	if !v.HasText("$1200") || len(v.host.starts) != 1 {
		t.Fatal("local slider recalculation failed", v.Texts())
	}
	v.click(t, "Reset")
	if !v.HasText("$360") {
		t.Fatal("reset failed", v.Texts())
	}
	detail := mobileMessages(v.app.activeConversation())
	if len(detail.Messages) < 2 || !strings.Contains(detail.Messages[1].Text, "Project cost estimator") || strings.Contains(detail.Messages[1].Text, "360") {
		t.Fatal(detail)
	}
}
