import { useState } from 'react';
import { motion, AnimatePresence } from 'framer-motion';
import {
  ChevronRight,
  Folder,
  FolderOpen,
  FolderPlus,
  Plus,
  Trash2,
  Radar,
  Check,
  X,
} from 'lucide-react';
import type { Conversation, LocalAgent, ProjectFolder } from '../types';
import { AgentIcon } from './AgentIcons';
import { TactileButton, TactileTooltip } from './ui/Tactile';

interface SidebarProps {
  projects: ProjectFolder[];
  conversations: Conversation[];
  agents: LocalAgent[];
  activeConversationId: string | null;
  draftProjectId: string | null;
  onSelectConversation: (id: string) => void;
  onToggleProject: (id: string) => void;
  onStartNewSession: (projectId: string) => void;
  onCreateProject: (name: string) => void;
  onRequestDeleteConversation: (conv: Conversation) => void;
  onOpenAgentHub: () => void;
}

export function Sidebar({
  projects,
  conversations,
  agents,
  activeConversationId,
  draftProjectId,
  onSelectConversation,
  onToggleProject,
  onStartNewSession,
  onCreateProject,
  onRequestDeleteConversation,
  onOpenAgentHub,
}: SidebarProps) {
  const [addingProject, setAddingProject] = useState(false);
  const [newProjectName, setNewProjectName] = useState('');

  const agentMap = new Map(agents.map((a) => [a.id, a]));
  const enabledAgents = agents.filter((a) => a.enabled);

  const handleSubmitProject = (e: React.FormEvent) => {
    e.preventDefault();
    const trimmed = newProjectName.trim();
    if (!trimmed) return;
    onCreateProject(trimmed);
    setNewProjectName('');
    setAddingProject(false);
  };

  return (
    <aside
      className="h-full flex flex-col select-none theme-smooth overflow-hidden"
      style={{
        backgroundColor: 'var(--bg-pane-side)',
        borderRadius: 'var(--radius-pane)',
        boxShadow: 'var(--shadow-pane)',
      }}
    >
      <div className="h-full min-w-[206px] flex flex-col">
      {/* Top concise header */}
      <div className="px-3.5 pt-3.5 pb-2 flex items-center justify-between shrink-0">
        <span className="text-[12px] font-semibold tracking-[0.02em]" style={{ color: 'var(--text-secondary)' }}>
          项目目录
        </span>
        <div className="flex items-center gap-1">
          <TactileTooltip content="导入 / 新建项目目录" side="bottom">
            <TactileButton
              variant="ghost"
              size="icon-sm"
              onClick={() => setAddingProject((v) => !v)}
            >
              <FolderPlus size={15} strokeWidth={1.9} />
            </TactileButton>
          </TactileTooltip>
          <TactileTooltip content="新建对话 (Ctrl+N)" side="bottom">
            <TactileButton
              variant="soft"
              size="icon-sm"
              onClick={() => onStartNewSession(projects[0]?.id ?? 'proj-lumina')}
            >
              <Plus size={15} strokeWidth={2.2} />
            </TactileButton>
          </TactileTooltip>
        </div>
      </div>

      {/* Inline quick new project input */}
      <AnimatePresence initial={false}>
        {addingProject && (
          <motion.form
            onSubmit={handleSubmitProject}
            initial={{ opacity: 0, height: 0, marginBottom: 0 }}
            animate={{ opacity: 1, height: 'auto', marginBottom: 6 }}
            exit={{ opacity: 0, height: 0, marginBottom: 0 }}
            transition={{ type: 'spring', stiffness: 460, damping: 32 }}
            className="px-3 overflow-hidden"
          >
            <div
              className="flex items-center gap-1.5 p-1.5"
              style={{
                backgroundColor: 'var(--bg-surface)',
                borderRadius: 'var(--radius-control)',
                boxShadow: 'var(--shadow-pill)',
              }}
            >
              <Folder size={14} className="ml-1 shrink-0" style={{ color: 'var(--accent)' }} />
              <input
                autoFocus
                value={newProjectName}
                onChange={(e) => setNewProjectName(e.target.value)}
                placeholder="输入目录名，如 my-app"
                className="flex-1 min-w-0 bg-transparent text-[12.5px] outline-none"
                style={{ color: 'var(--text-primary)' }}
                onKeyDown={(e) => {
                  if (e.key === 'Escape') {
                    setAddingProject(false);
                    setNewProjectName('');
                  }
                }}
              />
              <button
                type="submit"
                className="w-6 h-6 flex items-center justify-center rounded-md cursor-pointer"
                style={{ backgroundColor: 'var(--accent-soft)', color: 'var(--accent)' }}
              >
                <Check size={13} />
              </button>
              <button
                type="button"
                onClick={() => {
                  setAddingProject(false);
                  setNewProjectName('');
                }}
                className="w-6 h-6 flex items-center justify-center rounded-md cursor-pointer"
                style={{ color: 'var(--text-muted)' }}
              >
                <X size={13} />
              </button>
            </div>
          </motion.form>
        )}
      </AnimatePresence>

      {/* Tree Folder View (Zero divider lines — tonal blocks & clean indentation) */}
      <div className="flex-1 soft-scroll px-2.5 pb-3 space-y-1.5">
        {projects.map((project) => {
          const folderThreads = conversations.filter((c) => c.projectId === project.id);
          const isDraftHere = activeConversationId === null && draftProjectId === project.id;

          return (
            <div
              key={project.id}
              className="p-1 theme-smooth"
              style={{
                borderRadius: 'var(--radius-card)',
                backgroundColor: project.expanded ? 'var(--bg-surface-alt)' : 'transparent',
              }}
            >
              {/* Project Folder Row */}
              <div className="group flex items-center justify-between h-8 px-2 rounded-[var(--radius-control)] cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]">
                <button
                  type="button"
                  onClick={() => onToggleProject(project.id)}
                  className="flex-1 min-w-0 flex items-center gap-1.5 h-full text-left cursor-pointer"
                >
                  <motion.span
                    animate={{ rotate: project.expanded ? 90 : 0 }}
                    transition={{ type: 'spring', stiffness: 520, damping: 30 }}
                    className="inline-flex shrink-0"
                    style={{ color: 'var(--text-muted)' }}
                  >
                    <ChevronRight size={13.5} strokeWidth={2.2} />
                  </motion.span>

                  <span
                    className="inline-flex items-center justify-center w-[20px] h-[20px] rounded-[6px] shrink-0"
                    style={{ backgroundColor: `${project.color}1a`, color: project.color }}
                  >
                    {project.expanded ? (
                      <FolderOpen size={12.5} strokeWidth={2.1} />
                    ) : (
                      <Folder size={12.5} strokeWidth={2.1} />
                    )}
                  </span>

                  <span
                    className="text-[13px] font-semibold truncate tracking-[-0.01em]"
                    style={{ color: 'var(--text-primary)' }}
                  >
                    {project.name}
                  </span>
                </button>

                <div className="flex items-center gap-1 shrink-0">
                  {!project.expanded && folderThreads.length > 0 && (
                    <span
                      className="text-[10.5px] font-mono-code px-1.5 py-[1px] rounded-full group-hover:hidden"
                      style={{ color: 'var(--text-muted)' }}
                    >
                      {folderThreads.length}
                    </span>
                  )}
                  <motion.button
                    type="button"
                    title={`在 ${project.name} 新建对话`}
                    whileHover={{ scale: 1.1 }}
                    whileTap={{ scale: 0.9 }}
                    onClick={(e) => {
                      e.stopPropagation();
                      onStartNewSession(project.id);
                    }}
                    className="opacity-0 group-hover:opacity-100 focus:opacity-100 w-6 h-6 flex items-center justify-center rounded-[6px] cursor-pointer transition-opacity"
                    style={{
                      backgroundColor: 'var(--bg-surface)',
                      color: 'var(--text-secondary)',
                      boxShadow: 'var(--shadow-pill)',
                    }}
                  >
                    <Plus size={13} strokeWidth={2.2} />
                  </motion.button>
                </div>
              </div>

              {/* Nested Conversations under Project Folder */}
              <AnimatePresence initial={false}>
                {project.expanded && (
                  <motion.div
                    initial={{ height: 0, opacity: 0 }}
                    animate={{ height: 'auto', opacity: 1 }}
                    exit={{ height: 0, opacity: 0 }}
                    transition={{ type: 'spring', stiffness: 460, damping: 34 }}
                    className="overflow-hidden"
                  >
                    <div className="pt-1 pb-0.5 pl-[18px] pr-0.5 space-y-0.5">
                      {isDraftHere && (
                        <div
                          className="relative flex items-center gap-2.5 h-[34px] px-2.5"
                          style={{
                            borderRadius: 'var(--radius-control)',
                            color: 'var(--accent)',
                          }}
                        >
                          <motion.span
                            layoutId="sidebar-active-thread"
                            transition={{ type: 'spring', stiffness: 520, damping: 34 }}
                            className="absolute inset-0"
                            style={{
                              borderRadius: 'var(--radius-control)',
                              backgroundColor: 'var(--bg-active-row)',
                              boxShadow: 'var(--shadow-pill)',
                            }}
                          />
                          <span
                            className="relative z-10 w-[20px] h-[20px] rounded-[6px] flex items-center justify-center shrink-0"
                            style={{ backgroundColor: 'var(--accent-soft)' }}
                          >
                            <Plus size={12} strokeWidth={2.5} />
                          </span>
                          <span className="relative z-10 text-[12.5px] font-medium truncate">
                            新对话…
                          </span>
                        </div>
                      )}

                      {folderThreads.length === 0 && !isDraftHere ? (
                        <button
                          type="button"
                          onClick={() => onStartNewSession(project.id)}
                          className="w-full h-[32px] px-2.5 flex items-center gap-2 text-[12px] cursor-pointer rounded-[var(--radius-control)] hover:bg-[var(--bg-surface-hover)] transition-colors"
                          style={{ color: 'var(--text-muted)' }}
                        >
                          <Plus size={12.5} />
                          <span>开启第一段对话</span>
                        </button>
                      ) : (
                        folderThreads.map((conv) => {
                          const agent = agentMap.get(conv.agentId) ?? agents[0];
                          const isActive = conv.id === activeConversationId;

                          return (
                            <div
                              key={conv.id}
                              onClick={() => onSelectConversation(conv.id)}
                              className="group relative flex items-center gap-2.5 h-[34px] px-2.5 cursor-pointer"
                              style={{ borderRadius: 'var(--radius-control)' }}
                            >
                              {isActive && (
                                <motion.span
                                  layoutId="sidebar-active-thread"
                                  transition={{ type: 'spring', stiffness: 520, damping: 34 }}
                                  className="absolute inset-0"
                                  style={{
                                    borderRadius: 'var(--radius-control)',
                                    backgroundColor: 'var(--bg-active-row)',
                                    boxShadow: 'var(--shadow-pill)',
                                  }}
                                />
                              )}
                              {!isActive && (
                                <span
                                  className="absolute inset-0 opacity-0 group-hover:opacity-100 transition-opacity duration-120"
                                  style={{
                                    borderRadius: 'var(--radius-control)',
                                    backgroundColor: 'var(--bg-surface-hover)',
                                  }}
                                />
                              )}

                              {/* Agent icon clearly identifying which local agent drives this thread */}
                              <span
                                className="relative z-10 shrink-0"
                                title={agent ? `${agent.name} · ${agent.protocol}` : 'Agent'}
                              >
                                <AgentIcon
                                  iconKey={agent?.iconKey ?? 'custom'}
                                  color={agent?.color ?? '#3b6ef6'}
                                  size={20}
                                />
                              </span>

                              {/* Clean single-line title */}
                              <span
                                className={`relative z-10 flex-1 min-w-0 text-[12.5px] truncate ${
                                  isActive ? 'font-medium' : 'font-normal'
                                }`}
                                style={{
                                  color: isActive ? 'var(--text-primary)' : 'var(--text-secondary)',
                                }}
                              >
                                {conv.title}
                              </span>

                              {/* Right subtle status dot OR hover delete */}
                              <span className="relative z-10 flex items-center shrink-0">
                                {conv.isRunning && (
                                  <span
                                    className="w-[7px] h-[7px] rounded-full animate-soft-pulse group-hover:hidden"
                                    style={{ backgroundColor: 'var(--status-ok)' }}
                                    title="正在后台运行"
                                  />
                                )}
                                <button
                                  type="button"
                                  title="删除对话"
                                  onClick={(e) => {
                                    e.stopPropagation();
                                    onRequestDeleteConversation(conv);
                                  }}
                                  className="hidden group-hover:flex w-5 h-5 items-center justify-center rounded-md cursor-pointer hover:bg-[var(--status-danger-soft)] hover:text-[var(--status-danger)] transition-colors"
                                  style={{ color: 'var(--text-muted)' }}
                                >
                                  <Trash2 size={12} />
                                </button>
                              </span>
                            </div>
                          );
                        })
                      )}
                    </div>
                  </motion.div>
                )}
              </AnimatePresence>
            </div>
          );
        })}
      </div>

      {/* Bottom compact Local Agent Radar card */}
      <div className="p-2.5 pt-1 shrink-0">
        <motion.button
          type="button"
          onClick={onOpenAgentHub}
          whileHover={{ y: -1 }}
          whileTap={{ scale: 0.98 }}
          transition={{ type: 'spring', stiffness: 520, damping: 28 }}
          className="w-full px-3 py-2.5 flex items-center justify-between cursor-pointer theme-smooth"
          style={{
            backgroundColor: 'var(--bg-surface)',
            borderRadius: 'var(--radius-card)',
            boxShadow: 'var(--shadow-card)',
          }}
        >
          <div className="flex items-center gap-2.5 min-w-0">
            <div className="flex items-center -space-x-1.5">
              {enabledAgents.slice(0, 4).map((agent) => (
                <span
                  key={agent.id}
                  className="inline-flex rounded-[7px] p-[1.5px]"
                  style={{
                    backgroundColor: 'var(--bg-surface)',
                    boxShadow: '0 1px 3px rgba(0,0,0,0.08)',
                  }}
                >
                  <AgentIcon iconKey={agent.iconKey} color={agent.color} size={20} />
                </span>
              ))}
            </div>
            <div className="flex items-center gap-1.5 min-w-0">
              <span
                className="w-[6px] h-[6px] rounded-full shrink-0"
                style={{ backgroundColor: 'var(--status-ok)' }}
              />
              <span className="text-[12px] font-medium truncate" style={{ color: 'var(--text-primary)' }}>
                {enabledAgents.length} 个本地 Agent
              </span>
            </div>
          </div>
          <Radar size={14} className="shrink-0" style={{ color: 'var(--text-muted)' }} />
        </motion.button>
      </div>
      </div>
    </aside>
  );
}
