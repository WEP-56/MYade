export type ProtocolType = 'ACP' | 'JSON-RPC 2.0' | 'RPC-WS';
export type TransportType = 'stdio' | 'WebSocket' | 'Named Pipe';
export type AgentIconKey = 'claude' | 'codex' | 'pi' | 'opencode' | 'kiro' | 'gemini' | 'custom';
export type AgentStatus = 'ready' | 'sleeping' | 'unauth' | 'offline';
export type PermissionMode = 'supervised' | 'auto' | 'plan';

export interface LocalAgent {
  id: string;
  name: string;
  shortName: string;
  iconKey: AgentIconKey;
  color: string;
  protocol: ProtocolType;
  transport: TransportType;
  version: string;
  binaryPath: string;
  launchArgs: string;
  defaultModel: string;
  latencyMs: number;
  status: AgentStatus;
  enabled: boolean;
  capabilities: string[];
  tagline: string;
}

export interface ToolStep {
  id: string;
  kind: 'read' | 'edit' | 'canvas' | 'shell' | 'search';
  label: string;
  detail: string;
  durationMs: number;
  status: 'done' | 'running';
}

export interface PermissionRequest {
  id: string;
  title: string;
  command: string;
  reason: string;
  status: 'pending' | 'approved' | 'rejected';
}

export type AttachmentKind = 'canvas' | 'file' | 'element' | 'terminal';

export interface MessageAttachment {
  id: string;
  kind: AttachmentKind;
  label: string;
  meta: string;
}

export interface ChatMessage {
  id: string;
  role: 'user' | 'agent' | 'system';
  agentId?: string;
  content: string;
  timestamp: string;
  toolSteps?: ToolStep[];
  permission?: PermissionRequest;
  attachments?: MessageAttachment[];
  canvasBadge?: {
    label: string;
    nodeCount: number;
  };
}

export type CanvasItemKind = 'ui-card' | 'note' | 'palette' | 'callout';

export interface CanvasItem {
  id: string;
  kind: CanvasItemKind;
  x: number;
  y: number;
  w: number;
  title: string;
  subtitle?: string;
  color: string;
  accent?: string;
  tag?: string;
  swatches?: string[];
}

export interface CanvasStroke {
  id: string;
  points: { x: number; y: number }[];
  color: string;
  width: number;
}

export interface DiffLine {
  type: 'ctx' | 'add' | 'del';
  code: string;
}

export interface DiffFile {
  id: string;
  path: string;
  added: number;
  removed: number;
  status: 'modified' | 'applied' | 'reverted';
  lines: DiffLine[];
}

export interface RpcPacket {
  id: string;
  time: string;
  direction: 'out' | 'in';
  agentId: string;
  protocol: ProtocolType;
  method: string;
  latencyMs?: number;
  payload: Record<string, unknown>;
}

export interface Conversation {
  id: string;
  projectId: string;
  title: string;
  agentId: string;
  isRunning?: boolean;
  pinned?: boolean;
  updatedAt: string;
  messages: ChatMessage[];
  canvasItems: CanvasItem[];
  canvasStrokes: CanvasStroke[];
  diffs: DiffFile[];
  rpcLog: RpcPacket[];
}

export interface ProjectFolder {
  id: string;
  name: string;
  path: string;
  color: string;
  defaultAgentId: string;
  expanded: boolean;
  /** Optional nested sub-folder label for multi-level tree richness */
  parentId?: string;
}

export type ThemePresetId =
  | 'mica-light'
  | 'warm-paper'
  | 'sky-mist'
  | 'slate-dark'
  | 'obsidian-dark'
  | 'deep-ocean';
export type ShellMaterial = 'mica' | 'solid' | 'dots';
export type FontScalePreset = 'compact' | 'normal' | 'relaxed';
export type MonoFontPreset = 'jetbrains' | 'cascadia' | 'consolas';

/** Workspace tabs fused into the main pane (browser / design / files / git / terminal) */
export type WorkspaceTabKind = 'browser' | 'design' | 'files' | 'git' | 'terminal';

export interface FileNode {
  id: string;
  name: string;
  path: string;
  kind: 'file' | 'folder';
  language?: 'tsx' | 'ts' | 'css' | 'json' | 'md' | 'rs' | 'toml';
  content?: string;
  children?: FileNode[];
}

export interface TerminalLine {
  id: string;
  kind: 'cmd' | 'out' | 'ok' | 'err' | 'info' | 'dim';
  text: string;
}

export interface AppearanceConfig {
  theme: ThemePresetId;
  accent: string;
  ambientTint: number; // 0 .. 100 (%)
  material: ShellMaterial;
  fontScale: FontScalePreset;
  monoFont: MonoFontPreset;
  floatingWindow: boolean;
}

export interface ExtensionSettings {
  canvasBridge: boolean;
  autoAttachSelection: boolean;
  rpcTimeoutMs: number;
  defaultPermission: PermissionMode;
  autoScanOnLaunch: boolean;
  minimizeToTray: boolean;
}

export interface ToastItem {
  id: string;
  text: string;
  tone?: 'neutral' | 'success' | 'accent' | 'warn';
}
