package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/design"
	"myade/internal/icons"
	"myade/internal/workspace"
)

// Only called for a user-selected local attachment, never a managed chat
// cache path. Keep literal filenames intact (including % escapes and #L).
func (a *App) openLocalImageInFiles(inputPath string) bool {
	root := a.projectRoot()
	if root == "" || !filepath.IsAbs(inputPath) {
		return false
	}
	rel, err := filepath.Rel(root, inputPath)
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	name := filepath.ToSlash(rel)
	if _, err := workspace.DocumentPath(root, name, false); err != nil {
		return false
	}
	a.openProjectFile(a.panelProject(), name, 0)
	a.openWorkspaceTab("files")
	return true
}

// Lifecycle follows the visible file preview, not the lifetime of the project.
// Replacing a selection cancels queued work and drops the old bitmap.
func (a *App) fileImagePreview(t design.Tokens, name string, doc *workspace.Document) {
	picture := ui.NewAsync(nil, func(ctx context.Context, _ struct{}) (*ui.Bitmap, error) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case thumbnailSlot <- struct{}{}:
		}
		defer func() { <-thumbnailSlot }()
		return decodeMediaImage(doc.Raster)
	})
	ui.Errored(func(err error, _ func()) {
		panelEmpty(t, "无法预览图片", err.Error())
	}, func() {
		ui.Loading(func() { panelEmpty(t, "正在读取图片…", "") }, func() {
			ui.DynamicOn(picture.Get, func(img *ui.Bitmap) {
				format := strings.ToUpper(strings.TrimPrefix(doc.MIME, "image/"))
				if format == "GIF" {
					format += " 首帧"
				}
				a.filePicture(t, name, img, attachmentSize(int64(len(doc.Raster)))+" · "+format, func() { a.openImageViewer(filepath.Base(name), img, doc.Raster) })
			})
		})
	})
}

func (a *App) filePicture(t design.Tokens, name string, img *ui.Bitmap, detail string, open func()) {
	w, h := img.Size()

	ui.ButtonBase().Label("图片预览："+name).Tooltip("点击查看大图").OnClick(open).Style(
		s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.MinWidth(0),
		s.Cursor(s.CursorPointer), s.FocusVisible(s.Background(t.SurfaceHover)),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		// Like Kettu's FileMedia, only the actual image area
		// shows the transparency grid. Don't enlarge tiny assets.
		scale := min(float32(1), (r.W-20)/float32(w), (r.H-20)/float32(h))
		if scale <= 0 {
			return
		}
		box := ui.Rect{W: float32(w) * scale, H: float32(h) * scale}
		box.X, box.Y = r.X+(r.W-box.W)/2, r.Y+(r.H-box.H)/2
		const cell = 12
		p.Fill(box, t.SurfaceAlt, 0)
		for y, start := float32(0), float32(0); y < box.H; y, start = y+cell, cell-start {
			for x := start; x < box.W; x += cell * 2 {
				p.Fill(ui.Rect{X: box.X + x, Y: box.Y + y, W: min(cell, box.W-x), H: min(cell, box.H-y)}, t.TextMuted.Alpha(.12), 0)
			}
		}
		p.Image(img, box, ui.Contain)
	})
	ui.Row().Style(s.Width(s.Fill), s.Height(32), s.Padding(0, 6), s.Align(s.Center), s.Gap(4), s.NoShrink(true), s.Background(t.SurfaceAlt)).Children(func() {
		info := fmt.Sprintf("%d × %d", w, h)
		if detail != "" {
			info += " · " + detail
		}
		ui.Text(info).Tooltip(info).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(11), s.TextColor(t.TextSecondary))
		iconButton(t, BtnGhost, BtnIconSM, icons.Eye, 14, "在查看器中打开图片", "查看大图并缩放", open)
	})
}

type chatPicture struct {
	conversation, label, outputID string
	img                           *ui.Bitmap
}

// A temporary projection, not a project file. Never turn an attachment's
// cache path into a workspace location or replace the user's selected file.
func (a *App) openChatImageInFiles(name string, img *ui.Bitmap, outputID ...string) bool {
	c := a.activeConversation()
	if img == nil || c == nil || a.projectRoot() == "" {
		return false
	}
	label := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if label == "." || label == ".." || label == "/" || strings.Contains(label, ":") {
		label = "会话图片"
	}
	p := a.panelProject()
	a.openWorkspaceTab("files")
	pic := &chatPicture{conversation: c.ID, label: label, img: img}
	if len(outputID) == 1 {
		pic.outputID = outputID[0]
	}
	p.chatImage.Set(pic)
	return true
}

func (a *App) filesTab(t design.Tokens, p *panelProjectState) {
	clear := func() { p.chatImage.Set(nil) }
	ui.OnCleanup(clear)
	ui.Watch(a.activeConv.Get, func(id, _ string) {
		if pic := p.chatImage.Peek(); pic != nil && pic.conversation != id {
			clear()
		}
	})
	ui.DynamicOn(p.chatImage.Get, func(pic *chatPicture) {
		if pic == nil {
			a.projectFiles(t, p)
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Background(t.Surface), s.Radius(9), s.Overflow(s.Clip)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(38), s.Align(s.Center), s.Padding(0, 8), s.Gap(7), s.NoShrink(true)).Children(func() {
				ui.Text("会话图片 · 只读").Style(s.FontSize(12), s.TextColor(t.TextSecondary), s.NoShrink(true))
				ui.Text(pic.label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(12), s.TextColor(t.TextMuted))
				iconButton(t, BtnGhost, BtnIconSM, icons.X, 14, "关闭会话图片", "返回项目文件", clear)
			})
			a.filePicture(t, pic.label, pic.img, "", func() {
				// Reopen only the matching typed output, never infer a cache path from its name.
				if c := a.activeConversation(); pic.outputID != "" && c != nil && c.ID == pic.conversation {
					for _, m := range c.Messages {
						if m.Turn == nil {
							continue
						}
						for _, e := range m.Turn.Entries {
							if e.Media != nil && e.Media.Kind == "image" && e.Media.ID == pic.outputID {
								a.openOutputImage(*e.Media)
								return
							}
						}
					}
				}
				a.openImageViewer(pic.label, pic.img, nil)
			})
		})
	})
}
