// Package app is the MYade window: its state, its shell and its panes.
package app

import (
	"context"
	"time"

	"myade/internal/agent"
	"myade/internal/agenthost"
	"myade/internal/data"
	"myade/internal/design"
	"myade/internal/mediastore"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Fixed measures of the shell.
const (
	titleBarHeight = 42
	minChatWidth   = 300
	minWorkspace   = 380
	// The saved workspace width includes its left inset. Let the grip
	// own that blank space all the way to the visible card edge.
	workspaceInset = 8
	minMainWidth   = minChatWidth + minWorkspace + design.PaneGap
	minSideWidth   = 206
	maxSideWidth   = 340
)

// App is the state of the window. Its signals are made outside the view,
// so they belong to no element and every part of the view shares them.
type App struct {
	win               *mygo.Window
	desktop           *desktopState
	phone             *phonePane
	voice             *voicePane
	host              conversationHost
	post              func(func())
	handoffs          map[string]composerConfig
	drafts            map[string]string
	queued            map[string]*queuedPrompt
	campDrafts        map[campTarget]*ui.Signal[string]
	openPanes         map[string]bool
	attachmentDrafts  map[string][]data.Attachment
	ownedPictures     map[string]bool
	media             *mediastore.Store
	catalogs          map[string]*agent.Catalog
	usage             map[string]agent.Usage
	providers         map[string]agenthost.ProviderInfo
	probes            map[string]modelProbeState
	starting          *ui.Signal[bool]
	setupPending      bool
	onboarding        *ui.Signal[*setupGuide]
	discoverSetup     func(context.Context, map[string]bool, []data.Project) workspaceDiscovery
	startupCancel     context.CancelFunc
	inspectLocalAgent func(context.Context, string) agent.Installation
	readNativeHistory func(context.Context, data.NativeBinding) ([]agent.NativeTurn, error)
	historyRead       *nativeHistoryRead
	historyBusy       map[string]data.NativeBinding
	fullAccessOpen    *ui.Signal[bool]
	confirmAccess     func()
	agentRev          *ui.Signal[int]
	installations     map[string]*inspectionState
	closed            bool
	panelStates       map[string]*panelProjectState

	appearance *ui.Signal[design.Appearance]
	extensions *ui.Signal[data.Extensions]

	agents       []data.Agent
	projects     []data.Project
	projRev      *ui.Signal[int]
	convs        []data.Conversation
	convRev      *ui.Signal[int]
	unread       *ui.Set[string]
	usageOpen    *ui.Signal[bool]
	extensionTab *ui.Signal[string]
	designs      *designSession
	usageRev     *ui.Signal[int]

	activeConv, draftProject, draftAgent, draftModel, draftEffort *ui.Signal[string]
	permission                                                    *ui.Signal[data.PermissionMode]
	draft                                                         *ui.Signal[string]
	attachments                                                   []data.Attachment
	attachRev                                                     *ui.Signal[int]
	seq                                                           int
	addProjectOpen, renameOpen                                    *ui.Signal[bool]
	projectName, projectPath, projectError, renameText            *ui.Signal[string]
	renameKind, renameID                                          string
	pickDirectory                                                 func() (string, error)
	openPath                                                      func(string) error
	workspaceApps                                                 workspaceLaunchers
	showItemInFolder                                              func(string)
	local                                                         *localStore

	timelinePreview bool
	imageViewer     *ui.Signal[*imageGallery]
	editMessage     *ui.Signal[string]
	editTarget      *ui.Signal[editTarget]
	edits           map[string]*messageEdit
	composerInput   ui.Element

	draftCanvas  []data.CanvasItem
	draftStrokes []data.CanvasStroke

	leftOpen        *ui.Signal[bool]
	leftWidth       *ui.Signal[float32]
	workspaceOpen   *ui.Signal[bool]
	workspaceWidth  *ui.Signal[float32]
	mainWidth       *ui.Signal[float32]
	resizing        *ui.Signal[string] // Label of the active divider, or empty.
	minimized       *ui.Signal[bool]
	floating        *ui.Signal[bool] // the window is not maximized
	floatingPreview *ui.Signal[bool] // preview setting shown in Appearance

	// The design canvas of the workspace.
	canvasTool    *ui.Signal[string] // select | hand | frame | note | pen
	canvasMode    *ui.Signal[string] // design | interact
	canvasZoom    *ui.Signal[float32]
	canvasPanX    *ui.Signal[float32]
	canvasPanY    *ui.Signal[float32]
	canvasSel     *ui.Signal[string] // the item chosen
	canvasEdit    *ui.Signal[string] // the item whose title is being written
	canvasDrag    *ui.Signal[string] // the item being dragged
	canvasPanning *ui.Signal[bool]
	canvasPulse   *ui.Signal[string] // the item clicked in interact mode
	canvasTitle   *ui.Signal[string] // the title being written
	canvasRev     *ui.Signal[int]    // the items or the strokes changed
	canvasHistRev *ui.Signal[int]    // the history changed
	versionsOpen  *ui.Signal[bool]
	canvasPast    []canvasSnap
	canvasFuture  []canvasSnap

	hubOpen      *ui.Signal[bool]
	settingsOpen *ui.Signal[bool]
	settingsTab  *ui.Signal[string]
	removal      *ui.Signal[removalTarget]
	commandOpen  *ui.Signal[bool]
	modelOpen    *ui.Signal[bool]

	toasts   []data.Toast
	toastRev *ui.Signal[int]

	closeCount  int
	toggleTimer func()
}

// New makes the empty prototype, without a persistent storage backend.
func New() *App {
	a := &App{
		appearance: ui.NewSignal(design.DefaultAppearance),
		extensions: ui.NewSignal(data.DefaultExtensions),
		queued:     make(map[string]*queuedPrompt),

		handoffs: make(map[string]composerConfig), drafts: make(map[string]string), openPanes: make(map[string]bool), catalogs: make(map[string]*agent.Catalog), usage: make(map[string]agent.Usage),
		probes: make(map[string]modelProbeState), panelStates: make(map[string]*panelProjectState), starting: ui.NewSignal(false), fullAccessOpen: ui.NewSignal(false),
		agentRev: ui.NewSignal(0), installations: make(map[string]*inspectionState),
		agents:       append([]data.Agent(nil), data.Agents...),
		projRev:      ui.NewSignal(0),
		convRev:      ui.NewSignal(0),
		unread:       ui.NewSet[string](),
		extensionTab: ui.NewSignal(""),
		usageOpen:    ui.NewSignal(false), usageRev: ui.NewSignal(0),

		activeConv: ui.NewSignal(""), draftProject: ui.NewSignal(""), draftAgent: ui.NewSignal(data.Agents[0].ID), draftModel: ui.NewSignal("default"), draftEffort: ui.NewSignal("default"), permission: ui.NewSignal(data.PermissionSupervised), draft: ui.NewSignal(""), attachRev: ui.NewSignal(0),
		addProjectOpen: ui.NewSignal(false), renameOpen: ui.NewSignal(false), projectName: ui.NewSignal(""), projectPath: ui.NewSignal(""), projectError: ui.NewSignal(""), renameText: ui.NewSignal(""),
		leftOpen:        ui.NewSignal(true),
		leftWidth:       ui.NewSignal(float32(250)),
		workspaceOpen:   ui.NewSignal(false),
		workspaceWidth:  ui.NewSignal(float32(430)),
		mainWidth:       ui.NewSignal(float32(0)),
		resizing:        ui.NewSignal(""),
		minimized:       ui.NewSignal(false),
		floating:        ui.NewSignal(true),
		floatingPreview: ui.NewSignal(true),

		canvasTool:    ui.NewSignal("select"),
		canvasMode:    ui.NewSignal("design"),
		canvasZoom:    ui.NewSignal(float32(1)),
		canvasPanX:    ui.NewSignal(float32(0)),
		canvasPanY:    ui.NewSignal(float32(0)),
		canvasSel:     ui.NewSignal(""),
		canvasEdit:    ui.NewSignal(""),
		canvasDrag:    ui.NewSignal(""),
		canvasPanning: ui.NewSignal(false),
		canvasPulse:   ui.NewSignal(""),
		canvasTitle:   ui.NewSignal(""),
		canvasRev:     ui.NewSignal(0),
		canvasHistRev: ui.NewSignal(0),
		versionsOpen:  ui.NewSignal(false),

		hubOpen:      ui.NewSignal(false),
		settingsOpen: ui.NewSignal(false),
		settingsTab:  ui.NewSignal("appearance"),
		removal:      ui.NewSignal(removalTarget{}),
		commandOpen:  ui.NewSignal(false),
		modelOpen:    ui.NewSignal(false),

		toastRev:    ui.NewSignal(0),
		imageViewer: ui.NewSignal[*imageGallery](nil),
		editMessage: ui.NewSignal(""),
		editTarget:  ui.NewSignal(editTarget{}),
		edits:       make(map[string]*messageEdit),
	}
	a.phone = newPhonePane()
	a.voice = newVoicePane()
	a.onboarding = ui.NewSignal[*setupGuide](nil)
	a.discoverSetup = discoverWorkspaces
	a.designs = newDesignSession(a)
	a.pickDirectory = a.nativeProjectFolder
	a.openPath = mygo.Shell.OpenPath
	a.workspaceApps = desktopWorkspaceLaunchers(a.openPath)
	a.showItemInFolder = mygo.Shell.ShowItemInFolder
	return a
}

// SetWindow gives the app the window its title bar drives.
func (a *App) SetWindow(w *mygo.Window) { a.win = w }

// SetFloating tells the app whether the window floats or fills the screen.
func (a *App) SetFloating(v bool) { a.floating.Set(v) }

// The lists change as a whole, so each has a revision every read follows.

func (a *App) agentList() []data.Agent { return a.agents }
func (a *App) projectList() []data.Project {
	a.projRev.Get()
	var visible []data.Project
	for _, p := range a.projects {
		if !p.Hidden {
			visible = append(visible, p)
		}
	}
	return visible
}

func (a *App) convList() []data.Conversation     { a.convRev.Get(); return a.convs }
func (a *App) attachmentList() []data.Attachment { a.attachRev.Get(); return a.attachments }
func (a *App) toastList() []data.Toast           { a.toastRev.Get(); return a.toasts }

func (a *App) bump(rev *ui.Signal[int]) { rev.Update(func(n int) int { return n + 1 }) }

// Agent returns the agent of an id, or nil.
func (a *App) agent(id string) *data.Agent {
	for i := range a.agents {
		if a.agents[i].ID == id {
			return &a.agents[i]
		}
	}
	return nil
}

// activeConversation returns the conversation on screen, or nil for a draft.
func (a *App) activeConversation() *data.Conversation {
	a.convRev.Get()
	id := a.activeConv.Get()
	if id == "" {
		return nil
	}
	for i := range a.convs {
		if a.convs[i].ID == id {
			return &a.convs[i]
		}
	}
	return nil
}

func (a *App) activeProjectID() string {
	if c := a.activeConversation(); c != nil {
		return c.ProjectID
	}
	return a.draftProject.Get()
}
func (a *App) activeProject() data.Project { return a.projectByID(a.activeProjectID()) }
func (a *App) currentAgent() *data.Agent {
	if c := a.activeConversation(); c != nil {
		return a.agent(c.AgentID)
	}
	return a.agent(a.draftAgent.Get())
}

func (a *App) canvasItems() []data.CanvasItem {
	a.canvasRev.Get()
	if c := a.activeConversation(); c != nil {
		return c.CanvasItems
	}
	return a.draftCanvas
}

func (a *App) canvasStrokes() []data.CanvasStroke {
	a.canvasRev.Get()
	if c := a.activeConversation(); c != nil {
		return c.CanvasStrokes
	}
	return a.draftStrokes
}

func (a *App) diffs() []data.DiffFile {
	if c := a.activeConversation(); c != nil {
		return c.Diffs
	}
	return nil
}

func (a *App) rpcLog() []data.RpcPacket {
	if c := a.activeConversation(); c != nil {
		return c.RpcLog
	}
	return nil
}

// View is what the window shows. The whole interface is made anew when
// the appearance changes, as the colours of hover and pressed states are
// constants.
func (a *App) View() {
	c := ui.Current()
	a.post = c.Post
	if a.phone.ready {
		c.Post(func() {
			if !a.closed {
				a.bindPhone(c)
			}
		})
	}
	a.phone.watch()
	a.watchPreferences(c)
	a.designs.watch(c)
	a.watchReadConversation(c)
	a.startAgentSync()
	vibrant := c.Vibrancy()
	ui.Effect(func() {
		ap := a.appearance.Get()
		if a.win != nil {
			if ap.Material == design.MaterialMica {
				a.win.SetVibrancy(mygo.VibrancyMica)
			} else {
				a.win.SetVibrancy(mygo.VibrancyNone)
			}
		}
	})
	ui.DynamicOn(a.appearance.Get, func(ap design.Appearance) {
		t := design.Derive(ap)
		background := func() s.Color {
			if ap.Material == design.MaterialMica && vibrant.Get() {
				return s.Transparent
			}
			return t.Shell
		}
		c.Root().Style(s.Background(background))
		ui.Themed(func() *ui.Theme {
			theme := design.Theme(t)
			if ap.Material == design.MaterialMica && vibrant.Get() {
				theme.Background = s.Transparent
			}
			return theme
		}).Style(
			s.Width(s.Fill), s.Height(s.Fill),
			s.Background(background),
			s.Font(t.UIFont), s.FontSize(t.BaseFontSize()),
			s.TextColor(t.TextPrimary),
		).Children(func() {
			ui.Show(func() bool {
				return ap.Material == design.MaterialMica && vibrant.Get()
			}, func() {
				micaFrameTint(t)
				micaGlowLayer(t)
			})
			ui.Show(a.starting.Get, func() { startupView(t) }, func() {
				ui.DynamicOn(a.onboarding.Get, func(g *setupGuide) {
					if g == nil {
						a.shell(t, ap)
					} else {
						g.view(t)
					}
				})
			})
		})
	})
}

// micaFrameTint lightens the Mica surface visible through the custom frame.
func micaFrameTint(t design.Tokens) {
	color := s.RGBA(t.Shell.R, t.Shell.G, t.Shell.B, 0.88)
	if t.IsDark {
		color = s.RGBA(t.Shell.R, t.Shell.G, t.Shell.B, 0.58)
	}
	ui.Box().Style(
		s.Position(s.Absolute), s.Top(0), s.Left(0),
		s.Width(s.Fill), s.Height(s.Fill),
		s.Background(color),
	)
}

// micaGlowLayer paints the two accent glows from the preview over the
// Windows Mica surface, while leaving the native backdrop visible.
func micaGlowLayer(t design.Tokens) {
	ui.Box().Style(
		s.Position(s.Absolute), s.Top(0), s.Left(0),
		s.Width(s.Fill), s.Height(s.Fill),
		ui.GradientFill(ui.RadialGradient{
			Center: ui.Point{X: 0.12, Y: 0.08},
			Stops:  []ui.GradientStop{{Color: t.MicaGlow1, At: 0}, {Color: s.Transparent, At: 1}},
		}),
	)
	ui.Box().Style(
		s.Position(s.Absolute), s.Top(0), s.Left(0),
		s.Width(s.Fill), s.Height(s.Fill),
		ui.GradientFill(ui.RadialGradient{
			Center: ui.Point{X: 0.88, Y: 0.92},
			Stops:  []ui.GradientStop{{Color: t.MicaGlow2, At: 0}, {Color: s.Transparent, At: 1}},
		}),
	)
}

// shell is the window: the title bar over the three panes.
func (a *App) shell(t design.Tokens, ap design.Appearance) {
	ui.Shortcut(ui.Ctrl, ui.KeyK, func() { a.commandOpen.Set(true) })
	ui.Shortcut(ui.Ctrl, ui.KeyComma, func() { a.settingsOpen.Set(true) })
	ui.Shortcut(ui.Ctrl, ui.KeyN, func() { a.startNewSession(a.activeProjectID()) })
	ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyA, func() {
		if !a.usageOpen.Peek() && a.extensionTab.Peek() == "" {
			a.archiveConversation(a.activeConv.Peek(), true)
		}
	})
	ui.Shortcut(ui.Ctrl, ui.KeyBackslash, func() { a.leftOpen.Update(func(v bool) bool { return !v }) })
	ui.Shortcut(ui.Ctrl, ui.KeyPeriod, a.toggleWorkspace)

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		a.titleBar(t)

		ui.Row().Style(
			s.Grow(1), s.MinHeight(0),
			s.Align(s.Stretch),
			s.Padding(3, design.PaneGap, design.PaneGap, design.PaneGap),
		).Children(func() {
			a.leftPane(t)
			a.sideHandle(t)
			a.mainPane(t)
		})
	})

	a.toastLayer(t)
	a.overlays(t)
	a.designs.mcpDialog(t)
	a.designs.createDialog(t)
	a.imageViewerDialog(t)
	a.phoneDialogs(t)
	_ = ap
}

// leftPane is the project tree; its width springs between nothing and
// what the user dragged it to.
func (a *App) leftPane(t design.Tokens) {
	ui.Box().Style(
		s.Width(func() s.Length {
			if a.leftOpen.Get() {
				return s.Px(a.leftWidth.Get())
			}
			return s.Px(0)
		}),
		s.Height(s.Fill),
		s.NoShrink(true),
		s.Overflow(s.Clip),
		ui.Animate(&ui.Transition{Size: true, Animation: bouncy}),
	).Children(func() {
		ui.Box().Style(s.Width(func() s.Length { return s.Px(a.leftWidth.Get()) }), s.Height(s.Fill)).Children(func() {
			a.sidebar(t)
		})
	})
}

// mainPane is the fused surface the chat and the workspace share.
func (a *App) mainPane(t design.Tokens) {
	var main ui.Element
	ui.Box().Ref(&main).Style(
		s.Grow(1), s.MinWidth(0), s.Height(s.Fill),
		s.Direction(s.Horizontal), s.Align(s.Stretch),
		s.Background(t.PaneMain),
		s.Radius(design.RadiusPane),
		s.Shadow(t.ShadowPane),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.DynamicOn(a.extensionTab.Get, func(tab string) {
			if tab == overviewTab {
				a.overviewPage(t)
				return
			}
			if tab == designTab {
				a.designs.page(t)
				return
			}
			if tab != "" {
				a.extensionPage(t, tab)
				return
			}
			ui.Show(a.usageOpen.Get, func() { a.usagePage(t) }, func() {
				a.chatPane(t)
				a.chatHandle(t)
				a.workspacePane(t)
			})
		})
	})

	// The chat column animates between its own width and the whole pane,
	// which it needs to know in DIPs.
	ui.Watch(func() ui.Size { return main.Size().Get() }, func(v, prev ui.Size) {
		if v.Width != prev.Width {
			a.mainWidth.Set(v.Width)
		}
	})
}

// chatPane is the flexible conversation column. It absorbs the space left
// after the project tree and the user's chosen workspace width.
func (a *App) chatPane(t design.Tokens) {
	ui.Box().Style(
		s.Grow(1), s.Basis(s.Px(0)), s.MinWidth(minChatWidth),
		s.Height(s.Fill), s.Overflow(s.Clip),
		ui.Animate(&ui.Transition{Size: true, Animation: chatSpring}),
	).Children(func() {
		a.chat(t)
	})
}

func (a *App) effectiveWorkspaceWidth() float32 {
	w := a.workspaceWidth.Get()
	if m := a.mainWidth.Get(); m > 0 {
		w = min(w, max(minWorkspace, m-minChatWidth-design.PaneGap))
	}
	return w
}

// workspacePane is the tabbed side of the main pane.
func (a *App) workspacePane(t design.Tokens) {
	ui.Show(a.workspaceOpen.Get, func() {
		ui.Box().Style(
			s.Width(func() s.Length { return s.Px(a.effectiveWorkspaceWidth() - workspaceInset) }),
			s.MinWidth(minWorkspace-workspaceInset), s.NoShrink(true), s.Height(s.Fill),
			s.Enter(s.Opacity(0)),
			s.Exit(s.Opacity(0)),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 220 * time.Millisecond}}),
		).Children(func() {
			a.workspace(t)
		})
	})
}

// sideHandle and chatHandle are the invisible gaps that resize a pane:
// a short pill shows in them while the pointer rests or drags.
func (a *App) sideHandle(t design.Tokens) {
	ui.Show(a.leftOpen.Get, func() {
		a.resizeHandle(t, "调整侧边栏宽度", design.PaneGap, func(dx float32) {
			maxWidth := min(maxSideWidth, max(minSideWidth, a.leftWidth.Peek()+a.mainWidth.Peek()-minMainWidth))
			a.leftWidth.Set(clampF(a.leftWidth.Peek()+dx, minSideWidth, maxWidth))
		})
	})
}

func (a *App) chatHandle(t design.Tokens) {
	ui.Show(a.workspaceOpen.Get, func() {
		a.resizeHandle(t, "调整工作区宽度", design.PaneGap+workspaceInset, func(dx float32) {
			maxWidth := max(minWorkspace, a.mainWidth.Peek()-minChatWidth-design.PaneGap)
			a.workspaceWidth.Set(clampF(a.effectiveWorkspaceWidth()-dx, minWorkspace, maxWidth))
		})
	})
}

func (a *App) resizeHandle(t design.Tokens, which string, width float32, move func(dx float32)) {
	var at float32
	var dragging bool
	ui.Box().Group().Label(which).Style(
		s.Width(width), s.Height(s.Fill), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorResizeEW),
	).OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			dragging, at = true, ev.Window.X
			a.resizing.Set(which)
		case ui.PointerMove:
			if dragging && ev.Button == 0 {
				move(ev.Window.X - at)
				at = ev.Window.X
			}
		case ui.PointerRelease, ui.PointerCancel:
			dragging = false
			a.resizing.Set("")
		}
	}).Children(func() {
		// The pill is 3 by 36 DIPs, in the middle of the gap.
		ui.Box().Style(
			s.Width(3), s.Height(36),
			s.Radius(2),
			s.Background(func() s.Color {
				if a.resizing.Get() == which {
					return t.Accent
				}
				return t.TextMuted
			}),
			s.Opacity(0),
			s.GroupHover(s.Opacity(1)),
			s.When(func() bool { return a.resizing.Get() == which }, s.Opacity(1)),
			ui.Animate(&ui.Transition{Animation: ui.Smooth}),
		)
	})
}

func clampF(v, lo, hi float32) float32 { return max(lo, min(v, hi)) }

// Folding the pane leaves the current project's tabs and shell intact.
func (a *App) toggleWorkspace() {
	if a.usageOpen.Peek() || a.extensionTab.Peek() != "" {
		return
	}
	a.workspaceOpen.Update(func(open bool) bool { return !open })
}
