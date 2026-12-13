package app

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
)

func awaitViewer(t *testing.T, v liveTestUI, label string) ui.Rect {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		v.Frame()
		if r, ok := v.Find(label); ok {
			return r
		}
		if time.Now().After(deadline) {
			t.Fatalf("missing %s: %v", label, v.Texts())
		}
		runtime.Gosched()
	}
}

func TestImageViewerComposer(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	a := v.app
	run := v.send(t, "封面图")
	first, second := fileTestPNG(t, 640, 360), fileTestPNG(t, 320, 180)
	run.sink(agent.Event{Media: &agent.Media{ID: "one", Kind: "image", Data: first}})
	run.sink(agent.Event{Media: &agent.Media{ID: "two", Kind: "image", Data: second}})
	run.finish(nil)
	v.Frame()
	const draft = "保留构图，改成绿色"
	a.draft.Set(draft)
	v.Advance(time.Second)
	const label = "预览图片 图片 2.png"
	v.click(t, label)
	stage := awaitViewer(t, v, "图片画布")
	v.click(t, "原始大小")
	if !v.HasText("100%") {
		t.Fatal(v.Texts())
	}
	v.click(t, "放大图片")
	if !v.HasText("125%") {
		t.Fatal(v.Texts())
	}
	v.Scroll(stage.Center(), 0, -40)
	v.Pinch(stage.Center(), 1.1)
	v.click(t, "适应窗口")
	v.Key(0, ui.KeyEscape)
	v.Advance(300 * time.Millisecond)
	if a.imageViewer.Peek() != nil || a.draft.Peek() != draft || len(a.attachments) != 0 || len(v.host.starts) != 1 {
		t.Fatal("opening/closing a preview edited or sent a draft")
	}
	v.click(t, label)
	awaitViewer(t, v, "图片画布")
	v.click(t, "上一张")
	awaitViewer(t, v, "图片画布")
	if !v.HasText("发送时引用 · 图片 1.png") {
		t.Fatal(v.Texts())
	}
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if len(v.host.starts) != 2 || a.imageViewer.Peek() != nil || a.draft.Peek() != "" || len(a.attachments) > 0 {
		t.Fatal("send not accepted", v.Texts())
	}
	sent := v.host.starts[1]
	if sent.text != draft || len(sent.request.Attachments) != 1 || !sent.request.Attachments[0].Image {
		t.Fatal("unexpected viewer prompt")
	}
	b, err := os.ReadFile(sent.request.Attachments[0].Path)
	if err != nil || !bytes.Equal(b, first) {
		t.Fatal("wrong image after stepping", err)
	}
	sent.finish(nil)
	v.Frame()
	plain := v.send(t, "文字追问")
	if len(plain.request.Attachments) != 0 {
		t.Fatal("stale image in next prompt")
	}
	plain.finish(nil)
	v.Frame()
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
}

func TestImageViewerMissingAndExport(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	a := v.app
	run := v.send(t, "原图")
	raw := testPicture(t)
	run.sink(agent.Event{Media: &agent.Media{ID: "pic", Kind: "image", Data: raw}})
	run.finish(nil)
	v.Frame()
	att := *lastMessage(a.activeConversation()).Turn.Entries[0].Media
	saved := filepath.Join(v.root, "导出.png")
	if err := a.exportOutput(att, saved); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(saved); err != nil || !bytes.Equal(data, raw) {
		t.Fatal("export changed bytes", err)
	}
	v.click(t, "预览图片 "+att.Label)
	awaitViewer(t, v, "图片画布")
	if err := os.Remove(att.Path); err != nil {
		t.Fatal(err)
	}
	if err := a.exportOutput(att, saved); err == nil {
		t.Fatal("missing output should not export")
	}
	if data, err := os.ReadFile(saved); err != nil || !bytes.Equal(data, raw) {
		t.Fatal("failed export replaced a copy", err)
	}
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("再试一次")
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if len(v.host.starts) != 1 || a.draft.Peek() != "再试一次" || len(a.attachments) != 0 {
		t.Fatal("failed preview sent as text or changed draft")
	}
	v.click(t, "关闭图片查看器")
	v.Advance(300 * time.Millisecond)
	v.click(t, "预览图片 "+att.Label)
	awaitViewer(t, v, "图片不可用，文件可能已移除或格式不受支持")
	v.click(t, "关闭图片查看器")
}

func TestImageViewerExistingInput(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	file := filepath.Join(v.root, "icon.png")
	if err := os.WriteFile(file, testPicture(t), 0600); err != nil {
		t.Fatal(err)
	}
	if !v.DropFiles(composerCenter(t, v), file) {
		t.Fatal("image drop failed")
	}
	v.Frame()
	v.click(t, "预览附件 icon.png")
	awaitViewer(t, v, "图片画布")
	run := v.send(t, "查看图片")
	if len(run.request.Attachments) != 1 || run.request.Attachments[0].Path != file {
		t.Fatal("existing draft image sent twice")
	}
	run.finish(nil)
	v.Frame()
}

func TestImageViewerFileSnapshot(t *testing.T) {
	root := t.TempDir()
	raw := fileTestPNG(t, 240, 135)
	path := filepath.Join(root, "sample.png")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	v := newLiveTestUI(t, root)
	defer v.Close()
	run := v.send(t, "项目图片")
	run.finish(nil)
	v.Frame()
	v.app.workspaceWidth.Set(650)
	v.click(t, "展开右侧面板")
	v.Advance(300 * time.Millisecond)
	v.click(t, "打开 文件")
	awaitViewer(t, v, "项目条目：sample.png")
	v.click(t, "项目条目：sample.png")
	awaitViewer(t, v, "图片预览：sample.png")
	v.click(t, "图片预览：sample.png")
	awaitViewer(t, v, "图片画布")
	if err := os.WriteFile(path, testPicture(t), 0600); err != nil {
		t.Fatal(err)
	}
	req := v.send(t, "调整图标")
	if len(req.request.Attachments) != 1 || !req.request.Attachments[0].Image {
		t.Fatal("missing file picture")
	}
	got, err := os.ReadFile(req.request.Attachments[0].Path)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatal("did not send displayed snapshot", err)
	}
	req.finish(nil)
	v.Frame()
}
