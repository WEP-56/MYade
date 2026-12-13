package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"myade/design-vetta"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/designhost"
	"myade/internal/workspace"
)

const designTab = "设计"
const designIdle = 15 * time.Minute

type designPlacement struct {
	surface, project string
}

// One window owns one Gallery/Canvas renderer. MyGo hides a WebView when
// its element leaves the tree, retaining the page and its reverse tool loop.
// This is distinct from both the browser tabs and the old chat sketchpad.
type designSession struct {
	app                                  *App
	host                                 *designhost.Host
	cancel                               context.CancelFunc
	view                                 *ui.Signal[*mygo.WebView]
	project, path, problem, grant        *ui.Signal[string]
	enabled                              *ui.Signal[map[string]bool]
	bound, lastProject, pending, surface string
	ready                                *ui.Signal[bool]
	createPrompt, creating               *ui.Signal[string]
	scan                                 uint64
	remembered                           map[string]string
	visible                              bool
	turns                                map[string]int
	idle                                 *time.Timer
	lease                                uint64
}

func newDesignSession(a *App) *designSession {
	return &designSession{app: a, view: ui.NewSignal[*mygo.WebView](nil),
		project: ui.NewSignal(""), path: ui.NewSignal(""), problem: ui.NewSignal(""), grant: ui.NewSignal(""),
		enabled: ui.NewSignalFunc(map[string]bool{}, maps.Equal), ready: ui.NewSignal(false), createPrompt: ui.NewSignal(""), creating: ui.NewSignal(""), remembered: make(map[string]string)}
}

func designPath(path string) bool {
	ext := filepath.Ext(strings.TrimRight(path, "/\\"))
	return strings.EqualFold(ext, ".vetd") || strings.EqualFold(ext, ".vetdz")
}

func sameDesignPath(a, b string) bool {
	if a == "" || b == "" {
		return a == b
	}
	a, b = filepath.Clean(a), filepath.Clean(b)
	return a == b || runtime.GOOS == "windows" && strings.EqualFold(a, b)
}

func (d *designSession) roots() []string {
	var roots []string
	for _, p := range d.app.projectList() {
		if localDesignRoot(p.Path) {
			roots = append(roots, p.Path)
		}
	}
	return roots
}

// There is only one native surface. A dock is tied to the visible chat's
// workspace; Gallery can browse other projects without changing that chat.
func (d *designSession) placement() designPlacement {
	a := d.app
	if a.extensionTab.Get() == designTab {
		return designPlacement{"gallery", a.activeProjectID()}
	}
	if a.host != nil && !a.libraryOpen() && a.workspaceOpen.Get() && a.panelProject().activeTab.Get() == "design" {
		if p := a.activeProject(); p.ID != "" && localDesignRoot(p.Path) {
			return designPlacement{"dock", p.ID}
		}
	}
	return designPlacement{}
}

func localDesignRoot(path string) bool {
	return filepath.IsAbs(path) && !strings.HasPrefix(filepath.ToSlash(path), "//")
}

func (d *designSession) watch(c *ui.Context) {
	a := d.app
	hidden := c.WindowHidden()
	ui.Watch(func() designPlacement {
		if hidden.Get() {
			return designPlacement{}
		}
		return d.placement()
	}, func(next, _ designPlacement) {
		d.visible = next.surface != ""
		if !d.visible {
			d.scan++
			d.createPrompt.Set("")
			d.refreshLease()
			return
		}
		if d.host != nil && next.surface != d.surface {
			if err := d.host.Surface(next.surface); err != nil {
				a.pushToast(err.Error(), "warn")
			}
		}
		d.surface = next.surface
		if next.surface == "dock" || d.project.Peek() == "" || next.project != d.lastProject && next.project != "" {
			d.selectProject(next.project)
		}
		d.lastProject = next.project
		d.mount()
	})
	ui.WatchFunc(d.roots, func(roots, _ []string) {
		if d.host != nil {
			d.host.SetProjects(roots, a.projectByID(d.project.Peek()).Path)
		}
	}, slices.Equal)
}

// Moving a design to its own project's chat never changes the current
// conversation's workspace or writes over its draft.
func (d *designSession) toDock() {
	a := d.app
	if id := d.project.Peek(); id != "" && a.activeProjectID() != id {
		a.startNewSession(id)
	}
	a.closeLibrary()
	a.openWorkspaceTab("design")
}

func (d *designSession) close() {
	d.pending = ""
	d.release()
}

func (d *designSession) closePage() {
	a := d.app
	if a.workspaceOpen.Peek() && a.panelProject().activeTab.Peek() == "design" && d.project.Peek() == a.activeProjectID() {
		a.closeWorkspaceTab("design")
	} else {
		d.close()
	}
	a.closeLibrary()
}

// Open is reached through a deliberately clicked link or tree menu. The
// caller already resolved URL escaping. Never unescape a tree path again.
func (d *designSession) open(relative string) {
	a := d.app
	root := a.projectRoot()
	if root == "" || !designPath(relative) || !filepath.IsLocal(relative) {
		a.pushToast("仅能打开当前工作区中的设计", "warn")
		return
	}
	d.pending = filepath.Join(root, relative)
	a.closeLibrary()
	a.openWorkspaceTab("design")
	if d.visible && d.surface == "dock" {
		d.selectProject(a.activeProjectID())
		d.mount()
	}
}

func (d *designSession) selectProject(id string) {
	p := d.app.projectByID(id)
	if p.ID == "" || !localDesignRoot(p.Path) {
		return
	}
	if d.project.Peek() != p.ID {
		d.project.Set(p.ID)
		d.path.Set("")
		if d.host != nil {
			d.host.SetProjects(d.roots(), p.Path)
			d.bindTools()
			// Only revisit an already-open design within this renderer's
			// lifetime. Do not re-open the last project on process startup.
			if path := d.remembered[p.ID]; path != "" && d.pending == "" {
				if err := d.host.Open(path); err != nil {
					delete(d.remembered, p.ID)
				}
			}
		}
	}
}

func (d *designSession) chooseProject(id string) {
	d.selectProject(id)
	if d.visible && d.host == nil {
		d.mount()
	}
}

func (d *designSession) removeProject(id string) {
	delete(d.remembered, id)
	if d.enabled.Peek()[id] {
		if err := d.setEnabled(id, false); err != nil {
			d.app.pushToast(err.Error(), "warn")
		}
	}
	if d.project.Peek() == id {
		d.release()
		d.project.Set("")
		d.pending = ""
		if d.visible && d.surface == "gallery" {
			d.mount()
		}
	} else if d.host != nil {
		d.host.SetProjects(d.roots(), d.app.projectByID(d.project.Peek()).Path)
	}
}

func (d *designSession) mount() {
	a := d.app
	if !d.visible || a.closed {
		return
	}
	d.refreshLease()
	if d.host == nil {
		d.problem.Set("")
		roots := d.roots()
		if len(roots) == 0 {
			d.pending = ""
			return
		}
		if a.projectByID(d.project.Peek()).ID == "" {
			for _, p := range a.projectList() {
				if sameDesignPath(p.Path, roots[0]) {
					d.project.Set(p.ID)
					break
				}
			}
		}
		if a.win == nil || a.extensionStoreDir() == "" {
			d.problem.Set("设计需要 MYade 桌面窗口和系统 WebView。")
			return
		}
		if err := d.start(roots); err != nil {
			d.release()
			d.problem.Set(err.Error())
			return
		}
		if err := d.load(); err != nil {
			d.release()
			d.problem.Set("无法载入设计面板，请检查系统 WebView 后重试。")
			return
		}
	}
	if path := d.pending; path != "" {
		d.pending = ""
		if err := d.host.Open(path); err != nil {
			a.pushToast("无法打开设计："+err.Error(), "warn")
		}
	}
}

func (d *designSession) start(roots []string) error {
	a := d.app
	post := a.post
	life, cancel := context.WithCancel(context.Background())
	// RPCs execute on HTTP workers. A callback must not outlive its window,
	// render into a replacement page, or append to a background chat.
	run := func(ctx context.Context, fn func() error) error {
		done := make(chan error, 1)
		post(func() {
			if life.Err() != nil || ctx.Err() != nil || a.closed || !d.visible {
				done <- errors.New("请先返回设计面板")
				return
			}
			done <- fn()
		})
		select {
		case err := <-done:
			return err
		case <-ctx.Done():
			return ctx.Err()
		case <-life.Done():
			return life.Err()
		}
	}
	h, err := designhost.Start(designhost.Options{
		Assets: vettaui.Assets(), DataDir: a.extensionStoreDir(), Projects: roots, CWD: a.projectByID(d.project.Peek()).Path,
		Capture: captureDesignPage,
		Registered: func(ready bool) {
			post(func() {
				if life.Err() == nil && !a.closed {
					d.ready.Set(ready)
				}
			})
		},
		Attach: func(ctx context.Context, path, text string) error {
			return run(ctx, func() error { return d.attach(path, text) })
		},
		Reveal: func(ctx context.Context, path string) error {
			return run(ctx, func() error { a.showItemInFolder(path); return nil })
		},
		SaveAs: func(ctx context.Context, name string) (string, error) {
			// The renderer suggests only a basename. The user, not the
			// project or agent, chooses any destination outside the root.
			if !filepath.IsLocal(name) || filepath.Base(name) != name || strings.ContainsAny(name, "/\\:\x00\r\n") || name == "." {
				return "", errors.New("无效的导出文件名")
			}
			var path string
			err := run(ctx, func() error {
				var e error
				path, e = mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.win, Title: "导出设计", DefaultPath: name})
				return e
			})
			if err != nil {
				return "", err
			}
			return path, nil
		},
		Selected: func(cwd, path string) {
			post(func() {
				if life.Err() != nil || a.closed || d.host == nil || !sameDesignPath(path, d.host.Active()) {
					return
				}
				for _, p := range a.projectList() {
					if sameDesignPath(p.Path, cwd) {
						if d.visible && d.surface == "dock" && p.ID != a.activeProjectID() {
							// A stale gallery callback must not retarget a dock.
							d.host.SetProjects(d.roots(), a.projectRoot())
							return
						}
						d.project.Set(p.ID)
						d.path.Set(path)
						d.remembered[p.ID] = path
						d.bindTools()
						break
					}
				}
			})
		},
	})
	if err != nil {
		cancel()
		return fmt.Errorf("无法启动设计面板：%w", err)
	}
	d.host, d.cancel = h, cancel
	d.bindTools()
	return nil
}

func designOptions() mygo.WebViewOptions {
	return mygo.WebViewOptions{Page: mygo.PageOptions{
		Untrusted: true, Session: mygo.NewEphemeralSession(), DevTools: mygo.DevToolsDisabled,
	}}
}

func (d *designSession) load() error {
	view, err := d.app.win.NewWebView(designOptions())
	if err != nil {
		return err
	}
	d.view.Set(view)
	page := view.Page()
	entry, err := url.Parse(d.host.URL())
	if err != nil {
		return err
	}
	q := entry.Query()
	q.Set("locale", "zh-CN")
	q.Set("surface", d.surface)
	theme := "light"
	if design.Derive(d.app.appearance.Peek()).IsDark {
		theme = "dark"
	}
	q.Set("theme", theme)
	entry.RawQuery = q.Encode()
	dest := entry.String()
	// Never destroy the native surface in one of its own callbacks.
	post := d.app.post
	failed := func() {
		post(func() {
			if d.view.Peek() != view || d.app.closed {
				return
			}
			d.problem.Set("设计面板连接已中断，请重新打开。")
			d.release()
		})
	}
	// The local shell is the only top-level document. The Vite preview
	// runs inside it on a separate origin; never promote it to the shell.
	page.OnPageTitleUpdated(func(e *mygo.TitleEvent) { e.PreventDefault() })
	page.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if !designDestination(dest, e.URL) {
			e.PreventDefault()
		}
	})
	page.SetWindowOpenHandler(func(mygo.WindowOpenRequest) *mygo.WindowOptions { return nil })
	page.SetPermissionHandler(func(mygo.PermissionRequest) bool { return false })
	page.OnDidFailLoad(func(e *mygo.LoadError) {
		if designDestination(dest, e.URL) {
			failed()
		}
	})
	page.OnRenderProcessGone(func(string) { failed() })
	return page.LoadURL(dest)
}

func designDestination(entry, dest string) bool {
	address, _, _ := strings.Cut(dest, "#")
	return address == entry
}

func (d *designSession) attach(path, text string) error {
	a := d.app
	p := a.projectByID(d.project.Peek())
	if p.ID == "" || !d.visible || d.placement().surface != d.surface || (d.surface == "dock" && p.ID != a.activeProjectID()) || len(text) > 256<<10 || strings.IndexByte(text, 0) >= 0 {
		return errors.New("未添加到会话，请检查当前设计或缩小选区")
	}
	path = filepath.Clean(path)
	if d.host != nil {
		// A selection from a stale design must not land in the next draft.
		active := d.host.Active()
		rel, err := filepath.Rel(active, path)
		if active == "" || err != nil || !filepath.IsLocal(rel) {
			return errors.New("设计已切换，请重新选择引用")
		}
	}
	label := filepath.Base(path)
	if strings.EqualFold(filepath.Ext(path), ".vetd") {
		path = filepath.Join(path, "design.json")
	}
	if _, err := workspace.ReferenceInfo(p.Path, path); err != nil {
		return err
	}
	note := "已添加到草稿，未发送"
	if a.activeProjectID() != p.ID {
		// Preserve the previous composer. A cross-project gallery pick must
		// never leak a path or selection to an unrelated conversation.
		a.startNewSession(p.ID)
		note = "已添加到「" + p.Name + "」的草稿，未发送"
	}
	if c := a.activeConversation(); c != nil && c.Archived {
		return errors.New("请先恢复归档会话")
	}
	if !slices.ContainsFunc(a.attachments, func(att data.Attachment) bool { return sameDesignPath(att.Path, path) }) &&
		!a.addAttachment(data.Attachment{Kind: "reference", Path: path, Label: label}) {
		return errors.New("无法添加设计引用，请检查文件或附件数量")
	}
	if strings.TrimSpace(text) != "" {
		draft := a.draft.Peek()
		if draft != "" && !strings.HasSuffix(draft, "\n") {
			draft += "\n"
		}
		a.draft.Set(draft + text)
	}
	d.toDock()
	a.pushToast(note, "neutral")
	return nil
}

// Keep a single idle deadline, not a polling loop. A hidden renderer may
// still receive MCP calls and version events during a live turn.
func (d *designSession) refreshLease() {
	d.lease++
	if d.idle != nil {
		d.idle.Stop()
		d.idle = nil
	}
	if d.visible || d.host == nil || len(d.turns) > 0 || d.app.closed {
		return
	}
	lease, post := d.lease, d.app.post
	d.idle = time.AfterFunc(designIdle, func() {
		post(func() {
			if lease == d.lease && !d.visible && len(d.turns) == 0 {
				d.release()
			}
		})
	})
}

func (d *designSession) beginTurn(cwd string) func() {
	h := d.host
	if h == nil || !sameDesignPath(d.app.projectByID(d.project.Peek()).Path, cwd) {
		return nil
	}
	if d.turns == nil {
		d.turns = make(map[string]int)
	}
	d.turns[cwd]++
	if d.turns[cwd] == 1 {
		d.refreshLease()
		h.Turn(cwd, true)
	}
	return func() {
		if d.host != h {
			return
		}
		d.turns[cwd]--
		if d.turns[cwd] == 0 {
			delete(d.turns, cwd)
			h.Turn(cwd, false)
			d.refreshLease()
		}
	}
}

func (d *designSession) release() {
	h := d.host
	d.host = nil
	d.ready.Set(false)
	d.creating.Set("")
	d.createPrompt.Set("")
	d.scan++
	clear(d.remembered)
	d.turns = nil
	d.refreshLease()
	d.bindTools()
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	if v := d.view.Peek(); v != nil {
		d.view.Set(nil)
		if !v.IsDestroyed() {
			v.Destroy()
		}
	}
	if h != nil {
		_ = h.Close()
	}
	d.path.Set("")
}
