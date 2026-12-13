package app

import (
	"slices"
	"strings"

	"myade/internal/data"
	"myade/internal/extensions"
	"myade/internal/icons"
)

// Keep the managed routing metadata separate from the native checkmarks.
// An import must not accidentally turn an existing native copy into a target.
type mcpMatrixGroup struct {
	entry              extensions.MCPEntry
	nativeIDs, sources []string
}

func (l *extensionLibrary) hasNativeMCP(name, id string) bool {
	return slices.ContainsFunc(l.mcp, func(e extensions.MCPEntry) bool {
		return e.Native && strings.EqualFold(e.Name, name) && slices.Contains(e.Agents, id)
	})
}

func (l *extensionLibrary) mcpMatrixRows(query, id string) []matrixRow {
	// ListMCP returns managed entries first, followed by native discoveries.
	// Match exact definitions only, including hidden fields and scope.
	var groups []mcpMatrixGroup
	byName := map[string][]int{}
	for _, e := range l.mcp {
		key := strings.ToLower(e.Name)
		i := len(groups)
		for _, j := range byName[key] {
			if groups[j].entry.SameDefinition(e) {
				i = j
				break
			}
		}
		if i == len(groups) {
			groups = append(groups, mcpMatrixGroup{entry: e})
			byName[key] = append(byName[key], i)
		}
		g := &groups[i]
		if !e.Native {
			g.entry = e
			continue
		}
		g.nativeIDs = append(g.nativeIDs, e.Agents...)
		g.sources = append(g.sources, e.Source)
	}
	var rows []matrixRow
	for _, g := range groups {
		e := g.entry
		agents := g.nativeIDs
		if !e.Native {
			agents = slices.Concat(e.Agents, g.nativeIDs)
		}
		sources := strings.Join(g.sources, " · ")
		if !extMatches(query, id, agents, e.Name, e.Type, e.Command, e.URL, sources, e.Project) {
			continue
		}
		var occupied, shadowed bool
		var blocked []string
		for _, j := range byName[strings.ToLower(e.Name)] {
			other := groups[j]
			blocked = append(blocked, other.nativeIDs...)
			if !other.entry.Native {
				occupied = occupied || e.Native && (other.entry.Project == "") == (e.Project == "")
				shadowed = shadowed || e.Project == "" && other.entry.Project != ""
			}
		}
		scope := "全局"
		if e.Project != "" {
			scope = "项目"
		}
		label := scope
		switch {
		case e.Native:
			label = "原生 · " + scope
			e.Agents, e.Source = g.nativeIDs, sources
		case len(g.nativeIDs) > 0 && len(e.Agents) == 0:
			label += " · 仅原生"
		case len(g.nativeIDs) > 0:
			label += " · 含原生"
		case len(e.Agents) == 0:
			label += " · 未启用"
		}
		if shadowed && !e.Native {
			label += " · 项目优先"
		}
		detail := e.Command
		if e.URL != "" {
			detail = mcpOrigin(e.URL)
		}
		detail = strings.ToUpper(e.Type) + " · " + detail
		if sources != "" {
			detail += " · " + sources
		}
		if e.Issue != "" {
			label += " · 配置异常"
			detail = e.Issue + " · " + sources
		}
		row := matrixRow{Name: e.Name, Scope: label, Detail: detail, Cells: map[string]matrixCell{},
			Actions: func() { l.mcpMatrixActions(e, scope) }}
		for _, ag := range data.Agents {
			enabled := !e.Native && slices.Contains(e.Agents, ag.ID)
			native := slices.Contains(g.nativeIDs, ag.ID)
			toggle := func() {
				next := e
				if e.Native {
					next.Agents = []string{ag.ID}
				} else if i := slices.Index(e.Agents, ag.ID); i >= 0 {
					next.Agents = slices.Delete(slices.Clone(e.Agents), i, i+1)
				} else {
					next.Agents = append(slices.Clone(e.Agents), ag.ID)
				}
				l.save(func() error { return extensions.SaveMCP(l.dir, next) }, "已保存 "+e.Name+" · 下次建立连接时应用")
			}
			cell := matrixCell{Checked: enabled || native}
			switch {
			case e.Issue != "":
				cell.Hint = e.Issue
			case enabled:
				cell.Hint, cell.Click = "取消 MYade 同步", toggle
				if slices.Contains(blocked, ag.ID) {
					cell.Hint += "（同名原生配置仍将保留）"
				}
			case native:
				cell.Hint = "原生配置，只读"
			case !extensions.SupportsMCP(ag.ID, e.Type):
				cell.Hint = "不支持 " + strings.ToUpper(e.Type)
			case slices.Contains(blocked, ag.ID):
				cell.Hint = "已有同名原生配置"
			case occupied:
				cell.Hint = "此范围已有不同的同名配置，请在 MYade 管理的行中操作"
			default:
				cell.Hint, cell.Click = "同步到 "+ag.Name, toggle
			}
			row.Cells[ag.ID] = cell
		}
		rows = append(rows, row)
	}
	return rows
}

func (l *extensionLibrary) mcpMatrixActions(e extensions.MCPEntry, scope string) {
	if e.Issue != "" {
		return
	}
	t := l.t
	if e.Native {
		iconButton(t, BtnGhost, BtnIconSM, icons.Download, 14, "导入 MCP："+e.Name, "查看并导入原生配置", func() {
			l.mcpReview([]extensions.MCPEntry{e}, nil)
		}).Disabled(l.busy.Get)
		return
	}
	iconButton(t, BtnGhost, BtnIconSM, icons.Pencil, 14, "配置 MCP："+e.Name, "配置与同步", func() {
		l.mcpReview([]extensions.MCPEntry{e}, &e)
	}).Disabled(l.busy.Get)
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
}
