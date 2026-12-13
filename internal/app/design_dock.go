package app

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/design"
	"myade/internal/icons"
)

func (d *designSession) dock(t design.Tokens) {
	a := d.app
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0)).Children(func() {
		ui.Show(func() bool { return !localDesignRoot(a.activeProject().Path) }, func() {
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(24), s.Gap(12)).Children(func() {
				ui.Icon(icons.Frame).Style(s.Width(28), s.Height(28), s.TextColor(t.Accent))
				ui.Text("请先为会话选择本地工作区").Style(s.TextColor(t.TextSecondary), s.FontSize(13))
				button(t, BtnSoft, BtnSM, a.openProjectDialog, func() { treeIcon(icons.FolderPlus, 14); ui.Text("添加工作区") }).Label("添加设计工作区")
			})
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(5), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				treeIcon(icons.FolderOpen, 14)
				ui.Text(func() string { return a.activeProject().Name }).Tooltip(func() string { return a.activeProject().Path }).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(12), s.TextColor(t.TextSecondary))
				ui.Show(func() bool { return len(a.canvasItems()) > 0 || len(a.canvasStrokes()) > 0 }, func() {
					iconButton(t, BtnGhost, BtnIconSM, icons.StickyNote, 13, "打开旧版会话草图", "查看当前会话旧版草图", func() { a.openWorkspaceTab("sketch") })
				})
				d.toolsButton(t)
				button(t, BtnGhost, BtnXS, func() { a.extensionTab.Set(designTab) }, func() {
					treeIcon(icons.ArrowUpRight, 14)
					ui.Text("大屏查看")
				}).Label("大屏查看设计").Tooltip("在左侧「设计」中查看与管理本地工程")
			})
			ui.Show(func() bool { return d.creating.Get() == a.activeProjectID() }, func() {
				ui.Text("正在创建设计工程…").Style(s.Padding(5, 10), s.FontSize(12), s.TextColor(t.Accent), s.NoShrink(true))
			})
			d.content(t)
		})
	})
}

// Read at most one directory on an explicit tab launch. A missing manifest
// must not cause a second project to be scaffolded over a partial bundle.
func dockBundles(root string) (path string, multiple bool, err error) {
	if strings.EqualFold(filepath.Ext(root), ".vetd") {
		return root, false, nil
	}
	dir, err := os.Open(root)
	if err != nil {
		return "", false, err
	}
	defer dir.Close()
	for {
		entries, readErr := dir.ReadDir(128)
		for _, entry := range entries {
			if !entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".vetd") {
				continue
			}
			if path != "" {
				return "", true, nil
			}
			path = filepath.Join(root, entry.Name())
		}
		if errors.Is(readErr, io.EOF) {
			return path, false, nil
		}
		if readErr != nil {
			return "", false, readErr
		}
	}
}

func (d *designSession) inspectDock() {
	a := d.app
	p := a.activeProject()
	if !localDesignRoot(p.Path) || d.pending != "" || d.creating.Peek() != "" || d.remembered[p.ID] != "" {
		return
	}
	d.scan++
	token, post := d.scan, a.post
	go func() {
		path, multiple, err := dockBundles(p.Path)
		post(func() {
			if a.closed || d.scan != token || d.placement() != (designPlacement{"dock", p.ID}) || d.remembered[p.ID] != "" || d.pending != "" {
				return
			}
			switch {
			case err != nil:
				a.pushToast("无法读取当前工作区："+err.Error(), "warn")
			case multiple:
				// The renderer presents scoped, existing choices; no new files.
			case path != "":
				d.pending = path
				if d.host != nil && d.project.Peek() == p.ID {
					d.mount()
				}
			default:
				d.createPrompt.Set(p.ID)
			}
		})
	}()
}

func (d *designSession) createDialog(t design.Tokens) {
	ui.DialogFor(d.createPrompt, func(id string, panel ui.Element) {
		p := d.app.projectByID(id)
		panel.Style(s.Width(450), s.MaxWidth(s.Percent(94)), s.Padding(20), s.Gap(13), s.Radius(design.RadiusPane), s.Background(t.Surface), s.Shadow(t.ShadowFloat))
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			treeIcon(icons.Frame, 17)
			ui.Text("创建设计工程？").Style(s.FontSize(17), s.FontWeight(s.Semibold))
		})
		ui.Text(p.Path).Selectable().Style(s.FontSize(12), s.TextColor(t.TextSecondary), s.Padding(9, 11), s.Background(t.Sunken), s.Radius(7), s.MinWidth(0), s.MaxHeight(86), s.Overflow(s.Scroll))
		extNote(t, "将在这个工作区创建设计工程。创建后，可以在右栏继续编辑，也可以从左侧「设计」大屏查看，并在当前会话和 Agent 一起设计。")
		extNote(t, "仅对此工作区开放设计工具。Agent 通过工具修改或导出设计前，仍会询问你。")
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			button(t, BtnGhost, BtnSM, func() { d.createPrompt.Set("") }, func() { ui.Text("取消") }).AutoFocus().Label("取消创建设计工程")
			button(t, BtnPrimary, BtnSM, func() { d.createPrompt.Set(""); d.provision(id) }, func() { ui.Text("创建并打开") }).Label("确认创建设计工程")
		})
	})
}

func (d *designSession) provision(id string) {
	a := d.app
	h := d.host
	p := a.projectByID(id)
	if d.creating.Peek() != "" || d.placement() != (designPlacement{"dock", id}) || p.Path == "" || d.project.Peek() != id || h == nil {
		a.pushToast("设计面板还未就绪，请重新打开后再试", "warn")
		return
	}
	d.creating.Set(id)
	post := a.post
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		path, err := h.NewDesign(ctx, p.Path)
		post(func() {
			if a.closed || h != d.host {
				return
			}
			d.creating.Set("")
			if err != nil {
				a.pushToast("创建设计工程失败："+err.Error(), "warn")
				return
			}
			if d.project.Peek() != id || !sameDesignPath(path, h.Active()) || a.projectByID(id).Path != p.Path {
				a.pushToast("工作区已切换，未启用设计工具", "neutral")
				return
			}
			if err := d.setEnabled(id, true); err != nil {
				a.pushToast("设计工程已创建，未启用设计工具："+err.Error(), "warn")
				return
			}
			a.pushToast("设计工程已创建，可以和 Agent 一起设计了", "success")
		})
	}()
}
