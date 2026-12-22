// Package data holds MYade's frontend models.
package data

import "myade/internal/icons"

type Protocol string

const (
	ProtocolACP     Protocol = "ACP"
	ProtocolJSONRPC Protocol = "JSON-RPC 2.0"
	ProtocolRPCWeb  Protocol = "RPC-WS"
)

type Transport string

const (
	TransportStdio     Transport = "stdio"
	TransportWebSocket Transport = "WebSocket"
	TransportPipe      Transport = "Named Pipe"
)

type AgentStatus string

const (
	StatusReady    AgentStatus = "ready"
	StatusSleeping AgentStatus = "sleeping"
	StatusUnauth   AgentStatus = "unauth"
	StatusOffline  AgentStatus = "offline"
)

type PermissionMode string

const (
	PermissionSupervised  PermissionMode = "supervised"
	PermissionAuto        PermissionMode = "auto"
	PermissionReview      PermissionMode = "review"
	PermissionPlan        PermissionMode = "plan"
	PermissionAcceptEdits PermissionMode = "accept-edits"
	PermissionPlanFirst   PermissionMode = "plan-first"
)

type Agent struct {
	ID           string
	Name         string
	ShortName    string
	Icon         icons.AgentKey
	Color        string
	Protocol     Protocol
	Transport    Transport
	Version      string
	BinaryPath   string
	LaunchArgs   string
	DefaultModel string
	LatencyMs    int
	Status       AgentStatus
	Enabled      bool
	Capabilities []string
	Tagline      string
}

type ToolStep struct {
	ID         string
	Kind       string // read | edit | canvas | shell | search
	Label      string
	Detail     string
	DurationMs int
	Status     string // done | running
}

type PermissionRequest struct {
	ID      string
	Title   string
	Command string
	Reason  string
	Status  string // pending | approved | rejected
}

type Attachment struct {
	Restored bool `json:"-"` // Restoring a draft must not automatically decode a local image.
	ID       string
	Kind     string // canvas | file | image | video (output) | reference (workspace path only) | element | terminal
	Size     int64  `json:",omitempty"`
	MIME     string `json:",omitempty"`
	Path     string
	Label    string
	Meta     string
}

type CanvasBadge struct {
	Label     string
	NodeCount int
}

type Message struct {
	ID          string
	Role        string // user | agent | system
	AgentID     string
	HandoffFrom string `json:",omitempty"`
	RetryOf     string `json:",omitempty"`
	Unsent      bool   `json:",omitempty"`
	Content     string
	Timestamp   string
	ToolSteps   []ToolStep
	Permission  *PermissionRequest
	Attachments []Attachment
	CanvasBadge *CanvasBadge
	Turn        *Turn `json:"Turn,omitempty"`
}

type CanvasItem struct {
	ID       string
	Kind     string // ui-card | note | palette | callout
	X, Y, W  float32
	Title    string
	Subtitle string
	Color    string
	Accent   string
	Tag      string
	Swatches []string
}

type StrokePoint struct{ X, Y float32 }

type CanvasStroke struct {
	ID     string
	Points []StrokePoint
	Color  string
	Width  float32
}

type DiffLine struct {
	Type string // ctx | add | del
	Code string
}

type DiffFile struct {
	ID      string
	Path    string
	Added   int
	Removed int
	Status  string // modified | applied | reverted
	Lines   []DiffLine
}

type RpcPacket struct {
	ID        string
	Time      string
	Direction string // out | in
	AgentID   string
	Protocol  Protocol
	Method    string
	LatencyMs int
	Payload   string // pretty-printed JSON
}

// NativeBinding identifies the one current native session, not a title or
// provider-wide "last" session. It grants no permissions and contains no MCP config.
type NativeBinding struct {
	Provider, ID, Cwd string
	TurnID            string `json:",omitempty"`
}

type Conversation struct {
	Native         NativeBinding `json:",omitzero"`
	BranchPending  bool          `json:",omitempty"` // explicit local fork/edit awaiting its own session
	Usage          []UsageDay    `json:",omitempty"`
	Model, Effort  string
	PermissionMode PermissionMode
	Archived       bool
	ID             string
	ProjectID      string
	Title          string
	AgentID        string
	IsRunning      bool
	Pinned         bool
	UpdatedAt      string
	Messages       []Message
	CanvasItems    []CanvasItem
	CanvasStrokes  []CanvasStroke
	Diffs          []DiffFile
	RpcLog         []RpcPacket
}

type Project struct {
	ID             string
	Name           string
	Path           string
	Color          string
	DefaultAgentID string
	Expanded       bool
	Hidden         bool `json:",omitempty"` // Removed from the workspace list; history stays linked.
}

type FileNode struct {
	ID       string
	Name     string
	Path     string
	Kind     string // file | folder
	Language string
	Content  string
	Children []FileNode
}

type TerminalLine struct {
	ID   string
	Kind string // cmd | out | ok | err | info | dim
	Text string
}

type Toast struct {
	ID   string
	Text string
	Tone string // neutral | success | accent | warn
}

type Extensions struct {
	IntelligentUI       bool // native UI only; independent of subagent permission
	BuiltInMCP          bool // separately enabled; each child still requires per-task approval
	CanvasBridge        bool
	AutoAttachSelection bool
	RPCTimeoutMs        int
	DefaultPermission   PermissionMode
	AutoScanOnLaunch    bool
	MinimizeToTray      bool
}

// Agents are the choices exposed by the offline session prototype, not installation results.
var Agents = []Agent{
	{ID: "codex", Name: "Codex", ShortName: "Codex", Icon: icons.AgentCodex, Color: "#10a37f", Protocol: ProtocolJSONRPC, Transport: TransportStdio, Enabled: true},
	{ID: "claude-code", Name: "Claude Code", ShortName: "Claude", Icon: icons.AgentClaude, Color: "#d97757", Protocol: "Claude Agent SDK", Transport: TransportStdio, Enabled: true},
	{ID: "pi", Name: "Pi", ShortName: "Pi", Icon: icons.AgentPi, Color: "#64748b", Protocol: "Pi RPC", Transport: TransportStdio, Enabled: true},
	{ID: "opencode", Name: "OpenCode", ShortName: "OpenCode", Icon: icons.AgentOpenCode, Color: "#64748b", Protocol: "OpenCode v2", Transport: "HTTP + SSE", Enabled: true},
	{ID: "antigravity", Name: "Antigravity", ShortName: "Antigravity", Icon: icons.AgentAntigravity, Color: "#4285f4", Protocol: "ACP", Transport: TransportStdio, Enabled: true},
}

var DefaultExtensions = Extensions{
	CanvasBridge: true, AutoAttachSelection: true, RPCTimeoutMs: 15000, IntelligentUI: true,
	DefaultPermission: PermissionSupervised, AutoScanOnLaunch: true, MinimizeToTray: true,
}

var CloseWindowToasts = []string{
	"别点啦，这是网页预览，点了我也舍不得走。",
	"已假装关闭了 0.01 秒，是不是很有仪式感？",
	"真想收起来的话，可以试试左边的「—」最小化哦。",
}
