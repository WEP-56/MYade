import { useState, useEffect, useRef, useCallback } from 'react';
import { MotionConfig, motion, AnimatePresence } from 'framer-motion';
import type {
  AppearanceConfig,
  CanvasItem,
  CanvasStroke,
  ChatMessage,
  Conversation,
  DiffFile,
  ExtensionSettings,
  LocalAgent,
  MessageAttachment,
  PermissionMode,
  ProjectFolder,
  RpcPacket,
  TerminalLine,
  ToastItem,
  WorkspaceTabKind,
} from './types';
import {
  applyAppearanceToRoot,
  BOUNCY_SPRING,
  DEFAULT_APPEARANCE,
  THEME_PALETTES,
} from './data/themes';
import {
  CLOSE_WINDOW_TOASTS,
  DEFAULT_EXTENSIONS,
  DISCOVERABLE_AGENTS,
  INITIAL_AGENTS,
  INITIAL_CONVERSATIONS,
  INITIAL_PROJECTS,
  INITIAL_TERMINAL_LINES,
  getProjectTree,
} from './data/mockData';
import { TitleBar } from './components/TitleBar';
import { Sidebar } from './components/Sidebar';
import { CenterWorkspace } from './components/CenterWorkspace';
import { WorkspacePanel } from './components/workspace/WorkspacePanel';
import { AgentHubModal } from './components/AgentHubModal';
import { SettingsModal, type SettingsTabId } from './components/SettingsModal';
import { CommandPalette } from './components/CommandPalette';
import { ToastContainer } from './components/ToastContainer';
import { ConfirmDialog } from './components/ui/Tactile';
import { HangarLogo } from './components/AgentIcons';

const STORAGE_KEY = 'hangar_ade_appearance_v2';
const PROJECT_COLORS = ['#3b6ef6', '#d97757', '#10a37f', '#6e56cf', '#d44d7a', '#0d9488'];
const PANE_GAP = 7;
const MIN_CHAT_WIDTH = 300;
const MIN_WORKSPACE_WIDTH = 380;
const DEFAULT_WORKSPACE_TABS: WorkspaceTabKind[] = ['browser', 'files', 'design'];

const KNOWN_BRANCHES: Record<string, string> = {
  'conv-login-card': 'feat/login-shadow',
  'conv-router-lazy': 'perf/lazy-routes',
  'conv-theme-check': 'feat/dark-scale',
  'conv-tray-hotkey': 'feat/tray-hotkey',
  'conv-snap-anim': 'feat/titlebar-drag',
  'conv-sse-timeout': 'fix/sse-keepalive',
};

function nowTime() {
  const d = new Date();
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
}

function nowTimeSec() {
  const d = new Date();
  return `${nowTime()}:${String(d.getSeconds()).padStart(2, '0')}`;
}

let terminalSeq = 0;
function termLine(kind: TerminalLine['kind'], text: string): TerminalLine {
  return { id: `tl-app-${Date.now()}-${terminalSeq++}`, kind, text };
}

function defaultTerminalLines(projectId: string): TerminalLine[] {
  return (
    INITIAL_TERMINAL_LINES[projectId] ?? [
      { id: 't-0', kind: 'dim', text: 'Windows PowerShell · Hangar 内置终端 · cwd 跟随当前项目' },
    ]
  );
}

function loadInitialAppearance(): AppearanceConfig {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return DEFAULT_APPEARANCE;
    const parsed = JSON.parse(raw) as Partial<AppearanceConfig>;
    return {
      theme: parsed.theme && THEME_PALETTES[parsed.theme] ? parsed.theme : DEFAULT_APPEARANCE.theme,
      accent: typeof parsed.accent === 'string' ? parsed.accent : DEFAULT_APPEARANCE.accent,
      ambientTint:
        typeof parsed.ambientTint === 'number' ? parsed.ambientTint : DEFAULT_APPEARANCE.ambientTint,
      material: parsed.material ?? DEFAULT_APPEARANCE.material,
      fontScale: parsed.fontScale ?? DEFAULT_APPEARANCE.fontScale,
      monoFont: parsed.monoFont ?? DEFAULT_APPEARANCE.monoFont,
      floatingWindow:
        typeof parsed.floatingWindow === 'boolean'
          ? parsed.floatingWindow
          : DEFAULT_APPEARANCE.floatingWindow,
    };
  } catch {
    return DEFAULT_APPEARANCE;
  }
}

export function App() {
  const [appearance, setAppearance] = useState<AppearanceConfig>(loadInitialAppearance);
  const [extensions, setExtensions] = useState<ExtensionSettings>(DEFAULT_EXTENSIONS);

  const [agents, setAgents] = useState<LocalAgent[]>(INITIAL_AGENTS);
  const [projects, setProjects] = useState<ProjectFolder[]>(INITIAL_PROJECTS);
  const [conversations, setConversations] = useState<Conversation[]>(INITIAL_CONVERSATIONS);

  const [activeConversationId, setActiveConversationId] = useState<string | null>('conv-login-card');
  const [draftProjectId, setDraftProjectId] = useState<string>('proj-lumina');
  const [draftAgentId, setDraftAgentId] = useState<string>('claude-code');
  const [draftCanvasItems, setDraftCanvasItems] = useState<CanvasItem[]>([]);
  const [draftCanvasStrokes, setDraftCanvasStrokes] = useState<CanvasStroke[]>([]);

  const [permissionMode, setPermissionMode] = useState<PermissionMode>('supervised');
  const [pendingAttachments, setPendingAttachments] = useState<MessageAttachment[]>([]);
  const [thinkingConvId, setThinkingConvId] = useState<string | null>(null);
  const replyTimerRef = useRef<number | null>(null);

  // Layout & Window controls
  const [leftOpen, setLeftOpen] = useState(true);
  const [leftWidth, setLeftWidth] = useState(250);
  const [workspaceOpen, setWorkspaceOpen] = useState(() =>
    typeof window !== 'undefined' ? window.innerWidth >= 1024 : true,
  );
  const [workspaceTabs, setWorkspaceTabs] = useState<WorkspaceTabKind[]>(DEFAULT_WORKSPACE_TABS);
  const [activeWorkspaceTab, setActiveWorkspaceTab] = useState<WorkspaceTabKind>('design');
  const [chatWidth, setChatWidth] = useState(430);
  const [mainWidth, setMainWidth] = useState(0);
  const [resizing, setResizing] = useState<'sidebar' | 'chat' | null>(null);
  const [toggleAnimating, setToggleAnimating] = useState(false);
  const [minimized, setMinimized] = useState(false);
  const [terminalByProject, setTerminalByProject] = useState<Record<string, TerminalLine[]>>({});
  const mainRef = useRef<HTMLElement | null>(null);
  const closeCountRef = useRef(0);
  const toggleTimerRef = useRef<number | null>(null);

  // Modals & notifications
  const [agentHubOpen, setAgentHubOpen] = useState(false);
  const [isScanning, setIsScanning] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [settingsTab, setSettingsTab] = useState<SettingsTabId>('appearance');
  const [commandOpen, setCommandOpen] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<Conversation | null>(null);
  const [toasts, setToasts] = useState<ToastItem[]>([]);

  const palette = THEME_PALETTES[appearance.theme] ?? THEME_PALETTES['mica-light'];

  // Apply CSS tokens dynamically
  useEffect(() => {
    applyAppearanceToRoot(appearance);
    try {
      window.localStorage.setItem(STORAGE_KEY, JSON.stringify(appearance));
    } catch {
      // ignore storage quota errors
    }
  }, [appearance]);

  const pushToast = useCallback((text: string, tone: ToastItem['tone'] = 'neutral') => {
    const id = `toast-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`;
    setToasts((prev) => [...prev.slice(-2), { id, text, tone }]);
    window.setTimeout(() => {
      setToasts((prev) => prev.filter((t) => t.id !== id));
    }, 3100);
  }, []);

  const activeConversation = conversations.find((c) => c.id === activeConversationId) ?? null;
  const activeProjectId = activeConversation?.projectId ?? draftProjectId;
  const activeProject = projects.find((p) => p.id === activeProjectId) ?? projects[0];
  const selectedAgentId = activeConversation?.agentId ?? draftAgentId;
  const currentAgent = agents.find((a) => a.id === selectedAgentId) ?? agents.find((a) => a.enabled);

  const currentCanvasItems = activeConversation ? activeConversation.canvasItems : draftCanvasItems;
  const currentCanvasStrokes = activeConversation ? activeConversation.canvasStrokes : draftCanvasStrokes;
  const currentDiffs = activeConversation ? activeConversation.diffs : [];
  const currentRpcLog = activeConversation ? activeConversation.rpcLog : [];
  const currentBranch = activeConversation ? KNOWN_BRANCHES[activeConversation.id] ?? 'main' : 'main';
  const currentTerminalLines = terminalByProject[activeProjectId] ?? defaultTerminalLines(activeProjectId);

  // Measure the fused main pane so the chat column can animate between px widths
  useEffect(() => {
    const el = mainRef.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver((entries) => {
      for (const entry of entries) setMainWidth(entry.contentRect.width);
    });
    ro.observe(el);
    return () => ro.disconnect();
  }, [minimized]);

  useEffect(() => () => {
    if (toggleTimerRef.current) window.clearTimeout(toggleTimerRef.current);
  }, []);

  // Pane resizing via invisible gap handles
  useEffect(() => {
    if (!resizing) return;
    const onMove = (e: PointerEvent) => {
      if (resizing === 'sidebar') {
        const margin = appearance.floatingWindow ? 20 : 0;
        setLeftWidth(Math.max(206, Math.min(340, e.clientX - margin - 12)));
      } else {
        const rect = mainRef.current?.getBoundingClientRect();
        if (!rect) return;
        const maxChat = Math.max(MIN_CHAT_WIDTH, rect.width - MIN_WORKSPACE_WIDTH);
        setChatWidth(Math.max(MIN_CHAT_WIDTH, Math.min(maxChat, e.clientX - rect.left - PANE_GAP / 2)));
      }
    };
    const onUp = () => setResizing(null);
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
    return () => {
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
    };
  }, [resizing, appearance.floatingWindow]);

  /* ---------------- Workspace tab helpers ---------------- */
  const markToggleAnimating = () => {
    setToggleAnimating(true);
    if (toggleTimerRef.current) window.clearTimeout(toggleTimerRef.current);
    toggleTimerRef.current = window.setTimeout(() => setToggleAnimating(false), 440);
  };

  const openWorkspaceTab = useCallback((kind: WorkspaceTabKind) => {
    setWorkspaceTabs((prev) => (prev.includes(kind) ? prev : [...prev, kind]));
    setActiveWorkspaceTab(kind);
    setWorkspaceOpen((open) => {
      if (!open) {
        setToggleAnimating(true);
        if (toggleTimerRef.current) window.clearTimeout(toggleTimerRef.current);
        toggleTimerRef.current = window.setTimeout(() => setToggleAnimating(false), 440);
      }
      return true;
    });
  }, []);

  const closeWorkspaceTab = (kind: WorkspaceTabKind) => {
    const idx = workspaceTabs.indexOf(kind);
    const next = workspaceTabs.filter((t) => t !== kind);
    setWorkspaceTabs(next);
    if (next.length === 0) {
      markToggleAnimating();
      setWorkspaceOpen(false);
      return;
    }
    if (activeWorkspaceTab === kind) {
      setActiveWorkspaceTab(next[Math.min(Math.max(0, idx - 1), next.length - 1)]);
    }
  };

  const toggleWorkspace = useCallback(() => {
    markToggleAnimating();
    setWorkspaceOpen((open) => {
      if (!open) {
        setWorkspaceTabs((prev) => {
          if (prev.length > 0) return prev;
          setActiveWorkspaceTab('design');
          return ['design'];
        });
      }
      return !open;
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  /* ---------------- Sessions ---------------- */
  const startNewSession = useCallback(
    (projectId: string, preferredAgentId?: string) => {
      const proj = projects.find((p) => p.id === projectId) ?? projects[0];
      setProjects((prev) => prev.map((p) => (p.id === projectId ? { ...p, expanded: true } : p)));
      setDraftProjectId(projectId);
      const enabled = agents.filter((a) => a.enabled);
      const targetAgent =
        preferredAgentId ??
        (enabled.some((a) => a.id === proj?.defaultAgentId) ? proj?.defaultAgentId : enabled[0]?.id) ??
        'claude-code';
      setDraftAgentId(targetAgent);
      setDraftCanvasItems([]);
      setDraftCanvasStrokes([]);
      setPendingAttachments([]);
      setActiveConversationId(null);
    },
    [projects, agents],
  );

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const mod = e.ctrlKey || e.metaKey;
      if (mod && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setCommandOpen((v) => !v);
      } else if (mod && e.key === ',') {
        e.preventDefault();
        setSettingsTab('appearance');
        setSettingsOpen((v) => !v);
      } else if (mod && e.key === '\\') {
        e.preventDefault();
        setLeftOpen((v) => !v);
      } else if (mod && e.key === '.') {
        e.preventDefault();
        toggleWorkspace();
      } else if (mod && e.key.toLowerCase() === 'n') {
        e.preventDefault();
        startNewSession(activeProjectId);
      } else if (e.key === 'Escape') {
        setCommandOpen(false);
        setAgentHubOpen(false);
        setSettingsOpen(false);
        setDeleteTarget(null);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [activeProjectId, startNewSession, toggleWorkspace]);

  /* ---------------- Appearance ---------------- */
  const handleUpdateAppearance = (patch: Partial<AppearanceConfig>, toastText?: string) => {
    setAppearance((prev) => ({ ...prev, ...patch }));
    if (toastText) pushToast(toastText, 'accent');
  };

  const handleResetAppearance = () => {
    setAppearance(DEFAULT_APPEARANCE);
    pushToast('已一键还原出厂外观，假装什么都没发生过～', 'success');
  };

  const handleExportTheme = () => {
    const json = JSON.stringify(appearance, null, 2);
    if (navigator.clipboard) {
      navigator.clipboard.writeText(json).catch(() => {});
    }
    pushToast('主题 JSON 配置已复制到剪贴板，拿去和朋友炫耀吧。', 'success');
  };

  /* ---------------- Agents ---------------- */
  const handleSelectAgent = (agentId: string) => {
    const target = agents.find((a) => a.id === agentId);
    if (!target) return;

    if (!activeConversation) {
      setDraftAgentId(agentId);
      return;
    }

    if (activeConversation.agentId === agentId) return;

    const handoffMsg: ChatMessage = {
      id: `sys-${Date.now()}`,
      role: 'system',
      content: `已交棒给 ${target.name}（${target.protocol} · ${target.transport}）`,
      timestamp: nowTime(),
    };
    const handoffPacket: RpcPacket = {
      id: `rpc-${Date.now()}`,
      time: nowTimeSec(),
      direction: 'out',
      agentId: target.id,
      protocol: target.protocol,
      method: target.protocol === 'ACP' ? 'session/resume' : 'thread/attach',
      latencyMs: target.latencyMs,
      payload: {
        jsonrpc: '2.0',
        method: target.protocol === 'ACP' ? 'session/resume' : 'thread/attach',
        params: { sessionId: activeConversation.id, agent: target.id },
      },
    };

    setConversations((prev) =>
      prev.map((c) =>
        c.id === activeConversation.id
          ? {
              ...c,
              agentId: target.id,
              messages: [...c.messages, handoffMsg],
              rpcLog: [handoffPacket, ...c.rpcLog],
            }
          : c,
      ),
    );
    pushToast(`已无缝交棒给 ${target.name}（${target.protocol}）`, 'accent');
  };

  /* ---------------- Canvas & attachments ---------------- */
  const handleUpdateCanvasItems = (items: CanvasItem[]) => {
    if (!activeConversation) {
      setDraftCanvasItems(items);
      return;
    }
    setConversations((prev) =>
      prev.map((c) => (c.id === activeConversation.id ? { ...c, canvasItems: items } : c)),
    );
  };

  const handleUpdateCanvasStrokes = (strokes: CanvasStroke[]) => {
    if (!activeConversation) {
      setDraftCanvasStrokes(strokes);
      return;
    }
    setConversations((prev) =>
      prev.map((c) => (c.id === activeConversation.id ? { ...c, canvasStrokes: strokes } : c)),
    );
  };

  const addAttachment = (att: MessageAttachment) => {
    setPendingAttachments((prev) => [...prev.filter((a) => a.id !== att.id), att]);
  };

  const handleAttachCanvas = () => {
    const count = currentCanvasItems.length;
    const strokes = currentCanvasStrokes.length;
    if (count === 0 && strokes === 0) {
      openWorkspaceTab('design');
      pushToast('画布现在还空着呢，先放张画框或画两笔吧～', 'warn');
      return;
    }
    const metaParts: string[] = [];
    if (count > 0) metaParts.push(`${count} 个元素`);
    if (strokes > 0) metaParts.push(`${strokes} 处涂鸦`);
    addAttachment({
      id: 'att-canvas-live',
      kind: 'canvas',
      label: '设计画布快照',
      meta: metaParts.join(' · '),
    });
    pushToast('画布已打包塞进输入框，它看得懂你的灵魂草图。', 'accent');
  };

  const handleAttachFile = (path: string, name: string) => {
    addAttachment({ id: `att-file-${path}`, kind: 'file', label: name, meta: path });
    pushToast(`已把 ${name} 夹进输入框，发送时会一并带给 Agent。`, 'accent');
  };

  const handlePickElement = (name: string, file: string) => {
    addAttachment({ id: `att-el-${name}`, kind: 'element', label: `<${name}/>`, meta: file });
    pushToast(`已拾取 <${name}/>，想改哪儿直接说。`, 'accent');
  };

  /* ---------------- Terminal ---------------- */
  const updateTerminal = (projectId: string, updater: (prev: TerminalLine[]) => TerminalLine[]) => {
    setTerminalByProject((prev) => ({
      ...prev,
      [projectId]: updater(prev[projectId] ?? defaultTerminalLines(projectId)),
    }));
  };

  const handleTerminalLinesChange = (updater: (prev: TerminalLine[]) => TerminalLine[]) => {
    updateTerminal(activeProjectId, updater);
  };

  /* ---------------- Git ---------------- */
  const handleCommit = (message: string, files: DiffFile[]) => {
    if (!activeConversation) return;
    const convId = activeConversation.id;
    const firstLine = message.split('\n')[0];
    const added = files.reduce((n, d) => n + d.added, 0);
    const removed = files.reduce((n, d) => n + d.removed, 0);
    const hash = Math.random().toString(16).slice(2, 9);
    const fileIds = new Set(files.map((f) => f.id));

    const sysMsg: ChatMessage = {
      id: `sys-commit-${Date.now()}`,
      role: 'system',
      content: `已提交到 ${currentBranch} · ${firstLine}（${files.length} 个文件）`,
      timestamp: nowTime(),
    };

    setConversations((prev) =>
      prev.map((c) =>
        c.id === convId
          ? { ...c, messages: [...c.messages, sysMsg], diffs: c.diffs.filter((d) => !fileIds.has(d.id)) }
          : c,
      ),
    );
    updateTerminal(activeProjectId, (prev) => [
      ...prev,
      termLine('cmd', `git commit -m "${firstLine}"`),
      termLine('out', `[${currentBranch} ${hash}] ${firstLine}`),
      termLine('ok', ` ${files.length} file${files.length > 1 ? 's' : ''} changed, ${added} insertions(+), ${removed} deletions(-)`),
    ]);
    pushToast(`已提交 ${files.length} 个文件到 ${currentBranch}，push 前记得再瞄一眼。`, 'success');
  };

  /* ---------------- Messaging & simulated ACP / JSON-RPC turn ---------------- */
  const handleSendMessage = (text: string) => {
    const agent = agents.find((a) => a.id === selectedAgentId) ?? agents[0];
    const attached = [...pendingAttachments];
    setPendingAttachments([]);

    const userMsg: ChatMessage = {
      id: `u-${Date.now()}`,
      role: 'user',
      content: text,
      timestamp: nowTime(),
      attachments: attached.length > 0 ? attached : undefined,
    };

    const outPacket: RpcPacket = {
      id: `rpc-out-${Date.now()}`,
      time: nowTimeSec(),
      direction: 'out',
      agentId: agent.id,
      protocol: agent.protocol,
      method: agent.protocol === 'ACP' ? 'session/prompt' : 'turn/start',
      payload: {
        jsonrpc: '2.0',
        id: Math.floor(Math.random() * 900 + 100),
        method: agent.protocol === 'ACP' ? 'session/prompt' : 'turn/start',
        params: {
          mode: permissionMode,
          attachments: attached.map((a) => ({ kind: a.kind, ref: a.meta })),
          prompt: text.slice(0, 64),
        },
      },
    };

    let targetConvId = activeConversation?.id ?? '';

    if (!activeConversation) {
      targetConvId = `conv-${Date.now()}`;
      const shortTitle = text.replace(/[，。！？,.!?]/g, ' ').trim().slice(0, 14) || '新对话';
      const newConv: Conversation = {
        id: targetConvId,
        projectId: draftProjectId,
        title: shortTitle,
        agentId: agent.id,
        isRunning: true,
        updatedAt: '刚刚',
        messages: [userMsg],
        canvasItems: [...draftCanvasItems],
        canvasStrokes: [...draftCanvasStrokes],
        diffs: [],
        rpcLog: [outPacket],
      };
      setConversations((prev) => [newConv, ...prev]);
      setActiveConversationId(targetConvId);
      setProjects((prev) => prev.map((p) => (p.id === draftProjectId ? { ...p, expanded: true } : p)));
    } else {
      setConversations((prev) =>
        prev.map((c) =>
          c.id === targetConvId
            ? {
                ...c,
                isRunning: true,
                updatedAt: '刚刚',
                messages: [...c.messages, userMsg],
                rpcLog: [outPacket, ...c.rpcLog],
              }
            : c,
        ),
      );
    }

    setThinkingConvId(targetConvId);

    if (replyTimerRef.current) window.clearTimeout(replyTimerRef.current);
    replyTimerRef.current = window.setTimeout(() => {
      const elementAtt = attached.find((a) => a.kind === 'element');
      const fileAtt = attached.find((a) => a.kind === 'file');
      const wantsCanvas =
        /画布|草图|设计|卡片|页面|界面|面板|动效|按钮/.test(text) ||
        attached.some((a) => a.kind === 'canvas');
      const isBug = /bug|报错|异常|超时|修复|排查|异步/i.test(text);

      let replyText = '';
      let addedNode: CanvasItem | null = null;
      let newDiff: DiffFile | null = null;

      if (permissionMode === 'plan') {
        replyText = `当前为「仅规划」模式，我先不动本地文件。建议分三步推进：1) 梳理现有组件状态边界；2) 统一提取无边框阴影色块 token；3) 补上短促弹簧过渡与单元测试。准备好后切回「协作确认」我就开干。`;
      } else if (elementAtt) {
        replyText = `已定位到 \`${elementAtt.label}\`（\`${elementAtt.meta}\`），按你的意思调整了样式与间距，浏览器预览已热更新，切到「浏览器」标签就能看到；改动也排在「变更」里等你过目。`;
        newDiff = {
          id: `df-${Date.now()}`,
          path: elementAtt.meta,
          added: 6,
          removed: 3,
          status: 'modified',
          lines: [
            { type: 'ctx', code: `// ${elementAtt.label} · 按对话要求调整` },
            { type: 'del', code: '  className="rounded-md shadow-sm"' },
            { type: 'add', code: '  className="rounded-[13px] elev-card"' },
            { type: 'add', code: '  style={{ transition: "transform 160ms cubic-bezier(.34,1.3,.64,1)" }}' },
          ],
        };
      } else if (fileAtt) {
        replyText = `读完了 \`${fileAtt.meta}\`。这个文件的职责很清晰，我顺手按你的要求做了最小改动，没碰其他地方；具体 Diff 在「变更」标签里。`;
        newDiff = {
          id: `df-${Date.now()}`,
          path: fileAtt.meta,
          added: 4,
          removed: 2,
          status: 'modified',
          lines: [
            { type: 'ctx', code: `// ${fileAtt.label}` },
            { type: 'del', code: '  // TODO: tidy up' },
            { type: 'add', code: '  // 已按对话要求收口，保持无边框层次' },
            { type: 'add', code: '  const radius = 13;' },
          ],
        };
      } else if (wantsCanvas && extensions.canvasBridge) {
        const nodeTitle = /设置/.test(text) ? 'ProfilePanel' : /动效|按钮/.test(text) ? 'MotionSpec' : 'DraftCard';
        replyText = `已通过 \`${agent.protocol}\` 结合你的意图完成调整，并顺手往「设计」画布里同步了 \`${nodeTitle}\` 节点。你可以继续拖动位置或用画笔圈出想改的角落。`;
        addedNode = {
          id: `ci-ai-${Date.now()}`,
          kind: /动效/.test(text) ? 'callout' : 'ui-card',
          x: 42 + Math.round(Math.random() * 45),
          y: 64 + Math.round(Math.random() * 85),
          w: 210,
          title: nodeTitle,
          subtitle: /动效/.test(text)
            ? 'stiffness: 500 · damping: 28 · 160ms'
            : `由 ${agent.shortName} 生成的草图`,
          color: '#eef2ff',
          accent: agent.color,
          tag: agent.shortName,
        };
      } else if (isBug) {
        replyText = `排查完毕：问题出在竞态请求未在卸载时取消，导致旧回调覆盖了新状态。我已生成精简的 \`AbortController\` 清理方案，可在「变更」标签确认。`;
        newDiff = {
          id: `df-${Date.now()}`,
          path: 'src/hooks/useAsyncData.ts',
          added: 5,
          removed: 2,
          status: 'modified',
          lines: [
            { type: 'add', code: 'const controller = new AbortController();' },
            { type: 'del', code: 'fetch(url).then(setData);' },
            { type: 'add', code: 'fetch(url, { signal: controller.signal }).then(setData);' },
            { type: 'add', code: 'return () => controller.abort();' },
          ],
        };
      } else {
        replyText = `收到！我已通过本地 \`${agent.protocol}\` 管道处理「${text.slice(0, 18)}${
          text.length > 18 ? '…' : ''
        }」。需要我继续细化样式，或者直接在「设计」画布里起一张草图吗？`;
      }

      const agentMsg: ChatMessage = {
        id: `a-${Date.now()}`,
        role: 'agent',
        agentId: agent.id,
        content: replyText,
        timestamp: nowTime(),
        toolSteps:
          permissionMode === 'plan'
            ? undefined
            : [
                {
                  id: `ts-${Date.now()}-1`,
                  kind: isBug ? 'search' : elementAtt || fileAtt ? 'edit' : 'read',
                  label: isBug
                    ? '检索异步状态与副作用调用'
                    : elementAtt
                    ? `编辑 ${elementAtt.meta}`
                    : fileAtt
                    ? `编辑 ${fileAtt.meta}`
                    : '读取项目上下文与主题变量',
                  detail: `cwd: ${activeProject?.path ?? 'D:\\Projects\\lumina-web'}\nprotocol: ${agent.protocol} (${agent.transport})`,
                  durationMs: 38,
                  status: 'done',
                },
                ...(addedNode
                  ? [
                      {
                        id: `ts-${Date.now()}-2`,
                        kind: 'canvas' as const,
                        label: `推送 ${addedNode.title} 到设计画布`,
                        detail: `ext/canvas.upsert → ${addedNode.id}`,
                        durationMs: 14,
                        status: 'done' as const,
                      },
                    ]
                  : []),
              ],
        canvasBadge: addedNode
          ? { label: `已添加 ${addedNode.title} 至画布`, nodeCount: 1 }
          : undefined,
      };

      const inPacket: RpcPacket = {
        id: `rpc-in-${Date.now()}`,
        time: nowTimeSec(),
        direction: 'in',
        agentId: agent.id,
        protocol: agent.protocol,
        method: addedNode
          ? 'ext/canvas.upsert'
          : agent.protocol === 'ACP'
          ? 'session/update'
          : 'turn/completed',
        latencyMs: agent.latencyMs,
        payload: {
          jsonrpc: '2.0',
          method: addedNode ? 'ext/canvas.upsert' : 'session/update',
          params: {
            agent: agent.id,
            status: 'completed',
            ...(addedNode ? { node: addedNode.title } : {}),
            ...(newDiff ? { fileChange: newDiff.path } : {}),
          },
        },
      };

      setConversations((prev) =>
        prev.map((c) => {
          if (c.id !== targetConvId) return c;
          return {
            ...c,
            isRunning: false,
            messages: [...c.messages, agentMsg],
            canvasItems: addedNode ? [...c.canvasItems, addedNode] : c.canvasItems,
            diffs: newDiff ? [newDiff, ...c.diffs] : c.diffs,
            rpcLog: [inPacket, ...c.rpcLog],
          };
        }),
      );
      setThinkingConvId(null);
    }, 980);
  };

  const handleStopThinking = () => {
    if (replyTimerRef.current) {
      window.clearTimeout(replyTimerRef.current);
      replyTimerRef.current = null;
    }
    if (thinkingConvId) {
      setConversations((prev) =>
        prev.map((c) => (c.id === thinkingConvId ? { ...c, isRunning: false } : c)),
      );
    }
    setThinkingConvId(null);
    pushToast('已喊停当前回合，它乖乖放下了键盘。', 'neutral');
  };

  const handlePermissionDecision = (messageId: string, decision: 'approved' | 'rejected') => {
    if (!activeConversation) return;
    const convId = activeConversation.id;
    const projectId = activeConversation.projectId;
    const ag = agents.find((a) => a.id === activeConversation.agentId) ?? agents[0];
    const command =
      activeConversation.messages.find((m) => m.id === messageId)?.permission?.command ??
      'pnpm test:ui --filter LoginCard';

    setConversations((prev) =>
      prev.map((c) => {
        if (c.id !== convId) return c;
        const updatedMessages = c.messages.map((m) =>
          m.id === messageId && m.permission
            ? { ...m, permission: { ...m.permission, status: decision } }
            : m,
        );
        const followUp: ChatMessage = {
          id: `sys-perm-${Date.now()}`,
          role: 'system',
          content:
            decision === 'approved'
              ? '视觉回归检查已通过（4/4 用例正常，浅色与深色对比度均达标）'
              : '已跳过该终端命令，本地环境未作改动',
          timestamp: nowTime(),
        };
        const pkt: RpcPacket = {
          id: `rpc-perm-${Date.now()}`,
          time: nowTimeSec(),
          direction: 'out',
          agentId: ag.id,
          protocol: ag.protocol,
          method: 'session/permission_response',
          latencyMs: 3,
          payload: {
            jsonrpc: '2.0',
            id: 42,
            result: { outcome: decision === 'approved' ? 'allow_once' : 'reject' },
          },
        };
        return {
          ...c,
          messages: [...updatedMessages, followUp],
          rpcLog: [pkt, ...c.rpcLog],
        };
      }),
    );

    if (decision === 'approved') {
      updateTerminal(projectId, (prev) => [
        ...prev,
        termLine('cmd', command),
        termLine('dim', `  [${ag.shortName} · ${ag.protocol} · 已获授权 allow_once]`),
        termLine('ok', ' ✓ src/components/LoginCard.test.tsx (4 tests) 212ms'),
        termLine('out', ' Test Files  1 passed (1)'),
        termLine('out', '      Tests  4 passed (4)'),
      ]);
    }

    pushToast(
      decision === 'approved' ? '命令已放行，4 项视觉检查全部绿灯，输出已同步到「终端」。' : '已按住没跑，稳妥第一。',
      decision === 'approved' ? 'success' : 'neutral',
    );
  };

  const handleUpdateDiffStatus = (diffId: string, status: DiffFile['status']) => {
    if (!activeConversation) return;
    setConversations((prev) =>
      prev.map((c) =>
        c.id === activeConversation.id
          ? { ...c, diffs: c.diffs.map((d) => (d.id === diffId ? { ...d, status } : d)) }
          : c,
      ),
    );
    pushToast(
      status === 'applied' ? '变更已暂存，代码看起来顺眼多了。' : '已撤销该文件改动，回到原样。',
      status === 'applied' ? 'success' : 'neutral',
    );
  };

  /* ---------------- Local agent discovery ---------------- */
  const handleScanAgents = () => {
    if (isScanning) return;
    setIsScanning(true);
    window.setTimeout(() => {
      setIsScanning(false);
      const missing = DISCOVERABLE_AGENTS.filter((da) => !agents.some((a) => a.id === da.id));
      if (missing.length > 0) {
        setAgents((prev) => [...prev, ...missing]);
        pushToast(`哇，在 PATH 角落里新翻出 1 位：${missing[0].name}！`, 'success');
      } else {
        pushToast(`翻遍了本机常用目录，${agents.length} 位老熟人全都在岗。`, 'accent');
      }
    }, 1050);
  };

  const handleAddCustomAgent = (
    payload: Omit<LocalAgent, 'id' | 'status' | 'latencyMs' | 'capabilities'>,
  ) => {
    const newAgent: LocalAgent = {
      ...payload,
      id: `custom-${Date.now()}`,
      status: 'ready',
      latencyMs: Math.floor(Math.random() * 12) + 4,
      capabilities: ['画布桥接', '文件编辑', payload.protocol],
    };
    setAgents((prev) => [...prev, newAgent]);
    pushToast(`已通过 ${payload.protocol} 接入「${payload.name}」，现在就能聊！`, 'success');
  };

  const handleToggleAgent = (id: string, enabled: boolean) => {
    const enabledCount = agents.filter((a) => a.enabled).length;
    if (!enabled && enabledCount <= 1) {
      pushToast('至少得留一位本地 Agent 值班呀～', 'warn');
      return;
    }
    setAgents((prev) => prev.map((a) => (a.id === id ? { ...a, enabled } : a)));
  };

  const handleUpdateAgentArgs = (id: string, launchArgs: string) =>
    setAgents((prev) => prev.map((a) => (a.id === id ? { ...a, launchArgs } : a)));

  /* ---------------- Projects & conversations ---------------- */
  const handleCreateProject = (name: string) => {
    const newProj: ProjectFolder = {
      id: `proj-${Date.now()}`,
      name,
      path: `D:\\Projects\\${name}`,
      color: PROJECT_COLORS[projects.length % PROJECT_COLORS.length],
      defaultAgentId: selectedAgentId,
      expanded: true,
    };
    setProjects((prev) => [newProj, ...prev]);
    startNewSession(newProj.id);
    pushToast(`已添加项目目录「${name}」`, 'success');
  };

  const handleConfirmDeleteConversation = () => {
    if (!deleteTarget) return;
    const id = deleteTarget.id;
    setConversations((prev) => prev.filter((c) => c.id !== id));
    if (activeConversationId === id) {
      setActiveConversationId(null);
      setDraftProjectId(deleteTarget.projectId);
    }
    pushToast(`已把「${deleteTarget.title}」送进碎纸机（本地代码完好无损）`, 'neutral');
    setDeleteTarget(null);
  };

  /* ---------------- Layout ---------------- */
  const materialClass =
    appearance.material === 'mica'
      ? 'shell-material-mica'
      : appearance.material === 'dots'
      ? 'shell-material-dots'
      : 'shell-material-solid';

  const showDesktopFrame = appearance.floatingWindow || minimized;
  const maxChatWidth = mainWidth ? Math.max(MIN_CHAT_WIDTH, mainWidth - MIN_WORKSPACE_WIDTH) : chatWidth;
  const effectiveChatWidth = Math.min(chatWidth, maxChatWidth);
  const chatColumnWidth: number | string = workspaceOpen ? effectiveChatWidth : mainWidth || '100%';
  const chatTransition =
    toggleAnimating && !resizing ? 'width 380ms cubic-bezier(0.34, 1.22, 0.64, 1)' : 'none';

  return (
    <MotionConfig transition={BOUNCY_SPRING} reducedMotion="user">
      <div
        className={`relative w-screen h-screen overflow-hidden flex items-center justify-center transition-all duration-250 ${
          showDesktopFrame
            ? palette.isDark
              ? 'win11-desktop-backdrop-dark p-4 sm:p-5'
              : 'win11-desktop-backdrop p-4 sm:p-5'
            : ''
        }`}
      >
        {/* Main Windows 11 Frameless App Window */}
        <AnimatePresence>
          {!minimized && (
            <motion.div
              key="hangar-window"
              layout
              initial={{ opacity: 0, scale: 0.96 }}
              animate={{ opacity: 1, scale: 1 }}
              exit={{ opacity: 0, scale: 0.86, y: 80 }}
              transition={BOUNCY_SPRING}
              className={`w-full h-full flex flex-col overflow-hidden theme-smooth ${materialClass} ${
                resizing ? 'select-none cursor-col-resize' : ''
              }`}
              style={{
                borderRadius: appearance.floatingWindow ? 'calc(var(--radius-pane) + 2px)' : 0,
                boxShadow: appearance.floatingWindow ? 'var(--shadow-window)' : 'none',
              }}
            >
              {/* Windows Custom Title Bar */}
              <TitleBar
                leftOpen={leftOpen}
                floatingWindow={appearance.floatingWindow}
                onToggleLeft={() => setLeftOpen((v) => !v)}
                onOpenCommand={() => setCommandOpen(true)}
                onOpenSettings={() => {
                  setSettingsTab('appearance');
                  setSettingsOpen(true);
                }}
                onMinimize={() => setMinimized(true)}
                onToggleMaximize={() =>
                  handleUpdateAppearance({ floatingWindow: !appearance.floatingWindow })
                }
                onCloseClick={() => {
                  const msg = CLOSE_WINDOW_TOASTS[closeCountRef.current % CLOSE_WINDOW_TOASTS.length];
                  closeCountRef.current += 1;
                  pushToast(msg, 'neutral');
                }}
              />

              {/* Left tree + fused main pane (zero divider lines, fixed 7px gap) */}
              <div
                className="flex-1 min-h-0 flex items-stretch"
                style={{
                  paddingTop: '2px',
                  paddingLeft: 'var(--pane-gap)',
                  paddingRight: 'var(--pane-gap)',
                  paddingBottom: 'var(--pane-gap)',
                }}
              >
                {/* Left Column: Tree Folder Sidebar */}
                <AnimatePresence initial={false}>
                  {leftOpen && (
                    <motion.div
                      key="left-pane"
                      initial={{ width: 0, opacity: 0 }}
                      animate={{ width: leftWidth, opacity: 1 }}
                      exit={{ width: 0, opacity: 0 }}
                      transition={resizing === 'sidebar' ? { duration: 0 } : BOUNCY_SPRING}
                      className="h-full shrink-0 min-w-0"
                    >
                      <Sidebar
                        projects={projects}
                        conversations={conversations}
                        agents={agents}
                        activeConversationId={activeConversationId}
                        draftProjectId={draftProjectId}
                        onSelectConversation={(id) => {
                          setActiveConversationId(id);
                          setPendingAttachments([]);
                        }}
                        onToggleProject={(id) =>
                          setProjects((prev) =>
                            prev.map((p) => (p.id === id ? { ...p, expanded: !p.expanded } : p)),
                          )
                        }
                        onStartNewSession={(projectId) => startNewSession(projectId)}
                        onCreateProject={handleCreateProject}
                        onRequestDeleteConversation={(conv) => setDeleteTarget(conv)}
                        onOpenAgentHub={() => setAgentHubOpen(true)}
                      />
                    </motion.div>
                  )}
                </AnimatePresence>

                {/* Invisible resize gap (sidebar ↔ main) */}
                {leftOpen && (
                  <div
                    onPointerDown={() => setResizing('sidebar')}
                    className="group relative shrink-0 flex items-center justify-center cursor-col-resize select-none"
                    style={{ width: 'var(--pane-gap)' }}
                  >
                    <span className="absolute inset-y-0 -inset-x-1 z-20" />
                    <span
                      className="w-[3px] h-9 rounded-full opacity-0 group-hover:opacity-100 transition-opacity duration-150"
                      style={{
                        backgroundColor: resizing === 'sidebar' ? 'var(--accent)' : 'var(--text-muted)',
                        opacity: resizing === 'sidebar' ? 0.85 : undefined,
                      }}
                    />
                  </div>
                )}

                {/* Fused main pane: chat column + workspace tabs share one surface */}
                <main
                  ref={mainRef}
                  className="flex-1 min-w-0 h-full flex items-stretch overflow-hidden theme-smooth"
                  style={{
                    backgroundColor: 'var(--bg-pane-main)',
                    borderRadius: 'var(--radius-pane)',
                    boxShadow: 'var(--shadow-pane)',
                  }}
                >
                  <section
                    className="h-full shrink-0 min-w-0"
                    style={{ width: chatColumnWidth, transition: chatTransition }}
                  >
                    <CenterWorkspace
                      project={activeProject}
                      conversation={activeConversation}
                      agents={agents}
                      selectedAgentId={selectedAgentId}
                      permissionMode={permissionMode}
                      workspaceOpen={workspaceOpen}
                      isThinking={Boolean(activeConversation && thinkingConvId === activeConversation.id)}
                      pendingAttachments={pendingAttachments}
                      onToggleWorkspace={toggleWorkspace}
                      onSelectAgent={handleSelectAgent}
                      onChangePermissionMode={(mode) => {
                        setPermissionMode(mode);
                        const label = mode === 'supervised' ? '协作确认' : mode === 'auto' ? '全自动' : '仅规划';
                        pushToast(`权限模式已切换为「${label}」`, 'neutral');
                      }}
                      onSendMessage={handleSendMessage}
                      onStopThinking={handleStopThinking}
                      onAttachCanvas={handleAttachCanvas}
                      onRemoveAttachment={(id) =>
                        setPendingAttachments((prev) => prev.filter((a) => a.id !== id))
                      }
                      onFocusCanvas={() => openWorkspaceTab('design')}
                      onHandlePermission={handlePermissionDecision}
                      onStartNewSession={() => startNewSession(activeProjectId)}
                      onOpenAgentHub={() => setAgentHubOpen(true)}
                    />
                  </section>

                  <AnimatePresence initial={false}>
                    {workspaceOpen && (
                      <motion.section
                        key="workspace"
                        initial={{ opacity: 0 }}
                        animate={{ opacity: 1 }}
                        exit={{ opacity: 0 }}
                        transition={{ duration: 0.22, ease: 'easeOut' }}
                        className="flex-1 min-w-0 h-full flex items-stretch"
                      >
                        {/* Invisible resize gap (chat ↔ workspace) */}
                        <div
                          onPointerDown={() => setResizing('chat')}
                          className="group relative shrink-0 flex items-center justify-center cursor-col-resize select-none"
                          style={{ width: PANE_GAP }}
                        >
                          <span className="absolute inset-y-0 -inset-x-1 z-20" />
                          <span
                            className="w-[3px] h-9 rounded-full opacity-0 group-hover:opacity-100 transition-opacity duration-150"
                            style={{
                              backgroundColor: resizing === 'chat' ? 'var(--accent)' : 'var(--text-muted)',
                              opacity: resizing === 'chat' ? 0.85 : undefined,
                            }}
                          />
                        </div>

                        <div className="flex-1 min-w-0 h-full">
                          <WorkspacePanel
                            tabs={workspaceTabs}
                            activeTab={activeWorkspaceTab}
                            onActivateTab={setActiveWorkspaceTab}
                            onOpenTab={openWorkspaceTab}
                            onCloseTab={closeWorkspaceTab}
                            onCollapse={toggleWorkspace}
                            sessionKey={activeConversation?.id ?? `draft-${draftProjectId}`}
                            project={activeProject}
                            agents={agents}
                            currentAgent={currentAgent}
                            accentColor={appearance.accent}
                            isDark={palette.isDark}
                            pushToast={pushToast}
                            canvasItems={currentCanvasItems}
                            canvasStrokes={currentCanvasStrokes}
                            onUpdateCanvasItems={handleUpdateCanvasItems}
                            onUpdateCanvasStrokes={handleUpdateCanvasStrokes}
                            onAttachCanvas={handleAttachCanvas}
                            fileTree={getProjectTree(activeProjectId)}
                            onAttachFile={handleAttachFile}
                            onPickElement={handlePickElement}
                            diffs={currentDiffs}
                            branch={currentBranch}
                            onUpdateDiffStatus={handleUpdateDiffStatus}
                            onCommit={handleCommit}
                            terminalLines={currentTerminalLines}
                            onTerminalLinesChange={handleTerminalLinesChange}
                            rpcLog={currentRpcLog}
                          />
                        </div>
                      </motion.section>
                    )}
                  </AnimatePresence>
                </main>
              </div>
            </motion.div>
          )}
        </AnimatePresence>

        {/* Minimized Windows 11 Taskbar Pill */}
        <AnimatePresence>
          {minimized && (
            <motion.button
              type="button"
              initial={{ opacity: 0, y: 24, scale: 0.9 }}
              animate={{ opacity: 1, y: 0, scale: 1 }}
              exit={{ opacity: 0, y: 16, scale: 0.92 }}
              whileHover={{ y: -3, scale: 1.03 }}
              whileTap={{ scale: 0.96 }}
              onClick={() => setMinimized(false)}
              className="fixed bottom-6 left-1/2 -translate-x-1/2 z-50 px-4 py-2.5 inline-flex items-center gap-2.5 cursor-pointer"
              style={{
                backgroundColor: 'var(--bg-surface)',
                color: 'var(--text-primary)',
                borderRadius: '999px',
                boxShadow: 'var(--shadow-float)',
              }}
            >
              <HangarLogo size={22} />
              <span className="text-[13px] font-medium">Hangar 正在底部乖乖待命 · 点击唤醒</span>
            </motion.button>
          )}
        </AnimatePresence>

        {/* Local Agent Discovery & Protocol Hub */}
        <AgentHubModal
          open={agentHubOpen}
          onClose={() => setAgentHubOpen(false)}
          agents={agents}
          isScanning={isScanning}
          onScan={handleScanAgents}
          onToggleAgent={handleToggleAgent}
          onUpdateAgentArgs={handleUpdateAgentArgs}
          onAddCustomAgent={handleAddCustomAgent}
        />

        {/* Appearance & ADE Settings */}
        <SettingsModal
          open={settingsOpen}
          initialTab={settingsTab}
          appearance={appearance}
          extensions={extensions}
          agents={agents}
          isScanning={isScanning}
          onClose={() => setSettingsOpen(false)}
          onUpdateAppearance={handleUpdateAppearance}
          onResetAppearance={handleResetAppearance}
          onExportTheme={handleExportTheme}
          onUpdateExtensions={(patch) => setExtensions((prev) => ({ ...prev, ...patch }))}
          onScanAgents={handleScanAgents}
          onToggleAgent={handleToggleAgent}
          onUpdateAgentArgs={handleUpdateAgentArgs}
          onAddCustomAgent={handleAddCustomAgent}
        />

        {/* Quick Command Palette (Ctrl+K) */}
        <CommandPalette
          open={commandOpen}
          projects={projects}
          conversations={conversations}
          agents={agents}
          onClose={() => setCommandOpen(false)}
          onSelectConversation={(id) => {
            const target = conversations.find((c) => c.id === id);
            if (target) {
              setProjects((prev) =>
                prev.map((p) => (p.id === target.projectId ? { ...p, expanded: true } : p)),
              );
            }
            setActiveConversationId(id);
          }}
          onStartNewWithAgent={(agentId) => startNewSession(activeProjectId, agentId)}
          onOpenAgentHub={() => setAgentHubOpen(true)}
          onOpenSettings={() => {
            setSettingsTab('appearance');
            setSettingsOpen(true);
          }}
        />

        {/* Playful Delete Confirmation Dialog */}
        <ConfirmDialog
          open={Boolean(deleteTarget)}
          title={`确定把「${deleteTarget?.title ?? ''}」送进碎纸机吗？`}
          description="别慌，项目目录里已经写好的代码不会跟着消失，只会清掉这条会话记录。"
          confirmLabel="扔进碎纸机"
          cancelLabel="留着吧"
          tone="danger"
          onConfirm={handleConfirmDeleteConversation}
          onClose={() => setDeleteTarget(null)}
        />

        {/* Springy Floating Toasts */}
        <ToastContainer
          toasts={toasts}
          onDismiss={(id) => setToasts((prev) => prev.filter((t) => t.id !== id))}
        />
      </div>
    </MotionConfig>
  );
}

export default App;
