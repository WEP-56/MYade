package app

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
)

type campDispatch struct {
	project, path, provider, model string
}

func (a *App) campCanStart(task campDispatch) bool {
	p := a.projectByID(task.project)
	if a.closed || a.host == nil || p.ID == "" || p.Path == "" || p.Path != task.path || !a.agentEnabled(task.provider) {
		return false
	}
	a.convRev.Get()
	probe := a.probes[task.provider]
	if probe.loading {
		return false
	}
	if task.model == "default" {
		return true
	}
	return probe.catalogProject == task.project && probe.problem == "" && probe.catalog != nil && slices.ContainsFunc(probe.catalog.Models, func(m agent.Model) bool { return m.ID == task.model })
}

func (a *App) campCreate(task campDispatch, text string) bool {
	text = strings.TrimSpace(text)
	if !a.campCanStart(task) || !a.campText(text) {
		return false
	}
	// New work is independent of the foreground composer: no attachments,
	// canvas, native binding, history, queued prompts or elevated permissions.
	c := data.Conversation{ID: a.uid("session"), ProjectID: task.project, Title: shortTitle(text), AgentID: task.provider, Model: task.model, Effort: "default", PermissionMode: data.PermissionSupervised, UpdatedAt: nowTime()}
	m := data.Message{ID: a.uid("message"), Role: "user", Content: text, Timestamp: c.UpdatedAt}
	if !a.dispatchLive(&c, &m, task.path, true) {
		return false
	}
	c.Messages = []data.Message{m}
	a.convs = append([]data.Conversation{c}, a.convs...)
	a.bump(a.convRev)
	a.setProjectExpanded(task.project, true)
	a.saveLocal()
	return true
}

func campPicker(t design.Tokens, label string, items func() []choice, selected func() string, onOpen func(), choose func(string)) {
	open := ui.NewSignal(false)
	menu := ui.MenuBase(open)
	if onOpen != nil {
		ui.Watch(open.Get, func(show, _ bool) {
			if show {
				onOpen()
			}
		})
	}
	menu.Trigger.Style(pickerStyle(t), s.MinWidth(0), s.MaxWidth(s.Fill), s.Background(t.Sunken)).Label(label).Children(func() {
		ui.Text(func() string {
			for _, x := range items() {
				if x.id == selected() {
					return x.name
				}
			}
			return label
		}).Style(s.SingleLine(true), s.MinWidth(0))
		treeIcon(icons.ChevronDown, 12)
	})
	menu.Popup(func(panel ui.Element) {
		panel.Style(menuStyle(t), s.Width(256), s.MaxHeight(246), s.Overflow(s.Scroll))
		ui.For(items, func(x choice) choice { return x }, func(x choice) {
			pickerItem(t, menu, label+"："+x.name, x.name, func() bool { return selected() == x.id }, func() { choose(x.id) }, false)
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 5})
}

func (a *App) campNewTask(t design.Tokens, selected *ui.Signal[string]) {
	open := ui.NewSignal(false)
	form := ui.NewSignal(campDispatch{})
	text := ui.NewSignal("")
	button(t, BtnPrimary, BtnSM, func() {
		task := form.Peek()
		if text.Peek() == "" {
			task = campDispatch{provider: selected.Peek(), model: "default"}
			if !a.agentEnabled(task.provider) {
				task.provider = a.draftAgent.Peek()
			}
			project := a.activeProject()
			if projects := a.projectList(); project.ID == "" && len(projects) == 1 {
				project = projects[0]
			}
			task.project, task.path = project.ID, project.Path
			form.Set(task)
		}
		open.Set(true)
	}, func() { treeIcon(icons.Plus, 14); ui.Text("新任务") }).Label("新任务")
	ui.DialogBase(open, func(back, panel ui.Element) {
		back.Style(s.Background(t.Backdrop))
		panel.Style(s.Width(504), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(94)), s.Radius(design.RadiusPane), s.Background(t.Surface), s.Shadow(t.ShadowFloat), s.Padding(18))
		ui.Column().Style(s.Width(s.Fill), s.MinHeight(0), s.Gap(10), s.Overflow(s.Scroll)).Children(func() {
			ui.Text("新建任务").Style(s.FontSize(16), s.FontWeight(s.Semibold))
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
				campPicker(t, "选择工作区", func() []choice {
					var out []choice
					for _, p := range a.projectList() {
						out = append(out, choice{p.ID, p.Name})
					}
					return out
				}, func() string { return form.Get().project }, nil, func(id string) {
					p := a.projectByID(id)
					task := form.Peek()
					task.project, task.path, task.model = p.ID, p.Path, "default"
					form.Set(task)
				})
				campPicker(t, "选择 Agent", func() []choice {
					var out []choice
					for _, ag := range a.enabledAgents() {
						out = append(out, choice{ag.ID, ag.Name})
					}
					return out
				}, func() string { return form.Get().provider }, nil, func(id string) {
					task := form.Peek()
					task.provider, task.model = id, "default"
					form.Set(task)
				})
				campPicker(t, "选择模型", func() []choice {
					a.convRev.Get()
					out := []choice{{"default", "Agent 默认"}}
					task := form.Get()
					probe := a.probes[task.provider]
					if cat := probe.catalog; cat != nil && probe.catalogProject == task.project && probe.problem == "" {
						for _, m := range cat.Models {
							if m.ID != "" && m.ID != "default" {
								out = append(out, choice{m.ID, m.Label})
							}
						}
					}
					return out
				}, func() string { return form.Get().model }, func() {
					task := form.Peek()
					if p := a.projectByID(task.project); p.ID != "" && p.Path == task.path {
						a.probeFor(task.provider, p, false, false)
					}
				}, func(id string) {
					task := form.Peek()
					task.model = id
					form.Set(task)
				})
			})
			ui.Text(func() string {
				task := form.Get()
				if !a.agentEnabled(task.provider) {
					return "请先在设置中启用 Agent"
				}
				if task.project == "" {
					return "请选择工作区"
				}
				a.convRev.Get()
				probe := a.probes[task.provider]
				if probe.loading {
					return "正在读取模型…"
				}
				if probe.problem != "" {
					return "模型读取失败，可使用 Agent 默认模型或重新打开列表"
				}
				return task.path
			}).Style(s.MinWidth(0), s.FontSize(11.5), s.TextColor(t.TextMuted))
			ui.TextArea(text).Placeholder("希望 Agent 做什么？").AutoFocus().Label("任务内容").Style(formInput(t), s.Height(112), s.Padding(10))
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("新会话 · 请求批准").Style(s.Grow(1), s.MinWidth(0), s.FontSize(11.5), s.TextColor(t.TextSecondary))
				button(t, BtnGhost, BtnSM, func() { open.Set(false) }, func() { ui.Text("取消") }).Label("取消新任务")
				button(t, BtnPrimary, BtnSM, func() {
					if open.Peek() && a.campCreate(form.Peek(), text.Peek()) {
						text.Set("")
						open.Set(false)
					}
				}, func() { ui.Text("发送任务") }).Label("发送新任务").Disabled(func() bool { return strings.TrimSpace(text.Get()) == "" || !a.campCanStart(form.Get()) }).Style(s.Disabled(s.Opacity(.45)))
			})
		})
	})
}
