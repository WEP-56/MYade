package app

import (
	"context"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/icons"
	"myade/internal/workspace"
)

type panelProjectState struct {
	review                      *ui.Signal[turnReview]
	instances                   map[string]*panelProjectState
	nextTab                     uint64
	tabID                       string
	liveDiff                    *ui.Signal[*workspace.Change]
	root                        string
	treeNote                    *ui.Signal[string]
	treeCancel                  context.CancelFunc
	tabs                        *ui.Signal[[]string]
	activeTab                   *ui.Signal[string]
	tree                        *ui.Signal[[]workspace.Node]
	selected, search, errorText *ui.Signal[string]
	expanded                    *ui.Signal[map[string]bool]
	fileTreeOpen                *ui.Signal[bool]
	fileTreeWidth               *ui.Signal[float32]
	document                    *ui.Signal[*workspace.Document]
	chatImage                   *ui.Signal[*chatPicture]
	git                         *ui.Signal[workspace.GitSnapshot]
	gitExpanded                 *ui.Signal[map[string]bool]
	gitError, commitText        *ui.Signal[string]
	gitBusy                     *ui.Signal[bool]
	confirmDiscard              *ui.Signal[string]
	treeRev                     *ui.Signal[int]
	line                        *ui.Signal[int]
	browser                     *browserState
	term                        *terminal.Terminal
	treeReq, fileReq, gitReq    uint64
}

func newPanelProjectState(root string) *panelProjectState {
	return &panelProjectState{
		review:        ui.NewSignal(turnReview{}),
		liveDiff:      ui.NewSignal[*workspace.Change](nil),
		root:          root,
		tabs:          ui.NewSignalFunc([]string{newTab}, slices.Equal),
		activeTab:     ui.NewSignal(newTab),
		tree:          ui.NewSignalFunc([]workspace.Node(nil), slices.Equal),
		treeNote:      ui.NewSignal(""),
		selected:      ui.NewSignal(""),
		search:        ui.NewSignal(""),
		errorText:     ui.NewSignal(""),
		expanded:      ui.NewSignalFunc(map[string]bool{}, maps.Equal),
		fileTreeOpen:  ui.NewSignal(true),
		fileTreeWidth: ui.NewSignal(float32(248)),
		document:      ui.NewSignal[*workspace.Document](nil),
		chatImage:     ui.NewSignal[*chatPicture](nil),
		gitExpanded:   ui.NewSignalFunc(map[string]bool{}, maps.Equal),
		git: ui.NewSignalFunc(workspace.GitSnapshot{}, func(a, b workspace.GitSnapshot) bool {
			return a.Files == b.Files && a.Branch == b.Branch && a.Added == b.Added && a.Deleted == b.Deleted && slices.Equal(a.Changes, b.Changes)
		}),
		gitError:       ui.NewSignal(""),
		commitText:     ui.NewSignal(""),
		gitBusy:        ui.NewSignal(false),
		confirmDiscard: ui.NewSignal(""),
		treeRev:        ui.NewSignal(0),
		line:           ui.NewSignal(0),
		browser:        newBrowserState(),
	}
}

func (a *App) panelProject() *panelProjectState {
	id := a.activeProjectID()
	if a.panelStates[id] == nil {
		a.panelStates[id] = newPanelProjectState(a.projectRoot())
	}
	return a.panelStates[id]
}

func (a *App) projectRoot() string {
	p := a.activeProject()
	if p.ID == "" {
		return ""
	}
	return p.Path
}

func (a *App) refreshFiles(p *panelProjectState) {
	root := p.root
	if root == "" {
		p.tree.Set(nil)
		p.treeNote.Set("请先选择或创建一个工作区")
		return
	}
	expanded := p.expanded.Peek()
	query := p.search.Peek()
	id := a.activeProjectID()
	p.treeReq++
	req := p.treeReq
	c := ui.Current()
	if p.treeCancel != nil {
		p.treeCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	p.treeCancel = cancel
	go func() {
		defer cancel()
		tree, err := workspace.List(ctx, root, expanded, query)
		c.Post(func() {
			if a.activeProjectID() != id || p.treeReq != req || p.search.Peek() != query {
				return
			}
			if err != nil {
				p.treeNote.Set("读取目录失败：" + err.Error())
				return
			}
			p.treeNote.Set(tree.Note)
			p.tree.Set(tree.Rows)
		})
	}()
}

func (p *panelProjectState) clearFilePreview() {
	p.fileReq++
	p.selected.Set("")
	p.document.Set(nil)
	p.errorText.Set("")
}

func (a *App) openProjectFile(p *panelProjectState, name string, line int) {
	p.chatImage.Set(nil)
	p.line.Set(line)
	root := p.root
	id := a.activeProjectID()
	p.fileReq++
	req := p.fileReq
	c := ui.Current()
	p.selected.Set(name)
	p.document.Set(nil)
	p.errorText.Set("")
	go func() {
		doc, err := workspace.Read(root, filepath.FromSlash(name))
		c.Post(func() {
			if a.activeProjectID() != id || p.selected.Peek() != name || p.fileReq != req {
				return
			}
			if err != nil {
				p.errorText.Set(err.Error())
				return
			}
			p.document.Set(doc)
		})
	}()
}

func (a *App) activatePreview(dest string) {
	if strings.HasPrefix(strings.ToLower(dest), "http://") || strings.HasPrefix(strings.ToLower(dest), "https://") {
		address := webAddress(dest)
		if address == "" {
			a.pushToast("无法预览此网址，请检查地址或移除登录信息", "warn")
			return
		}
		p := a.browserForAddress(address)
		if p.browser.current.Peek() != address || p.browser.failure.Peek() != "" {
			p.browser.navigate(a.win, address)
		} else {
			p.browser.input.Set(address)
		}
		return
	}
	root := a.projectRoot()
	if root == "" {
		a.pushToast("请先选择文件所在的项目", "warn")
		return
	}
	loc, err := workspace.Resolve(root, dest)
	if err != nil {
		a.pushToast(err.Error(), "warn")
		return
	}
	a.previewLocation(loc)
}

func (a *App) previewLocation(loc workspace.Location) {
	if designPath(loc.Path) {
		a.designs.open(loc.Path)
		return
	}
	a.openProjectFile(a.fileForPath(loc.Path), loc.Path, loc.Line)
}

const fileSplitWidth = 520

func (a *App) browserForAddress(address string) *panelProjectState {
	p := a.panelProject()
	empty := ""
	for _, id := range p.tabs.Peek() {
		if dockKind(id) != "browser" {
			continue
		}
		state := p.dockPanel(id)
		url := state.browser.current.Peek()
		if url == address {
			a.openWorkspaceTab(id)
			return state
		}
		if empty == "" && url == "" && strings.TrimSpace(state.browser.input.Peek()) == "" {
			empty = id
		}
	}
	if empty != "" {
		a.openWorkspaceTab(empty)
		return p.dockPanel(empty)
	}
	return p.dockPanel(a.newDockInstance("browser"))
}
func (a *App) fileForPath(name string) *panelProjectState {
	p := a.panelProject()
	empty := ""
	for _, id := range p.tabs.Peek() {
		if dockKind(id) != "files" {
			continue
		}
		state := p.dockPanel(id)
		if state.chatImage.Peek() != nil {
			continue
		}
		if state.selected.Peek() == name {
			a.openWorkspaceTab(id)
			return state
		}
		if empty == "" && state.selected.Peek() == "" {
			empty = id
		}
	}
	if empty != "" {
		a.openWorkspaceTab(empty)
		return p.dockPanel(empty)
	}
	return p.dockPanel(a.newDockInstance("files"))
}
func (a *App) liveDiffTab(t design.Tokens, p *panelProjectState) {
	ui.DynamicOn(p.liveDiff.Get, func(change *workspace.Change) {
		if change == nil {
			return
		}
		f := *change
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(8), s.Gap(8), s.Overflow(s.Scroll)).Children(func() {
			ui.Text(f.Path).Style(s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary))
			gitDiff(t, f.Code)
		})
	})
}
func (a *App) fileTreeWidth(p *panelProjectState) float32 {
	return clampF(p.fileTreeWidth.Get(), 150, a.effectiveWorkspaceWidth()-220)
}

func (a *App) projectFiles(t design.Tokens, p *panelProjectState) {
	type treeQuery struct {
		search   string
		revision int
	}
	wide := func() bool { return a.effectiveWorkspaceWidth() >= fileSplitWidth }
	first := true
	ui.Watch(func() treeQuery { return treeQuery{p.search.Get(), p.treeRev.Get()} }, func(query, prev treeQuery) {
		if !first && query.search != prev.search {
			if !wide() {
				p.clearFilePreview()
			} else if query.search != "" {
				p.fileTreeOpen.Set(true)
			}
		}
		first = false
		a.refreshFiles(p)
	})
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Padding(6), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(34), s.Gap(5), s.NoShrink(true)).Children(func() {
			ui.Show(func() bool { return p.root != "" && wide() }, func() {
				ui.DynamicOn(p.fileTreeOpen.Get, func(open bool) {
					label := "展开目录栏"
					if open {
						label = "收起目录栏"
					}
					iconButton(t, BtnGhost, BtnIconSM, icons.PanelLeft, 14, label, label, func() { p.fileTreeOpen.Set(!open) })
				})
			})
			ui.TextInput(p.search).Placeholder("搜索项目文件…").Label("搜索项目文件").Style(s.Grow(1), s.MinWidth(0), s.Height(30), s.Padding(0, 8), s.Background(t.Surface), s.Radius(7), s.TextColor(t.TextPrimary))
			iconButton(t, BtnGhost, BtnIconSM, icons.RefreshCw, 13, "刷新文件", "刷新项目文件", func() {
				a.refreshFiles(p)
				if name := p.selected.Peek(); name != "" {
					a.openProjectFile(p, name, p.line.Peek())
				}
			})
		})
		root := p.root
		if root == "" {
			panelEmpty(t, "项目文件", "先选择或创建工作区，即可浏览与引用项目文件。")
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Stretch), s.Gap(0)).Children(func() {
			ui.Show(func() bool { return wide() && p.fileTreeOpen.Get() }, func() {
				a.fileTreeView(t, p)
				a.resizeHandle(t, "调整目录栏宽度", design.PaneGap, func(dx float32) {
					p.fileTreeWidth.Set(clampF(a.fileTreeWidth(p)+dx, 150, a.effectiveWorkspaceWidth()-220))
				})
			}, func() {
				ui.Show(func() bool { return !wide() && p.selected.Get() == "" }, func() { a.fileTreeView(t, p) })
			})
			ui.Show(func() bool { return wide() || p.selected.Get() != "" }, func() { a.filePreview(t, p) })
		})
	})
}
func (a *App) fileTreeView(t design.Tokens, p *panelProjectState) {
	// Wait for a second click before replacing the preview, especially in
	// narrow panels where opening a file hides the entire tree.
	var pending string
	var cancel func()
	cancelPreview := func() {
		if cancel != nil {
			cancel()
			cancel = nil
			pending = ""
		}
	}
	ui.OnCleanup(cancelPreview)
	ui.Column().Label("项目目录").Style(
		s.Width(func() s.Length {
			if a.effectiveWorkspaceWidth() < fileSplitWidth {
				return s.Fill
			}
			return s.Px(a.fileTreeWidth(p))
		}),
		s.Height(s.Fill), s.NoShrink(true), s.MinWidth(0), s.MinHeight(0),
		s.Padding(4), s.Gap(3), s.Background(t.PaneSide), s.Radius(8),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(32), s.Padding(0, 5), s.Gap(5), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			treeIcon(icons.FolderOpen, 13)
			ui.Text(filepath.Base(p.root)).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(t.TextSecondary))
		})
		ui.Show(func() bool { return p.treeNote.Get() != "" }, func() { ui.Text(p.treeNote).Style(s.FontSize(11), s.TextColor(t.StatusWarn)) })
		ui.Show(func() bool { return len(p.tree.Get()) == 0 && p.treeNote.Get() == "" }, func() {
			ui.Text(func() string {
				if p.search.Get() != "" {
					return "没有匹配的文件"
				}
				return "空目录或无法读取"
			}).Style(s.Padding(8), s.FontSize(11), s.TextColor(t.TextMuted))
		})
		ui.List(func() []workspace.Node { return p.tree.Get() }, func(n workspace.Node) string { return n.Path }, func(n workspace.Node, r ui.ListRow) {
			open := ui.NewSignal(false)
			chosen := func() bool { return open.Get() || p.selected.Get() == n.Path }
			activate := func() {
				cancelPreview()
				if !n.Dir && designPath(n.Path) {
					a.designs.open(n.Path)
					return
				}
				if !n.Dir {
					// The literal tree path may include percent escapes or #L.
					a.openProjectFile(a.fileForPath(n.Path), n.Path, 0)
					return
				}
				next := maps.Clone(p.expanded.Peek())
				next[n.Path] = !next[n.Path]
				p.expanded.Set(next)
				p.treeRev.Update(func(n int) int { return n + 1 })
			}
			openNew := func() {
				cancelPreview()
				project := a.panelProject()
				a.openProjectFile(project.dockPanel(a.newDockInstance("files")), n.Path, 0)
			}
			click := activate
			if !n.Dir && !designPath(n.Path) {
				click = func() {
					if pending == n.Path {
						openNew()
						return
					}
					cancelPreview()
					pending = n.Path
					req := p.fileReq
					cancel = ui.Current().After(300*time.Millisecond, func() {
						pending, cancel = "", nil
						if p.fileReq == req {
							a.openProjectFile(p, n.Path, 0)
						}
					})
				}
			}
			row := ui.Row().Label("项目条目："+n.Path).Style(s.Width(s.Fill), s.Height(27), s.MinWidth(0), s.Gap(4), s.PaddingLeft(float32(n.Depth*12+4)), s.PaddingRight(4), s.Align(s.Center), s.Radius(5), s.Background(func() s.Color {
				if chosen() {
					return t.ActiveRow
				}
				return s.Transparent
			}), s.Hover(s.Background(t.SurfaceHover))).OnClick(click)
			if n.Dir && designPath(n.Path) {
				menu := ui.ContextMenuBase(row, open)
				menu.Popup(func(panel ui.Element) {
					panel.Style(menuStyle(t), s.Width(198))
					menuAction(t, menu, icons.Frame, "在设计画布中打开", func() { a.designs.open(n.Path) })
				})
			} else if !n.Dir {
				menu := ui.ContextMenuBase(row, open)
				menu.Popup(func(panel ui.Element) {
					panel.Style(menuStyle(t), s.Width(198))
					menuAction(t, menu, icons.Eye, "在 MYade 中预览", activate)
					if !designPath(n.Path) {
						menuAction(t, menu, icons.FileText, "在新标签页中打开", openNew)
					}
					if canOpenDocument(n.Path) {
						menuAction(t, menu, icons.ExternalLink, "用系统默认应用打开", func() { a.openDocument(p.root, n.Path) })
					}
					if desktopFileManager {
						menuAction(t, menu, icons.FolderOpen, "在文件管理器中定位", func() { a.revealDocument(p.root, n.Path) })
					}
				})
			}
			row.Children(func() {
				if n.Dir {
					if n.Expanded {
						treeIcon(icons.ChevronDown, 12)
						treeIcon(icons.FolderOpen, 13)
					} else {
						treeIcon(icons.ChevronRight, 12)
						treeIcon(icons.Folder, 13)
					}
				} else {
					ui.Box().Style(s.Width(12))
					treeIcon(icons.FileText, 13)
				}
				ui.Text(func() string {
					if p.search.Get() != "" {
						return n.Path
					}
					return filepath.Base(n.Path)
				}).Style(s.SingleLine(true), s.MinWidth(0), s.Grow(1), s.FontSize(12.5), s.TextColor(func() s.Color {
					if chosen() {
						return t.TextPrimary
					}
					return t.TextSecondary
				}))
			})
		}).Style(s.Grow(1), s.MinHeight(0)).RowHeight(28)
	})
}

func (a *App) filePreview(t design.Tokens, p *panelProjectState) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Background(t.Surface), s.Radius(9), s.Overflow(s.Clip)).Children(func() {
		ui.DynamicOn(p.selected.Get, func(name string) {
			if name == "" {
				panelEmpty(t, "文件预览", "从左侧选择一个文件查看内容。")
				return
			}
			ui.Row().Style(s.Height(39), s.Padding(0, 7), s.Gap(5), s.NoShrink(true), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(t.SurfaceHover)).Children(func() {
				ui.Show(func() bool { return a.effectiveWorkspaceWidth() < fileSplitWidth }, func() {
					iconButton(t, BtnGhost, BtnIconSM, icons.ArrowLeft, 12, "返回文件列表", "返回文件列表", p.clearFilePreview)
				})
				ui.Text(filepath.ToSlash(name)).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(12), s.Font(t.MonoFont), s.TextColor(t.TextSecondary))
				iconButton(t, BtnGhost, BtnIconSM, icons.Copy, 13, "复制路径", "复制相对路径", func() { ui.Current().WriteClipboard(name) })
				button(t, BtnSoft, BtnXS, func() {
					full, err := workspace.DocumentPath(p.root, filepath.ToSlash(name), false)
					if err != nil {
						a.pushToast(err.Error(), "warn")
						return
					}
					a.addAttachment(data.Attachment{ID: "file:" + full, Kind: "file", Label: filepath.Base(name), Path: full})
				}, func() { treeIcon(icons.Paperclip, 13); ui.Text("引用") }).Label("引用到对话").Tooltip("把此文件添加为对话附件")
			})
			ui.DynamicOn(p.document.Get, func(doc *workspace.Document) {
				if doc == nil {
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(15)).Children(func() {
						ui.Text(func() string {
							if p.errorText.Get() != "" {
								return p.errorText.Get()
							}
							return "正在读取文件…"
						}).Style(s.FontSize(12), s.TextColor(t.TextMuted))
					})
					return
				}
				if doc.Raster != nil {
					a.fileImagePreview(t, name, doc)
					return
				}
				buf := editor.NewBuffer(doc.Text)
				buf.SetLanguage(editor.LanguageFor(name))
				st := &editor.State{Buffer: buf, ReadOnly: true, SoftWrap: true}
				if line := p.line.Peek(); line > 0 {
					st.GoTo(editor.Pos{Line: min(line-1, max(0, doc.Lines-1))})
				}
				editor.View(st).Label("文件正文").Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.FontSize(12.5), s.LineHeight(1.45))
				ui.Row().Style(s.Height(23), s.Padding(0, 8), s.Justify(s.SpaceBetween), s.NoShrink(true), s.Background(t.SurfaceAlt)).Children(func() {
					ui.Text(fmt.Sprintf("%d 行 · %s", doc.Lines, doc.Encoding)).Style(s.FontSize(11), s.TextColor(t.TextSecondary))
					ui.Text(strings.ToUpper(filepath.Ext(name))).Style(s.FontSize(11), s.TextColor(t.TextSecondary))
				})
			})
		})
	})
}

func (a *App) refreshGit(p *panelProjectState) {
	root := p.root
	if root == "" {
		p.gitError.Set("请先选择一个工作区")
		return
	}
	id := ui.Untrack(a.activeProjectID)
	p.gitReq++
	req := p.gitReq
	c := ui.Current()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		snap, err := workspace.GitStatus(ctx, root)
		c.Post(func() {
			if a.activeProjectID() != id || p.gitReq != req {
				return
			}
			if err != nil {
				p.gitError.Set(err.Error())
				return
			}
			p.gitError.Set("")
			p.git.Set(snap)
		})
	}()
}
func (a *App) gitTab(t design.Tokens, p *panelProjectState) {
	if p.root != "" {
		a.refreshGit(p)
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Padding(7), s.Gap(8)).Children(func() {
		root := p.root
		if root == "" {
			panelEmpty(t, "没有可用的 Git 仓库", "选择工作区后，将显示 Git 分支、工作区差异和暂存区差异。")
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Height(30), s.Gap(5), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			treeIcon(icons.GitBranch, 14)
			ui.Text(func() string {
				x := p.git.Get().Branch
				if x == "" {
					return "HEAD"
				}
				return x
			}).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(13), s.TextColor(t.TextPrimary))
			ui.Text(func() string { return fmt.Sprintf("%d 个文件", p.git.Get().Files) }).Style(s.FontSize(12), s.TextColor(t.TextSecondary))
			ui.Text(func() string { return fmt.Sprintf("+%d", p.git.Get().Added) }).Style(s.FontSize(12.5), s.TextColor(t.StatusOk))
			ui.Text(func() string { return fmt.Sprintf("−%d", p.git.Get().Deleted) }).Style(s.FontSize(12.5), s.TextColor(t.StatusDanger))
			ui.Show(func() bool {
				for _, change := range p.git.Get().Changes {
					if !change.Staged && !change.Conflict {
						return true
					}
				}
				return false
			}, func() {
				button(t, BtnSoft, BtnXS, func() { a.stageAll(p) }, func() { ui.Text("全部暂存") }).Label("暂存全部变更")
			})
			iconButton(t, BtnGhost, BtnIconSM, icons.RefreshCw, 13, "刷新 Git", "刷新 Git 状态", func() { a.refreshGit(p) })
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.TextInput(p.commitText).Placeholder("提交说明…").OnSubmit(func() { a.commitChanges(p) }).Label("提交说明").Style(s.Grow(1), s.MinWidth(0), s.Height(32), s.Padding(0, 8), s.Background(t.Surface), s.Radius(7), s.TextColor(t.TextPrimary))
			button(t, BtnPrimary, BtnSM, func() { a.commitChanges(p) }, func() { ui.Text("提交暂存内容") }).Disabled(func() bool { return p.gitBusy.Get() })
		})
		ui.Show(func() bool { return p.gitError.Get() != "" }, func() {
			ui.Text(func() string { return p.gitError.Get() }).Style(s.FontSize(11), s.TextColor(t.StatusDanger), s.Padding(4))
		})
		ui.Show(func() bool { return p.gitBusy.Get() }, func() { ui.Text("正在执行 Git 操作…").Style(s.FontSize(11), s.TextColor(t.TextMuted)) })
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Background(t.Surface), s.Radius(8), s.Overflow(s.Scroll)).Children(func() {
			ui.Dynamic(func() {
				snap := p.git.Get()
				if len(snap.Changes) == 0 {
					ui.Text("工作区干净").Style(s.AlignSelf(s.Center), s.MarginTop(24), s.FontSize(12), s.TextColor(t.TextMuted))
					return
				}
				for _, change := range snap.Changes {
					change := change
					a.gitChangeRow(t, p, change)
				}
			})
		})
	})
}
func (a *App) commitChanges(p *panelProjectState) {
	if p.gitBusy.Peek() {
		return
	}
	root := p.root
	id := a.activeProjectID()
	msg := p.commitText.Peek()
	p.gitBusy.Set(true)
	p.gitError.Set("")
	c := ui.Current()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := workspace.GitCommit(ctx, root, msg)
		c.Post(func() {
			p.gitBusy.Set(false)
			if a.activeProjectID() != id {
				return
			}
			if err != nil {
				p.gitError.Set(err.Error())
				return
			}
			p.commitText.Set("")
			a.refreshGit(p)
		})
	}()
}

func (a *App) stageAll(p *panelProjectState) {
	if p.gitBusy.Peek() {
		return
	}
	paths := make([]string, 0, len(p.git.Peek().Changes))
	seen := make(map[string]bool)
	for _, change := range p.git.Peek().Changes {
		if !change.Staged && !change.Conflict && !seen[change.Path] {
			paths = append(paths, change.Path)
			seen[change.Path] = true
		}
	}
	if len(paths) > 0 {
		a.mutateGit(p, paths, workspace.GitAdd)
	}
}

func (a *App) mutateGit(p *panelProjectState, paths []string, action func(context.Context, string, ...string) error) {
	if p.gitBusy.Peek() {
		return
	}
	root := p.root
	id := a.activeProjectID()
	p.gitBusy.Set(true)
	p.gitError.Set("")
	c := ui.Current()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := action(ctx, root, paths...)
		c.Post(func() {
			p.gitBusy.Set(false)
			if a.activeProjectID() != id {
				return
			}
			if err != nil {
				p.gitError.Set(err.Error())
				return
			}
			a.refreshGit(p)
		})
	}()
}
func (a *App) gitChangeRow(t design.Tokens, p *panelProjectState, f workspace.Change) {
	status := "未暂存"
	switch {
	case f.Conflict:
		status = "冲突"
	case f.Staged:
		status = "已暂存"
	case f.Untracked:
		status = "未跟踪"
	}
	key := status + " " + f.Path
	expanded := func() bool { return p.gitExpanded.Get()[key] }
	setExpanded := func(open bool) {
		next := maps.Clone(p.gitExpanded.Peek())
		if open {
			next[key] = true
		} else {
			delete(next, key)
			if p.confirmDiscard.Peek() == key {
				p.confirmDiscard.Set("")
			}
		}
		p.gitExpanded.Set(next)
	}

	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.BorderWidth(0, 0, 1, 0), s.BorderColor(t.SurfaceHover)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(39), s.Padding(0, 6), s.Gap(3), s.Align(s.Center), s.Hover(s.Background(t.SurfaceHover))).Children(func() {
			iconButton(t, BtnGhost, BtnIconSM, icons.FileText, 15, "在新标签页预览差异 "+key, "新标签页预览", func() { state := p.dockPanel(a.newDockInstance("liveDiff")); state.liveDiff.Set(&f) })
			ui.ButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(7), s.Cursor(s.CursorPointer)).
				Label(func() string {
					if expanded() {
						return "收起差异 " + key
					}
					return "展开差异 " + key
				}).Tooltip(f.Path).OnClick(func() { setExpanded(!expanded()) }).Children(func() {
				ui.Show(expanded, func() { treeIcon(icons.ChevronDown, 14) }, func() { treeIcon(icons.ChevronRight, 14) })
				dir, name := path.Split(f.Path)
				ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center)).Children(func() {
					if dir != "" {
						ui.Text(dir).Style(s.MinWidth(0), s.SingleLine(true), s.FontSize(13), s.TextColor(t.TextSecondary))
					}
					ui.Text(name).Style(s.NoShrink(true), s.MaxWidth(s.Fill), s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary))
				})
				ui.Text(fmt.Sprintf("+%d", f.Added)).Style(s.FontSize(12.5), s.TextColor(t.StatusOk), s.NoShrink(true))
				ui.Text(fmt.Sprintf("−%d", f.Deleted)).Style(s.FontSize(12.5), s.TextColor(t.StatusDanger), s.NoShrink(true))
				ui.Text(status).Style(s.FontSize(12), s.TextColor(t.TextSecondary), s.NoShrink(true))
			})
			if !f.Staged && !f.Untracked && !f.Conflict {
				iconButton(t, BtnGhost, BtnIconSM, icons.Undo2, 15, "丢弃 "+f.Path, "回滚未暂存修改", func() {
					setExpanded(true)
					p.confirmDiscard.Set(key)
				})
			} else {
				ui.Box().Style(s.Width(28), s.NoShrink(true))
			}
			if f.Staged && !f.Conflict {
				iconButton(t, BtnGhost, BtnIconSM, icons.Minus, 16, "取消暂存 "+f.Path, "取消暂存", func() { a.mutateGit(p, []string{f.Path}, workspace.GitUnstage) })
			} else if !f.Conflict {
				iconButton(t, BtnGhost, BtnIconSM, icons.Plus, 16, "暂存 "+f.Path, "暂存", func() { a.mutateGit(p, []string{f.Path}, workspace.GitAdd) })
			}
		})
		ui.Show(expanded, func() {
			if f.Conflict {
				ui.Text("检测到未合并冲突，请在终端中解决后刷新。").Style(s.FontSize(12), s.TextColor(t.StatusWarn))
			}
			ui.Show(func() bool { return p.confirmDiscard.Get() == key }, func() {
				ui.Row().Style(s.Gap(7), s.Align(s.Center), s.Padding(6)).Children(func() {
					ui.Text("确认丢弃此文件的未暂存修改？").Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(t.StatusDanger))
					button(t, BtnGhost, BtnXS, func() { p.confirmDiscard.Set("") }, func() { ui.Text("取消") })
					button(t, BtnDanger, BtnXS, func() {
						p.confirmDiscard.Set("")
						a.mutateGit(p, []string{f.Path}, func(ctx context.Context, root string, paths ...string) error {
							return workspace.GitDiscard(ctx, root, paths[0])
						})
					}, func() { ui.Text("确认回滚") })
				})
			})
			gitDiff(t, f.Code)
		})
	})
}

func gitDiff(t design.Tokens, code string) {
	if code == "" {
		ui.Text("没有可预览的文本差异").Style(s.Padding(8), s.FontSize(12), s.TextColor(t.TextSecondary))
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Overflow(s.ScrollX), s.Background(t.CodeBg)).Children(func() {
		ui.Column().Style(s.Width(s.MaxContent), s.MinWidth(s.Fill), s.NoShrink(true), s.PaddingBottom(6)).Children(func() {
			for _, line := range strings.Split(strings.TrimSuffix(code, "\n"), "\n") {
				fg, bg := t.TextSecondary, t.CodeBg
				if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
					fg, bg = t.StatusOk, t.StatusOkSoft
				} else if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") {
					fg, bg = t.StatusDanger, t.StatusDangerSoft
				}
				ui.Text(line).Selectable().Style(s.Padding(3, 10), s.SingleLine(true), s.Font(t.MonoFont), s.FontSize(12.5), s.TextColor(fg), s.Background(bg))
			}
		})
	})
}

func (a *App) terminalTab(t design.Tokens, p *panelProjectState) {
	root := p.root
	if root == "" {
		panelEmpty(t, "终端未连接", "先选择或创建工作区，再启动项目终端。")
		return
	}
	if p.term == nil {
		term, err := terminal.New(terminal.Options{
			Dir: root, Scrollback: 2 << 20, ClipboardRead: terminal.ClipboardDeny,
			OpenLink: func(link string) bool {
				if target := previewOf(link); target.kind != "" {
					a.activatePreview(target.address)
				} else {
					a.pushToast("暂不支持此链接", "warn")
				}
				// Never pass an unknown shell-supplied protocol to the OS.
				return true
			},
		})
		if err != nil {
			panelEmpty(t, "终端启动失败", err.Error())
			return
		}
		p.term = term
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Padding(5), s.Gap(5)).Children(func() {
		ui.Row().Style(s.Height(26), s.Justify(s.SpaceBetween), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Text(filepath.Base(root)+" · 本机终端").Style(s.FontSize(10.5), s.TextColor(t.TextMuted))
			ui.Text("关闭标签将结束 Shell 进程").Style(s.FontSize(9.5), s.TextColor(t.TextMuted))
		})
		terminal.View(p.term).Style(s.Grow(1), s.MinHeight(0), s.Radius(7))
	})
}

func (a *App) closePanelResources() {
	for _, p := range a.panelStates {
		p.closeResources()
	}
}

func (p *panelProjectState) closeResources() {
	p.fileReq++
	for id, child := range p.instances {
		child.closeResources()
		delete(p.instances, id)
	}
	if p.treeCancel != nil {
		p.treeCancel()
	}
	p.closeTerminal()
	p.closeBrowser()
}

func (p *panelProjectState) closeTerminal() {
	if p.term != nil {
		_ = p.term.Close()
		p.term = nil
	}
}

func (p *panelProjectState) hasTerminal() bool {
	if p.term != nil {
		return true
	}
	for _, tab := range p.instances {
		if tab.term != nil {
			return true
		}
	}
	return false
}
