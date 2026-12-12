// Package icons holds the icon set of MYade: the lucide glyphs of the
// interface, the marks of the agents it can drive and the MYade emblem.
package icons

import (
	"embed"
	"path"

	"github.com/egoist/mygo/ui"
)

//go:embed svg/*.svg
var files embed.FS

func load(name string) *ui.SVG {
	data, err := files.ReadFile(path.Join("svg", name+".svg"))
	if err != nil {
		panic("icons: " + err.Error())
	}
	return ui.MustParseSVG(data)
}

var (
	AlertCircle         = load("alert-circle")
	ArrowDownLeft       = load("arrow-down-left")
	ArrowLeft           = load("arrow-left")
	ArrowRight          = load("arrow-right")
	ArrowUp             = load("arrow-up")
	ArrowUpRight        = load("arrow-up-right")
	Braces              = load("braces")
	Bug                 = load("bug")
	Check               = load("check")
	CheckCircle2        = load("check-circle-2")
	ChevronDown         = load("chevron-down")
	ChevronRight        = load("chevron-right")
	Copy                = load("copy")
	CornerDownLeft      = load("corner-down-left")
	Download            = load("download")
	Eraser              = load("eraser")
	ExternalLink        = load("external-link")
	Eye                 = load("eye")
	Archive             = load("archive")
	FileCode2           = load("file-code-2")
	FileJson            = load("file-json")
	FileText            = load("file-text")
	Folder              = load("folder")
	FolderOpen          = load("folder-open")
	FolderPlus          = load("folder-plus")
	Frame               = load("frame")
	GitBranch           = load("git-branch")
	GitCommitHorizontal = load("git-commit-horizontal")
	Globe               = load("globe")
	Hand                = load("hand")
	HelpCircle          = load("help-circle")
	History             = load("history")
	Info                = load("info")
	Keyboard            = load("keyboard")
	Layers              = load("layers")
	Layout              = load("layout")
	Loader2             = load("loader-2")
	Lock                = load("lock")
	Minus               = load("minus")
	Monitor             = load("monitor")
	MousePointer2       = load("mouse-pointer-2")
	MousePointerClick   = load("mouse-pointer-click")
	Palette             = load("palette")
	PanelLeft           = load("panel-left")
	PanelRight          = load("panel-right")
	Paperclip           = load("paperclip")
	PenTool             = load("pen-tool")
	Pencil              = load("pencil")
	Plus                = load("plus")
	Radar               = load("radar")
	Radio               = load("radio")
	Redo2               = load("redo-2")
	RefreshCw           = load("refresh-cw")
	RotateCcw           = load("rotate-ccw")
	RotateCw            = load("rotate-cw")
	Search              = load("search")
	Settings            = load("settings")
	ShieldCheck         = load("shield-check")
	Shuffle             = load("shuffle")
	Sliders             = load("sliders")
	Smartphone          = load("smartphone")
	Sparkles            = load("sparkles")
	Square              = load("square")
	SquareTerminal      = load("square-terminal")
	StickyNote          = load("sticky-note")
	Tablet              = load("tablet")
	Terminal            = load("terminal")
	Trash2              = load("trash-2")
	Undo2               = load("undo-2")
	Wand2               = load("wand-2")
	X                   = load("x")
)

// The window controls are drawn in the caption bar, not taken from lucide.

var (
	Minimize = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" fill="none" stroke="currentColor" stroke-width="1" stroke-linecap="round"><path d="M0.5 5H9.5"/></svg>`))
	Maximize = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" fill="none" stroke="currentColor" stroke-width="1" stroke-linejoin="round"><rect x="1" y="1" width="8" height="8" rx="1"/></svg>`))
	Restore = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" fill="none" stroke="currentColor" stroke-width="1" stroke-linejoin="round"><path d="M3 1.5H8.5V7"/><rect x="1.5" y="3" width="5.5" height="5.5" rx="1"/></svg>`))
	Close = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" fill="none" stroke="currentColor" stroke-width="1" stroke-linecap="round"><path d="M1.2 1.2L8.8 8.8M8.8 1.2L1.2 8.8"/></svg>`))
)

// Emblem is the MYade mark: a hangar arch cradling a spark, drawn in the
// color of the text it sits on.
var Emblem = ui.MustParseSVG([]byte(
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 28 28" fill="none" stroke="currentColor" stroke-linecap="round">` +
		`<path d="M7.2 19.2V13.8C7.2 9.95 10.25 7.2 14 7.2C17.75 7.2 20.8 9.95 20.8 13.8V19.2" stroke-width="2.4"/>` +
		`<path d="M10.8 19.2V15.4C10.8 13.65 12.22 12.25 14 12.25C15.78 12.25 17.2 13.65 17.2 15.4V19.2" stroke-opacity="0.6" stroke-width="2"/>` +
		`<circle cx="14" cy="18.2" r="1.75" fill="currentColor" stroke="none"/>` +
		`</svg>`))

// AgentKey names the mark of an agent.
type AgentKey string

const (
	AgentClaude      AgentKey = "claude"
	AgentCodex       AgentKey = "codex"
	AgentPi          AgentKey = "pi"
	AgentOpenCode    AgentKey = "opencode"
	AgentAntigravity AgentKey = "antigravity"
	AgentKiro        AgentKey = "kiro"
	AgentGemini      AgentKey = "gemini"
	AgentCustom      AgentKey = "custom"
)

var agentGlyphs = map[AgentKey]*ui.SVG{
	AgentAntigravity: ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round">` +
			`<path d="M3 17C8 17 8.5 5 12 5S16 17 21 17M9 18Q12 14 15 18"/>` +
			`</svg>`)),
	AgentClaude: ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-linecap="round">` +
			`<path d="M12 3.2V20.8M3.2 12H20.8M5.8 5.8L18.2 18.2M18.2 5.8L5.8 18.2" stroke-width="2.5"/>` +
			`<circle cx="12" cy="12" r="2.2" fill="currentColor" stroke="none"/>` +
			`</svg>`)),
	AgentCodex: ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round">` +
			`<path d="M12 3.4L19.4 7.7V16.3L12 20.6L4.6 16.3V7.7L12 3.4Z" stroke-width="2.25"/>` +
			`<path d="M9.5 10L12.2 12L9.5 14M13.2 14.2H15.6" stroke-width="2.1"/>` +
			`</svg>`)),
	AgentPi: ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-linecap="round">` +
			`<path d="M5 7.6C6.4 6.6 8 6.4 10 6.4H19" stroke-width="2.5"/>` +
			`<path d="M9.6 6.6L8.2 17.8M14.8 6.6V15.4C14.8 17 15.8 17.8 17.4 17.4" stroke-width="2.5"/>` +
			`</svg>`)),
	AgentOpenCode: ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-linecap="round">` +
			`<path d="M9.5 5.5H6.2C5.5 5.5 5 6 5 6.7V17.3C5 18 5.5 18.5 6.2 18.5H9.5" stroke-width="2.4"/>` +
			`<path d="M14.5 5.5H17.8C18.5 5.5 19 6 19 6.7V17.3C19 18 18.5 18.5 17.8 18.5H14.5" stroke-width="2.4"/>` +
			`<rect x="10.1" y="10.1" width="3.8" height="3.8" rx="1" fill="currentColor" stroke="none"/>` +
			`</svg>`)),
	AgentKiro: ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-linejoin="round">` +
			`<path d="M7 18.5V10.8C7 7.6 9.2 5.2 12.2 5.2C15.2 5.2 17.4 7.6 17.4 10.8V18.5L14.5 16.5L12.2 18.5L9.9 16.5L7 18.5Z" stroke-width="2.2"/>` +
			`<circle cx="10.6" cy="11.2" r="1.2" fill="currentColor" stroke="none"/>` +
			`<circle cx="14" cy="11.2" r="1.2" fill="currentColor" stroke="none"/>` +
			`</svg>`)),
	AgentGemini: ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none">` +
			`<path d="M12 3C12.8 8.2 15.8 11.2 21 12C15.8 12.8 12.8 15.8 12 21C11.2 15.8 8.2 12.8 3 12C8.2 11.2 11.2 8.2 12 3Z" fill="currentColor"/>` +
			`</svg>`)),
	AgentCustom: ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-linecap="round">` +
			`<circle cx="7" cy="12" r="2.8" stroke-width="2.2"/>` +
			`<circle cx="17" cy="7.5" r="2.5" stroke-width="2.1"/>` +
			`<circle cx="17" cy="16.5" r="2.5" stroke-width="2.1"/>` +
			`<path d="M9.6 10.8L14.6 8.5M9.6 13.2L14.6 15.5" stroke-width="2"/>` +
			`</svg>`)),
}

// Agent returns the mark of an agent; unknown keys get the custom one.
func Agent(k AgentKey) *ui.SVG {
	if g, ok := agentGlyphs[k]; ok {
		return g
	}
	return agentGlyphs[AgentCustom]
}
