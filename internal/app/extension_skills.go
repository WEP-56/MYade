package app

import (
	"fmt"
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

func (l *extensionLibrary) skillRow(skill extensions.Skill) {
	scope := map[string]string{"myade": "MYade", "project": "项目", "user": "全局"}[skill.Scope]
	hint := skill.Path
	if skill.Description != "" {
		hint = skill.Description + " · " + skill.Path
	}
	l.row(icons.Layers, skill.Name, hint, scope, skill.Agents, func() {
		iconButton(l.t, BtnGhost, BtnIconSM, icons.FolderOpen, 14, "定位技能："+skill.Name, skill.Path, func() { l.app.showItemInFolder(skill.Path) })
		button(l.t, BtnSoft, BtnXS, func() { l.syncSkill(skill) }, func() { ui.Text("同步") }).Label("同步技能：" + skill.Name).Disabled(l.busy.Get)
	})
}

func (l *extensionLibrary) syncSkill(skill extensions.Skill) {
	t := l.t
	l.modal("同步 "+skill.Name, func() {
		source := ""
		if skill.Scope == "project" {
			source = l.cwd
		}
		scope, selected := ui.NewSignal(source), ui.NewSet[string]()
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
