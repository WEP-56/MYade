import { useState, type ReactNode } from 'react';
import { motion, AnimatePresence } from 'framer-motion';
import { Globe, PenTool, FileText, GitBranch, SquareTerminal, Plus, X, PanelRight, Check } from 'lucide-react';
import type {
  CanvasItem,
  CanvasStroke,
  DiffFile,
  FileNode,
  LocalAgent,
  ProjectFolder,
  RpcPacket,
  TerminalLine,
  WorkspaceTabKind,
} from '../../types';
import { TactileTooltip } from '../ui/Tactile';
import { BrowserTab } from './BrowserTab';
import { DesignTab } from './DesignTab';
import { FilesTab } from './FilesTab';
import { GitTab } from './GitTab';
import { TerminalTab } from './TerminalTab';

export const WORKSPACE_TAB_META: Record<WorkspaceTabKind, { label: string; icon: ReactNode; hint: string }> = {
  browser: { label: '浏览器', icon: <Globe size={13.5} />, hint: '实时预览本地 dev server' },
  design: { label: '设计', icon: <PenTool size={13.5} />, hint: '画框、便签与草图' },
  files: { label: '文件', icon: <FileText size={13.5} />, hint: '浏览项目文件并引用' },
  git: { label: '变更', icon: <GitBranch size={13.5} />, hint: '审查 Diff 并提交' },
  terminal: { label: '终端', icon: <SquareTerminal size={13.5} />, hint: '本机 Shell 与协议流' },
};

export const WORKSPACE_TAB_ORDER: WorkspaceTabKind[] = ['browser', 'design', 'files', 'git', 'terminal'];

interface WorkspacePanelProps {
  tabs: WorkspaceTabKind[];
  activeTab: WorkspaceTabKind;
  onActivateTab: (kind: WorkspaceTabKind) => void;
  onOpenTab: (kind: WorkspaceTabKind) => void;
  onCloseTab: (kind: WorkspaceTabKind) => void;
  onCollapse: () => void;

  sessionKey: string;
  project: ProjectFolder | undefined;
  agents: LocalAgent[];
  currentAgent: LocalAgent | undefined;
  accentColor: string;
  isDark: boolean;
  pushToast: (text: string, tone?: 'neutral' | 'success' | 'accent' | 'warn') => void;

  canvasItems: CanvasItem[];
  canvasStrokes: CanvasStroke[];
  onUpdateCanvasItems: (items: CanvasItem[]) => void;
  onUpdateCanvasStrokes: (strokes: CanvasStroke[]) => void;
  onAttachCanvas: () => void;

  fileTree: FileNode[];
  onAttachFile: (path: string, name: string) => void;
  onPickElement: (name: string, file: string) => void;

  diffs: DiffFile[];
  branch: string;
  onUpdateDiffStatus: (diffId: string, status: DiffFile['status']) => void;
  onCommit: (message: string, files: DiffFile[]) => void;

  terminalLines: TerminalLine[];
  onTerminalLinesChange: (updater: (prev: TerminalLine[]) => TerminalLine[]) => void;
  rpcLog: RpcPacket[];
}

export function WorkspacePanel({
  tabs,
  activeTab,
  onActivateTab,
  onOpenTab,
  onCloseTab,
  onCollapse,
  sessionKey,
  project,
  agents,
  currentAgent,
  accentColor,
  isDark,
  pushToast,
  canvasItems,
  canvasStrokes,
  onUpdateCanvasItems,
  onUpdateCanvasStrokes,
  onAttachCanvas,
  fileTree,
  onAttachFile,
  onPickElement,
  diffs,
  branch,
  onUpdateDiffStatus,
  onCommit,
  terminalLines,
  onTerminalLinesChange,
  rpcLog,
}: WorkspacePanelProps) {
  const [addOpen, setAddOpen] = useState(false);

  const pendingDiffs = diffs.filter((d) => d.status === 'modified').length;
  const agentName = currentAgent?.shortName ?? 'Agent';

  const badgeFor = (kind: WorkspaceTabKind): number | null => {
    if (kind === 'git' && pendingDiffs > 0) return pendingDiffs;
    return null;
  };

  const renderTabContent = (kind: WorkspaceTabKind) => {
    switch (kind) {
      case 'browser':
        return <BrowserTab project={project} accentColor={accentColor} onPickElement={onPickElement} pushToast={pushToast} />;
      case 'design':
        return (
          <DesignTab
            sessionKey={sessionKey}
            project={project}
            agentName={agentName}
            items={canvasItems}
            strokes={canvasStrokes}
            accentColor={accentColor}
            isDark={isDark}
            onUpdateItems={onUpdateCanvasItems}
            onUpdateStrokes={onUpdateCanvasStrokes}
            onAttachCanvas={onAttachCanvas}
            pushToast={pushToast}
          />
        );
      case 'files':
        return (
          <FilesTab
            project={project}
            tree={fileTree}
            modifiedPaths={diffs.filter((d) => d.status !== 'reverted').map((d) => d.path)}
            onAttachFile={onAttachFile}
            pushToast={pushToast}
          />
        );
      case 'git':
        return (
          <GitTab branch={branch} diffs={diffs} agentName={agentName} onUpdateDiffStatus={onUpdateDiffStatus} onCommit={onCommit} />
        );
      case 'terminal':
        return (
          <TerminalTab
            cwd={project?.path ?? 'D:\\Projects'}
            lines={terminalLines}
            onLinesChange={onTerminalLinesChange}
            agents={agents}
            diffs={diffs}
            rpcLog={rpcLog}
          />
        );
    }
  };

  return (
    <div className="h-full flex flex-col min-w-0">
      {/* Fused browser-style tab strip */}
      <div className="h-[44px] shrink-0 flex items-end pl-[18px] pr-2 relative">
        <div className="flex items-end min-w-0 px-2.5 overflow-x-auto" style={{ scrollbarWidth: 'none' }}>
          {tabs.map((kind) => {
            const meta = WORKSPACE_TAB_META[kind];
            const active = kind === activeTab;
            const badge = badgeFor(kind);
            return (
              <button
                key={kind}
                type="button"
                onClick={() => onActivateTab(kind)}
                onAuxClick={(e) => {
                  if (e.button === 1) {
                    e.preventDefault();
                    onCloseTab(kind);
                  }
                }}
                className={`group relative flex items-center gap-1.5 pl-3 pr-1.5 shrink-0 cursor-pointer select-none transition-colors ${
                  active ? 'ws-tab-active h-[32px]' : 'h-[28px] mb-[3px] mx-[1px] hover:bg-[var(--bg-surface-hover)]'
                }`}
                style={{
                  borderRadius: active ? '10px 10px 0 0' : 'var(--radius-control)',
                  backgroundColor: active ? 'var(--bg-sunken)' : 'transparent',
                  color: active ? 'var(--text-primary)' : 'var(--text-secondary)',
                  zIndex: active ? 2 : 1,
                }}
              >
                <span style={{ color: active ? 'var(--accent)' : 'var(--text-muted)' }}>{meta.icon}</span>
                <span className={`text-[12.5px] ${active ? 'font-medium' : ''}`}>{meta.label}</span>
                {badge !== null && (
                  <span
                    className="text-[10px] font-mono-code px-1.5 py-[1px] rounded-full"
                    style={{ backgroundColor: 'var(--status-warn-soft)', color: 'var(--status-warn)' }}
                  >
                    {badge}
                  </span>
                )}
                <span
                  role="button"
                  aria-label={`关闭${meta.label}`}
                  onClick={(e) => {
                    e.stopPropagation();
                    onCloseTab(kind);
                  }}
                  className={`w-5 h-5 ml-0.5 rounded-[5px] flex items-center justify-center transition-opacity hover:bg-[var(--bg-surface-hover)] ${
                    active ? 'opacity-70 hover:opacity-100' : 'opacity-0 group-hover:opacity-70'
                  }`}
                  style={{ color: 'var(--text-muted)' }}
                >
                  <X size={12} />
                </span>
              </button>
            );
          })}
        </div>

        <div className="flex-1" />

        {/* Add tab */}
        <div className="relative mb-[5px]">
          <TactileTooltip content="再开一个面板" side="bottom">
            <button
              type="button"
              onClick={() => setAddOpen((v) => !v)}
              className="w-7 h-7 flex items-center justify-center cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
              style={{ borderRadius: 'var(--radius-sm)', color: 'var(--text-secondary)' }}
            >
              <Plus size={15} />
            </button>
          </TactileTooltip>
          <AnimatePresence>
            {addOpen && (
              <>
                <div className="fixed inset-0 z-30" onClick={() => setAddOpen(false)} />
                <motion.div
                  initial={{ opacity: 0, scale: 0.94, y: -6 }}
                  animate={{ opacity: 1, scale: 1, y: 0 }}
                  exit={{ opacity: 0, scale: 0.95, y: -4 }}
                  transition={{ type: 'spring', stiffness: 520, damping: 30 }}
                  className="absolute right-0 top-full mt-1.5 z-40 w-[216px] p-1.5"
                  style={{ backgroundColor: 'var(--bg-surface)', borderRadius: 'var(--radius-card)', boxShadow: 'var(--shadow-float)' }}
                >
                  <div className="px-2.5 py-1.5 text-[11px] font-medium" style={{ color: 'var(--text-muted)' }}>
                    工作区面板
                  </div>
                  {WORKSPACE_TAB_ORDER.map((kind) => {
                    const meta = WORKSPACE_TAB_META[kind];
                    const opened = tabs.includes(kind);
                    return (
                      <button
                        key={kind}
                        type="button"
                        onClick={() => {
                          if (opened) onActivateTab(kind);
                          else onOpenTab(kind);
                          setAddOpen(false);
                        }}
                        className="w-full px-2.5 py-1.5 flex items-center gap-2.5 text-left cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
                        style={{ borderRadius: 'var(--radius-control)' }}
                      >
                        <span
                          className="w-6 h-6 rounded-[7px] flex items-center justify-center shrink-0"
                          style={{ backgroundColor: 'var(--accent-soft)', color: 'var(--accent)' }}
                        >
                          {meta.icon}
                        </span>
                        <span className="min-w-0 flex-1">
                          <span className="block text-[12.5px] font-medium" style={{ color: 'var(--text-primary)' }}>
                            {meta.label}
                          </span>
                          <span className="block text-[10.5px] truncate" style={{ color: 'var(--text-muted)' }}>
                            {meta.hint}
                          </span>
                        </span>
                        {opened && <Check size={13} style={{ color: 'var(--accent)' }} />}
                      </button>
                    );
                  })}
                </motion.div>
              </>
            )}
          </AnimatePresence>
        </div>

        {/* Collapse workspace */}
        <div className="mb-[5px] ml-0.5">
          <TactileTooltip content="收起工作区 (Ctrl+.)" side="bottom">
            <motion.button
              type="button"
              whileTap={{ scale: 0.92 }}
              onClick={onCollapse}
              className="w-7 h-7 flex items-center justify-center cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
              style={{ borderRadius: 'var(--radius-sm)', color: 'var(--accent)' }}
            >
              <PanelRight size={15} strokeWidth={1.95} />
            </motion.button>
          </TactileTooltip>
        </div>
      </div>

      {/* Content card (fused with the active tab) */}
      <div
        className="relative flex-1 min-h-0 mx-2 mb-2 overflow-hidden theme-smooth"
        style={{ backgroundColor: 'var(--bg-sunken)', borderRadius: 'var(--radius-card)' }}
      >
        {tabs.map((kind) => {
          const active = kind === activeTab;
          return (
            <motion.div
              key={kind}
              initial={false}
              animate={{ opacity: active ? 1 : 0, scale: active ? 1 : 0.992 }}
              transition={{ duration: 0.14, ease: 'easeOut' }}
              className="absolute inset-0"
              style={{ visibility: active ? 'visible' : 'hidden', pointerEvents: active ? 'auto' : 'none' }}
              aria-hidden={!active}
            >
              {renderTabContent(kind)}
            </motion.div>
          );
        })}
      </div>
    </div>
  );
}
