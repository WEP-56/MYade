package app

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/data"
)

func TestTimelinePreviewFlow(t *testing.T) {
	a := NewTimelinePreview()
	tt := ui.NewTester(a.View, 1440, 900)
	frame := func() { tt.Advance(250 * time.Millisecond) }
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		frame()
	}
	typeInto := func(label, text string) {
		t.Helper()
		if err := tt.Focus(label); err != nil {
			t.Fatal(err)
		}
		tt.Type(text)
		frame()
	}
	visible := func(label string, want bool) {
		t.Helper()
		if tt.HasText(label) != want {
			t.Fatalf("visibility of %q: want %t, texts: %q", label, want, tt.Texts())
		}
	}
	capture := func(name string) {
		t.Helper()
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
	frame()
	visible("展开本轮过程：用时 1 分 24 秒", true)
	visible("下一步可以演练审批、询问和工作途中调整方向。", true)
	visible("展开活动：读取文件 · 运行命令", false)
	visible("我先检查了现有布局", false)
	click("展开本轮过程：用时 1 分 24 秒")
	visible("展开活动：读取文件 · 运行命令", true)
	visible("查看布局、主题和现有组件的组织方式。", false)
	visible("我先检查了现有布局", true)
	visible("上下文已压缩", true)
	capture("timeline-collapsed")
	if text, ok := tt.Find("我先检查了现有布局。工具栏应在所有宽度下保持一行，窄栏只保留核心操作。"); ok {
		y := text.Y + text.H/2
		tt.Drag(ui.Point{X: text.X + 2, Y: y}, ui.Point{X: text.X + 102, Y: y})
		tt.Key(ui.Ctrl, ui.KeyC)
		if got := tt.Clipboard(); !strings.HasPrefix(got, "我先检查了") || strings.Contains(got, "工具栏") {
			t.Fatalf("selection wasn't copied: %q", got)
		}
	} else {
		t.Fatal("assistant prose is not mounted")
	}
	click("收起本轮过程：用时 1 分 24 秒")
	click("跳转到 读取界面结构")
	visible("查看布局、主题和现有组件的组织方式。", true)
	capture("timeline-expanded")
	click("收起活动：读取文件 · 运行命令")
	visible("查看布局、主题和现有组件的组织方式。", false)
	click("复制消息")
	if tt.Clipboard() != "检查项目并整理界面调整建议。" {
		t.Fatalf("bad copy: %q", tt.Clipboard())
	}
	prompt := "检查这个示例。"
	typeInto("会话内容", prompt)
	click("发送演练消息")
	visible("等待审批", true)
	visible("撤回并编辑消息", false)
	capture("timeline-approval")
	messageID := lastMessage(a.activeConversation()).ID
	typeInto("会话内容", "优先看键盘。")
	click("加入待发")
	click("立即插话")
	visible("你调整了本轮方向", false)
	visible("优先看键盘。", true)
	m := lastMessage(a.activeConversation())
	if m.ID != messageID || m.Turn.Entries[len(m.Turn.Entries)-1].Kind != data.EntrySteer || len(a.convs[0].Messages) != 2 {
		t.Fatalf("steer opened a new run: %+v", m)
	}
	visible("等待审批", true)
	click("允许本次")
	visible("等待回答", true)
	visible("仅允许这次", true)
	if tt.HasExactText("允许本次") {
		t.Fatal("approval is still actionable")
	}
	tt.Resize(960, 600)
	frame()
	click("展开右侧面板")
	capture("timeline-question-narrow")
	visible("选择权限", false)
	visible("上下文用量", false)
	visible("停止本轮", true)
	typeInto("回答 Agent", "先验证窄栏。")
	click("提交回答")
	visible("已回答", true)
	visible("已回应：先验证窄栏。", false)
	capture("timeline-settled-narrow")
	click("查看详情：已回答")
	visible("已回应：先验证窄栏。", true)
	click("收起详情：已回答")
	visible("已回应：先验证窄栏。", false)
	if tt.HasExactText("提交回答") {
		t.Fatal("question is still actionable")
	}
	if a.runningTurn() != nil {
		t.Fatal("run did not finish")
	}
	tt.Resize(1440, 900)
	frame()
	// At narrow widths long turns can hide the prompt; reveal the most recent run
	// by scrolling up in the transcript, without replacing its final state.
	if rect, ok := tt.Find("会话内容"); ok {
		tt.Scroll(ui.Point{X: rect.X + 60, Y: rect.Y - 150}, 0, 330)
		frame()
	}
	click("撤回并编辑消息")
	click("确认重新编辑")
	if a.draft.Peek() != prompt || len(a.activeConversation().Messages) != 1 {
		t.Fatal("edit should restore input and temporarily cut the last turn")
	}
	click("放回原处")
	if a.draft.Peek() != "" || lastMessage(a.activeConversation()).ID != messageID {
		t.Fatal("cancel should leave history untouched")
	}
	click("撤回并编辑消息")
	click("确认重新编辑")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("重新检查。")
	frame()
	click("重发消息")
	if got := lastMessage(a.activeConversation()); got.ID == messageID || got.Content != "重新检查。" || len(a.convs[0].Messages) != 2 {
		t.Fatalf("resend did not replace last turn: %+v", got)
	}
	click("停止本轮")
	visible("请求已失效", true)
	visible("已停止", true)
	if tt.HasExactText("允许本次") {
		t.Fatal("a stopped turn still accepts approvals")
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Fatalf("untracked reads: %v", got)
	}
	if got := tt.StaticEffects(); len(got) != 0 {
		t.Fatalf("static effects: %v", got)
	}
}

func TestImageActivitySummary(t *testing.T) {
	items := []data.TimelineEntry{
		{Activity: data.ActivityImageGen, Title: "生成图片"},
		{Activity: data.ActivityImage, Title: "查看图片"},
		{Activity: data.ActivityImage, Title: "生成图片"}, // Previously saved turn.
	}
	if label := activitySummary(items[:1]); label != "生成图片" {
		t.Fatal(label)
	}
	if label := activitySummary(items); label != "生成图片 2 次 · 查看图片" {
		t.Fatal(label)
	}
}
