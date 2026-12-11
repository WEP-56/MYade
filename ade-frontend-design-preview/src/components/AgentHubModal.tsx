import { useState } from 'react';
import { motion, AnimatePresence } from 'framer-motion';
import {
  Radar,
  Plus,
  ChevronDown,
  X,
  Terminal,
  Check,
} from 'lucide-react';
import type { LocalAgent, ProtocolType, TransportType } from '../types';
import { AgentIcon } from './AgentIcons';
import { TactileBadge, TactileButton, TactileSegmented, TactileSwitch } from './ui/Tactile';

interface AgentManagerContentProps {
  agents: LocalAgent[];
  isScanning: boolean;
  onScan: () => void;
  onToggleAgent: (id: string, enabled: boolean) => void;
  onUpdateAgentArgs: (id: string, args: string) => void;
  onAddCustomAgent: (agent: Omit<LocalAgent, 'id' | 'status' | 'latencyMs' | 'capabilities'>) => void;
}

const CUSTOM_COLORS = ['#d97706', '#0d9488', '#e11d48', '#4f46e5', '#059669'];

export function AgentManagerContent({
  agents,
  isScanning,
  onScan,
  onToggleAgent,
  onUpdateAgentArgs,
  onAddCustomAgent,
}: AgentManagerContentProps) {
  const [expandedId, setExpandedId] = useState<string | null>(null);
  const [showAddForm, setShowAddForm] = useState(false);
  const [name, setName] = useState('');
  const [protocol, setProtocol] = useState<ProtocolType>('ACP');
  const [transport, setTransport] = useState<TransportType>('stdio');
  const [binaryPath, setBinaryPath] = useState('');
  const [launchArgs, setLaunchArgs] = useState('acp');
  const [color, setColor] = useState(CUSTOM_COLORS[0]);

  const handleCreate = (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim() || !binaryPath.trim()) return;
    const trimmed = name.trim();
    onAddCustomAgent({
      name: trimmed,
      shortName: trimmed.split(' ')[0].slice(0, 10),
      iconKey: 'custom',
      color,
      protocol,
      transport,
      version: 'custom',
      binaryPath: binaryPath.trim(),
      launchArgs: launchArgs.trim() || '--acp',
      defaultModel: 'auto',
      enabled: true,
      tagline: '手动接入的自定义协议 Agent',
    });
    setName('');
    setBinaryPath('');
    setLaunchArgs('acp');
    setShowAddForm(false);
  };

  return (
    <div className="space-y-4">
      {/* Top action banner */}
      <div
        className="p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3"
        style={{
          backgroundColor: 'var(--bg-surface-alt)',
          borderRadius: 'var(--radius-card)',
        }}
      >
        <div className="flex items-center gap-3">
          <div
            className="relative w-10 h-10 rounded-[12px] flex items-center justify-center shrink-0"
            style={{ backgroundColor: 'var(--accent-soft)', color: 'var(--accent)' }}
          >
            {isScanning && (
              <motion.span
                initial={{ scale: 0.7, opacity: 0.7 }}
                animate={{ scale: 1.75, opacity: 0 }}
                transition={{ duration: 0.9, repeat: Infinity, ease: 'easeOut' }}
                className="absolute inset-0 rounded-[12px]"
                style={{ backgroundColor: 'var(--accent-glow)' }}
              />
            )}
            <motion.span
              animate={isScanning ? { rotate: 360 } : { rotate: 0 }}
              transition={isScanning ? { duration: 1.1, repeat: Infinity, ease: 'linear' } : { duration: 0.2 }}
              className="inline-flex"
            >
              <Radar size={19} />
            </motion.span>
          </div>
          <div>
            <div className="text-[13.5px] font-semibold" style={{ color: 'var(--text-primary)' }}>
              {isScanning ? '正在翻找本机 PATH、Scoop 与 npm 目录…' : `已发现 ${agents.length} 个本地 AI Agent`}
            </div>
            <div className="text-[11.5px] mt-0.5" style={{ color: 'var(--text-muted)' }}>
              只做停机坪，不卖飞机票——全部通过本地 ACP / JSON-RPC 2.0 协议直连。
            </div>
          </div>
        </div>

        <div className="flex items-center gap-2 shrink-0">
          <TactileButton variant="surface" size="sm" onClick={() => setShowAddForm((v) => !v)}>
            <Plus size={14} />
            手动接入
          </TactileButton>
          <TactileButton variant="primary" size="sm" disabled={isScanning} onClick={onScan}>
            <Radar size={14} />
            {isScanning ? '扫描中…' : '扫描本机'}
          </TactileButton>
        </div>
      </div>

      {/* Add custom ACP / JSON-RPC agent form */}
      <AnimatePresence initial={false}>
        {showAddForm && (
          <motion.form
            onSubmit={handleCreate}
            initial={{ opacity: 0, height: 0 }}
            animate={{ opacity: 1, height: 'auto' }}
            exit={{ opacity: 0, height: 0 }}
            transition={{ type: 'spring', stiffness: 460, damping: 34 }}
            className="overflow-hidden"
          >
            <div
              className="p-4 space-y-3"
              style={{
                backgroundColor: 'var(--bg-surface)',
                borderRadius: 'var(--radius-card)',
                boxShadow: 'var(--shadow-card)',
              }}
            >
              <div className="flex items-center justify-between">
                <span className="text-[13px] font-semibold" style={{ color: 'var(--text-primary)' }}>
                  接入自定义协议 Agent
                </span>
                <button
                  type="button"
                  onClick={() => setShowAddForm(false)}
                  className="p-1 rounded-md cursor-pointer hover:bg-[var(--bg-surface-hover)]"
                  style={{ color: 'var(--text-muted)' }}
                >
                  <X size={14} />
                </button>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                <label className="space-y-1 block">
                  <span className="text-[11.5px] font-medium" style={{ color: 'var(--text-secondary)' }}>
                    显示名称
                  </span>
                  <input
                    required
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    placeholder="如 Gemini CLI / Aider"
                    className="w-full h-8 px-3 text-[12.5px] outline-none"
                    style={{
                      backgroundColor: 'var(--bg-sunken)',
                      borderRadius: 'var(--radius-control)',
                      color: 'var(--text-primary)',
                      boxShadow: 'var(--shadow-inset)',
                    }}
                  />
                </label>

                <label className="space-y-1 block">
                  <span className="text-[11.5px] font-medium" style={{ color: 'var(--text-secondary)' }}>
                    可执行文件路径 / 命令
                  </span>
                  <input
                    required
                    value={binaryPath}
                    onChange={(e) => setBinaryPath(e.target.value)}
                    placeholder="如 gemini.cmd 或 ws://127.0.0.1:8080"
                    className="w-full h-8 px-3 text-[12px] font-mono-code outline-none"
                    style={{
                      backgroundColor: 'var(--bg-sunken)',
                      borderRadius: 'var(--radius-control)',
                      color: 'var(--text-primary)',
                      boxShadow: 'var(--shadow-inset)',
                    }}
                  />
                </label>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5 items-end">
                <div className="space-y-1">
                  <span className="text-[11.5px] font-medium block" style={{ color: 'var(--text-secondary)' }}>
                    通信协议
                  </span>
                  <TactileSegmented
                    layoutId="add-agent-proto"
                    size="sm"
                    fullWidth
                    value={protocol}
                    onChange={setProtocol}
                    options={[
                      { value: 'ACP', label: 'ACP' },
                      { value: 'JSON-RPC 2.0', label: 'JSON-RPC' },
                    ]}
                  />
                </div>

                <div className="space-y-1">
                  <span className="text-[11.5px] font-medium block" style={{ color: 'var(--text-secondary)' }}>
                    传输层
                  </span>
                  <TactileSegmented
                    layoutId="add-agent-transport"
                    size="sm"
                    fullWidth
                    value={transport}
                    onChange={setTransport}
                    options={[
                      { value: 'stdio', label: 'stdio' },
                      { value: 'WebSocket', label: 'WS' },
                    ]}
                  />
                </div>

                <label className="space-y-1 block">
                  <span className="text-[11.5px] font-medium" style={{ color: 'var(--text-secondary)' }}>
                    启动参数
                  </span>
                  <input
                    value={launchArgs}
                    onChange={(e) => setLaunchArgs(e.target.value)}
                    placeholder="--acp"
                    className="w-full h-8 px-3 text-[12px] font-mono-code outline-none"
                    style={{
                      backgroundColor: 'var(--bg-sunken)',
                      borderRadius: 'var(--radius-control)',
                      color: 'var(--text-primary)',
                      boxShadow: 'var(--shadow-inset)',
                    }}
                  />
                </label>
              </div>

              <div className="flex items-center justify-between pt-1">
                <div className="flex items-center gap-2">
                  <span className="text-[11.5px]" style={{ color: 'var(--text-muted)' }}>
                    图标色标
                  </span>
                  {CUSTOM_COLORS.map((c) => (
                    <button
                      key={c}
                      type="button"
                      onClick={() => setColor(c)}
                      className="w-5 h-5 rounded-full flex items-center justify-center cursor-pointer transition-transform hover:scale-110"
                      style={{
                        backgroundColor: c,
                        boxShadow: color === c ? '0 0 0 2px var(--bg-surface), 0 0 0 3.5px var(--accent)' : 'none',
                      }}
                    >
                      {color === c && <Check size={11} className="text-white" strokeWidth={3} />}
                    </button>
                  ))}
                </div>

                <TactileButton type="submit" variant="primary" size="sm">
                  确认接入
                </TactileButton>
              </div>
            </div>
          </motion.form>
        )}
      </AnimatePresence>

      {/* Agent Cards List */}
      <div className="space-y-2.5">
        {agents.map((agent) => {
          const isOpen = expandedId === agent.id;
          return (
            <motion.div
              layout
              key={agent.id}
              initial={{ opacity: 0, y: 6 }}
              animate={{ opacity: 1, y: 0 }}
              className="p-3.5 theme-smooth"
              style={{
                backgroundColor: 'var(--bg-surface)',
                borderRadius: 'var(--radius-card)',
                boxShadow: 'var(--shadow-card)',
                opacity: agent.enabled ? 1 : 0.65,
              }}
            >
              <div className="flex items-center justify-between gap-3">
                <div className="flex items-center gap-3 min-w-0">
                  <AgentIcon iconKey={agent.iconKey} color={agent.color} size={38} />
                  <div className="min-w-0">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="text-[13.5px] font-semibold" style={{ color: 'var(--text-primary)' }}>
                        {agent.name}
                      </span>
                      <TactileBadge tone="mono">
                        {agent.protocol} · {agent.transport}
                      </TactileBadge>
                      <span className="text-[11px] font-mono-code" style={{ color: 'var(--text-muted)' }}>
                        {agent.version}
                      </span>
                    </div>
                    <p className="text-[12px] truncate mt-0.5" style={{ color: 'var(--text-secondary)' }}>
                      {agent.tagline}
                    </p>
                  </div>
                </div>

                <div className="flex items-center gap-2.5 shrink-0">
                  <span
                    className="hidden sm:inline-flex items-center gap-1 text-[11px] font-mono-code"
                    style={{ color: agent.enabled ? 'var(--status-ok)' : 'var(--text-muted)' }}
                  >
                    <span
                      className="w-1.5 h-1.5 rounded-full"
                      style={{ backgroundColor: agent.enabled ? 'var(--status-ok)' : 'var(--text-muted)' }}
                    />
                    {agent.enabled ? `${agent.latencyMs}ms` : '已停用'}
                  </span>
                  <TactileSwitch
                    checked={agent.enabled}
                    onChange={(v) => onToggleAgent(agent.id, v)}
                    size="sm"
                  />
                  <button
                    type="button"
                    onClick={() => setExpandedId(isOpen ? null : agent.id)}
                    className="w-7 h-7 flex items-center justify-center rounded-[8px] cursor-pointer hover:bg-[var(--bg-surface-hover)] transition-colors"
                    style={{ color: 'var(--text-muted)' }}
                    title="展开协议与启动参数"
                  >
                    <motion.span animate={{ rotate: isOpen ? 180 : 0 }} className="inline-flex">
                      <ChevronDown size={15} />
                    </motion.span>
                  </button>
                </div>
              </div>

              <AnimatePresence initial={false}>
                {isOpen && (
                  <motion.div
                    initial={{ opacity: 0, height: 0, marginTop: 0 }}
                    animate={{ opacity: 1, height: 'auto', marginTop: 12 }}
                    exit={{ opacity: 0, height: 0, marginTop: 0 }}
                    transition={{ type: 'spring', stiffness: 460, damping: 34 }}
                    className="overflow-hidden"
                  >
                    <div
                      className="p-3 space-y-2.5"
                      style={{
                        backgroundColor: 'var(--bg-sunken)',
                        borderRadius: 'var(--radius-control)',
                        boxShadow: 'var(--shadow-inset)',
                      }}
                    >
                      <div className="flex items-center gap-2 text-[11.5px] font-mono-code overflow-x-auto" style={{ color: 'var(--text-secondary)' }}>
                        <Terminal size={12.5} className="shrink-0" style={{ color: 'var(--text-muted)' }} />
                        <span className="truncate">{agent.binaryPath}</span>
                      </div>

                      <div className="flex flex-col sm:flex-row sm:items-center gap-2">
                        <span className="text-[11.5px] shrink-0" style={{ color: 'var(--text-muted)' }}>
                          启动参数：
                        </span>
                        <input
                          value={agent.launchArgs}
                          onChange={(e) => onUpdateAgentArgs(agent.id, e.target.value)}
                          className="flex-1 h-7 px-2.5 text-[11.5px] font-mono-code outline-none"
                          style={{
                            backgroundColor: 'var(--bg-surface)',
                            borderRadius: 'var(--radius-sm)',
                            color: 'var(--text-primary)',
                            boxShadow: 'var(--shadow-pill)',
                          }}
                        />
                      </div>

                      <div className="flex items-center gap-1.5 flex-wrap pt-0.5">
                        {agent.capabilities.map((cap) => (
                          <span
                            key={cap}
                            className="text-[10.5px] px-2 py-0.5 font-medium"
                            style={{
                              backgroundColor: 'var(--bg-surface)',
                              color: 'var(--text-secondary)',
                              borderRadius: '999px',
                            }}
                          >
                            {cap}
                          </span>
                        ))}
                      </div>
                    </div>
                  </motion.div>
                )}
              </AnimatePresence>
            </motion.div>
          );
        })}
      </div>
    </div>
  );
}

interface AgentHubModalProps {
  open: boolean;
  onClose: () => void;
  agents: LocalAgent[];
  isScanning: boolean;
  onScan: () => void;
  onToggleAgent: (id: string, enabled: boolean) => void;
  onUpdateAgentArgs: (id: string, args: string) => void;
  onAddCustomAgent: (agent: Omit<LocalAgent, 'id' | 'status' | 'latencyMs' | 'capabilities'>) => void;
}

export function AgentHubModal({
  open,
  onClose,
  ...rest
}: AgentHubModalProps) {
  return (
    <AnimatePresence>
      {open && (
        <div className="fixed inset-0 z-[70] flex items-center justify-center p-4">
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.16 }}
            onClick={onClose}
            className="absolute inset-0"
            style={{ backgroundColor: 'var(--backdrop-overlay)', backdropFilter: 'blur(5px)' }}
          />
          <motion.div
            initial={{ opacity: 0, scale: 0.94, y: 10 }}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            exit={{ opacity: 0, scale: 0.96, y: 8 }}
            transition={{ type: 'spring', stiffness: 460, damping: 32 }}
            className="relative z-10 w-full max-w-[680px] max-h-[82vh] flex flex-col overflow-hidden"
            style={{
              backgroundColor: 'var(--bg-pane-main)',
              borderRadius: 'var(--radius-pane)',
              boxShadow: 'var(--shadow-float)',
            }}
          >
            <div className="px-5 pt-4 pb-3 flex items-center justify-between shrink-0">
              <div>
                <h2 className="text-[16px] font-semibold" style={{ color: 'var(--text-primary)' }}>
                  本地 Agent 停机坪
                </h2>
                <p className="text-[12px]" style={{ color: 'var(--text-muted)' }}>
                  检索、开关与定制你设备上的 Codex、Claude Code、Pi、OpenCode 等工具
                </p>
              </div>
              <TactileButton variant="ghost" size="icon" onClick={onClose}>
                <X size={16} />
              </TactileButton>
            </div>
            <div className="flex-1 soft-scroll px-5 pb-5">
              <AgentManagerContent {...rest} />
            </div>
          </motion.div>
        </div>
      )}
    </AnimatePresence>
  );
}
