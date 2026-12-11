import { useState, useEffect, useRef } from 'react';
import { motion, AnimatePresence } from 'framer-motion';
import { Search, Plus, Radar, Settings, CornerDownLeft } from 'lucide-react';
import type { Conversation, LocalAgent, ProjectFolder } from '../types';
import { AgentIcon } from './AgentIcons';

interface CommandPaletteProps {
  open: boolean;
  projects: ProjectFolder[];
  conversations: Conversation[];
  agents: LocalAgent[];
  onClose: () => void;
  onSelectConversation: (id: string) => void;
  onStartNewWithAgent: (agentId: string) => void;
  onOpenAgentHub: () => void;
  onOpenSettings: () => void;
}

export function CommandPalette({
  open,
  projects,
  conversations,
  agents,
  onClose,
  onSelectConversation,
  onStartNewWithAgent,
  onOpenAgentHub,
  onOpenSettings,
}: CommandPaletteProps) {
  const [query, setQuery] = useState('');
  const inputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (open) {
      setQuery('');
      window.setTimeout(() => inputRef.current?.focus(), 20);
    }
  }, [open]);

  const q = query.trim().toLowerCase();
  const agentMap = new Map(agents.map((a) => [a.id, a]));
  const projectMap = new Map(projects.map((p) => [p.id, p]));

  const matchedConversations = conversations.filter((c) => {
    if (!q) return true;
    const pName = projectMap.get(c.projectId)?.name ?? '';
    const aName = agentMap.get(c.agentId)?.name ?? '';
    return (
      c.title.toLowerCase().includes(q) ||
      pName.toLowerCase().includes(q) ||
      aName.toLowerCase().includes(q)
    );
  });

  const matchedAgents = agents.filter(
    (a) => a.enabled && (!q || a.name.toLowerCase().includes(q) || a.protocol.toLowerCase().includes(q)),
  );

  return (
    <AnimatePresence>
      {open && (
        <div className="fixed inset-0 z-[80] flex items-start justify-center pt-[13vh] px-4">
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.14 }}
            onClick={onClose}
            className="absolute inset-0"
            style={{ backgroundColor: 'var(--backdrop-overlay)', backdropFilter: 'blur(4px)' }}
          />

          <motion.div
            initial={{ opacity: 0, scale: 0.95, y: -10 }}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            exit={{ opacity: 0, scale: 0.96, y: -6 }}
            transition={{ type: 'spring', stiffness: 520, damping: 32 }}
            className="relative z-10 w-full max-w-[520px] p-2.5 overflow-hidden"
            style={{
              backgroundColor: 'var(--bg-surface)',
              borderRadius: 'var(--radius-pane)',
              boxShadow: 'var(--shadow-float)',
            }}
          >
            {/* Search input */}
            <div
              className="flex items-center gap-2.5 px-3.5 h-11"
              style={{
                backgroundColor: 'var(--bg-sunken)',
                borderRadius: 'var(--radius-card)',
                boxShadow: 'var(--shadow-inset)',
              }}
            >
              <Search size={16} style={{ color: 'var(--text-muted)' }} />
              <input
                ref={inputRef}
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="搜对话、换 Agent，或者输入想做的事…"
                className="flex-1 bg-transparent outline-none text-[13.5px]"
                style={{ color: 'var(--text-primary)' }}
              />
              <kbd
                className="text-[10.5px] font-mono-code px-1.5 py-0.5 rounded-md"
                style={{ backgroundColor: 'var(--bg-surface)', color: 'var(--text-muted)' }}
              >
                Esc
              </kbd>
            </div>

            <div className="max-h-[340px] soft-scroll mt-2 space-y-2.5 px-0.5 pb-1">
              {/* Quick launch with local agent */}
              {matchedAgents.length > 0 && (
                <div>
                  <div className="px-2.5 py-1 text-[11px] font-medium" style={{ color: 'var(--text-muted)' }}>
                    快速发起新对话
                  </div>
                  <div className="grid grid-cols-2 gap-1.5">
                    {matchedAgents.slice(0, 4).map((ag) => (
                      <button
                        key={ag.id}
                        type="button"
                        onClick={() => {
                          onStartNewWithAgent(ag.id);
                          onClose();
                        }}
                        className="px-2.5 py-2 flex items-center gap-2.5 text-left cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
                        style={{
                          backgroundColor: 'var(--bg-surface-alt)',
                          borderRadius: 'var(--radius-control)',
                        }}
                      >
                        <AgentIcon iconKey={ag.iconKey} color={ag.color} size={24} />
                        <div className="min-w-0 flex-1">
                          <div className="text-[12.5px] font-medium truncate" style={{ color: 'var(--text-primary)' }}>
                            {ag.name}
                          </div>
                          <div className="text-[10px] font-mono-code" style={{ color: 'var(--text-muted)' }}>
                            {ag.protocol}
                          </div>
                        </div>
                        <Plus size={13} style={{ color: 'var(--text-muted)' }} />
                      </button>
                    ))}
                  </div>
                </div>
              )}

              {/* Conversations */}
              {matchedConversations.length > 0 && (
                <div>
                  <div className="px-2.5 py-1 text-[11px] font-medium" style={{ color: 'var(--text-muted)' }}>
                    项目对话
                  </div>
                  <div className="space-y-0.5">
                    {matchedConversations.map((c) => {
                      const ag = agentMap.get(c.agentId);
                      const proj = projectMap.get(c.projectId);
                      return (
                        <button
                          key={c.id}
                          type="button"
                          onClick={() => {
                            onSelectConversation(c.id);
                            onClose();
                          }}
                          className="group w-full px-2.5 py-2 flex items-center justify-between gap-2 cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
                          style={{ borderRadius: 'var(--radius-control)' }}
                        >
                          <span className="flex items-center gap-2.5 min-w-0">
                            <AgentIcon
                              iconKey={ag?.iconKey ?? 'custom'}
                              color={ag?.color ?? '#3b6ef6'}
                              size={22}
                            />
                            <span className="text-[13px] truncate" style={{ color: 'var(--text-primary)' }}>
                              {c.title}
                            </span>
                            {proj && (
                              <span className="text-[11px] shrink-0" style={{ color: 'var(--text-muted)' }}>
                                {proj.name}
                              </span>
                            )}
                          </span>
                          <CornerDownLeft
                            size={12.5}
                            className="opacity-0 group-hover:opacity-100 transition-opacity shrink-0"
                            style={{ color: 'var(--text-muted)' }}
                          />
                        </button>
                      );
                    })}
                  </div>
                </div>
              )}

              {/* Quick actions */}
              <div>
                <div className="px-2.5 py-1 text-[11px] font-medium" style={{ color: 'var(--text-muted)' }}>
                  常用入口
                </div>
                <div className="flex flex-wrap gap-1.5 px-1">
                  <button
                    type="button"
                    onClick={() => {
                      onClose();
                      onOpenAgentHub();
                    }}
                    className="h-8 px-3 inline-flex items-center gap-1.5 text-[12px] font-medium cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
                    style={{
                      backgroundColor: 'var(--bg-sunken)',
                      color: 'var(--text-secondary)',
                      borderRadius: '999px',
                    }}
                  >
                    <Radar size={13} />
                    扫描本地 Agent
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      onClose();
                      onOpenSettings();
                    }}
                    className="h-8 px-3 inline-flex items-center gap-1.5 text-[12px] font-medium cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
                    style={{
                      backgroundColor: 'var(--bg-sunken)',
                      color: 'var(--text-secondary)',
                      borderRadius: '999px',
                    }}
                  >
                    <Settings size={13} />
                    完整设置
                  </button>
                </div>
              </div>
            </div>
          </motion.div>
        </div>
      )}
    </AnimatePresence>
  );
}
