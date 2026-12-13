package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
)

func TestExtensionMatrix(t *testing.T) {
	appearance := design.DefaultAppearance
	appearance.Theme = design.SlateDark
	l := extensionLibrary{t: design.Derive(appearance), busy: ui.NewSignal(false)}
	reviews := 0
	review := func() { reviews++ }
	rows := []matrixRow{
		{Name: "chrome-devtools", Detail: "npx -y chrome-devtools-mcp@latest", Scope: "项目",
			Cells: map[string]matrixCell{
				"codex":       {Checked: true, Hint: "原生配置，只读"},
				"claude-code": {Click: review, Hint: "同步到 Claude Code"},
				"pi":          {Hint: "不支持"},
				"opencode":    {Checked: true, Click: review},
				"antigravity": {Click: review},
			},
			Actions: func() {
				iconButton(l.t, BtnGhost, BtnIconSM, icons.Pencil, 14, "编辑", "编辑", review)
				iconButton(l.t, BtnGhost, BtnIconSM, icons.Trash2, 14, "移除", "移除", review)
			},
		},
		{Name: "a-very-long-service-name-without-a-break", Detail: strings.Repeat("path/", 50), Scope: "原生 · 全局",
			Cells: map[string]matrixCell{"codex": {Checked: true}, "pi": {Click: review}}},
		{Name: "next-page", Cells: map[string]matrixCell{"codex": {Checked: true}}},
	}
	v := liveTestUI{Tester: ui.NewTester(func() {
		ui.Themed(func() *ui.Theme { return design.Theme(l.t) }).Children(func() { l.matrix(rows, 2) })
	}, 968, 158)}
	defer v.Close()
	v.capture(t, "extension-matrix-dark")
	if v.HasText("next-page") {
		t.Fatal("row limit was ignored")
	}
	for _, width := range []float32{968, 400} {
		v.Resize(width, 158)
		v.Frame()
		counts := map[string]string{"codex": "3", "claude-code": "0", "pi": "0", "opencode": "1", "antigravity": "0"}
		for _, ag := range data.Agents {
			header, ok := v.Find(ag.Name + " · " + counts[ag.ID])
			if !ok || header.W < 28 || header.X+header.W > width {
				t.Fatalf("missing or clipped header for %s at %v: %+v", ag.Name, width, header)
			}
			for _, row := range rows[:2] {
				cell, ok := v.AccessNamed(row.Name + " · " + ag.Name)
				want := row.Cells[ag.ID]
				if !ok || cell.Role != ui.RoleCheckBox || cell.Disabled != (want.Click == nil) || cell.Checked != want.Checked || cell.Bounds.Center().X != header.Center().X {
					t.Fatalf("wrong state or misaligned %s at width %v, header=%+v cell=%+v", ag.Name, width, header, cell)
				}
			}
		}
		action, ok := v.Find("移除")
		if !ok || action.X+action.W > width {
			t.Fatalf("action clipped at %v: %+v", width, action)
		}
	}
	target := "chrome-devtools · Claude Code"
	if err := v.Focus(target); err != nil {
		t.Fatal(err)
	}
	v.Key(0, ui.KeySpace)
	v.Frame()
	if reviews != 1 || v.Checked(target) {
		t.Fatalf("keyboard must request review without prematurely checking the cell: %d", reviews)
	}
	l.busy.Set(true)
	v.Frame()
	v.checkDisabled(t, true, target)
	l.busy.Set(false)
	v.Frame()
	v.click(t, target)
	if reviews != 2 || v.Checked(target) {
		t.Fatal("click must re-open review without prematurely checking the cell")
	}
}
