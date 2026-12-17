package app

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
)

func testPicture(t *testing.T) []byte {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			im.Set(x, y, color.RGBA{R: uint8(x * 30), G: uint8(y * 30), B: 150, A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func composerCenter(t *testing.T, v liveTestUI) ui.Point {
	t.Helper()
	rect, ok := v.Find("会话内容")
	if !ok {
		t.Fatal("missing composer")
	}
	return rect.Center()
}
func paste(t *testing.T, v liveTestUI, d transfer.Data) {
	t.Helper()
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.SetClipboardData(d)
	v.Key(ui.Cmd, ui.KeyV)
	v.Frame()
}
func TestAttachmentComposerInput(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	file := filepath.Join(v.root, "项目 文档.txt")
	img := filepath.Join(v.root, "photo.jpeg")
	pngData := testPicture(t)
	for path, content := range map[string][]byte{file: []byte("hello"), img: pngData} {
		if err := os.WriteFile(path, content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	v.visible(t, "添加附件", true)
	paste(t, v, transfer.TextData("先看这里"))
	if a.draft.Peek() != "先看这里" {
		t.Fatal("ordinary paste intercepted")
	}
	if !v.DropFiles(composerCenter(t, v), file, img) {
		t.Fatal("file drop not taken")
	}
	v.Frame()
	if len(a.attachments) != 2 || a.attachments[0].Path != file || a.attachments[1].Kind != "image" {
		t.Fatalf("drop: %#v", a.attachments)
	}
	v.capture(t, "attachments")
	v.click(t, "移除附件："+filepath.Base(file))
	if _, err := os.Stat(file); err != nil {
		t.Fatal("removing reference deleted source", err)
	}
	files, err := transfer.FileData(file, img)
	if err != nil {
		t.Fatal(err)
	}
	paste(t, v, files)
	if len(a.attachments) != 2 || a.attachments[1].Path != file {
		t.Fatalf("paste, deduplicate: %#v", a.attachments)
	}
	bitmap := transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, pngData)))
	if op := v.DropData(composerCenter(t, v), bitmap, transfer.Copy); op != transfer.Copy {
		t.Fatal("data drop", op)
	}
	v.Frame()
	if len(a.attachments) != 3 || a.draft.Peek() != "先看这里" {
		t.Fatalf("data drop: %#v", a.attachments)
	}
	temp := a.attachments[2]
	v.click(t, "移除附件："+temp.Label)
	if _, err := os.Stat(temp.Path); !os.IsNotExist(err) {
		t.Fatal("orphaned draft picture", err)
	}
	paste(t, v, bitmap)
	if len(a.attachments) != 3 {
		t.Fatalf("paste bitmap: %#v", a.attachments)
	}
	v.click(t, "创建会话")
	if len(v.host.starts) != 1 {
		t.Fatal("missing host call")
	}
	run := v.host.starts[0]
	if run.text != "先看这里" || len(run.request.Attachments) != 3 || !run.request.Attachments[0].Image || run.request.Attachments[1].Image || !run.request.Attachments[2].Image {
		t.Fatalf("bad host request %#v", run.request)
	}
	if len(a.attachments) != 0 {
		t.Fatal("draft not cleared")
	}
	run.finish(errors.New("模拟连接错误"))
	v.Frame()
	v.click(t, "重试本轮")
	if len(v.host.starts) != 2 || len(v.host.starts[1].request.Attachments) != 3 || len(a.activeConversation().Messages[1].Attachments) != 3 {
		t.Fatal("retry lost attachments")
	}
	v.host.starts[1].finish(nil)
	v.Frame()
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(run.request.Attachments[2].Path); err != nil {
		t.Fatal("saved picture prematurely cleaned up", err)
	}
	b, err := os.ReadFile(filepath.Join(v.root, "sessions.json"))
	if err != nil || bytes.Contains(b, []byte("iVBOR")) {
		t.Fatal("unexpected image payload in history", err)
	}
}
func TestAttachmentOnlyMissingAndDraft(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	file := filepath.Join(v.root, "单文件.md")
	if err := os.WriteFile(file, []byte("example"), 0600); err != nil {
		t.Fatal(err)
	}
	if !v.DropFiles(composerCenter(t, v), file) {
		t.Fatal("drop refused")
	}
	v.Frame()
	v.click(t, "创建会话")
	if len(v.host.starts) != 1 || len(v.host.starts[0].request.Attachments) != 1 || v.host.starts[0].text != "" {
		t.Fatal("attachment-only session not sent")
	}
	run := v.host.starts[0]
	run.sink(agent.Event{SteerReady: true})
	v.Frame()
	cover := transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, testPicture(t))))
	paste(t, v, cover)
	v.Key(0, ui.KeyEnter)
	v.Frame()
	v.checkDisabled(t, false, "立即插话")
	v.click(t, "撤回到输入框")
	if len(a.attachments) != 1 || len(v.host.responses) > 0 || len(v.host.cancels) != 0 {
		t.Fatal("steer consumed media or stopped turn")
	}
	path := a.attachments[0].Path
	run.finish(nil)
	v.Frame()
	v.Key(ui.Ctrl, ui.KeyN)
	v.Frame()
	if len(a.attachments) != 0 {
		t.Fatal("pending attachments leaked to new conversation")
	}
	v.click(t, "会话：单文件.md")
	if len(a.attachments) != 1 || a.attachments[0].Path != path {
		t.Fatal("draft not restored")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	v.click(t, "发送消息")
	if len(v.host.starts) != 1 || len(a.attachments) != 1 {
		t.Fatal("missing image silently sent or draft destroyed")
	}
	if !strings.Contains(strings.Join(v.Texts(), " "), "文件不存在") {
		t.Fatal(v.Texts())
	}
	v.Advance(3500 * time.Millisecond)
}
func TestAttachmentRejectionsAndTextPriority(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	paste(t, v, transfer.New(transfer.NewItem(transfer.Bytes(transfer.Text, []byte("A\tB\nC\tD")), transfer.Bytes(transfer.PNG, testPicture(t)))))
	if len(a.attachments) != 0 || !strings.Contains(a.draft.Peek(), "C") {
		t.Fatal("table pasted as bitmap")
	}
	paste(t, v, transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, []byte("not a picture")))))
	if len(a.attachments) != 0 {
		t.Fatal("invalid picture accepted")
	}
	v.DropFiles(composerCenter(t, v), v.root)
	v.Frame()
	if len(a.attachments) != 0 {
		t.Fatal("directory accepted")
	}
}

func TestAttachmentDropAndRemoveKeepTyping(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	file := filepath.Join(v.root, "before.md")
	if err := os.WriteFile(file, []byte("before"), 0600); err != nil {
		t.Fatal(err)
	}
	if !v.DropFiles(composerCenter(t, v), file) {
		t.Fatal("file drop refused")
	}
	v.Frame()
	v.Type("对比")
	v.Frame()
	if v.app.draft.Peek() != "对比" {
		t.Error("typing immediately after a file drop did not reach the composer")
	}
	v.click(t, "移除附件：before.md")
	v.Type("这两张图")
	v.Frame()
	if v.app.draft.Peek() != "对比这两张图" {
		t.Error("typing immediately after removing an attachment did not reach the composer")
	}
	bitmap := transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, testPicture(t))))
	if err := v.Focus("选择工作区"); err != nil {
		t.Fatal(err)
	}
	if op := v.DropData(composerCenter(t, v), bitmap, transfer.Copy); op != transfer.Copy {
		t.Fatal("image drop refused", op)
	}
	v.Frame()
	if !v.Focused("会话内容") {
		t.Error("image drop did not focus the composer")
	}
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
}

func TestAttachmentPasteSeveralImages(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	picture := transfer.NewItem(transfer.Bytes(transfer.PNG, testPicture(t)))
	paste(t, v, transfer.New(picture, picture))
	if len(v.app.attachments) != 2 {
		t.Fatal(v.app.attachments)
	}
	first, second := v.app.attachments[0], v.app.attachments[1]
	v.capture(t, "clipboard-images")
	if first.Label != "粘贴图片 1" || second.Label != "粘贴图片 2" {
		t.Fatalf("unexpected paste labels: %q, %q", first.Label, second.Label)
	}
	v.click(t, "移除附件："+first.Label)
	paste(t, v, transfer.New(picture))
	if len(v.app.attachments) != 2 || v.app.attachments[0] != second || v.app.attachments[1].Label != "粘贴图片 3" {
		t.Fatal("removing and pasting images reassigned a label", v.app.attachments)
	}
}
