package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
)

// Render only typed outputs. Do not interpret paths, URLs or data in prose.
// Reserve space before loading so the timeline's tail anchor never jumps.
func (a *App) outputCard(t design.Tokens, att data.Attachment) {
	if att.Kind != "image" && att.Kind != "video" {
		ui.Text("媒体附件不可用")
		return
	}
	if att.Kind == "image" {
		tile := ui.ButtonBase().Label("预览图片 "+att.Label).Style(s.Width(480), s.MaxWidth(s.Fill), s.Height(270), s.AlignSelf(s.Start), s.Align(s.Start), s.Justify(s.Center), s.Radius(14), s.Overflow(s.Clip), s.Cursor(s.CursorPointer)).OnClick(func() { a.openOutputImage(att) })
		near := tile.InView(ui.InViewOptions{Margin: s.Edges{Top: 280, Bottom: 280}})
		tile.Children(func() {
			ui.Show(near.Get, func() {
				thumb := a.loadChatImage(att, false, 960)
				ui.DynamicOn(thumb.Get, func(img *ui.Bitmap) {
					if img == nil {
						ui.Text("图片不可用").Style(s.TextColor(t.TextMuted), s.FontSize(12))
						return
					}
					w, h := img.Size()
					ui.Image(img).Fit(ui.Contain).Style(s.Width(min(480, 270*float32(w)/float32(h))), s.MaxWidth(s.Fill), s.Height(270), s.Radius(14))
				})
			})
		})
		return
	}
	ui.Column().Style(s.Width(360), s.MaxWidth(s.Fill), s.MinWidth(0), s.Background(t.Sunken), s.Radius(design.RadiusCard), s.Padding(5), s.Gap(4)).Children(func() {
		button(t, BtnSoft, BtnSM, func() { a.openOutputFile(att, true) }, func() { treeIcon(icons.ExternalLink, 14); ui.Text("用系统播放器打开") }).Label("播放视频 " + att.Label).Style(s.Width(s.Fill))
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.PaddingX(5), s.Gap(4)).Children(func() {
			ui.Text(att.Label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(12), s.FontWeight(s.Medium))
			ui.Text(attachmentSize(att.Size)).Style(s.TextColor(t.TextMuted), s.FontSize(11))
			a.outputActions(t, func() data.Attachment { return att })
		})
	})
}

func (a *App) outputActions(t design.Tokens, current func() data.Attachment) {
	if desktopFileManager {
		iconButton(t, BtnGhost, BtnIconSM, icons.FolderOpen, 14, "定位附件", "在文件管理器中定位", func() { a.openOutputFile(current(), false) })
	}
	iconButton(t, BtnGhost, BtnIconSM, icons.Download, 14, "另存为", "另存为", func() { a.saveOutput(current()) })
}

// A cache entry may have disappeared or changed since its thumbnail loaded.
// Revalidate on every explicit action. Never pass an agent hint to the shell.
func (a *App) openOutputFile(att data.Attachment, play bool) {
	if play && att.Kind != "image" && (att.Kind != "video" || (att.MIME != "video/mp4" && att.MIME != "video/webm")) {
		return
	}
	post := a.post
	go func() {
		path, err := a.cachedMediaFile(att)
		post(func() {
			if a.closed {
				return
			}
			if err != nil {
				a.pushToast("附件已移除或不可用", "warn")
				return
			}
			if !play {
				a.showItemInFolder(path)
				return
			}
			if a.openPath(path) != nil {
				a.pushToast("无法打开附件，请检查系统默认应用", "warn")
			}
		})
	}()
}

func (a *App) saveOutput(att data.Attachment) {
	ext := filepath.Ext(att.Path)
	name := att.Label
	if !filepath.IsLocal(name) || filepath.Base(name) != name || strings.ContainsAny(name, "/\\:\x00\r\n") || filepath.Ext(name) != ext {
		name = "MYade" + ext
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.win, Title: "附件另存为", DefaultPath: name, Filters: []mygo.FileFilter{{Name: att.MIME, Extensions: []string{ext}}}})
	if err != nil {
		a.pushToast("无法打开保存窗口", "warn")
		return
	}
	if path == "" {
		return
	}
	post := a.post
	go func() {
		err := a.exportOutput(att, path)
		post(func() {
			if a.closed {
				return
			}
			if err != nil {
				a.pushToast("无法保存附件，请检查原文件和目标位置", "warn")
				return
			}
			a.pushToast("附件已保存", "success")
		})
	}()
}

func (a *App) exportOutput(att data.Attachment, path string) error {
	b, err := a.readCachedMedia(att)
	if err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Ext(path), filepath.Ext(att.Path)) {
		return os.ErrInvalid
	}
	// Never truncate an existing file before the new copy is complete.
	f, err := os.CreateTemp(filepath.Dir(path), ".myade-export-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
