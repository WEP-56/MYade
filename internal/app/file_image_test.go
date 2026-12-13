package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"myade/internal/workspace"
)

func fileTestPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if x > width/4 && x < 3*width/4 && y > height/4 && y < 3*height/4 {
				img.SetNRGBA(x, y, color.NRGBA{R: 24, G: 99, B: 225, A: 255})
			}
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestMediaRasterDecoder(t *testing.T) {
	raw := fileTestPNG(t, 200, 100)
	for _, edge := range []int{0, 64} {
		image, err := decodeMediaThumbnail(raw, edge)
		if err != nil {
			t.Fatal(err)
		}
		if edge == 0 {
			edge = 200
		}
		if w, h := image.Size(); w != edge || h != edge/2 {
			t.Fatalf("unexpected bitmap dimensions %d × %d", w, h)
		}
	}
	for _, bad := range [][]byte{
		[]byte("<svg><script>alert(1)</script></svg>"),
		[]byte("https://example.org/file.png"), raw[:35],
		make([]byte, workspace.ImagePreviewLimit+1),
	} {
		if img, err := decodeMediaImage(bad); err == nil || img != nil {
			t.Fatal("accepted invalid image")
		}
	}
}

func TestFileImagePreview(t *testing.T) {
	root := t.TempDir()
	const name = "asset%20#L2.png"
	write := func(name string, raw []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	raw := fileTestPNG(t, 320, 180)
	write(name, raw)
	write("source.go", []byte("package example\n// line 2\n"))
	v := newLiveTestUI(t, root)
	defer v.Close()
	a := v.app
	wait := func(label string) {
		t.Helper()
		until := time.Now().Add(3 * time.Second)
		for {
			if _, ok := v.Find(label); ok {
				return
			}
			if time.Now().After(until) {
				t.Fatalf("missing %q: %q", label, v.Texts())
			}
			runtime.Gosched()
			v.Frame()
		}
	}
	a.workspaceWidth.Set(650)
	v.click(t, "展开右侧面板")
	v.Advance(300 * time.Millisecond)
	v.click(t, "打开 文件")
	wait("项目条目：" + name)
	v.click(t, "项目条目："+name)
	wait("图片预览：" + name)
	v.Advance(300 * time.Millisecond)
	v.capture(t, "files-picture-wide")
	if !v.HasText("320 × 180") || v.HasText("无法显示文本") {
		t.Fatal(v.Texts())
	}
	rect, _ := v.Find("图片预览：" + name)
	surface := v.Image()
	r, g, b, _ := surface.At(int(rect.X+rect.W/2), int(rect.Y+rect.H/2)).RGBA()
	if r >= g || g >= b {
		t.Fatalf("preview did not paint blue pixels: %d, %d, %d", r, g, b)
	}
	v.click(t, "图片预览："+name)
	wait("关闭图片查看器")
	v.click(t, "放大图片")
	v.click(t, "关闭图片查看器")
	v.Advance(300 * time.Millisecond)
	if got, err := os.ReadFile(filepath.Join(root, name)); err != nil || !bytes.Equal(raw, got) {
		t.Fatal("source changed")
	}
	a.workspaceWidth.Set(400)
	v.Frame()
	wait("返回文件列表")
	v.capture(t, "files-picture-narrow")
	v.click(t, "返回文件列表")
	if a.panelProject().document.Peek() != nil {
		t.Fatal("back retained raster data")
	}
	wait("项目条目：" + name)
	outside := filepath.Join(t.TempDir(), "outside.png")
	if err := os.WriteFile(outside, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if a.openLocalImageInFiles(outside) || a.openLocalImageInFiles("https://example.org/file.png") {
		t.Fatal("viewer admitted a file outside the project")
	}
	a.post(func() { a.openLocalImageInFiles(filepath.Join(root, name)) })
	wait("在查看器中打开图片")
	if a.panelProject().selected.Peek() != name {
		t.Fatal("viewer changed literal filename")
	}
	write(name, raw[:35])
	v.click(t, "刷新文件")
	wait("无法预览图片")
	if _, ok := v.Find("图片预览：" + name); ok {
		t.Fatal("stale bitmap after refresh")
	}
	v.click(t, "返回文件列表")
	wait("项目条目：source.go")
	v.click(t, "项目条目：source.go")
	wait("文件正文")
	if !v.HasText("2 行 · UTF-8") {
		t.Fatal("text file broken after image preview")
	}
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
}

func TestChatImageFilesProjection(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	a := v.app
	img, err := decodeMediaImage(fileTestPNG(t, 200, 100))
	if err != nil {
		t.Fatal(err)
	}
	if a.openChatImageInFiles("x.png", img) {
		t.Fatal("opened session image in a draft")
	}
	run := v.send(t, "文件测试")
	run.finish(nil)
	v.Frame()
	p := a.panelProject()
	p.selected.Set("previous.go")
	doc := &workspace.Document{Text: "package previous", Lines: 1, Encoding: "UTF-8"}
	p.document.Set(doc)
	open := func() {
		t.Helper()
		if !a.openChatImageInFiles("private/cache/picture.png", img) {
			t.Fatal("snapshot did not open")
		}
		v.Frame()
		v.Advance(300 * time.Millisecond)
		if !v.HasText("会话图片 · 只读") || !v.HasText("picture.png") || v.HasText("private/cache") {
			t.Fatal(v.Texts())
		}
		for _, label := range []string{"引用到对话", "复制路径", "文件正文"} {
			if _, ok := v.Find(label); ok {
				t.Fatalf("workspace action exposed on snapshot: %s", label)
			}
		}
	}
	restored := func() {
		t.Helper()
		if p.chatImage.Peek() != nil || p.document.Peek() != doc || p.selected.Peek() != "previous.go" {
			t.Fatal("snapshot retained or replaced original file")
		}
	}
	open()
	v.capture(t, "files-chat-picture")
	v.click(t, "关闭会话图片")
	restored()
	if _, ok := v.Find("文件正文"); !ok {
		t.Fatal("previous preview not restored")
	}
	open()
	a.openWorkspaceTab("new")
	v.Frame()
	v.Advance(300 * time.Millisecond)
	restored()
	open()
	a.activeConv.Set("")
	v.Frame()
	v.Advance(300 * time.Millisecond)
	restored()
	if v.HasText("会话图片 · 只读") {
		t.Fatal("image escaped conversation")
	}
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
}
