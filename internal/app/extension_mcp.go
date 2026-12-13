package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/extensions"
	"myade/internal/icons"
)

func (l *extensionLibrary) builtins() {
	t := l.t
	ui.Text("MYade MCP").Style(formLabel(t))
	action, status := "启用", "未启用"
	if l.builtin {
		action, status = "停用", "已启用"
	}
	l.row(icons.GitBranch, "subagent", "向其他 Agent（Codex / Claude Code）发起单轮只读咨询，每次需确认。", status, nil, func() {
		button(t, BtnSoft, BtnXS, func() {
			enabled := !l.builtin
			l.modal(action+" subagent", func() {
				note := "向另一个 Agent（Codex 或 Claude Code）发送任务文本，不能指派自己。仅限单轮只读咨询，不自动提供项目文件。每次派发需要确认，可能产生额外模型用量。"
				if !enabled {
					note = "停用后，MYade 不再接受新的子任务。"
				}
				extNote(t, note)
				l.actions("确认"+action, BtnPrimary, func() {
					l.dismiss()
					if err := l.app.setBuiltInMCP(enabled); err != nil {
						l.problem.Set(err.Error())
						l.notice.Set("")
						l.builtin = l.app.builtInMCPEnabled()
						l.app.bump(l.revision)
						return
					}
					l.refresh(nil, "subagent "+map[bool]string{true: "已启用", false: "已停用"}[enabled])
				})
			})
		}, func() { ui.Text(action) }).Label(action + " subagent").Disabled(l.busy.Get)
	})
	l.row(icons.Frame, "设计画布", "已预留工具入口，暂未向 Agent 开放。", "未开放", nil, func() {})
}

func (l *extensionLibrary) mcpRow(e extensions.MCPEntry) {
	t := l.t
	scope := "全局"
	if e.Project != "" {
		scope = "项目"
	}
	if len(e.Agents) == 0 && !e.Native {
		scope += " · 未启用"
	}
	hint, icon := e.Command, icons.SquareTerminal
	if e.URL != "" {
		hint, icon = mcpOrigin(e.URL), icons.Globe
	}
	if e.Source != "" {
		hint += " · " + e.Source
	}
	l.row(icon, e.Name, strings.ToUpper(e.Type)+" · "+hint, scope, e.Agents, func() {
		if e.Native {
			button(t, BtnSoft, BtnXS, func() { l.mcpReview([]extensions.MCPEntry{e}, nil) }, func() { ui.Text("导入") }).Label("导入 MCP：" + e.Name).Disabled(l.busy.Get)
			return
		}
		button(t, BtnSoft, BtnXS, func() { l.mcpReview([]extensions.MCPEntry{e}, &e) }, func() { ui.Text("配置与同步") }).Label("配置 MCP：" + e.Name).Disabled(l.busy.Get)
		iconButton(t, BtnGhost, BtnIconSM, icons.Trash2, 14, "移除 MCP："+e.Name, "仅移除 MYade 的配置", func() {
			l.modal("移除 "+e.Name+"？", func() {
				extNote(t, "仅移除 MYade 中的这条"+scope+"配置，不修改 Agent 原生文件。")
				if e.Project != "" {
					extNote(t, "移除后，同名的全局配置将不再被此项目遮盖。")
				}
				l.actions("确认移除", BtnDanger, func() {
					l.save(func() error { return extensions.DeleteMCP(l.dir, e.Name, e.Project) }, "已移除 "+e.Name)
				})
			})
		}).Disabled(l.busy.Get)
	})
}

// A pasted address can contain confidential path segments or query values.
// Only the explicit editor shows the complete original URL.
func mcpOrigin(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		return u.Scheme + "://" + u.Host
	}
	return "远程服务"
}

func mcpJSON(e extensions.MCPEntry) string {
	b, _ := json.MarshalIndent(extensions.MCPForEdit(e), "", "  ")
	return string(b)
}

func (l *extensionLibrary) mcpEditor(initial string, editing *extensions.MCPEntry) {
	t := l.t
	title := "添加 MCP 服务"
	if editing != nil {
		title = "编辑 " + editing.Name
	}
	l.modal(title, func() {
		raw, problem := ui.NewSignal(initial), ui.NewSignal("")
		if editing == nil {
			extNote(t, "粘贴单项或多项服务的 JSON、JSONC 或 Codex TOML，也可从模板开始。")
			ui.Row().Style(s.Wrap(true), s.Gap(6), s.NoShrink(true)).Children(func() {
				for _, tp := range []string{"stdio", "http", "sse"} {
					button(t, BtnSoft, BtnXS, func() {
						sample := extensions.MCPEntry{Name: "my-server", Type: tp, URL: "https://example.org/mcp"}
						if tp == "stdio" {
							sample.URL = ""
							sample.Command = "your-command"
							sample.Args = []string{"--stdio"}
						}
						raw.Set(mcpJSON(sample))
					}, func() { ui.Text(strings.ToUpper(tp)) }).Label(tp + " 模板").Disabled(func() bool { return strings.TrimSpace(raw.Get()) != "" }).Style(s.Disabled(s.Opacity(.45)))
				}
			})
		} else {
			extNote(t, "编辑时保留服务名称和范围。如需更名，请新增配置。")
		}
		ui.TextArea(raw).Placeholder("粘贴 MCP 配置…").Label("MCP 配置正文").AutoFocus().Style(s.Height(200), s.NoShrink(true), s.Width(s.Fill), s.MinWidth(0), s.Padding(12), s.Background(t.Sunken), s.Font(t.MonoFont), s.Radius(8), s.TextColor(t.TextPrimary), s.FontSize(12))
		extNote(t, "配置会以明文保存在本机。密钥建议在 env 或 headers 中引用 ${变量名}。")
		ui.Show(func() bool { return problem.Get() != "" }, func() { ui.Text(problem).Style(s.FontSize(12), s.TextColor(t.StatusDanger)) })
		l.actions("预览配置", BtnPrimary, func() {
			values, err := extensions.ParseMCP(raw.Peek())
			if err != nil {
				problem.Set(err.Error())
				return
			}
			if len(values) == 0 {
				problem.Set("未发现可导入的服务")
				return
			}
			if editing != nil {
				if len(values) != 1 || values[0].Name != editing.Name {
					problem.Set("请只编辑当前服务并保留名称")
					return
				}
				values[0].Project, values[0].Agents = editing.Project, editing.Agents
			}
			l.mcpReview(values, editing)
		}).Disabled(func() bool { return strings.TrimSpace(raw.Get()) == "" })
	})
}

func (l *extensionLibrary) mcpReview(values []extensions.MCPEntry, editing *extensions.MCPEntry) {
	t := l.t
	first := values[0]
	heading := fmt.Sprintf("预览 %d 项 MCP 配置", len(values))
	if len(values) == 1 {
		heading = "配置 " + first.Name
	}
	l.modal(heading, func() {
		selected := ui.NewSet[string]()
		if editing != nil {
			for _, id := range editing.Agents {
				if extensions.SupportsMCP(id, first.Type) {
					selected.Add(id)
				}
			}
		}
		scope := ui.NewSignal(first.Project)
		if first.Native {
			extNote(t, "原生配置来自 "+first.Source+"。导入将一并复制命令参数、环境变量或请求头；不修改原文件。")
		}
		ui.Column().Style(s.NoShrink(true), s.MaxHeight(130), s.Gap(5), s.Overflow(s.Scroll)).Children(func() {
			for _, e := range values {
				dest := e.Command
				if e.URL != "" {
					dest = mcpOrigin(e.URL)
				}
				ui.Text(e.Name+"  ·  "+strings.ToUpper(e.Type)+"  ·  "+dest).Style(s.MinWidth(0), s.NoShrink(true), s.FontSize(12), s.SingleLine(true), s.TextColor(t.TextSecondary)).Tooltip(dest)
			}
		})
		if len(values) == 1 {
			if first.Native {
				reveal := ui.NewSignal(false)
				button(t, BtnSoft, BtnXS, func() { reveal.Set(!reveal.Peek()) }, func() { treeIcon(icons.Eye, 14); ui.Text("显示 / 隐藏原始配置（可能含密钥）") }).Label("查看原始配置")
				ui.Show(reveal.Get, func() {
					ui.Text(mcpJSON(first)).Selectable().Style(s.Font(t.MonoFont), s.MaxHeight(130), s.Overflow(s.Scroll), s.FontSize(11), s.Background(t.Sunken), s.Padding(8))
				})
			} else {
				button(t, BtnGhost, BtnXS, func() { l.mcpEditor(mcpJSON(first), editing) }, func() { treeIcon(icons.Pencil, 13); ui.Text("显示并编辑 JSON（可能含密钥）") }).Label("显示并编辑 JSON")
			}
		} else {
			button(t, BtnGhost, BtnXS, func() {
				b, err := json.MarshalIndent(values, "", "  ")
				if err == nil {
					l.mcpEditor(string(b), nil)
				}
			}, func() { treeIcon(icons.Pencil, 13); ui.Text("显示并编辑全部 JSON（可能含密钥）") }).Label("显示并编辑全部 JSON")
		}
		if editing == nil {
			l.scopePicker(scope)
		} else {
			scopeLabel := "全局"
			if first.Project != "" {
				scopeLabel = first.Project
			}
			extNote(t, "作用范围："+scopeLabel)
		}
		ui.Text("同步到以下 Agent").Style(formLabel(t))
		l.targetPicker(selected, func(id string) bool {
			for _, e := range values {
				if !extensions.SupportsMCP(id, e.Type) || e.Native && slices.Contains(e.Agents, id) {
					return false
				}
			}
			return true
		})
		extNote(t, "仅加入 MYade 会话，不改写 Agent 原生配置。不选 Agent 则保存为未启用。项目同名配置优先。")
		if slices.ContainsFunc(values, func(e extensions.MCPEntry) bool { return e.Type == "stdio" }) {
			extNote(t, "Agent 会在工作目录中按配置执行本地命令和参数。相对路径基于该目录，全局配置建议使用绝对路径。")
		}
		extNote(t, "启用前请核对命令或远程地址，确认来源可信。")
		problem := ui.NewSignal("")
		ui.Show(func() bool { return problem.Get() != "" }, func() { ui.Text(problem).Style(s.FontSize(12), s.TextColor(t.StatusDanger)) })
		l.actions("确认保存", BtnPrimary, func() {
			entries := slices.Clone(values)
			for i, e := range entries {
				if editing == nil {
					for _, old := range l.mcp {
						if !old.Native && strings.EqualFold(old.Name, e.Name) && strings.EqualFold(old.Project, scope.Peek()) {
							problem.Set("同一范围已有 " + e.Name + "，请编辑已有服务或换名。")
							return
						}
					}
				}
				entries[i].Agents, entries[i].Project = selected.PeekKeys(), scope.Peek()
			}
			l.save(func() error { return extensions.SaveMCPBatch(l.dir, entries) }, fmt.Sprintf("已保存 %d 项配置 · 下次建立连接时应用", len(entries)))
		})
	})
}

// Online searches use their own empty field and an explicit action so a
// local filter (possibly a private filename) never becomes a network query.
func (l *extensionLibrary) registry() {
	t := l.t
	l.modal("在线查找 MCP", func() {
		query, problem := ui.NewSignal(""), ui.NewSignal("")
		pending := ui.NewSignal(false)
		revision := ui.NewSignal(0)
		var results []extensions.RegistryEntry
		ctx, cancel := context.WithCancel(l.ctx)
		ui.OnCleanup(cancel)
		post := l.app.post
		lookup := func() {
			if pending.Peek() {
				return
			}
			q := strings.TrimSpace(query.Peek())
			pending.Set(true)
			problem.Set("")
			go func() {
				entries, err := extensions.SearchMCPRegistry(ctx, q)
				post(func() {
					if ctx.Err() != nil || l.app.closed {
						return
					}
					pending.Set(false)
					results = entries
					if err != nil {
						problem.Set(err.Error())
					} else if len(entries) == 0 {
						problem.Set("未找到匹配的服务")
					}
					l.app.bump(revision)
				})
			}()
		}
		extNote(t, "只向 MCP 官方目录发送此处的关键词。第三方服务并非官方背书，不会自动安装。")
		ui.Row().Style(s.Gap(8), s.MinWidth(0), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.TextInput(query).Placeholder("至少 3 个字符").OnSubmit(lookup).Label("官方目录关键词").AutoFocus().Style(formInput(t), s.Width(s.Px(0)), s.Grow(1), s.MinWidth(0))
			button(t, BtnPrimary, BtnSM, lookup, func() { treeIcon(icons.Search, 13); ui.Text("查找") }).Label("查找服务").Disabled(pending.Get)
		})
		ui.Show(pending.Get, func() { extNote(t, "正在查询…") })
		ui.Show(func() bool { return problem.Get() != "" }, func() { ui.Text(problem).Style(formLabel(t)) })
		ui.DynamicOn(revision.Get, func(_ int) {
			if len(results) == 0 {
				return
			}
			ui.Column().Style(s.Gap(8), s.MaxHeight(330), s.Overflow(s.Scroll)).Children(func() {
				for _, e := range results {
					ui.Column().Style(s.Padding(10), s.Gap(5), s.NoShrink(true), s.Radius(8), s.Background(t.Sunken)).Children(func() {
						ui.Text(e.Name+"   "+e.Version).Style(s.FontWeight(s.Semibold), s.FontSize(13), s.SingleLine(true), s.MinWidth(0)).Tooltip(e.Name)
						if e.Description != "" {
							ui.Text(e.Description).Style(s.FontSize(12), s.SingleLine(true), s.MinWidth(0), s.TextColor(t.TextSecondary)).Tooltip(e.Description)
						}
						ui.Row().Style(s.Wrap(true), s.Gap(5)).Children(func() {
							website := e.Repository
							if website == "" {
								website = e.Website
							}
							if website != "" {
								button(t, BtnGhost, BtnXS, func() { ui.Current().OpenURL(website) }, func() { treeIcon(icons.ExternalLink, 12); ui.Text("查看来源") }).Label("查看来源：" + e.Name).Tooltip(website)
							}
							for _, remote := range e.Remotes {
								button(t, BtnSoft, BtnXS, func() { l.mcpEditor(mcpJSON(remote), nil) }, func() { ui.Text("配置 " + strings.ToUpper(remote.Type)) }).Label("配置远程服务：" + e.Name).Tooltip(remote.URL)
							}
							if len(e.Remotes) == 0 {
								extNote(t, "需按发布者说明手动配置")
							}
						})
					})
				}
			})
		})
	})
}
