package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/data"
	"myade/internal/extensions"
	"myade/internal/icons"
)

func (l *extensionLibrary) importSkill() {
	t := l.t
	l.modal("导入技能", func() {
		path, problem := ui.NewSignal(""), ui.NewSignal("")
		extNote(t, "选择含 SKILL.md 的目录，或粘贴 SKILL.md 的绝对路径。")
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			ui.TextInput(path).Placeholder("本机路径").Label("技能来源").AutoFocus().Style(formInput(t), s.Width(s.Px(0)), s.MinWidth(0), s.Grow(1))
			button(t, BtnSoft, BtnSM, func() {
				dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: l.app.win, Title: "选择含 SKILL.md 的技能目录", Directory: true})
				if err != nil {
					problem.Set(err.Error())
				} else if len(dirs) > 0 {
					path.Set(dirs[0])
					problem.Set("")
				}
			}, func() { treeIcon(icons.FolderOpen, 14); ui.Text("选择目录") }).Label("选择技能目录")
		})
		extNote(t, "将整个技能目录复制到 MYade 库，不执行脚本，也不会自动同步到 Agent。只导入你信任的内容。")
		ui.Show(func() bool { return problem.Get() != "" }, func() { ui.Text(problem).Style(formLabel(t)) })
		l.actions("确认导入", BtnPrimary, func() {
			src := strings.TrimSpace(path.Peek())
			l.save(func() error { _, err := extensions.ImportSkill(src); return err }, "已导入 MYade，可选择 Agent 同步")
		}).Disabled(func() bool { return strings.TrimSpace(path.Get()) == "" })
	})
}

// Group only for display. A check means the Agent can see a skill by this
// name, not that the copies have identical contents or belong to MYade.
func (l *extensionLibrary) skillMatrixRows(query, id string) []matrixRow {
	var names []string
	byName := make(map[string][]extensions.Skill)
	for _, skill := range l.skills {
		if _, ok := byName[skill.Name]; !ok {
			names = append(names, skill.Name)
		}
		byName[skill.Name] = append(byName[skill.Name], skill)
	}

	var rows []matrixRow
	for _, name := range names {
		sources := byName[name]
		var agents, details []string
		for _, skill := range sources {
			agents = append(agents, skill.Agents...)
			details = append(details, skill.Description, skill.Path)
		}
		if !extMatches(query, id, agents, append(details, name)...) {
			continue
		}

		first := sources[0]
		description := first.Description
		row := matrixRow{Name: name, Scope: skillScope(first), Detail: first.Path, Cells: make(map[string]matrixCell)}
		if len(sources) > 1 {
			row.Scope = fmt.Sprintf("%d 个来源", len(sources))
			var scopes []string
			for _, skill := range sources {
				if scope := skillScope(skill); !slices.Contains(scopes, scope) {
					scopes = append(scopes, scope)
				}
				if skill.Description != description {
					description = ""
				}
			}
			row.Detail = strings.Join(scopes, " / ")
		}
		if description != "" {
			row.Detail = description + " · " + row.Detail
		}
		for _, agent := range data.Agents {
			var paths []string
			for _, skill := range sources {
				if slices.Contains(skill.Agents, agent.ID) {
					paths = append(paths, skill.Path)
				}
			}
			if len(paths) > 0 {
				row.Cells[agent.ID] = matrixCell{Checked: true, Hint: "已有同名技能，只读，不会移除。\n" + strings.Join(paths, "\n")}
				continue
			}
			row.Cells[agent.ID] = matrixCell{Hint: "预览同步…", Click: func() {
				l.chooseSkill(sources, func(skill extensions.Skill) { l.syncSkill(skill, agent.ID) })
			}}
		}
		row.Actions = func() {
			iconButton(l.t, BtnGhost, BtnIconSM, icons.FolderOpen, 14, "定位技能："+name, "定位技能文件", func() {
				l.chooseSkill(sources, func(skill extensions.Skill) { l.app.showItemInFolder(skill.Path) })
			})
			iconButton(l.t, BtnGhost, BtnIconSM, icons.RefreshCw, 14, "同步技能："+name, "选择同步目标", func() {
				l.chooseSkill(sources, func(skill extensions.Skill) { l.syncSkill(skill) })
			}).Disabled(l.busy.Get)
		}
		rows = append(rows, row)
	}
	return rows
}

func skillScope(skill extensions.Skill) string {
	switch skill.Scope {
	case "myade":
		return "MYade"
	case "project":
		return "项目"
	default:
		return "全局"
	}
}

// Keep each concrete installation selectable even when its name is shared.
// Never silently pick a managed copy over an independent native one.
func (l *extensionLibrary) chooseSkill(sources []extensions.Skill, choose func(extensions.Skill)) {
	if len(sources) == 1 {
		choose(sources[0])
		return
	}
	l.modal("选择来源："+sources[0].Name, func() {
		for _, skill := range sources {
			labels := []string{skillScope(skill)}
			for _, id := range skill.Agents {
				labels = append(labels, usageAgent(id))
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
					ui.Text(strings.Join(labels, " · ")).Style(formLabel(l.t))
					if skill.Description != "" {
						ui.Text(skill.Description).Tooltip(skill.Description).Style(s.MinWidth(0), s.SingleLine(true), s.FontSize(12))
					}
					extNote(l.t, skill.Path)
				})
				button(l.t, BtnSoft, BtnSM, func() {
					l.dismiss()
					choose(skill)
				}, func() { ui.Text("选择") }).Label("选择来源：" + skill.Path)
			})
		}
	})
}

func (l *extensionLibrary) syncSkill(skill extensions.Skill, targets ...string) {
	t := l.t
	l.modal("同步 "+skill.Name, func() {
		source := ""
		if skill.Scope == "project" {
			source = l.cwd
		}
		scope, selected := ui.NewSignal(source), ui.NewSet(targets...)
		extNote(t, "来源："+skill.Path)
		l.scopePicker(scope)
		l.targetPicker(selected, func(id string) bool { return true })
		ui.Dynamic(func() {
			dest := scope.Get()
			for _, a := range data.Agents {
				if !selected.Has(a.ID) {
					continue
				}
				p, err := extensions.SkillTargetPath(skill, a.ID, dest)
				if err != nil {
					p = err.Error()
				}
				extNote(t, a.ShortName+" → "+p)
			}
		})
		extNote(t, "复制整个技能目录（包括脚本），同步时不执行，不覆盖已有独立技能。兼容同一目录的其他 Agent 也可能读取。")
		l.actions("确认同步", BtnPrimary, func() {
			ids, dest := selected.PeekKeys(), scope.Peek()
			l.save(func() error {
				var issues []string
				for _, id := range ids {
					if err := extensions.SyncSkill(skill, id, dest); err != nil {
						issues = append(issues, usageAgent(id)+"："+err.Error())
					}
				}
				if len(issues) > 0 {
					return fmt.Errorf("已同步 %d/%d，%s", len(ids)-len(issues), len(ids), strings.Join(issues, "；"))
				}
				return nil
			}, "已同步 "+skill.Name+"，请在目标 Agent 的新会话中使用")
		}).Disabled(func() bool { return selected.Len() == 0 })
	})
}
