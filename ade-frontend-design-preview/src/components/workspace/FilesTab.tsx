import { useState, useMemo, useEffect } from 'react';
import { motion, AnimatePresence } from 'framer-motion';
import {
  ChevronRight,
  Folder,
  FolderOpen,
  FileCode2,
  FileJson,
  FileText,
  Braces,
  Search,
  Paperclip,
  Copy,
} from 'lucide-react';
import type { FileNode, ProjectFolder } from '../../types';
import { TactileBadge, TactileButton, TactileTooltip } from '../ui/Tactile';

interface FilesTabProps {
  project: ProjectFolder | undefined;
  tree: FileNode[];
  modifiedPaths: string[];
  onAttachFile: (path: string, name: string) => void;
  pushToast: (text: string, tone?: 'neutral' | 'success' | 'accent' | 'warn') => void;
}

const TOKEN_RE =
  /(\/\/.*$|\/\*[\s\S]*?\*\/)|("(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|`(?:[^`\\]|\\.)*`)|\b(import|export|from|const|let|var|function|return|default|if|else|type|interface|async|await|new|extends|null|undefined|true|false)\b|(\b\d+(?:\.\d+)?\b)/g;

function highlightLine(line: string, isDark: boolean) {
  const parts: React.ReactNode[] = [];
  let last = 0;
  let match: RegExpExecArray | null;
  const re = new RegExp(TOKEN_RE.source, 'g');
  while ((match = re.exec(line)) !== null) {
    if (match.index > last) parts.push(line.slice(last, match.index));
    const [text, comment, str, kw, num] = match;
    const color = comment
      ? 'var(--text-muted)'
      : str
      ? isDark
        ? '#86d3a6'
        : '#1a7f4a'
      : kw
      ? isDark
        ? '#b7a6ff'
        : '#6d4ad7'
      : num
      ? '#0d9488'
      : undefined;
    parts.push(
      <span key={`${match.index}-${parts.length}`} style={{ color, fontStyle: comment ? 'italic' : undefined }}>
        {text}
      </span>,
    );
    last = match.index + text.length;
    if (text.length === 0) re.lastIndex += 1;
  }
  if (last < line.length) parts.push(line.slice(last));
  return parts;
}

function iconFor(node: FileNode, open: boolean) {
  if (node.kind === 'folder') return open ? <FolderOpen size={13} /> : <Folder size={13} />;
  switch (node.language) {
    case 'json':
      return <FileJson size={13} />;
    case 'md':
      return <FileText size={13} />;
    case 'css':
    case 'toml':
      return <Braces size={13} />;
    default:
      return <FileCode2 size={13} />;
  }
}

function flatten(nodes: FileNode[]): FileNode[] {
  return nodes.flatMap((n) => (n.kind === 'folder' ? flatten(n.children ?? []) : [n]));
}

function collectFolders(nodes: FileNode[], depth = 0, acc: string[] = []): string[] {
  for (const n of nodes) {
    if (n.kind === 'folder') {
      if (depth < 2) acc.push(n.path);
      collectFolders(n.children ?? [], depth + 1, acc);
    }
  }
  return acc;
}

export function FilesTab({ project, tree, modifiedPaths, onAttachFile, pushToast }: FilesTabProps) {
  const files = useMemo(() => flatten(tree), [tree]);
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set(collectFolders(tree)));
  const [selectedPath, setSelectedPath] = useState<string | null>(
    () => modifiedPaths[0] ?? files[0]?.path ?? null,
  );
  const [query, setQuery] = useState('');

  // Reset when switching project
  useEffect(() => {
    setExpanded(new Set(collectFolders(tree)));
    setSelectedPath(modifiedPaths[0] ?? flatten(tree)[0]?.path ?? null);
    setQuery('');
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [project?.id]);

  const isDark = typeof document !== 'undefined' && getComputedStyle(document.documentElement).getPropertyValue('--is-dark').trim() === '1';
  const selected = files.find((f) => f.path === selectedPath) ?? null;
  const q = query.trim().toLowerCase();
  const searchResults = q ? files.filter((f) => f.path.toLowerCase().includes(q)) : null;
  const modifiedSet = new Set(modifiedPaths);

  const toggleFolder = (path: string) => {
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });
  };

  const renderNode = (node: FileNode, depth: number): React.ReactNode => {
    const isFolder = node.kind === 'folder';
    const open = expanded.has(node.path);
    const active = node.path === selectedPath;
    const modified = modifiedSet.has(node.path);
    return (
      <div key={node.id}>
        <button
          type="button"
          onClick={() => (isFolder ? toggleFolder(node.path) : setSelectedPath(node.path))}
          className="relative w-full h-7 pr-2 flex items-center gap-1.5 text-left cursor-pointer transition-colors"
          style={{
            paddingLeft: 8 + depth * 12,
            borderRadius: 'var(--radius-sm)',
            backgroundColor: active ? 'var(--bg-surface)' : 'transparent',
            boxShadow: active ? 'var(--shadow-pill)' : 'none',
            color: active ? 'var(--text-primary)' : 'var(--text-secondary)',
          }}
        >
          {isFolder ? (
            <motion.span animate={{ rotate: open ? 90 : 0 }} className="inline-flex shrink-0" style={{ color: 'var(--text-muted)' }}>
              <ChevronRight size={11.5} strokeWidth={2.2} />
            </motion.span>
          ) : (
            <span className="w-[11.5px] shrink-0" />
          )}
          <span className="shrink-0" style={{ color: isFolder ? 'var(--accent)' : active ? 'var(--text-primary)' : 'var(--text-muted)' }}>
            {iconFor(node, open)}
          </span>
          <span className="text-[12px] truncate">{node.name}</span>
          {modified && (
            <span className="ml-auto w-1.5 h-1.5 rounded-full shrink-0" style={{ backgroundColor: 'var(--status-warn)' }} title="有未提交改动" />
          )}
        </button>
        <AnimatePresence initial={false}>
          {isFolder && open && (
            <motion.div
              initial={{ height: 0, opacity: 0 }}
              animate={{ height: 'auto', opacity: 1 }}
              exit={{ height: 0, opacity: 0 }}
              transition={{ type: 'spring', stiffness: 460, damping: 34 }}
              className="overflow-hidden"
            >
              {(node.children ?? []).map((child) => renderNode(child, depth + 1))}
            </motion.div>
          )}
        </AnimatePresence>
      </div>
    );
  };

  const lines = (selected?.content ?? '').replace(/\n$/, '').split('\n');

  return (
    <div className="h-full flex min-w-0">
      {/* Tree column */}
      <div className="w-[196px] shrink-0 h-full flex flex-col p-2 pr-1">
        <div
          className="h-8 px-2.5 flex items-center gap-1.5 mb-1.5"
          style={{ backgroundColor: 'var(--bg-surface)', borderRadius: 'var(--radius-control)', boxShadow: 'var(--shadow-pill)' }}
        >
          <Search size={12.5} style={{ color: 'var(--text-muted)' }} />
          <input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="搜文件…"
            className="flex-1 min-w-0 bg-transparent outline-none text-[12px]"
            style={{ color: 'var(--text-primary)' }}
          />
        </div>

        <div className="px-2 py-1 flex items-center gap-1.5 text-[11px] font-semibold" style={{ color: 'var(--text-secondary)' }}>
          <Folder size={12} style={{ color: 'var(--accent)' }} />
          <span className="truncate">{project?.name ?? 'project'}</span>
        </div>

        <div className="flex-1 soft-scroll space-y-[1px] pr-1">
          {searchResults
            ? searchResults.length === 0
              ? (
                <div className="px-2 py-3 text-[11.5px]" style={{ color: 'var(--text-muted)' }}>
                  没找到，换个关键词试试。
                </div>
              )
              : searchResults.map((f) => (
                  <button
                    key={f.id}
                    type="button"
                    onClick={() => setSelectedPath(f.path)}
                    className="w-full h-7 px-2 flex items-center gap-1.5 text-left cursor-pointer"
                    style={{
                      borderRadius: 'var(--radius-sm)',
                      backgroundColor: f.path === selectedPath ? 'var(--bg-surface)' : 'transparent',
                      color: 'var(--text-secondary)',
                    }}
                  >
                    <span style={{ color: 'var(--text-muted)' }}>{iconFor(f, false)}</span>
                    <span className="text-[11.5px] truncate font-mono-code">{f.path}</span>
                  </button>
                ))
            : tree.map((n) => renderNode(n, 0))}
        </div>
      </div>

      {/* Preview column */}
      <div className="flex-1 min-w-0 h-full p-2 pl-1">
        <div
          className="h-full flex flex-col overflow-hidden"
          style={{ backgroundColor: 'var(--bg-surface)', borderRadius: 'var(--radius-card)', boxShadow: 'var(--shadow-card)' }}
        >
          {selected ? (
            <>
              <div className="h-10 px-3 flex items-center justify-between gap-2 shrink-0">
                <div className="flex items-center gap-1.5 min-w-0">
                  <span style={{ color: 'var(--text-muted)' }}>{iconFor(selected, false)}</span>
                  <span className="text-[12px] font-mono-code truncate" style={{ color: 'var(--text-primary)' }}>
                    {selected.path}
                  </span>
                  {modifiedSet.has(selected.path) && <TactileBadge tone="warn">已修改</TactileBadge>}
                </div>
                <div className="flex items-center gap-1 shrink-0">
                  <TactileTooltip content="复制路径" side="bottom">
                    <TactileButton
                      variant="ghost"
                      size="icon-sm"
                      onClick={() => {
                        navigator.clipboard?.writeText(selected.path).catch(() => {});
                        pushToast('路径已复制', 'success');
                      }}
                    >
                      <Copy size={13} />
                    </TactileButton>
                  </TactileTooltip>
                  <TactileButton variant="soft" size="xs" onClick={() => onAttachFile(selected.path, selected.name)}>
                    <Paperclip size={12} />
                    引用到对话
                  </TactileButton>
                </div>
              </div>

              <div className="flex-1 soft-scroll px-2 pb-3">
                <pre className="font-mono-code text-[11.5px] leading-[1.7]" style={{ color: 'var(--text-primary)' }}>
                  {lines.map((line, i) => (
                    <div key={i} className="flex">
                      <span className="w-8 shrink-0 text-right pr-3 select-none" style={{ color: 'var(--text-muted)', opacity: 0.7 }}>
                        {i + 1}
                      </span>
                      <span className="whitespace-pre">{highlightLine(line, isDark)}</span>
                    </div>
                  ))}
                </pre>
              </div>

              <div className="h-7 px-3 flex items-center justify-between text-[10.5px] font-mono-code shrink-0" style={{ color: 'var(--text-muted)' }}>
                <span>{lines.length} 行 · UTF-8</span>
                <span>{selected.language?.toUpperCase() ?? 'TXT'}</span>
              </div>
            </>
          ) : (
            <div className="h-full flex flex-col items-center justify-center text-center px-6">
              <FileCode2 size={22} className="mb-2 opacity-40" style={{ color: 'var(--text-muted)' }} />
              <p className="text-[12.5px] font-medium" style={{ color: 'var(--text-secondary)' }}>
                挑一个文件看看
              </p>
              <p className="text-[11.5px] mt-1" style={{ color: 'var(--text-muted)' }}>
                选中后可以一键 @ 给 Agent 当上下文。
              </p>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
