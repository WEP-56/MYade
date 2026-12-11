package app

import (
	"fmt"

	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type canvasSnap struct {
	items   []data.CanvasItem
	strokes []data.CanvasStroke
}

func copyCanvasItems(v []data.CanvasItem) []data.CanvasItem {
	return append([]data.CanvasItem(nil), v...)
}

func copyCanvasStrokes(v []data.CanvasStroke) []data.CanvasStroke {
	return append([]data.CanvasStroke(nil), v...)
}

func (a *App) rememberCanvas() {
	a.canvasPast = append(a.canvasPast, canvasSnap{copyCanvasItems(a.canvasItems()), copyCanvasStrokes(a.canvasStrokes())})
	if len(a.canvasPast) > 60 {
		a.canvasPast = a.canvasPast[1:]
	}
	a.canvasFuture = nil
	a.bump(a.canvasHistRev)
}

func (a *App) setCanvas(items []data.CanvasItem, strokes []data.CanvasStroke) {
	if c := a.activeConversation(); c != nil {
		c.CanvasItems, c.CanvasStrokes = items, strokes
		a.bump(a.convRev)
		a.saveLocal()
	} else {
		a.draftCanvas, a.draftStrokes = items, strokes
		a.bump(a.canvasRev)
	}
}

func (a *App) undoCanvas() {
	if len(a.canvasPast) == 0 {
		return
	}
	a.canvasFuture = append(a.canvasFuture, canvasSnap{copyCanvasItems(a.canvasItems()), copyCanvasStrokes(a.canvasStrokes())})
	last := a.canvasPast[len(a.canvasPast)-1]
	a.canvasPast = a.canvasPast[:len(a.canvasPast)-1]
	a.setCanvas(copyCanvasItems(last.items), copyCanvasStrokes(last.strokes))
	a.bump(a.canvasHistRev)
}

func (a *App) redoCanvas() {
	if len(a.canvasFuture) == 0 {
		return
	}
	a.canvasPast = append(a.canvasPast, canvasSnap{copyCanvasItems(a.canvasItems()), copyCanvasStrokes(a.canvasStrokes())})
	last := a.canvasFuture[len(a.canvasFuture)-1]
	a.canvasFuture = a.canvasFuture[:len(a.canvasFuture)-1]
	a.setCanvas(copyCanvasItems(last.items), copyCanvasStrokes(last.strokes))
	a.bump(a.canvasHistRev)
}

func (a *App) addCanvasItem(kind string) {
	a.rememberCanvas()
	items := copyCanvasItems(a.canvasItems())
	idx := len(items)
	item := data.CanvasItem{ID: a.uid("node"), Kind: kind, X: 60 + float32(idx%3)*180, Y: 72 + float32(idx/3)*150, W: 160, Title: "新元素", Subtitle: "双击可编辑标题", Accent: "#3b6ef6", Tag: "MYade"}
	if kind == "note" {
		item.W, item.Title, item.Subtitle, item.Color = 150, "设计备注", "记下下一步想法", "#fff4cc"
	}
	items = append(items, item)
	a.setCanvas(items, copyCanvasStrokes(a.canvasStrokes()))
	a.canvasSel.Set(item.ID)
	a.pushToast("已把一个元素放到画布上", "accent")
}

func (a *App) designTab(t design.Tokens) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Row().Style(s.Height(46), s.NoShrink(true), s.Padding(0, 10), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
				iconButton(t, BtnGhost, BtnIconSM, icons.Undo2, 14, "撤销", "撤销", a.undoCanvas)
				iconButton(t, BtnGhost, BtnIconSM, icons.Redo2, 14, "重做", "重做", a.redoCanvas)
				ui.Box().Style(s.Width(1), s.Height(18), s.Background(t.SurfaceHover), s.MarginX(4))
				for _, tool := range []struct {
					id, label string
					icon      *ui.SVG
				}{{"select", "选择", icons.MousePointer2}, {"hand", "平移", icons.Hand}, {"frame", "卡片", icons.Frame}, {"note", "便签", icons.StickyNote}, {"pen", "画笔", icons.Pencil}} {
					tool := tool
					iconButton(t, BtnGhost, BtnIconSM, tool.icon, 14, tool.label, tool.label, func() {
						a.canvasTool.Set(tool.id)
						if tool.id == "frame" || tool.id == "note" {
							a.addCanvasItem(map[string]string{"frame": "ui-card", "note": "note"}[tool.id])
						}
					})
				}
				ui.Text(func() string { return fmt.Sprintf("%.0f%%", a.canvasZoom.Get()*100) }).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.MarginLeft(8))
			})
			ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
				iconButton(t, BtnGhost, BtnIconSM, icons.Minus, 13, "缩小", "缩小", func() { a.canvasZoom.Set(maxF(0.25, a.canvasZoom.Peek()-0.1)) })
				iconButton(t, BtnGhost, BtnIconSM, icons.Plus, 13, "放大", "放大", func() { a.canvasZoom.Set(minF(2.5, a.canvasZoom.Peek()+0.1)) })
				iconButton(t, BtnGhost, BtnIconSM, icons.Paperclip, 14, "附到对话", "把画布快照附到对话", a.attachCanvas)
				button(t, BtnSoft, BtnXS, func() {
					a.canvasMode.Update(func(v string) string {
						if v == "design" {
							return "interact"
						}
						return "design"
					})
				}, func() {
					ui.Text(func() string {
						if a.canvasMode.Get() == "design" {
							return "设计"
						}
						return "交互"
					})
				})
			})
		})
		ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip), s.Background(t.PaneMain), s.Position(s.Relative)).Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(t.PaneMain)).Draw(func(p *ui.Painter, r ui.Rect) {
				step := float32(20) * a.canvasZoom.Peek()
				for x := float32(0); x < r.W; x += step {
					p.Line(x, 0, x, r.H, 1, t.CanvasDot)
				}
				for y := float32(0); y < r.H; y += step {
					p.Line(0, y, r.W, y, 1, t.CanvasDot)
				}
			})
			ui.Box().Style(s.Position(s.Absolute), s.Left(func() float32 { return a.canvasPanX.Get() }), s.Top(func() float32 { return a.canvasPanY.Get() }), s.Gap(12)).Children(func() {
				ui.For(func() []data.CanvasItem { return a.canvasItems() }, func(item data.CanvasItem) string { return item.ID }, func(item data.CanvasItem) {
					titleColor := t.TextPrimary
					bg := t.Surface
					if item.Kind == "note" {
						bg = s.Hex(item.Color)
						titleColor = s.Hex("#3a301c")
					}
					ui.Box().Style(s.Position(s.Absolute), s.Left(item.X), s.Top(item.Y), s.Width(item.W), s.Padding(14), s.Radius(design.RadiusCard), s.Background(bg), s.Shadow(func() []s.BoxShadow {
						if a.canvasSel.Peek() == item.ID {
							return t.ShadowCardHover
						}
						return t.ShadowCard
					}()), s.Cursor(s.CursorPointer), s.Opacity(func() float32 {
						if a.canvasPulse.Get() == item.ID {
							return 0.7
						}
						return 1
					})).OnClick(func() {
						if a.canvasMode.Peek() == "interact" {
							a.canvasPulse.Set(item.ID)
							a.pushToast("交互模式：已点击「"+item.Title+"」", "neutral")
							return
						}
						a.canvasSel.Set(item.ID)
					}).Children(func() {
						ui.Row().Style(s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
							ui.Text(item.Title).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(titleColor))
							if item.Tag != "" {
								badge(t, item.Tag, func() {})
							}
						})
						ui.Text(item.Subtitle).Style(s.FontSize(11), s.TextColor(func() s.Color {
							if item.Kind == "note" {
								return s.Hex("#6f6144")
							}
							return t.TextSecondary
						}), s.MarginTop(8))
						if len(item.Swatches) > 0 {
							ui.Row().Style(s.Gap(4), s.MarginTop(12)).Children(func() {
								for _, c := range item.Swatches {
									ui.Box().Style(s.Width(20), s.Height(20), s.Radius(6), s.Background(s.Hex(c)))
								}
							})
						}
					})
				})
			})
		})
	})
}

func (a *App) browserTab(t design.Tokens) {
	panelEmpty(t, "浏览器未连接", "本轮不启动本地预览服务。")
}
func (a *App) filesTab(t design.Tokens) {
	panelEmpty(t, "项目文件", "本轮仅登记工作区路径，不读取目录内容。")
}
func (a *App) gitTab(t design.Tokens) {
	panelEmpty(t, "没有变更记录", "本轮不读取 Git 或生成模拟变更。")
}
func (a *App) terminalTab(t design.Tokens) {
	panelEmpty(t, "终端未连接", "本轮不会启动 Shell 或运行命令。")
}
func panelEmpty(t design.Tokens, title, body string) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(16), s.Gap(6)).Children(func() {
		ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary))
		ui.Text(body).Style(s.FontSize(12), s.TextColor(t.TextSecondary))
	})
}

func maxF(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
func minF(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}
