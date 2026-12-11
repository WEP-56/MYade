import { useState } from 'react';
import { motion, AnimatePresence } from 'framer-motion';
import { GitBranch, GitCommitHorizontal, Wand2, Check, RotateCcw, Loader2, ArrowUp } from 'lucide-react';
import type { DiffFile } from '../../types';
import { TactileBadge, TactileButton, TactileTooltip } from '../ui/Tactile';

interface GitTabProps {
  branch: string;
  diffs: DiffFile[];
  agentName: string;
  onUpdateDiffStatus: (diffId: string, status: DiffFile['status']) => void;
  onCommit: (message: string, files: DiffFile[]) => void;
}

function suggestCommitMessage(diffs: DiffFile[]): string {
  const paths = diffs.map((d) => d.path);
  if (paths.some((p) => /LoginCard|tokens/.test(p))) {
    return 'style(login): replace hairline borders with layered shadows\n\n- drop border-slate-200 on LoginCard\n- unify control radius at 13px';
  }
  if (paths.some((p) => /router/.test(p))) {
    return 'perf(router): lazy-load settings & analytics routes\n\nmain bundle 412 KB → 198 KB';
  }
  if (paths.some((p) => /useAsyncData/.test(p))) {
    return 'fix(hooks): abort in-flight fetch on unmount to avoid stale state';
  }
  return `chore: update ${paths.length} file${paths.length > 1 ? 's' : ''}`;
}

export function GitTab({ branch, diffs, agentName, onUpdateDiffStatus, onCommit }: GitTabProps) {
  const [message, setMessage] = useState('');
  const [drafting, setDrafting] = useState(false);

  const pending = diffs.filter((d) => d.status === 'modified');
  const applied = diffs.filter((d) => d.status === 'applied');
  const committable = [...pending, ...applied];
  const added = committable.reduce((n, d) => n + d.added, 0);
  const removed = committable.reduce((n, d) => n + d.removed, 0);

  const draftWithAgent = () => {
    if (committable.length === 0 || drafting) return;
    setDrafting(true);
    const full = suggestCommitMessage(committable);
    setMessage('');
    let i = 0;
    const tick = () => {
      i += Math.max(2, Math.round(full.length / 28));
      setMessage(full.slice(0, i));
      if (i < full.length) window.setTimeout(tick, 22);
      else setDrafting(false);
    };
    window.setTimeout(tick, 260);
  };

  const commit = () => {
    if (!message.trim() || committable.length === 0) return;
    onCommit(message.trim(), committable);
    setMessage('');
  };

  return (
    <div className="h-full flex flex-col min-w-0">
      {/* Branch & summary */}
      <div className="h-[46px] px-3 flex items-center justify-between gap-2 shrink-0">
        <div className="flex items-center gap-2 min-w-0">
          <span
            className="h-8 pl-2.5 pr-3 inline-flex items-center gap-1.5 text-[12px] font-medium"
            style={{ backgroundColor: 'var(--bg-surface)', borderRadius: '999px', boxShadow: 'var(--shadow-pill)', color: 'var(--text-primary)' }}
          >
            <GitBranch size={13} style={{ color: 'var(--accent)' }} />
            <span className="font-mono-code truncate max-w-[180px]">{branch}</span>
          </span>
          <span className="text-[11.5px] font-mono-code hidden sm:inline" style={{ color: 'var(--text-muted)' }}>
            <span style={{ color: 'var(--status-ok)' }}>+{added}</span> <span style={{ color: 'var(--status-danger)' }}>−{removed}</span> · {committable.length} 个文件
          </span>
        </div>
        {pending.length > 0 && (
          <TactileButton variant="ghost" size="xs" onClick={() => pending.forEach((d) => onUpdateDiffStatus(d.id, 'applied'))}>
            <Check size={12} />
            全部保留
          </TactileButton>
        )}
      </div>

      <div className="flex-1 min-h-0 soft-scroll px-3 pb-3 space-y-2.5">
        {/* Commit box */}
        <div
          className="p-3 space-y-2"
          style={{ backgroundColor: 'var(--bg-surface)', borderRadius: 'var(--radius-card)', boxShadow: 'var(--shadow-card)' }}
        >
          <textarea
            value={message}
            onChange={(e) => setMessage(e.target.value)}
            rows={message.includes('\n') ? 4 : 2}
            placeholder={committable.length === 0 ? '没有待提交的改动' : '写点提交信息，或者让 Agent 代笔…'}
            disabled={committable.length === 0}
            className="w-full resize-none bg-transparent outline-none text-[12.5px] leading-relaxed font-mono-code disabled:opacity-60"
            style={{ color: 'var(--text-primary)' }}
            onKeyDown={(e) => {
              if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
                e.preventDefault();
                commit();
              }
            }}
          />
          <div className="flex items-center justify-between gap-2">
            <TactileTooltip content={`根据 Diff 生成 Conventional Commit（遵循项目 AGENTS.md）`} side="top">
              <TactileButton variant="soft" size="xs" disabled={committable.length === 0 || drafting} onClick={draftWithAgent}>
                {drafting ? <Loader2 size={12} className="animate-spin" /> : <Wand2 size={12} />}
                让 {agentName} 代笔
              </TactileButton>
            </TactileTooltip>
            <div className="flex items-center gap-1.5">
              <span className="text-[10.5px] hidden sm:inline" style={{ color: 'var(--text-muted)' }}>
                Ctrl+Enter
              </span>
              <TactileButton variant="primary" size="xs" disabled={!message.trim() || committable.length === 0} onClick={commit}>
                <GitCommitHorizontal size={13} />
                提交 {committable.length > 0 ? committable.length : ''}
              </TactileButton>
            </div>
          </div>
        </div>

        {/* Diff list */}
        {diffs.length === 0 ? (
          <div className="py-14 flex flex-col items-center justify-center text-center px-6">
            <div
              className="w-11 h-11 flex items-center justify-center mb-3"
              style={{ backgroundColor: 'var(--bg-surface)', borderRadius: 'var(--radius-card)', boxShadow: 'var(--shadow-card)', color: 'var(--status-ok)' }}
            >
              <Check size={18} />
            </div>
            <p className="text-[12.5px] font-medium" style={{ color: 'var(--text-primary)' }}>
              工作区干干净净
            </p>
            <p className="text-[11.5px] mt-1" style={{ color: 'var(--text-muted)' }}>
              Agent 改过的文件会乖乖排在这里等你过目。
            </p>
          </div>
        ) : (
          <AnimatePresence initial={false}>
            {diffs.map((file) => (
              <motion.div
                key={file.id}
                layout
                initial={{ opacity: 0, y: 6 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, scale: 0.97 }}
                className="p-3"
                style={{
                  backgroundColor: 'var(--bg-surface)',
                  borderRadius: 'var(--radius-card)',
                  boxShadow: 'var(--shadow-card)',
                  opacity: file.status === 'reverted' ? 0.6 : 1,
                }}
              >
                <div className="flex items-center justify-between gap-2 mb-2">
                  <span className="font-mono-code text-[11.5px] font-medium truncate" style={{ color: 'var(--text-primary)' }}>
                    {file.path}
                  </span>
                  <div className="flex items-center gap-1.5 shrink-0 font-mono-code text-[10.5px]">
                    <span style={{ color: 'var(--status-ok)' }}>+{file.added}</span>
                    <span style={{ color: 'var(--status-danger)' }}>−{file.removed}</span>
                  </div>
                </div>

                <div className="p-2 space-y-0.5 font-mono-code text-[10.5px] overflow-x-auto" style={{ backgroundColor: 'var(--bg-code)', borderRadius: 'var(--radius-sm)' }}>
                  {file.lines.map((ln, idx) => (
                    <div
                      key={idx}
                      className="px-1.5 py-0.5 rounded-[4px] whitespace-pre"
                      style={{
                        backgroundColor:
                          ln.type === 'add' ? 'var(--status-ok-soft)' : ln.type === 'del' ? 'var(--status-danger-soft)' : 'transparent',
                        color: ln.type === 'add' ? 'var(--status-ok)' : ln.type === 'del' ? 'var(--status-danger)' : 'var(--text-secondary)',
                      }}
                    >
                      {ln.type === 'add' ? '+ ' : ln.type === 'del' ? '- ' : '  '}
                      {ln.code}
                    </div>
                  ))}
                </div>

                <div className="mt-2.5 flex items-center justify-end gap-1.5">
                  {file.status === 'modified' ? (
                    <>
                      <TactileButton variant="ghost" size="xs" onClick={() => onUpdateDiffStatus(file.id, 'reverted')}>
                        <RotateCcw size={11.5} />
                        回滚
                      </TactileButton>
                      <TactileButton variant="soft" size="xs" onClick={() => onUpdateDiffStatus(file.id, 'applied')}>
                        <Check size={11.5} />
                        保留变更
                      </TactileButton>
                    </>
                  ) : file.status === 'applied' ? (
                    <TactileBadge tone="ok">
                      <ArrowUp size={10} />
                      已暂存
                    </TactileBadge>
                  ) : (
                    <TactileBadge tone="neutral">已回滚</TactileBadge>
                  )}
                </div>
              </motion.div>
            ))}
          </AnimatePresence>
        )}
      </div>
    </div>
  );
}
