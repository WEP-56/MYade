package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestComposerGrowingDraft(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	run := v.send(t, "梳理项目里的输入框交互。")
	run.finish(nil)
	v.Frame()
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	field := func() ui.Rect {
		t.Helper()
		v.Frame()
		r, ok := v.Find("会话内容")
		if !ok {
			t.Fatal("missing composer")
		}
		return r
	}
	initial := field()
	v.Type("请检查以下几点：")
	for _, line := range []string{"手动换行", "自动折行", "切换会话", "保留草稿"} {
		v.Key(ui.Shift, ui.KeyEnter)
		v.Type(line)
	}
	grown := field()
	if grown.H <= initial.H || grown.Y+grown.H != initial.Y+initial.H || len(v.host.starts) != 1 {
		t.Fatalf("Shift+Enter did not grow the field upward: %v -> %v", initial, grown)
	}
	v.capture(t, "composer-multiline")

	v.Type(strings.Repeat("\n更多细节", 20))
	capped := field()
	v.Type(strings.Repeat("\n补充说明", 20))
	if r := field(); capped.H <= grown.H || r != capped {
		t.Fatalf("long input did not plateau: %v -> %v -> %v", grown, capped, r)
	}
	v.Resize(960, 540)
	if r := field(); r.H > 180 || r.H >= capped.H || !v.Focused("会话内容") {
		t.Fatalf("window cap or focus lost: %v -> %v", capped, r)
	}
	v.Type("。")
	if !strings.HasSuffix(v.app.draft.Peek(), "补充说明。") {
		t.Fatal("lost caret on resize")
	}
	v.capture(t, "composer-capped")
	v.Key(ui.Ctrl, ui.KeyA)
	v.Key(0, ui.KeyBackspace)
	if r := field(); r.H != initial.H || v.app.draft.Peek() != "" {
		t.Fatalf("delete left expanded field: %v", r)
	}
	next := v.send(t, "再检查：\n键盘\n鼠标\n触控\n滚动")
	next.finish(nil)
	if r := field(); r.H != initial.H || v.app.draft.Peek() != "" {
		t.Fatalf("send left expanded field: %v", r)
	}
}
