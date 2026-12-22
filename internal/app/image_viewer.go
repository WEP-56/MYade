package app

import (
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
)

// Kettu's window-wide media viewer with Paseo's dismissal on session change.
// Only the selected item owns a full bitmap. A file tab supplies an already
// decoded image, never a path to reopen outside its workspace.
type imageGallery struct {
	items  []data.Attachment
	start  int
	file   *ui.Bitmap
	raster []byte // The exact workspace preview. Never reread a path on Send.
	input  bool
	page   *ui.Signal[int]
	ready  *ui.Bitmap
}

func (a *App) openImageViewer(name string, img *ui.Bitmap, raster []byte) {
	if img != nil {
		a.imageViewer.Set(&imageGallery{page: ui.NewSignal(0), file: img, raster: raster, items: []data.Attachment{{Label: name}}})
	}
}

func (a *App) openInputImage(att data.Attachment) {
	a.imageViewer.Set(&imageGallery{page: ui.NewSignal(0), input: true, items: []data.Attachment{att}})
}

func (a *App) openOutputImage(att data.Attachment) {
	g := &imageGallery{start: -1}
	if c := a.activeConversation(); c != nil {
		for _, m := range c.Messages {
			if m.Turn == nil {
				continue
			}
			for _, e := range m.Turn.Entries {
				if e.Kind != data.EntryMedia || e.Media == nil || e.Media.Kind != "image" {
					continue
				}
				if e.Media.ID == att.ID {
					g.start = len(g.items)
				}
				g.items = append(g.items, *e.Media)
			}
		}
	}
	if g.start < 0 {
		g.items = []data.Attachment{att}
		g.start = 0
	}
	g.page = ui.NewSignal(g.start)
	a.imageViewer.Set(g)
}

// Only the explicit user gesture on an input attachment can read its path.
// Generated attachments must go through the separate, checked cache reader.
func readInputImage(file data.Attachment) ([]byte, error) {
	st, err := agent.CheckLocalFile(file.Path)
	if err != nil || file.Kind != "image" || st.Size() > agent.MaxImageBytes {
		return nil, os.ErrInvalid
	}
	f, err := os.Open(file.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !os.SameFile(st, info) {
		return nil, os.ErrInvalid
	}
	b, err := io.ReadAll(io.LimitReader(f, agent.MaxImageBytes+1))
	if len(b) > agent.MaxImageBytes {
		return nil, os.ErrInvalid
	}
	return b, err
}

// A visible thumbnail and the full copy use separate lifetimes. The same
// slot as the composer limits peak allocations when restoring a long chat.
func (a *App) loadChatImage(att data.Attachment, input bool, edge int) *ui.Async[*ui.Bitmap] {
	return ui.NewAsync(nil, func(ctx context.Context, _ int) (*ui.Bitmap, error) {
		select {
		case <-ctx.Done():
			return nil, nil
		case thumbnailSlot <- struct{}{}:
		}
		defer func() { <-thumbnailSlot }()
		read := a.readCachedMedia
		if input {
			read = readInputImage
		}
		b, err := read(att)
		if err != nil || ctx.Err() != nil {
			return nil, nil
		}
		img, err := decodeMediaThumbnail(b, edge)
		if err != nil {
			return nil, nil
		}
		return img, nil
	})
}

// Move the real composer into the image dialog; a preview never edits a draft.
func (a *App) viewingChatImage() bool {
	return isChatImageViewer(a.imageViewer.Get())
}

// Call from handlers and the one-time voice composer setup. The reactive
// predicate above remains in the layout binding that mounts/unmounts it.
func (a *App) viewingChatImageNow() bool { return isChatImageViewer(a.imageViewer.Peek()) }
func isChatImageViewer(g *imageGallery) bool {
	return g != nil && (g.file == nil || len(g.raster) != 0)
}

func (a *App) submitImage(g *imageGallery) {
	if g.ready == nil {
		a.pushToast("图片尚不可用，未发送消息", "warn")
		return
	}
	att := g.items[g.page.Peek()]
	before := len(a.attachments)
	if !slices.ContainsFunc(a.attachments, func(f data.Attachment) bool { return f.Kind == "image" && f.Path == att.Path }) {
		if len(g.raster) != 0 {
			if err := a.attachBitmap(g.raster); err != nil {
				a.pushToast("未添加图片："+err.Error(), "warn")
				return
			}
			a.attachments[before].Label = att.Label
		} else if g.input {
			if !a.addAttachment(data.Attachment{Kind: "file", Path: att.Path, Label: att.Label}) {
				return
			}
			if a.attachments[before].Kind != "image" {
				a.removeAttachment(a.attachments[before].ID)
				a.pushToast("文件已不是图片，未发送消息", "warn")
				return
			}
		} else if !a.attachCachedImage(att) {
			return
		}
	}
	if a.submitDraft() {
		a.imageViewer.Set(nil)
	} else if len(a.attachments) > before {
		// Undo only the provisional reference, never an existing draft item.
		a.removeAttachment(a.attachments[before].ID)
	}
}

func (a *App) imageViewerDialog(_ design.Tokens) {
	closeView := func() { a.imageViewer.Set(nil) }
	ui.Watch(a.activeConv.Get, func(_, _ string) { closeView() })
	ui.Watch(a.draftProject.Get, func(_, _ string) { closeView() })
	ui.DynamicOn(a.imageViewer.Get, func(g *imageGallery) {
		if g == nil {
			return
		}
		open := ui.NewSignal(true)
		ui.Watch(open.Get, func(v, _ bool) {
			if !v {
				closeView()
			}
		})
		ui.DialogBase(open, func(back, panel ui.Element) {
			ap := a.appearance.Peek()
			ap.Theme = design.ObsidianDark
			t := design.Derive(ap)
			back.Style(s.Background(s.RGBA(10, 11, 14, 0.94)))
			panel.Style(s.Width(s.Percent(98)), s.Height(s.Percent(98)), s.TextColor(t.TextPrimary), s.Gap(10))
			step := func(delta int) { g.page.Set(max(0, min(g.page.Peek()+delta, len(g.items)-1))) }
			ui.Shortcut(0, ui.KeyLeft, func() { step(-1) })
			ui.Shortcut(0, ui.KeyRight, func() { step(1) })
			ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Position(s.Relative)).Children(func() {
				ui.DynamicOn(g.page.Get, func(i int) {
					g.ready = nil
					att := g.items[i]
					render := func(img *ui.Bitmap, loading bool) {
						g.ready = img
						var controls func()
						if img != nil {
							controls = imageStage(t, img)
						} else if loading {
							imageMessage(t, "正在打开图片…")
						} else {
							imageMessage(t, "图片不可用，文件可能已移除或格式不受支持")
						}
						ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Left(4), s.Right(4), s.Align(s.Center), s.Gap(7)).Children(func() {
							ui.Text(att.Label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary))
							if len(g.items) > 1 {
								iconButton(t, BtnGhost, BtnIconSM, icons.ArrowLeft, 15, "上一张", "上一张 (←)", func() { step(-1) }).Disabled(i == 0)
								ui.Text(fmt.Sprintf("%d / %d", i+1, len(g.items))).Style(s.FontSize(12), s.TextColor(t.TextSecondary))
								iconButton(t, BtnGhost, BtnIconSM, icons.ArrowRight, 15, "下一张", "下一张 (→)", func() { step(1) }).Disabled(i+1 == len(g.items))
							}
							if controls != nil {
								controls()
							}
							if !g.input && g.file == nil {
								button(t, BtnSurface, BtnSM, func() { a.openOutputFile(att, true) }, func() { treeIcon(icons.ExternalLink, 13); ui.Text("打开") }).Label("打开原图").Style(s.Radius(18))
								a.outputActions(t, func() data.Attachment { return att })
							}
							root := ui.Untrack(a.projectRoot)
							rel, err := filepath.Rel(root, att.Path)
							if img != nil && g.file == nil && (!g.input || (err == nil && filepath.IsLocal(rel) && rel != "." && strings.TrimSpace(root) != "")) {
								iconButton(t, BtnSurface, BtnIcon, icons.PanelRight, 15, "在右侧查看", "在右侧文件面板中查看", func() {
									var ok bool
									if g.input {
										ok = a.openLocalImageInFiles(att.Path)
									} else {
										ok = a.openChatImageInFiles(att.Label, img, att.ID)
									}
									if ok {
										closeView()
									}
								}).Style(s.Radius(18))
							}
							iconButton(t, BtnSurface, BtnIcon, icons.X, 16, "关闭图片查看器", "关闭 (Esc)", closeView).Style(s.Radius(18))
						})
					}
					if g.file != nil {
						render(g.file, false)
						return
					}
					full := a.loadChatImage(att, g.input, 0)
					ui.Loading(func() { render(nil, true) }, func() { ui.DynamicOn(full.Get, func(img *ui.Bitmap) { render(img, false) }) })
				})
			})
			if g.file == nil || len(g.raster) != 0 {
				ui.Row().Style(s.AlignSelf(s.Center), s.Background(t.Surface), s.Radius(12), s.Gap(5), s.Padding(4, 10), s.Align(s.Center)).Children(func() {
					treeIcon(icons.Paperclip, 12)
					ui.Text(func() string { return "发送时引用 · " + g.items[g.page.Get()].Label }).Style(s.FontSize(11.5), s.TextColor(t.TextSecondary), s.SingleLine(true))
				})
				a.composer(t)
			}
		})
	})
}

func imageMessage(t design.Tokens, msg string) {
	ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Background(t.Sunken), s.Radius(design.RadiusCard)).Children(func() { ui.Text(msg).Style(s.FontSize(12), s.TextColor(t.TextSecondary)) })
}

// Zoom is device pixels per source pixel; zero follows the stage. Panning
// never scrolls a smaller image away or exposes blank edges on the large axis.
type imagePose struct{ zoom, x, y float32 }

func (p imagePose) fit(view ui.Size, w, h, dpi float32) imagePose {
	if p.zoom == 0 {
		p.zoom = min(view.Width/w, view.Height/h) * dpi
	}
	dx := max(0, (w*p.zoom/dpi-view.Width)/2)
	dy := max(0, (h*p.zoom/dpi-view.Height)/2)
	p.x = clampF(p.x, -dx, dx)
	p.y = clampF(p.y, -dy, dy)
	return p
}

func imageStage(t design.Tokens, img *ui.Bitmap) func() {
	iw, ih := img.Size()
	w, h, dpi := float32(iw), float32(ih), float32(1)
	pose := ui.NewSignal(imagePose{})
	stage := ui.Box().Label("图片画布").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.MarginTop(40), s.Cursor(s.CursorGrab))
	size := stage.Size()
	ui.Watch(pose.Get, func(_, _ imagePose) { stage.Repaint() })
	stage.Draw(func(p *ui.Painter, r ui.Rect) {
		dpi = p.Scale()
		v := pose.Peek().fit(ui.Size{Width: r.W, Height: r.H}, w, h, dpi)
		width, height := w*v.zoom/dpi, h*v.zoom/dpi
		dst := ui.Rect{X: r.X + (r.W-width)/2 + v.x, Y: r.Y + (r.H-height)/2 + v.y, W: width, H: height}
		p.Clip(r, 0, func() { p.Image(img, dst, ui.Contain) })
	})
	zoom := func(factor, x, y float32) {
		box := size.Get()
		cur := pose.Peek().fit(box, w, h, dpi)
		if cur.zoom <= 0 {
			return
		}
		z := clampF(cur.zoom*factor, min(0.05, cur.zoom), max(16, cur.zoom))
		next := imagePose{z, x + (cur.x-x)*z/cur.zoom, y + (cur.y-y)*z/cur.zoom}
		pose.Set(next.fit(box, w, h, dpi))
	}
	zoomIn := func() { zoom(1.25, 0, 0) }
	zoomOut := func() { zoom(0.8, 0, 0) }
	fit := func() { pose.Set(imagePose{}) }
	actual := func() { pose.Set(imagePose{zoom: 1}) }
	ui.Shortcut(ui.Ctrl, ui.KeyEqual, zoomIn)
	ui.Shortcut(ui.Ctrl, ui.KeyMinus, zoomOut)
	ui.Shortcut(ui.Ctrl, ui.Key0, fit)
	var last ui.Point
	var down bool
	stage.OnScroll(func(e ui.ScrollEvent) bool {
		box := size.Get()
		zoom(float32(math.Exp(float64(clampF(-e.DY/240, -0.35, 0.35)))), e.X-box.Width/2, e.Y-box.Height/2)
		return true
	}).OnPinch(func(e ui.Pinch) {
		box := size.Get()
		zoom(e.Scale, e.X-box.Width/2, e.Y-box.Height/2)
	}).OnPointer(func(e ui.PointerEvent) {
		switch e.Kind {
		case ui.PointerPress:
			if e.Button != 0 {
				return
			}
			if e.Clicks == 2 {
				if pose.Peek().zoom == 0 {
					actual()
				} else {
					fit()
				}
				return
			}
			down, last = true, e.Window
		case ui.PointerMove:
			if down {
				box := size.Get()
				next := pose.Peek().fit(box, w, h, dpi)
				next.x += e.Window.X - last.X
				next.y += e.Window.Y - last.Y
				next = next.fit(box, w, h, dpi)
				if next != pose.Peek().fit(box, w, h, dpi) {
					pose.Set(next)
				}
				last = e.Window
			}
		case ui.PointerCancel, ui.PointerRelease:
			down = false
		}
	})
	return func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(1), s.Background(t.Surface), s.Radius(20), s.Padding(2, 4)).Children(func() {
			iconButton(t, BtnGhost, BtnIconSM, icons.Minus, 15, "缩小图片", "缩小 (Ctrl −)", zoomOut)
			button(t, BtnGhost, BtnXS, actual, func() {
				ui.Text(func() string {
					v := pose.Get().fit(size.Get(), w, h, dpi)
					return fmt.Sprintf("%.0f%%", v.zoom*100)
				})
			}).Label("原始大小").Tooltip(fmt.Sprintf("原始大小 · %d × %d", iw, ih))
			iconButton(t, BtnGhost, BtnIconSM, icons.Plus, 15, "放大图片", "放大 (Ctrl +)", zoomIn)
			iconButton(t, BtnGhost, BtnIconSM, icons.Frame, 15, "适应窗口", "适应窗口 (Ctrl 0)", fit)
		})
	}
}
