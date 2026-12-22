package app

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/data"
)

func TestOfflineSessionFlow(t *testing.T) {
	a := New()
	root := t.TempDir()
	statePath := filepath.Join(root, "sessions.json")
	if err := a.attachLocal(statePath); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	path := filepath.Join(root, "仅从路径命中", "a-long-parent-folder-for-checking-workspace-path-overflow", "界面 工程")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	a.pickDirectory = func() (string, error) { return path, nil }
	tt := ui.NewTester(a.View, 1440, 900)
	advance := func() { tt.Advance(250 * time.Millisecond) }
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		advance()
	}
	right := func(label string) {
		t.Helper()
		if err := tt.RightClick(label); err != nil {
			t.Fatal(err)
		}
		advance()
	}
	focus := func(label string) {
		t.Helper()
		if err := tt.Focus(label); err != nil {
			t.Fatal(err)
		}
	}
	has := func(label string) {
		t.Helper()
		if !tt.HasText(label) {
			t.Fatalf("missing %q: %q", label, tt.Texts())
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
	click("创建会话")
	if len(a.convs) != 0 {
		t.Fatal("created without workspace")
	}
	click("选择工作区")
	has("还没有添加工作区")
	click("添加本地项目")
	capture("add-workspace")
	click("选择本地目录")
	if a.projectPath.Peek() != path {
		t.Fatalf("not using selected directory: %v", a.projectPath.Peek())
	}
	focus("项目名称")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	click("确认添加项目")
	if len(a.projects) != 1 || a.projects[0].Path != path {
		t.Fatalf("bad project: %#v", a.projects)
	}
	click("选择工作区")
	if !tt.Focused("搜索工作区") {
		t.Fatal("workspace search did not receive focus")
	}
	tt.Type("不匹配")
	advance()
	has("没有匹配的工作区")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("仅从路径命中")
	advance()
	click("选择：界面 工程")
	capture("new-session")
	tt.Resize(960, 600)
	advance()
	capture("new-session-narrow")
	tt.Key(ui.Ctrl, ui.KeyPeriod)
	advance()
	capture("new-session-with-panel")
	click("选择工作区")
	if !tt.Focused("搜索工作区") {
		t.Fatal("workspace search did not receive focus with side panel open")
	}
	tt.Key(0, ui.KeyEscape)
	has("我们要构建什么？")

	click("选择 Agent、模型与思考强度")
	capture("model-picker-three-columns")
	click("Codex 系列")
	click("选择 Agent：Claude Code")
	if a.draftModel.Peek() != "default" {
		t.Fatal("previous agent's model survived switch")
	}
	focus("搜索模型")
	tt.Type("不存在")
	advance()
	has("没有匹配的模型")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("sonnet")
	advance()
	click("Sonnet")
	focus("思考强度：默认")
	tt.Key(0, ui.KeyEnd)
	if !tt.Focused("思考强度：高") {
		t.Fatal("keyboard did not navigate to high effort")
	}
	tt.Key(0, ui.KeyEnter)
	advance()
	tt.Key(0, ui.KeyEscape)
	advance()
	if !tt.Focused("选择 Agent、模型与思考强度") {
		t.Fatal("picker did not restore focus")
	}
	// The narrow toolbar folds permissions into the model picker.
	click("选择 Agent、模型与思考强度")
	click("选择权限")
	click("仅规划")
	tt.Key(0, ui.KeyEscape)
	advance()
	focus("会话内容")
	tt.Type("做一个干净的会话原型")
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Type("第二行")
	if !strings.Contains(a.draft.Peek(), "\n") {
		t.Fatal("Shift+Enter did not insert a newline")
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("做一个干净的会话原型")
	advance()
	click("创建会话")
	if len(a.convs) != 1 {
		t.Fatalf("session count %d", len(a.convs))
	}
	c := a.convs[0]
	if c.AgentID != "claude-code" || c.Model != "sonnet" || c.Effort != "high" || c.PermissionMode != data.PermissionPlan || len(c.Messages) != 1 || c.Messages[0].Role != "user" {
		t.Fatalf("wrong session: %#v", c)
	}

	click("选择 Agent、模型与思考强度")
	click("Opus")
	click("思考强度：低")
	click("选择 Agent：Codex")
	if a.convs[0].AgentID != "claude-code" {
		t.Fatal("existing session allowed a provider change")
	}
	click("选择权限")
	click("完全访问")
	if a.convs[0].Model != "opus" || a.convs[0].Effort != "low" || a.convs[0].PermissionMode != data.PermissionAuto {
		t.Fatalf("active session options did not persist: %#v", a.convs[0])
	}
	click("思考强度：高")
	if a.convs[0].Effort != "high" {
		t.Fatal("effort was not changed back")
	}
	capture("active-model-picker")
	tt.Key(0, ui.KeyEscape)
	advance()

	// Wrapping changes the field height, not the toolbar position or height.
	const picker = "选择 Agent、模型与思考强度"
	rect := func(label string) ui.Rect {
		t.Helper()
		b, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing layout box: %s", label)
		}
		return b
	}
	focus("会话内容")
	empty := rect("会话内容")
	longDraft := strings.Repeat("用一段长草稿验证缩窄后文本折行向上扩展。", 6)
	tt.Type(longDraft)
	advance()
	narrowToolbar, narrowInput := rect("聊天工具栏"), rect("会话内容")
	if narrowInput.H <= empty.H || narrowInput.Y >= empty.Y {
		t.Fatalf("wrapped draft did not expand upward: %v -> %v", empty, narrowInput)
	}
	if tt.HasText("选择权限") || tt.HasText("上下文用量") {
		t.Fatal("wide controls visible in narrow toolbar")
	}
	// Capture the empty composer; keep the long draft for the resize checks below.
	a.draft.Set("")
	advance()
	capture("active-composer-narrow")
	focus("会话内容")
	tt.Type(longDraft)
	advance()
	for _, v := range []struct {
		width            int
		permission, ring bool
	}{{1080, false, true}, {1200, true, true}, {1440, true, true}, {960, false, false}} {
		tt.Resize(float32(v.width), 600)
		advance()
		toolbar := rect("聊天工具栏")
		// Layout coordinates are float32 DIPs; subpixel rounding is not a visual movement.
		if math.Abs(float64(toolbar.H-narrowToolbar.H)) > 0.05 || math.Abs(float64(toolbar.Y-narrowToolbar.Y)) > 0.05 {
			t.Fatalf("toolbar moved at %d: %v / %v", v.width, toolbar, narrowToolbar)
		}
		if v.width == 1440 && rect("会话内容").H >= narrowInput.H {
			t.Fatal("wider input did not reflow the long draft")
		}
		if tt.HasText("选择权限") != v.permission || tt.HasText("上下文用量") != v.ring {
			t.Fatalf("wrong controls at %d: toolbar=%v", v.width, toolbar)
		}
		labels := []string{"添加附件", picker}
		if v.permission {
			labels = append(labels, "选择权限")
		}
		if v.ring {
			labels = append(labels, "上下文用量")
		}
		labels = append(labels, "保存消息")
		last := toolbar.X
		for _, label := range labels {
			b := rect(label)
			if b.X < last-1 || b.X+b.W > toolbar.X+toolbar.W+1 || b.Y < toolbar.Y-1 || b.Y+b.H > toolbar.Y+toolbar.H+1 {
				t.Fatalf("%s didn't fit in the row at %d: control=%v toolbar=%v", label, v.width, b, toolbar)
			}
			last = b.X + b.W
		}
		if v.width == 1440 {
			a.draft.Set("")
			advance()
			capture("active-composer-wide")
			click("上下文用量")
			has("暂无统计")
			capture("context-meter")
			tt.Key(0, ui.KeyEscape)
			advance()
		}
	}
	click("打开 设计画布")
	click("便签")
	click("添加附件")
	click("引用设计画布")
	has("设计画布")
	click("保存消息")
	if messages := a.convs[0].Messages; len(messages) != 2 || messages[1].Content != "" || len(messages[1].Attachments) != 1 || messages[1].Attachments[0].Kind != "canvas" {
		t.Fatalf("attachment-only message was not saved: %#v", messages)
	}

	right("项目：界面 工程")
	has("复制项目路径")
	tt.Key(0, ui.KeyEscape)
	advance()
	focus("会话：" + c.Title)
	tt.Key(ui.Shift, ui.KeyF10)
	advance()
	has("归档会话")
	capture("session-menu")
	click("置顶会话")
	if !a.convs[0].Pinned {
		t.Fatal("pin failed")
	}
	click("归档会话：" + c.Title)
	if !a.convs[0].Archived || a.activeConv.Peek() != "" {
		t.Fatal("archive failed")
	}
	if _, ok := tt.Find("会话：" + c.Title); ok || tt.HasText("已归档：界面 工程") {
		t.Fatal("archived conversation leaked into the sidebar")
	}
	tt.Key(ui.Ctrl, ui.KeyComma)
	advance()
	click("归档")
	capture("settings-archive")
	click("查看归档会话：" + c.Title)
	has("此会话已归档。恢复后可继续记录内容。")
	click("恢复当前会话")
	if a.convs[0].Archived {
		t.Fatal("restore failed")
	}
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyA)
	advance()
	if !a.convs[0].Archived {
		t.Fatal("archive shortcut failed")
	}
	focus("项目：界面 工程")
	tt.Key(ui.Shift, ui.KeyF10)
	advance()
	has("重命名项目")
	click("重命名项目")
	if !tt.Focused("新名称") {
		t.Fatal("rename did not focus the name input")
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("本地项目")
	click("保存名称")
	has("本地项目")
	if got := tt.Untracked(); len(got) != 0 {
		t.Fatalf("untracked signal reads: %v", got)
	}
	if got := tt.StaticEffects(); len(got) != 0 {
		t.Fatalf("static effects: %v", got)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	restored := New()
	if err := restored.attachLocal(statePath); err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	saved := restored.convs[0]
	if saved.AgentID != "claude-code" || saved.Model != "opus" || saved.Effort != "high" || saved.PermissionMode != data.PermissionAuto || len(saved.Messages) != 2 || len(saved.Messages[1].Attachments) != 1 {
		t.Fatalf("composer changes did not survive reopening: %#v", saved)
	}

}

func TestProjectValidationAndPersistence(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "state", "sessions.json")
	a := New()
	if err := a.attachLocal(p); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	if _, err := a.importProject("bad", "relative"); err == nil {
		t.Fatal("relative path accepted")
	}
	if _, err := a.importProject("bad", filepath.Join(dir, "missing")); err == nil {
		t.Fatal("missing path accepted")
	}
	first, err := a.importProject("project", dir)
	if err != nil {
		t.Fatal(err)
	}
	same, err := a.importProject("other", dir+string(filepath.Separator))
	if err != nil || same.ID != first.ID || len(a.projects) != 1 {
		t.Fatalf("duplicate project: %#v, %v", same, err)
	}
	a.draftProject.Set(first.ID)
	a.draft.Set("本地内容")
	a.createSession()
	tt := ui.NewTester(a.View, 960, 600)
	if err := tt.Click("归档会话：" + a.convs[0].Title); err != nil {
		t.Fatal(err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	b := New()
	if err := b.attachLocal(p); err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if len(b.projects) != 1 || b.projects[0].Path != dir || len(b.convs) != 1 || !b.convs[0].Archived || b.convs[0].Messages[0].Content != "本地内容" {
		t.Fatalf("restore: %#v, %#v", b.projects, b.convs)
	}
}
