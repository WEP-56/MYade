import { useState, useRef, useEffect } from 'react';
import { motion, AnimatePresence } from 'framer-motion';
import {
  ArrowUp,
  ChevronDown,
  ChevronRight,
  Check,
  X,
  FileCode2,
  Eye,
  Terminal,
  Search,
  Layers,
  ShieldCheck,
  HelpCircle,
  RefreshCw,
  Layout,
  Bug,
  Sparkles,
  Plus,
  Square,
  PanelRight,
  FileCode2 as FileRefIcon,
  MousePointerClick,
} from 'lucide-react';
import type {
  AttachmentKind,
  ChatMessage,
  Conversation,
  LocalAgent,
  MessageAttachment,
  PermissionMode,
  ProjectFolder,
  ToolStep,
} from '../types';
import { NEW_SESSION_GREETINGS, STARTER_PROMPTS } from '../data/mockData';
import { AgentIcon } from './AgentIcons';
import { TactileBadge, TactileButton, TactileTooltip } from './ui/Tactile';

interface CenterWorkspaceProps {
  project: ProjectFolder | undefined;
  conversation: Conversation | null;
  agents: LocalAgent[];
  selectedAgentId: string;
  permissionMode: PermissionMode;
  workspaceOpen: boolean;
  isThinking: boolean;
  pendingAttachments: MessageAttachment[];
  onToggleWorkspace: () => void;
  onSelectAgent: (agentId: string) => void;
  onChangePermissionMode: (mode: PermissionMode) => void;
  onSendMessage: (text: string) => void;
  onStopThinking: () => void;
  onAttachCanvas: () => void;
  onRemoveAttachment: (id: string) => void;
  onFocusCanvas: () => void;
  onHandlePermission: (messageId: string, decision: 'approved' | 'rejected') => void;
  onStartNewSession: () => void;
  onOpenAgentHub: () => void;
}

function AttachmentIcon({ kind, size = 12 }: { kind: AttachmentKind; size?: number }) {
  if (kind === 'file') return <FileRefIcon size={size} />;
  if (kind === 'element') return <MousePointerClick size={size} />;
  if (kind === 'terminal') return <Terminal size={size} />;
  return <Layers size={size} />;
}

function renderInlineCode(text: string) {
  const parts = text.split(/(`[^`]+`)/g);
  return parts.map((part, idx) => {
    if (part.startsWith('`') && part.endsWith('`') && part.length > 2) {
      return (
        <code
          key={idx}
          className="font-mono-code text-[12px] px-1.5 py-[1.5px] mx-0.5"
          style={{
            backgroundColor: 'var(--bg-code)',
            borderRadius: 'var(--radius-sm)',
            color: 'var(--accent)',
          }}
        >
          {part.slice(1, -1)}
        </code>
      );
    }
    return <span key={idx}>{part}</span>;
  });
}

function ToolStepsCluster({ steps }: { steps: ToolStep[] }) {
  const [expanded, setExpanded] = useState(false);

  const iconFor = (kind: ToolStep['kind']) => {
    switch (kind) {
      case 'read':
        return <Eye size={12.5} />;
      case 'edit':
        return <FileCode2 size={12.5} />;
      case 'canvas':
        return <Layers size={12.5} />;
      case 'shell':
        return <Terminal size={12.5} />;
      case 'search':
        return <Search size={12.5} />;
    }
  };

  return (
    <div className="mb-2.5">
      <motion.button
        type="button"
        onClick={() => setExpanded((v) => !v)}
        whileTap={{ scale: 0.98 }}
        className="inline-flex items-center gap-1.5 px-2.5 py-1 text-[11.5px] font-medium cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
        style={{
          backgroundColor: 'var(--bg-sunken)',
          color: 'var(--text-secondary)',
          borderRadius: '999px',
        }}
      >
        <span
          className="w-3.5 h-3.5 rounded-full flex items-center justify-center"
          style={{ backgroundColor: 'var(--status-ok-soft)', color: 'var(--status-ok)' }}
        >
          <Check size={9.5} strokeWidth={3} />
        </span>
        <span>已完成 {steps.length} 项操作</span>
        <motion.span
          animate={{ rotate: expanded ? 90 : 0 }}
          transition={{ type: 'spring', stiffness: 520, damping: 30 }}
          className="inline-flex"
        >
          <ChevronRight size={12} />
        </motion.span>
      </motion.button>

      <AnimatePresence initial={false}>
        {expanded && (
          <motion.div
            initial={{ opacity: 0, height: 0, marginTop: 0 }}
            animate={{ opacity: 1, height: 'auto', marginTop: 8 }}
            exit={{ opacity: 0, height: 0, marginTop: 0 }}
            transition={{ type: 'spring', stiffness: 460, damping: 34 }}
            className="overflow-hidden"
          >
            <div
              className="p-2 space-y-1.5"
              style={{
                backgroundColor: 'var(--bg-sunken)',
                borderRadius: 'var(--radius-control)',
                boxShadow: 'var(--shadow-inset)',
              }}
            >
              {steps.map((step) => (
                <div
                  key={step.id}
                  className="px-2.5 py-2"
                  style={{
                    backgroundColor: 'var(--bg-surface)',
                    borderRadius: 'var(--radius-sm)',
                    boxShadow: 'var(--shadow-pill)',
                  }}
                >
                  <div className="flex items-center justify-between gap-2 text-[12px]">
                    <span className="inline-flex items-center gap-1.5 font-medium" style={{ color: 'var(--text-primary)' }}>
                      <span style={{ color: 'var(--accent)' }}>{iconFor(step.kind)}</span>
                      {step.label}
                    </span>
                    <span className="font-mono-code text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
                      {step.durationMs}ms
                    </span>
                  </div>
                  <pre
                    className="mt-1 font-mono-code text-[11px] whitespace-pre-wrap leading-relaxed"
                    style={{ color: 'var(--text-secondary)' }}
                  >
                    {step.detail}
                  </pre>
                </div>
              ))}
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
}

function PermissionCard({
  message,
  onDecide,
}: {
  message: ChatMessage;
  onDecide: (decision: 'approved' | 'rejected') => void;
}) {
  const perm = message.permission;
  if (!perm) return null;

  return (
    <motion.div
      layout
      initial={{ opacity: 0, y: 6 }}
      animate={{ opacity: 1, y: 0 }}
      className="mt-3 p-3.5 theme-smooth"
      style={{
        backgroundColor: perm.status === 'pending' ? 'var(--bg-surface-alt)' : 'var(--bg-sunken)',
        borderRadius: 'var(--radius-card)',
        boxShadow: perm.status === 'pending' ? 'var(--shadow-pill)' : 'none',
      }}
    >
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <span
            className="w-6 h-6 rounded-[7px] flex items-center justify-center shrink-0"
            style={{
              backgroundColor:
                perm.status === 'approved'
                  ? 'var(--status-ok-soft)'
                  : perm.status === 'rejected'
                  ? 'var(--bg-surface-hover)'
                  : 'var(--status-warn-soft)',
              color:
                perm.status === 'approved'
                  ? 'var(--status-ok)'
                  : perm.status === 'rejected'
                  ? 'var(--text-muted)'
                  : 'var(--status-warn)',
            }}
          >
            <ShieldCheck size={13.5} />
          </span>
          <span className="text-[12.5px] font-semibold" style={{ color: 'var(--text-primary)' }}>
            {perm.title}
          </span>
        </div>

        {perm.status === 'pending' ? (
          <TactileTooltip content="ACP 权限确认：不放心就点「先等等」，它不会记仇。" side="top">
            <span className="cursor-help inline-flex" style={{ color: 'var(--text-muted)' }}>
              <HelpCircle size={14} />
            </span>
          </TactileTooltip>
        ) : (
          <TactileBadge tone={perm.status === 'approved' ? 'ok' : 'neutral'}>
            {perm.status === 'approved' ? '已允许并执行' : '已跳过'}
          </TactileBadge>
        )}
      </div>

      <div
        className="mt-2 px-3 py-2 font-mono-code text-[11.5px] overflow-x-auto"
        style={{
          backgroundColor: 'var(--bg-surface)',
          borderRadius: 'var(--radius-sm)',
          color: 'var(--text-primary)',
          boxShadow: 'var(--shadow-inset)',
        }}
      >
        <span style={{ color: 'var(--text-muted)' }}>$ </span>
        {perm.command}
      </div>

      {perm.status === 'pending' && (
        <div className="mt-3 flex items-center justify-between gap-2">
          <span className="text-[11.5px]" style={{ color: 'var(--text-muted)' }}>
            {perm.reason}
          </span>
          <div className="flex items-center gap-1.5 shrink-0">
            <TactileButton variant="ghost" size="xs" onClick={() => onDecide('rejected')}>
              先等等
            </TactileButton>
            <TactileButton variant="primary" size="xs" onClick={() => onDecide('approved')}>
              <Check size={12} strokeWidth={2.5} />
              允许执行
            </TactileButton>
          </div>
        </div>
      )}
    </motion.div>
  );
}

const PERMISSION_META: Record<PermissionMode, { label: string; tip: string }> = {
  supervised: { label: '协作确认', tip: '自动改文件，跑命令前先问你一句（推荐）' },
  auto: { label: '全自动', tip: '放手让本地 Agent 自己跑完整个回合' },
  plan: { label: '仅规划', tip: '只出主意不动手，不修改任何本地文件' },
};

export function CenterWorkspace({
  project,
  conversation,
  agents,
  selectedAgentId,
  permissionMode,
  workspaceOpen,
  isThinking,
  pendingAttachments,
  onToggleWorkspace,
  onSelectAgent,
  onChangePermissionMode,
  onSendMessage,
  onStopThinking,
  onAttachCanvas,
  onRemoveAttachment,
  onFocusCanvas,
  onHandlePermission,
  onStartNewSession,
  onOpenAgentHub,
}: CenterWorkspaceProps) {
  const [input, setInput] = useState('');
  const [agentMenuOpen, setAgentMenuOpen] = useState<'header' | 'composer' | null>(null);
  const [modeMenuOpen, setModeMenuOpen] = useState(false);
  const [greetingIdx, setGreetingIdx] = useState(0);
  const scrollRef = useRef<HTMLDivElement | null>(null);
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);

  const enabledAgents = agents.filter((a) => a.enabled);
  const currentAgent = agents.find((a) => a.id === selectedAgentId) ?? enabledAgents[0] ?? agents[0];
  const agentMap = new Map(agents.map((a) => [a.id, a]));
  const greeting = NEW_SESSION_GREETINGS[greetingIdx % NEW_SESSION_GREETINGS.length];

  useEffect(() => {
    if (scrollRef.current) {
      scrollRef.current.scrollTo({ top: scrollRef.current.scrollHeight, behavior: 'smooth' });
    }
  }, [conversation?.id, conversation?.messages.length, isThinking]);

  useEffect(() => {
    if (!textareaRef.current) return;
    textareaRef.current.style.height = 'auto';
    textareaRef.current.style.height = `${Math.min(140, textareaRef.current.scrollHeight)}px`;
  }, [input]);

  const submit = () => {
    const trimmed = input.trim();
    if ((!trimmed && pendingAttachments.length === 0) || isThinking) return;
    onSendMessage(trimmed || '请根据我附带的设计画布继续完善当前界面。');
    setInput('');
  };

  const renderAgentDropdown = (anchor: 'header' | 'composer') => (
    <AnimatePresence>
      {agentMenuOpen === anchor && (
        <>
          <div className="fixed inset-0 z-40" onClick={() => setAgentMenuOpen(null)} />
          <motion.div
            initial={{ opacity: 0, scale: 0.94, y: anchor === 'header' ? -6 : 6 }}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            exit={{ opacity: 0, scale: 0.95, y: anchor === 'header' ? -4 : 4 }}
            transition={{ type: 'spring', stiffness: 520, damping: 30 }}
            className={`absolute z-50 w-[236px] p-1.5 ${
              anchor === 'header' ? 'right-0 top-full mt-2' : 'left-0 bottom-full mb-2'
            }`}
            style={{
              backgroundColor: 'var(--bg-surface)',
              borderRadius: 'var(--radius-card)',
              boxShadow: 'var(--shadow-float)',
            }}
          >
            <div className="px-2.5 py-1.5 text-[11px] font-medium flex items-center justify-between" style={{ color: 'var(--text-muted)' }}>
              <span>切换本地 Agent</span>
              <span className="font-mono-code">ACP / RPC</span>
            </div>
            <div className="space-y-0.5">
              {enabledAgents.map((ag) => {
                const active = ag.id === currentAgent?.id;
                return (
                  <button
                    key={ag.id}
                    type="button"
                    onClick={() => {
                      onSelectAgent(ag.id);
                      setAgentMenuOpen(null);
                    }}
                    className="w-full px-2.5 py-2 flex items-center justify-between gap-2 cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
                    style={{
                      borderRadius: 'var(--radius-control)',
                      backgroundColor: active ? 'var(--accent-soft)' : 'transparent',
                    }}
                  >
                    <span className="flex items-center gap-2.5 min-w-0">
                      <AgentIcon iconKey={ag.iconKey} color={ag.color} size={24} />
                      <span className="text-left min-w-0">
                        <span className="block text-[12.5px] font-medium truncate" style={{ color: 'var(--text-primary)' }}>
                          {ag.name}
                        </span>
                        <span className="block text-[10.5px] font-mono-code" style={{ color: 'var(--text-muted)' }}>
                          {ag.protocol} · {ag.latencyMs}ms
                        </span>
                      </span>
                    </span>
                    {active && <Check size={14} style={{ color: 'var(--accent)' }} />}
                  </button>
                );
              })}
            </div>
            <button
              type="button"
              onClick={() => {
                setAgentMenuOpen(null);
                onOpenAgentHub();
              }}
              className="mt-1 w-full px-2.5 py-1.5 flex items-center justify-center gap-1.5 text-[11.5px] font-medium cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
              style={{
                borderRadius: 'var(--radius-sm)',
                backgroundColor: 'var(--bg-sunken)',
                color: 'var(--text-secondary)',
              }}
            >
              <Plus size={12.5} />
              <span>管理 / 扫描更多 Agent</span>
            </button>
          </motion.div>
        </>
      )}
    </AnimatePresence>
  );

  const starterIcon = (key: string) => {
    if (key === 'layout') return <Layout size={14} />;
    if (key === 'bug') return <Bug size={14} />;
    return <Sparkles size={14} />;
  };

  return (
    <section className="h-full flex flex-col min-w-0 overflow-hidden relative">
      {/* Ultra-clean floating top bar (zero divider line) */}
      <div className="h-[44px] pl-5 pr-3 flex items-center justify-between gap-3 shrink-0">
        <div className="flex items-center gap-2 min-w-0">
          {project && (
            <span className="text-[12.5px] font-medium shrink-0" style={{ color: 'var(--text-muted)' }}>
              {project.name}
            </span>
          )}
          <span style={{ color: 'var(--text-muted)', opacity: 0.45 }}>/</span>
          <h1 className="text-[14px] font-semibold truncate tracking-[-0.01em]" style={{ color: 'var(--text-primary)' }}>
            {conversation ? conversation.title : '新对话'}
          </h1>
        </div>

        <div className="flex items-center gap-1.5 shrink-0">
          {conversation && currentAgent && (
            <div className="relative">
              <motion.button
                type="button"
                whileHover={{ y: -0.5 }}
                whileTap={{ scale: 0.96 }}
                onClick={() => setAgentMenuOpen((v) => (v === 'header' ? null : 'header'))}
                className="h-8 pl-1.5 pr-2.5 inline-flex items-center gap-1.5 cursor-pointer theme-smooth"
                style={{
                  backgroundColor: 'var(--bg-surface)',
                  borderRadius: '999px',
                  boxShadow: 'var(--shadow-pill)',
                }}
              >
                <AgentIcon iconKey={currentAgent.iconKey} color={currentAgent.color} size={21} />
                <span className="text-[12px] font-medium" style={{ color: 'var(--text-primary)' }}>
                  {currentAgent.shortName}
                </span>
                <span className="text-[10px] font-mono-code hidden md:inline" style={{ color: 'var(--text-muted)' }}>
                  {currentAgent.protocol === 'ACP' ? 'ACP' : 'RPC'}
                </span>
                <ChevronDown size={12} style={{ color: 'var(--text-muted)' }} />
              </motion.button>
              {renderAgentDropdown('header')}
            </div>
          )}

          {conversation && (
            <TactileTooltip content="在此项目开启新对话" side="bottom">
              <TactileButton variant="ghost" size="icon" onClick={onStartNewSession}>
                <Plus size={16} strokeWidth={2} />
              </TactileButton>
            </TactileTooltip>
          )}

          {/* Workspace expand toggle — lives at the top-right of the chat column only while the workspace is collapsed */}
          {!workspaceOpen && (
            <TactileTooltip content="展开工作区 (Ctrl+.)" side="bottom">
              <motion.button
                type="button"
                whileHover={{ y: -1 }}
                whileTap={{ scale: 0.92 }}
                transition={{ type: 'spring', stiffness: 520, damping: 28, mass: 0.55 }}
                onClick={onToggleWorkspace}
                className="w-8 h-8 inline-flex items-center justify-center cursor-pointer theme-smooth"
                style={{
                  borderRadius: 'var(--radius-control)',
                  backgroundColor: 'var(--bg-surface)',
                  color: 'var(--text-secondary)',
                  boxShadow: 'var(--shadow-pill)',
                }}
              >
                <PanelRight size={15.5} strokeWidth={1.95} />
              </motion.button>
            </TactileTooltip>
          )}
        </div>
      </div>

      {/* Main Content Body: either New Session Welcome OR Active Conversation */}
      <div ref={scrollRef} className="flex-1 soft-scroll px-5 py-3">
        <AnimatePresence mode="wait">
          {!conversation ? (
            <motion.div
              key="new-session-welcome"
              initial={{ opacity: 0, y: 10 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: -8 }}
              transition={{ type: 'spring', stiffness: 420, damping: 30 }}
              className="h-full min-h-[340px] max-w-[600px] mx-auto flex flex-col items-center justify-center text-center py-6"
            >
              {/* Playful, concise rotatable greeting */}
              <motion.button
                type="button"
                onClick={() => setGreetingIdx((i) => i + 1)}
                whileHover={{ scale: 1.04 }}
                whileTap={{ scale: 0.94, rotate: 90 }}
                className="mb-4 w-12 h-12 flex items-center justify-center cursor-pointer"
                title="换一句开场白"
                style={{
                  backgroundColor: 'var(--bg-surface)',
                  borderRadius: 'var(--radius-pane)',
                  boxShadow: 'var(--shadow-card)',
                }}
              >
                <AgentIcon
                  iconKey={currentAgent?.iconKey ?? 'claude'}
                  color={currentAgent?.color ?? '#3b6ef6'}
                  size={34}
                />
              </motion.button>

              <AnimatePresence mode="wait">
                <motion.div
                  key={greetingIdx}
                  initial={{ opacity: 0, y: 6 }}
                  animate={{ opacity: 1, y: 0 }}
                  exit={{ opacity: 0, y: -6 }}
                  transition={{ duration: 0.16 }}
                  className="space-y-1.5"
                >
                  <h2
                    className="text-[20px] sm:text-[22px] font-semibold tracking-[-0.02em]"
                    style={{ color: 'var(--text-primary)' }}
                  >
                    {greeting.title}
                  </h2>
                  <p className="text-[13px] flex items-center justify-center gap-1.5" style={{ color: 'var(--text-muted)' }}>
                    <span>{greeting.sub}</span>
                    <button
                      type="button"
                      onClick={() => setGreetingIdx((i) => i + 1)}
                      className="inline-flex p-1 rounded-full cursor-pointer hover:bg-[var(--bg-surface-hover)] transition-colors"
                      title="换一句"
                    >
                      <RefreshCw size={11.5} />
                    </button>
                  </p>
                </motion.div>
              </AnimatePresence>

              {/* Visual Local Agent Picker Cards */}
              <div className="mt-7 w-full grid grid-cols-2 sm:grid-cols-4 gap-2.5">
                {enabledAgents.map((agent) => {
                  const selected = agent.id === currentAgent?.id;
                  return (
                    <motion.button
                      key={agent.id}
                      type="button"
                      onClick={() => onSelectAgent(agent.id)}
                      whileHover={{ y: -2.5 }}
                      whileTap={{ scale: 0.96 }}
                      transition={{ type: 'spring', stiffness: 500, damping: 28 }}
                      className="relative p-3.5 flex flex-col items-center gap-2 cursor-pointer theme-smooth"
                      style={{
                        backgroundColor: selected ? 'var(--bg-surface)' : 'var(--bg-surface-alt)',
                        borderRadius: 'var(--radius-card)',
                        boxShadow: selected
                          ? `var(--shadow-card-hover), 0 0 0 2px ${agent.color}55`
                          : 'var(--shadow-pill)',
                      }}
                    >
                      <span
                        className="absolute top-2.5 right-2.5 w-[6px] h-[6px] rounded-full"
                        style={{ backgroundColor: 'var(--status-ok)' }}
                      />
                      <AgentIcon iconKey={agent.iconKey} color={agent.color} size={34} />
                      <div className="text-center">
                        <div className="text-[12.5px] font-semibold" style={{ color: 'var(--text-primary)' }}>
                          {agent.shortName}
                        </div>
                        <div className="text-[10px] font-mono-code mt-0.5" style={{ color: 'var(--text-muted)' }}>
                          {agent.protocol}
                        </div>
                      </div>
                    </motion.button>
                  );
                })}
              </div>

              {/* Beginner-friendly one-click starter pills */}
              <div className="mt-6 flex flex-wrap items-center justify-center gap-2">
                {STARTER_PROMPTS.map((sp) => (
                  <motion.button
                    key={sp.id}
                    type="button"
                    whileHover={{ y: -1.5 }}
                    whileTap={{ scale: 0.96 }}
                    onClick={() => onSendMessage(sp.prompt)}
                    className="h-8 px-3.5 inline-flex items-center gap-1.5 text-[12px] font-medium cursor-pointer theme-smooth"
                    style={{
                      backgroundColor: 'var(--bg-surface)',
                      color: 'var(--text-secondary)',
                      borderRadius: '999px',
                      boxShadow: 'var(--shadow-pill)',
                    }}
                  >
                    <span style={{ color: 'var(--accent)' }}>{starterIcon(sp.emoji)}</span>
                    <span>{sp.label}</span>
                  </motion.button>
                ))}
              </div>
            </motion.div>
          ) : (
            <motion.div
              key={conversation.id}
              initial={{ opacity: 0, y: 8 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: -6 }}
              transition={{ duration: 0.16, ease: 'easeOut' }}
              className="max-w-[700px] mx-auto space-y-5 py-2"
            >
              {conversation.messages.map((msg) => {
                if (msg.role === 'system') {
                  return (
                    <motion.div
                      key={msg.id}
                      initial={{ opacity: 0, scale: 0.96 }}
                      animate={{ opacity: 1, scale: 1 }}
                      className="flex justify-center py-1"
                    >
                      <span
                        className="px-3 py-1 text-[11.5px] rounded-full"
                        style={{
                          backgroundColor: 'var(--bg-sunken)',
                          color: 'var(--text-muted)',
                        }}
                      >
                        {msg.content}
                      </span>
                    </motion.div>
                  );
                }

                if (msg.role === 'user') {
                  return (
                    <motion.div
                      key={msg.id}
                      initial={{ opacity: 0, y: 8 }}
                      animate={{ opacity: 1, y: 0 }}
                      transition={{ type: 'spring', stiffness: 460, damping: 32 }}
                      className="flex flex-col items-end gap-1.5"
                    >
                      {msg.attachments && msg.attachments.length > 0 && (
                        <div className="flex flex-wrap justify-end gap-1.5">
                          {msg.attachments.map((att) => (
                            <button
                              key={att.id}
                              type="button"
                              onClick={onFocusCanvas}
                              className="inline-flex items-center gap-1.5 px-2.5 py-1 text-[11.5px] font-medium cursor-pointer transition-transform hover:-translate-y-0.5"
                              style={{
                                backgroundColor: 'var(--accent-soft)',
                                color: 'var(--accent)',
                                borderRadius: '999px',
                              }}
                            >
                              <AttachmentIcon kind={att.kind} />
                              <span className={att.kind === 'element' || att.kind === 'file' ? 'font-mono-code' : ''}>{att.label}</span>
                              <span className="opacity-70 max-w-[140px] truncate">{att.meta}</span>
                            </button>
                          ))}
                        </div>
                      )}
                      <div
                        className="max-w-[84%] px-4 py-2.5 text-[13.5px] leading-[1.62] theme-smooth"
                        style={{
                          backgroundColor: 'var(--bg-user-bubble)',
                          color: 'var(--text-primary)',
                          borderRadius: 'var(--radius-card)',
                          borderBottomRightRadius: '4px',
                          boxShadow: 'var(--shadow-pill)',
                        }}
                      >
                        {renderInlineCode(msg.content)}
                      </div>
                    </motion.div>
                  );
                }

                const msgAgent = agentMap.get(msg.agentId ?? conversation.agentId) ?? currentAgent;

                return (
                  <motion.div
                    key={msg.id}
                    initial={{ opacity: 0, y: 8 }}
                    animate={{ opacity: 1, y: 0 }}
                    transition={{ type: 'spring', stiffness: 460, damping: 28, mass: 0.72 }}
                    className="flex items-start gap-3"
                  >
                    <div className="mt-0.5 shrink-0">
                      <AgentIcon
                        iconKey={msgAgent?.iconKey ?? 'custom'}
                        color={msgAgent?.color ?? '#3b6ef6'}
                        size={28}
                      />
                    </div>

                    <div className="flex-1 min-w-0 pt-0.5 pb-1.5">
                      <div className="flex items-center gap-2 mb-1.5">
                        <span className="text-[12.5px] font-semibold" style={{ color: 'var(--text-primary)' }}>
                          {msgAgent?.name}
                        </span>
                        <span className="text-[10.5px] font-mono-code" style={{ color: 'var(--text-muted)' }}>
                          {msgAgent?.protocol}
                        </span>
                      </div>

                      {msg.toolSteps && msg.toolSteps.length > 0 && (
                        <ToolStepsCluster steps={msg.toolSteps} />
                      )}

                      <p className="text-[13.5px] leading-[1.68]" style={{ color: 'var(--text-primary)' }}>
                        {renderInlineCode(msg.content)}
                      </p>

                      {msg.canvasBadge && (
                        <motion.button
                          type="button"
                          whileHover={{ x: 2 }}
                          whileTap={{ scale: 0.97 }}
                          onClick={onFocusCanvas}
                          className="mt-3 inline-flex items-center gap-2 px-3 py-1.5 text-[12px] font-medium cursor-pointer"
                          style={{
                            backgroundColor: 'var(--accent-soft)',
                            color: 'var(--accent)',
                            borderRadius: 'var(--radius-control)',
                          }}
                        >
                          <Layers size={13.5} />
                          <span>{msg.canvasBadge.label}</span>
                          <ChevronRight size={13} />
                        </motion.button>
                      )}

                      {msg.permission && (
                        <PermissionCard
                          message={msg}
                          onDecide={(decision) => onHandlePermission(msg.id, decision)}
                        />
                      )}
                    </div>
                  </motion.div>
                );
              })}

              {/* Tactile thinking state */}
              <AnimatePresence>
                {isThinking && currentAgent && (
                  <motion.div
                    initial={{ opacity: 0, y: 8 }}
                    animate={{ opacity: 1, y: 0 }}
                    exit={{ opacity: 0, y: -4 }}
                    className="flex items-center gap-3"
                  >
                    <AgentIcon iconKey={currentAgent.iconKey} color={currentAgent.color} size={28} />
                    <div
                      className="inline-flex items-center gap-2.5 px-3.5 py-2"
                      style={{
                        backgroundColor: 'var(--bg-surface)',
                        borderRadius: '999px',
                        boxShadow: 'var(--shadow-pill)',
                      }}
                    >
                      <span className="flex items-center gap-1">
                        {[0, 1, 2].map((i) => (
                          <motion.span
                            key={i}
                            animate={{ y: [0, -3.5, 0], opacity: [0.4, 1, 0.4] }}
                            transition={{
                              duration: 0.85,
                              repeat: Infinity,
                              delay: i * 0.14,
                              ease: 'easeInOut',
                            }}
                            className="w-1.5 h-1.5 rounded-full"
                            style={{ backgroundColor: currentAgent.color }}
                          />
                        ))}
                      </span>
                      <span className="text-[12px]" style={{ color: 'var(--text-secondary)' }}>
                        {currentAgent.shortName} 正在思考…
                      </span>
                    </div>
                  </motion.div>
                )}
              </AnimatePresence>
            </motion.div>
          )}
        </AnimatePresence>
      </div>

      {/* Floating Bottom Composer (zero border, crisp elevation) */}
      <div className="px-4 pb-4 pt-1.5 shrink-0">
        <div
          className="max-w-[700px] mx-auto p-3 theme-smooth"
          style={{
            backgroundColor: 'var(--bg-surface)',
            borderRadius: 'var(--radius-pane)',
            boxShadow: 'var(--shadow-card-hover)',
          }}
        >
          {/* Pending attachments (e.g. linked Design Canvas snapshot) */}
          <AnimatePresence initial={false}>
            {pendingAttachments.length > 0 && (
              <motion.div
                initial={{ opacity: 0, height: 0, marginBottom: 0 }}
                animate={{ opacity: 1, height: 'auto', marginBottom: 8 }}
                exit={{ opacity: 0, height: 0, marginBottom: 0 }}
                className="flex flex-wrap gap-1.5 overflow-hidden"
              >
                {pendingAttachments.map((att) => (
                  <motion.span
                    key={att.id}
                    initial={{ scale: 0.88, opacity: 0 }}
                    animate={{ scale: 1, opacity: 1 }}
                    exit={{ scale: 0.88, opacity: 0 }}
                    className="inline-flex items-center gap-1.5 pl-2.5 pr-1.5 py-1 text-[11.5px] font-medium"
                    style={{
                      backgroundColor: 'var(--accent-soft)',
                      color: 'var(--accent)',
                      borderRadius: '999px',
                    }}
                  >
                    <AttachmentIcon kind={att.kind} />
                    <span className={att.kind === 'element' || att.kind === 'file' ? 'font-mono-code' : ''}>{att.label}</span>
                    <span className="opacity-70 max-w-[160px] truncate">{att.meta}</span>
                    <button
                      type="button"
                      onClick={() => onRemoveAttachment(att.id)}
                      className="w-4 h-4 rounded-full flex items-center justify-center cursor-pointer hover:bg-black/10"
                    >
                      <X size={10.5} />
                    </button>
                  </motion.span>
                ))}
              </motion.div>
            )}
          </AnimatePresence>

          <textarea
            ref={textareaRef}
            rows={1}
            value={input}
            onChange={(e) => setInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey) {
                e.preventDefault();
                submit();
              }
            }}
            placeholder={
              currentAgent
                ? `给 ${currentAgent.name} 留个话…`
                : '说说你想做什么…'
            }
            className="w-full resize-none bg-transparent outline-none text-[13.5px] leading-relaxed px-1.5 max-h-[140px]"
            style={{ color: 'var(--text-primary)' }}
          />

          <div className="mt-2 flex items-center justify-between gap-2">
            <div className="flex items-center gap-1.5 flex-wrap">
              {/* Composer Agent Switcher */}
              {currentAgent && (
                <div className="relative">
                  <motion.button
                    type="button"
                    whileTap={{ scale: 0.96 }}
                    onClick={() => setAgentMenuOpen((v) => (v === 'composer' ? null : 'composer'))}
                    className="h-7 pl-1.5 pr-2 inline-flex items-center gap-1.5 text-[12px] font-medium cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
                    style={{
                      backgroundColor: 'var(--bg-sunken)',
                      color: 'var(--text-primary)',
                      borderRadius: '999px',
                    }}
                  >
                    <AgentIcon iconKey={currentAgent.iconKey} color={currentAgent.color} size={18} />
                    <span>{currentAgent.shortName}</span>
                    <ChevronDown size={11.5} style={{ color: 'var(--text-muted)' }} />
                  </motion.button>
                  {renderAgentDropdown('composer')}
                </div>
              )}

              {/* Permission mode selector */}
              <div className="relative">
                <TactileTooltip content={PERMISSION_META[permissionMode].tip} side="top">
                  <motion.button
                    type="button"
                    whileTap={{ scale: 0.96 }}
                    onClick={() => setModeMenuOpen((v) => !v)}
                    className="h-7 px-2.5 inline-flex items-center gap-1 text-[11.5px] font-medium cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
                    style={{
                      backgroundColor: 'var(--bg-sunken)',
                      color: 'var(--text-secondary)',
                      borderRadius: '999px',
                    }}
                  >
                    <span>{PERMISSION_META[permissionMode].label}</span>
                    <ChevronDown size={11} style={{ color: 'var(--text-muted)' }} />
                  </motion.button>
                </TactileTooltip>

                <AnimatePresence>
                  {modeMenuOpen && (
                    <>
                      <div className="fixed inset-0 z-40" onClick={() => setModeMenuOpen(false)} />
                      <motion.div
                        initial={{ opacity: 0, scale: 0.94, y: 6 }}
                        animate={{ opacity: 1, scale: 1, y: 0 }}
                        exit={{ opacity: 0, scale: 0.95, y: 4 }}
                        transition={{ type: 'spring', stiffness: 520, damping: 30 }}
                        className="absolute left-0 bottom-full mb-2 z-50 w-[228px] p-1.5"
                        style={{
                          backgroundColor: 'var(--bg-surface)',
                          borderRadius: 'var(--radius-card)',
                          boxShadow: 'var(--shadow-float)',
                        }}
                      >
                        {(['supervised', 'auto', 'plan'] as PermissionMode[]).map((mode) => {
                          const active = mode === permissionMode;
                          return (
                            <button
                              key={mode}
                              type="button"
                              onClick={() => {
                                onChangePermissionMode(mode);
                                setModeMenuOpen(false);
                              }}
                              className="w-full text-left px-2.5 py-2 cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
                              style={{
                                borderRadius: 'var(--radius-control)',
                                backgroundColor: active ? 'var(--accent-soft)' : 'transparent',
                              }}
                            >
                              <div className="flex items-center justify-between text-[12px] font-medium" style={{ color: 'var(--text-primary)' }}>
                                <span>{PERMISSION_META[mode].label}</span>
                                {active && <Check size={13} style={{ color: 'var(--accent)' }} />}
                              </div>
                              <div className="text-[11px] mt-0.5" style={{ color: 'var(--text-muted)' }}>
                                {PERMISSION_META[mode].tip}
                              </div>
                            </button>
                          );
                        })}
                      </motion.div>
                    </>
                  )}
                </AnimatePresence>
              </div>

              {/* Quick attach Design Canvas snapshot */}
              <TactileTooltip content="附上右侧设计画布快照" side="top">
                <motion.button
                  type="button"
                  whileTap={{ scale: 0.92 }}
                  onClick={onAttachCanvas}
                  className="h-7 w-7 inline-flex items-center justify-center cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
                  style={{
                    borderRadius: '999px',
                    color: pendingAttachments.some((a) => a.kind === 'canvas')
                      ? 'var(--accent)'
                      : 'var(--text-muted)',
                    backgroundColor: pendingAttachments.some((a) => a.kind === 'canvas')
                      ? 'var(--accent-soft)'
                      : 'transparent',
                  }}
                >
                  <Layers size={14.5} />
                </motion.button>
              </TactileTooltip>
            </div>

            {/* Send / Stop button */}
            {isThinking ? (
              <motion.button
                type="button"
                whileHover={{ scale: 1.05 }}
                whileTap={{ scale: 0.92 }}
                onClick={onStopThinking}
                title="停止当前回合"
                className="w-8 h-8 flex items-center justify-center cursor-pointer"
                style={{
                  backgroundColor: 'var(--status-danger-soft)',
                  color: 'var(--status-danger)',
                  borderRadius: 'var(--radius-control)',
                }}
              >
                <Square size={12} fill="currentColor" />
              </motion.button>
            ) : (
              <motion.button
                type="button"
                whileHover={input.trim() || pendingAttachments.length > 0 ? { scale: 1.05, y: -1 } : undefined}
                whileTap={input.trim() || pendingAttachments.length > 0 ? { scale: 0.92 } : undefined}
                disabled={!input.trim() && pendingAttachments.length === 0}
                onClick={submit}
                className="w-8 h-8 flex items-center justify-center cursor-pointer disabled:cursor-not-allowed transition-opacity"
                style={{
                  backgroundColor:
                    input.trim() || pendingAttachments.length > 0 ? 'var(--accent)' : 'var(--bg-sunken)',
                  color:
                    input.trim() || pendingAttachments.length > 0 ? '#ffffff' : 'var(--text-muted)',
                  borderRadius: 'var(--radius-control)',
                  boxShadow:
                    input.trim() || pendingAttachments.length > 0
                      ? '0 4px 12px -2px var(--accent-glow)'
                      : 'none',
                }}
              >
                <ArrowUp size={16} strokeWidth={2.4} />
              </motion.button>
            )}
          </div>
        </div>
      </div>
    </section>
  );
}
