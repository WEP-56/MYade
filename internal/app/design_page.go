package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/agenthost"
	"myade/internal/design"
	"myade/internal/icons"
	"myade/internal/myademcp"
)

func (d *designSession) page(t design.Tokens) {
	a := d.app
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0)).Children(func() {
		ui.Row().Style(s.Padding(7, 10), s.Gap(6), s.Align(s.Center), s.NoShrink(true), s.Width(s.Fill)).Children(func() {
			a.projectPicker(t, d.project.Get, false, d.chooseProject)
			ui.Text(func() string {
				if path := d.path.Get(); path != "" {
					return filepath.Base(path)
				}
				return "设计"
			}).Tooltip(d.path.Get).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(12), s.TextColor(t.TextMuted))
			d.toolsButton(t)
			ui.Show(func() bool { return d.project.Get() != "" }, func() {
				button(t, BtnSoft, BtnXS, d.toDock, func() { treeIcon(icons.PanelRight, 13); ui.Text("在右侧编辑") }).Label("在右侧编辑").Tooltip("在对应工作区的会话旁继续设计")
			})
			button(t, BtnGhost, BtnSM, a.closeLibrary, func() { treeIcon(icons.ArrowLeft, 13); ui.Text("返回对话") }).Label("返回对话").Tooltip("回到原对话")
			iconButton(t, BtnGhost, BtnIconSM, icons.X, 14, "关闭设计面板", "关闭设计并停止本地服务", d.closePage)
		})
		d.content(t)
	})
}

func (d *designSession) toolsButton(t design.Tokens) {
	ui.Show(func() bool { return d.project.Get() != "" }, func() {
		button(t, BtnSoft, BtnXS, func() { d.grant.Set(d.project.Peek()) }, func() {
			treeIcon(icons.Braces, 13)
			ui.Text(func() string {
				if !d.enabled.Get()[d.project.Get()] {
					return "MCP 未启用"
				}
				if !d.ready.Get() {
					return "MCP 待连接"
				}
				return "MCP 已就绪"
			})
		}).Label("设置设计 MCP").Tooltip("仅当前工作区，下一轮对话检查 Agent 工具连接").Disabled(func() bool { return d.creating.Get() != "" })
	})
}

func (d *designSession) content(t design.Tokens) {
	ui.DynamicOn(d.view.Get, func(v *mygo.WebView) {
		if v != nil {
			ui.WebView(v).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
			return
		}
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(32), s.Gap(12)).Children(func() {
			ui.Icon(icons.Frame).Style(s.Width(30), s.Height(30), s.TextColor(t.Accent))
			ui.Show(func() bool { return d.problem.Get() != "" }, func() {
				ui.Text(d.problem).Selectable().Style(s.FontSize(13), s.TextColor(t.TextSecondary), s.MinWidth(0))
				button(t, BtnSoft, BtnSM, d.mount, func() { treeIcon(icons.RefreshCw, 13); ui.Text("重新打开") }).Label("重新打开设计")
			}, func() {
				ui.Show(func() bool { return len(d.roots()) == 0 }, func() {
					ui.Text("添加工作区后，即可创建或打开 .vetd 设计。").Style(s.FontSize(13), s.TextColor(t.TextSecondary))
					button(t, BtnPrimary, BtnSM, d.app.openProjectDialog, func() { treeIcon(icons.FolderPlus, 14); ui.Text("添加工作区") }).Label("添加设计工作区")
				}, func() { ui.Text("正在打开设计…").Style(formLabel(t)) })
			})
		})
	})
}

func (l *extensionLibrary) designToolsRow() {
	d := l.app.designs
	ui.DynamicOn(func() string { return l.app.activeProjectID() }, func(id string) {
		ui.DynamicOn(func() bool { return d.enabled.Get()[id] }, func(on bool) {
			status, action := "未启用", "启用"
			if id == "" {
				status = "未选择工作区"
			} else if on {
				status, action = "已启用", "停用"
			}
			l.row(icons.Frame, "设计画布", "仅限当前工作区打开的设计。独立于 subagent，修改前需确认。", status, nil, func() {
				button(l.t, BtnSoft, BtnXS, func() { d.grant.Set(id) }, func() { ui.Text(action) }).Label(action + "设计 MCP").Disabled(func() bool { return l.busy.Get() || id == "" })
				button(l.t, BtnGhost, BtnXS, func() {
					d.selectProject(id)
					l.app.extensionTab.Set(designTab)
				}, func() { ui.Text("打开设计") }).Label("打开设计")
			})
		})
	})
}

func (d *designSession) mcpDialog(t design.Tokens) {
	ui.DialogFor(d.grant, func(id string, panel ui.Element) {
		p := d.app.projectByID(id)
		enable := !d.enabled.Peek()[id]
		action := "启用"
		if !enable {
			action = "停用"
		}
		panel.Style(s.Width(450), s.MaxWidth(s.Percent(95)), s.Padding(18), s.Gap(12), s.Radius(design.RadiusPane), s.Background(t.Surface), s.Shadow(t.ShadowFloat))
		ui.Text(action+"设计 MCP").Style(s.FontSize(16), s.FontWeight(s.Semibold))
		ui.Text(p.Name+" · "+p.Path).Style(s.FontSize(12), s.SingleLine(true), s.TextColor(t.TextMuted)).Tooltip(p.Path)
		if enable {
			extNote(t, "仅在此工作区开放设计工具。打开设计面板后，Agent 可查询设计、历史或截图；修改、导出等操作仍需逐次确认。")
			extNote(t, "返回对话会保留连接。关闭面板或后台空闲 15 分钟后停止服务，不影响 subagent。")
		} else {
			extNote(t, "立即撤销此工作区的设计工具，不会关闭画布或更改设计文件。")
		}
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			button(t, BtnGhost, BtnSM, func() { d.grant.Set("") }, func() { ui.Text("取消") }).Label("取消设置设计 MCP").AutoFocus()
			button(t, BtnPrimary, BtnSM, func() {
				d.grant.Set("")
				if err := d.setEnabled(id, enable); err != nil {
					d.app.pushToast(err.Error(), "warn")
					return
				}
				d.app.pushToast("此工作区的设计 MCP 已"+action, "success")
			}, func() { ui.Text("确认" + action) }).Label("确认" + action + "设计 MCP")
		})
	})
}

type designConnector interface{ SetDesignMCP(agenthost.DesignMCP) }

func (d *designSession) setEnabled(id string, enable bool) error {
	a := d.app
	old := d.enabled.Peek()
	if old[id] == enable {
		return nil
	}
	if enable {
		if _, ok := a.host.(designConnector); !ok || a.local == nil || a.local.preferences == "" || a.projectByID(id).ID == "" {
			return errors.New("请选择可保存偏好的本地工作区")
		}
	}
	next := maps.Clone(old)
	if enable {
		if next == nil {
			next = make(map[string]bool)
		}
		next[id] = true
	} else {
		delete(next, id)
	}
	d.enabled.Set(next)
	if !enable {
		d.bindTools()
	}
	if err := a.FlushPreferences(); err != nil {
		if enable {
			d.enabled.Set(old)
		}
		return fmt.Errorf("保存设计 MCP 偏好失败：%w", err)
	}
	if enable {
		d.bindTools()
	}
	return nil
}

// Immutable scope across the UI/Agent boundary. In particular there is a
// gap between a gallery selection in the renderer and the posted UI update:
// even then no newly selected, unapproved workspace may acquire a tool.
type projectDesign struct {
	source agenthost.DesignMCP
	root   string
}

func (p *projectDesign) DesignBinding(cwd string) string {
	if !sameDesignPath(cwd, p.root) {
		return ""
	}
	return p.source.DesignBinding(cwd)
}
func (p *projectDesign) DesignTools(cwd string) []myademcp.DesignTool {
	if !sameDesignPath(cwd, p.root) {
		return nil
	}
	return p.source.DesignTools(cwd)
}
func (p *projectDesign) CallDesignTool(ctx context.Context, cwd, name string, args json.RawMessage) (json.RawMessage, error) {
	if !sameDesignPath(cwd, p.root) {
		return nil, errors.New("未向该工作区开放设计工具")
	}
	return p.source.CallDesignTool(ctx, cwd, name, args)
}

func (d *designSession) bindTools() {
	connector, ok := d.app.host.(designConnector)
	if !ok {
		return
	}
	id := d.project.Peek()
	root := ""
	if d.host != nil && d.enabled.Peek()[id] {
		root = d.app.projectByID(id).Path
	}
	if d.bound == root {
		return
	}
	d.bound = root
	if root == "" {
		connector.SetDesignMCP(nil)
		return
	}
	connector.SetDesignMCP(&projectDesign{source: d.host, root: root})
}
