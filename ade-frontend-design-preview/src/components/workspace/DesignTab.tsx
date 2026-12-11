import { useState, useRef, useEffect, useReducer } from 'react';
import { motion, AnimatePresence } from 'framer-motion';
import {
  Undo2,
  Redo2,
  MousePointer2,
  Hand,
  Frame,
  StickyNote,
  Pencil,
  Minus,
  Plus,
  ChevronDown,
  Download,
  Paperclip,
  Trash2,
  Eraser,
  Check,
  History,
  Sparkles,
} from 'lucide-react';
import type { CanvasItem, CanvasStroke, ProjectFolder } from '../../types';
import { TactileButton, TactileSegmented, TactileTooltip } from '../ui/Tactile';

type Tool = 'select' | 'hand' | 'frame' | 'note' | 'pen';
type Mode = 'design' | 'interact';

interface Snapshot {
  items: CanvasItem[];
  strokes: CanvasStroke[];
}

interface DesignTabProps {
  sessionKey: string;
  project: ProjectFolder | undefined;
  agentName: string;
  items: CanvasItem[];
  strokes: CanvasStroke[];
  accentColor: string;
  isDark: boolean;
  onUpdateItems: (items: CanvasItem[]) => void;
  onUpdateStrokes: (strokes: CanvasStroke[]) => void;
  onAttachCanvas: () => void;
  pushToast: (text: string, tone?: 'neutral' | 'success' | 'accent' | 'warn') => void;
}

const NOTE_COLORS = ['#fff4cc', '#e8f7f1', '#eef2ff', '#fde8ef'];
const NOTE_DARK_MAP: Record<string, string> = {
  '#fff4cc': '#393322',
  '#e8f7f1': '#1f352e',
  '#eef2ff': '#252c46',
  '#fde8ef': '#3b242d',
};
const MIN_ZOOM = 0.25;
const MAX_ZOOM = 2.5;

const clampZoom = (z: number) => Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, z));

export function DesignTab({
  sessionKey,
  project,
  agentName,
  items,
  strokes,
  accentColor,
  isDark,
  onUpdateItems,
  onUpdateStrokes,
  onAttachCanvas,
  pushToast,
}: DesignTabProps) {
  const [tool, setTool] = useState<Tool>('select');
  const [mode, setMode] = useState<Mode>('design');
  const [zoom, setZoom] = useState(1);
  const [pan, setPan] = useState({ x: 0, y: 0 });
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [draggingId, setDraggingId] = useState<string | null>(null);
  const [isPanning, setIsPanning] = useState(false);
  const [pulseId, setPulseId] = useState<string | null>(null);
  const [versionsOpen, setVersionsOpen] = useState(false);
  const [, bump] = useReducer((x: number) => x + 1, 0);

  const boardRef = useRef<HTMLDivElement | null>(null);
  const itemsRef = useRef(items);
  const strokesRef = useRef(strokes);
  itemsRef.current = items;
  strokesRef.current = strokes;

  const historyRef = useRef<{ past: Snapshot[]; future: Snapshot[] }>({ past: [], future: [] });
  const dragRef = useRef<{
    id: string;
    startX: number;
    startY: number;
    originX: number;
    originY: number;
    moved: boolean;
    before: Snapshot;
  } | null>(null);
  const panRef = useRef<{ startX: number; startY: number; originX: number; originY: number } | null>(null);
  const strokeRef = useRef<{ stroke: CanvasStroke; before: Snapshot } | null>(null);
  const editBeforeRef = useRef<Snapshot | null>(null);

  // Reset view & history when the session changes
  useEffect(() => {
    historyRef.current = { past: [], future: [] };
    setSelectedId(null);
    setEditingId(null);
    setZoom(1);
    setPan({ x: 0, y: 0 });
    setMode('design');
    setTool('select');
    bump();
  }, [sessionKey]);

  const snapshot = (): Snapshot => ({ items: itemsRef.current, strokes: strokesRef.current });

  const commit = (before: Snapshot) => {
    const h = historyRef.current;
    h.past.push(before);
    if (h.past.length > 60) h.past.shift();
    h.future = [];
    bump();
  };

  const applySnapshot = (s: Snapshot) => {
    onUpdateItems(s.items);
    onUpdateStrokes(s.strokes);
  };

  const undo = () => {
    const h = historyRef.current;
    const prev = h.past.pop();
    if (!prev) return;
    h.future.push(snapshot());
    applySnapshot(prev);
    setSelectedId(null);
    bump();
  };

  const redo = () => {
    const h = historyRef.current;
    const next = h.future.pop();
    if (!next) return;
    h.past.push(snapshot());
    applySnapshot(next);
    setSelectedId(null);
    bump();
  };

  const toCanvasPoint = (clientX: number, clientY: number) => {
    const rect = boardRef.current?.getBoundingClientRect();
    if (!rect) return { x: 0, y: 0 };
    return { x: (clientX - rect.left - pan.x) / zoom, y: (clientY - rect.top - pan.y) / zoom };
  };

  const zoomAt = (factor: number, cx: number, cy: number) => {
    const next = clampZoom(zoom * factor);
    const k = next / zoom;
    setPan({ x: cx - (cx - pan.x) * k, y: cy - (cy - pan.y) * k });
    setZoom(next);
  };

  const zoomAroundCenter = (factor: number) => {
    const rect = boardRef.current?.getBoundingClientRect();
    if (!rect) return;
    zoomAt(factor, rect.width / 2, rect.height / 2);
  };

  const resetView = () => {
    setZoom(1);
    setPan({ x: 0, y: 0 });
  };

  // Wheel: ctrl/meta + wheel zooms around the cursor, plain wheel pans
  useEffect(() => {
    const el = boardRef.current;
    if (!el) return;
    const onWheel = (e: WheelEvent) => {
      e.preventDefault();
      const rect = el.getBoundingClientRect();
      if (e.ctrlKey || e.metaKey) {
        const factor = e.deltaY < 0 ? 1.08 : 1 / 1.08;
        zoomAt(factor, e.clientX - rect.left, e.clientY - rect.top);
      } else {
        setPan((p) => ({ x: p.x - e.deltaX, y: p.y - e.deltaY }));
      }
    };
    el.addEventListener('wheel', onWheel, { passive: false });
    return () => el.removeEventListener('wheel', onWheel);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [zoom, pan]);

  const placeItem = (kind: 'frame' | 'note', cx: number, cy: number) => {
    const count = itemsRef.current.length;
    const item: CanvasItem =
      kind === 'frame'
        ? {
            id: `ci-${Date.now()}`,
            kind: 'ui-card',
            x: Math.round(cx - 104),
            y: Math.round(cy - 90),
            w: 208,
            title: `Frame_${count + 1}`,
            subtitle: '双击标题可改名',
            color: '#ffffff',
            accent: accentColor,
            tag: 'new',
          }
        : {
            id: `ci-${Date.now()}`,
            kind: 'note',
            x: Math.round(cx - 82),
            y: Math.round(cy - 36),
            w: 164,
            title: '这里改一下',
            subtitle: '双击修改备注，然后附到对话里',
            color: NOTE_COLORS[count % NOTE_COLORS.length],
          };
    commit(snapshot());
    onUpdateItems([...itemsRef.current, item]);
    setSelectedId(item.id);
  };

  const placeAtCenter = (kind: 'frame' | 'note') => {
    const rect = boardRef.current?.getBoundingClientRect();
    if (!rect) return;
    const p = toCanvasPoint(rect.left + rect.width / 2, rect.top + rect.height / 2);
    placeItem(kind, p.x, p.y);
    setTool('select');
  };

  /* ---------------- Board pointer handlers ---------------- */
  const handleBoardPointerDown = (e: React.PointerEvent) => {
    boardRef.current?.focus();
    if (e.button === 1 || tool === 'hand') {
      panRef.current = { startX: e.clientX, startY: e.clientY, originX: pan.x, originY: pan.y };
      setIsPanning(true);
      (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
      return;
    }
    if (e.button !== 0) return;
    if (mode === 'interact') {
      setSelectedId(null);
      return;
    }
    if (tool === 'pen') {
      const p = toCanvasPoint(e.clientX, e.clientY);
      const stroke: CanvasStroke = {
        id: `st-${Date.now()}`,
        points: [p],
        color: accentColor,
        width: 2.8,
      };
      strokeRef.current = { stroke, before: snapshot() };
      onUpdateStrokes([...strokesRef.current, stroke]);
      (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
      return;
    }
    if (tool === 'frame' || tool === 'note') {
      const p = toCanvasPoint(e.clientX, e.clientY);
      placeItem(tool, p.x, p.y);
      setTool('select');
      return;
    }
    setSelectedId(null);
    setEditingId(null);
  };

  const handleBoardPointerMove = (e: React.PointerEvent) => {
    if (panRef.current) {
      const p = panRef.current;
      setPan({ x: p.originX + (e.clientX - p.startX), y: p.originY + (e.clientY - p.startY) });
      return;
    }
    if (strokeRef.current) {
      const p = toCanvasPoint(e.clientX, e.clientY);
      const updated: CanvasStroke = {
        ...strokeRef.current.stroke,
        points: [...strokeRef.current.stroke.points, p],
      };
      strokeRef.current.stroke = updated;
      onUpdateStrokes([...strokesRef.current.slice(0, -1), updated]);
    }
  };

  const handleBoardPointerUp = () => {
    if (panRef.current) {
      panRef.current = null;
      setIsPanning(false);
    }
    if (strokeRef.current) {
      if (strokeRef.current.stroke.points.length > 1) {
        commit(strokeRef.current.before);
      } else {
        onUpdateStrokes(strokeRef.current.before.strokes);
      }
      strokeRef.current = null;
    }
  };

  /* ---------------- Item pointer handlers ---------------- */
  const handleItemPointerDown = (e: React.PointerEvent, item: CanvasItem) => {
    if (mode === 'interact' || tool !== 'select' || editingId === item.id || e.button !== 0) return;
    e.stopPropagation();
    boardRef.current?.focus();
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    setSelectedId(item.id);
    setDraggingId(item.id);
    dragRef.current = {
      id: item.id,
      startX: e.clientX,
      startY: e.clientY,
      originX: item.x,
      originY: item.y,
      moved: false,
      before: snapshot(),
    };
  };

  const handleItemPointerMove = (e: React.PointerEvent, item: CanvasItem) => {
    const d = dragRef.current;
    if (!d || d.id !== item.id) return;
    const dx = (e.clientX - d.startX) / zoom;
    const dy = (e.clientY - d.startY) / zoom;
    if (Math.abs(dx) + Math.abs(dy) > 0.5) d.moved = true;
    onUpdateItems(
      itemsRef.current.map((it) =>
        it.id === item.id ? { ...it, x: Math.round(d.originX + dx), y: Math.round(d.originY + dy) } : it,
      ),
    );
  };

  const handleItemPointerUp = () => {
    const d = dragRef.current;
    if (d?.moved) commit(d.before);
    dragRef.current = null;
    setDraggingId(null);
  };

  const beginEdit = (item: CanvasItem) => {
    if (mode === 'interact') return;
    editBeforeRef.current = snapshot();
    setEditingId(item.id);
  };

  const endEdit = (item: CanvasItem) => {
    const before = editBeforeRef.current;
    const original = before?.items.find((i) => i.id === item.id);
    if (before && original && original.title !== item.title) commit(before);
    editBeforeRef.current = null;
    setEditingId(null);
  };

  const updateTitle = (id: string, title: string) => {
    onUpdateItems(itemsRef.current.map((i) => (i.id === id ? { ...i, title } : i)));
  };

  const deleteSelected = () => {
    if (!selectedId) return;
    commit(snapshot());
    onUpdateItems(itemsRef.current.filter((i) => i.id !== selectedId));
    setSelectedId(null);
    setEditingId(null);
  };

  const recolorSelected = (color: string) => {
    if (!selectedId) return;
    commit(snapshot());
    onUpdateItems(itemsRef.current.map((i) => (i.id === selectedId ? { ...i, color } : i)));
  };

  const clearStrokes = () => {
    if (strokesRef.current.length === 0) return;
    commit(snapshot());
    onUpdateStrokes([]);
  };

  const exportCanvas = () => {
    const payload = {
      file: `${project?.name ?? 'canvas'}.design`,
      exportedAt: new Date().toISOString(),
      items,
      strokes,
    };
    const blob = new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${project?.name ?? 'canvas'}.design.json`;
    a.click();
    window.setTimeout(() => URL.revokeObjectURL(url), 800);
    pushToast(`已导出 ${a.download}`, 'success');
  };

  const restoreVersion = (index: number) => {
    const h = historyRef.current;
    const target = h.past[index];
    if (!target) return;
    h.past.push(snapshot());
    h.future = [];
    applySnapshot(target);
    setVersionsOpen(false);
    bump();
    pushToast('已回到那个版本，当前状态也留在了历史里。', 'accent');
  };

  const handleKeyDown = (e: React.KeyboardEvent) => {
    const target = e.target as HTMLElement;
    if (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA') return;
    const mod = e.ctrlKey || e.metaKey;
    if (mod && e.key.toLowerCase() === 'z') {
      e.preventDefault();
      if (e.shiftKey) redo();
      else undo();
      return;
    }
    if (mod && e.key.toLowerCase() === 'y') {
      e.preventDefault();
      redo();
      return;
    }
    if (mod) return;
    switch (e.key.toLowerCase()) {
      case 'v':
        setTool('select');
        break;
      case 'h':
        setTool('hand');
        break;
      case 'f':
        setTool('frame');
        break;
      case 'n':
        setTool('note');
        break;
      case 'p':
        setTool('pen');
        break;
      case 'delete':
      case 'backspace':
        deleteSelected();
        break;
      case 'escape':
        setTool('select');
        setSelectedId(null);
        setEditingId(null);
        break;
    }
  };

  const selectedItem = items.find((i) => i.id === selectedId) ?? null;
  const history = historyRef.current;
  const canUndo = history.past.length > 0;
  const canRedo = history.future.length > 0;
  const isEmpty = items.length === 0 && strokes.length === 0;
  const itemsInteractive = mode === 'interact' || tool === 'select';

  const boardCursor =
    tool === 'hand' || isPanning
      ? isPanning
        ? 'grabbing'
        : 'grab'
      : tool === 'pen' || tool === 'frame' || tool === 'note'
      ? 'crosshair'
      : 'default';

  const strokeToPath = (pts: { x: number; y: number }[]) =>
    pts.map((p, i) => `${i === 0 ? 'M' : 'L'} ${p.x.toFixed(1)} ${p.y.toFixed(1)}`).join(' ');

  const toolButton = (
    key: Tool,
    icon: React.ReactNode,
    label: string,
    shortcut: string,
  ) => (
    <TactileTooltip key={key} content={`${label} (${shortcut})`} side="top">
      <button
        type="button"
        onClick={() => setTool(key)}
        disabled={mode === 'interact' && key !== 'hand'}
        className="w-8 h-8 flex items-center justify-center rounded-[7px] cursor-pointer transition-colors disabled:opacity-35 disabled:cursor-not-allowed hover:bg-[var(--bg-surface-hover)]"
        style={{
          backgroundColor: tool === key ? 'var(--text-primary)' : 'transparent',
          color: tool === key ? 'var(--bg-surface)' : 'var(--text-secondary)',
        }}
      >
        {icon}
      </button>
    </TactileTooltip>
  );

  return (
    <div className="h-full flex flex-col min-w-0">
      {/* Top bar: design file + versions | export · attach · mode */}
      <div className="h-[46px] px-3 flex items-center justify-between gap-2 shrink-0">
        <div className="relative">
          <motion.button
            type="button"
            whileTap={{ scale: 0.97 }}
            onClick={() => setVersionsOpen((v) => !v)}
            className="h-8 pl-2.5 pr-2 inline-flex items-center gap-1.5 cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
            style={{ borderRadius: 'var(--radius-control)', color: 'var(--text-primary)' }}
          >
            <span className="text-[13px] font-semibold tracking-[-0.01em]">
              {project?.name ?? 'canvas'}.design
            </span>
            <ChevronDown size={13} style={{ color: 'var(--text-muted)' }} />
          </motion.button>

          <AnimatePresence>
            {versionsOpen && (
              <>
                <div className="fixed inset-0 z-30" onClick={() => setVersionsOpen(false)} />
                <motion.div
                  initial={{ opacity: 0, scale: 0.95, y: -6 }}
                  animate={{ opacity: 1, scale: 1, y: 0 }}
                  exit={{ opacity: 0, scale: 0.96, y: -4 }}
                  transition={{ type: 'spring', stiffness: 520, damping: 30 }}
                  className="absolute left-0 top-full mt-1.5 z-40 w-[232px] p-1.5"
                  style={{
                    backgroundColor: 'var(--bg-surface)',
                    borderRadius: 'var(--radius-card)',
                    boxShadow: 'var(--shadow-float)',
                  }}
                >
                  <div className="px-2.5 py-1.5 flex items-center justify-between text-[11px] font-medium" style={{ color: 'var(--text-muted)' }}>
                    <span className="inline-flex items-center gap-1.5">
                      <History size={12} />
                      版本历史
                    </span>
                    <span className="font-mono-code">{history.past.length} 次改动</span>
                  </div>
                  <div className="px-2.5 py-2 flex items-center justify-between text-[12px]" style={{ color: 'var(--text-primary)' }}>
                    <span className="font-medium">当前 · {items.length} 个元素</span>
                    <Check size={13} style={{ color: 'var(--accent)' }} />
                  </div>
                  {history.past.length === 0 ? (
                    <div className="px-2.5 pb-2 text-[11.5px]" style={{ color: 'var(--text-muted)' }}>
                      每次改动都会自动留档，放心折腾。
                    </div>
                  ) : (
                    <div className="max-h-[200px] soft-scroll space-y-0.5">
                      {history.past
                        .map((snap, idx) => ({ snap, idx }))
                        .reverse()
                        .slice(0, 8)
                        .map(({ snap, idx }) => (
                          <button
                            key={idx}
                            type="button"
                            onClick={() => restoreVersion(idx)}
                            className="w-full px-2.5 py-1.5 flex items-center justify-between text-[12px] cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
                            style={{ borderRadius: 'var(--radius-sm)', color: 'var(--text-secondary)' }}
                          >
                            <span>版本 {idx + 1}</span>
                            <span className="font-mono-code text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
                              {snap.items.length} 元素 · {snap.strokes.length} 涂鸦
                            </span>
                          </button>
                        ))}
                    </div>
                  )}
                </motion.div>
              </>
            )}
          </AnimatePresence>
        </div>

        <div className="flex items-center gap-1">
          <TactileTooltip content="导出画布 JSON" side="bottom">
            <TactileButton variant="ghost" size="icon" onClick={exportCanvas}>
              <Download size={15} />
            </TactileButton>
          </TactileTooltip>
          <TactileTooltip content="把画布快照附到对话" side="bottom">
            <TactileButton variant="ghost" size="icon" onClick={onAttachCanvas}>
              <Paperclip size={15} />
            </TactileButton>
          </TactileTooltip>
          <TactileSegmented<Mode>
            layoutId="design-mode-seg"
            size="sm"
            value={mode}
            onChange={(next) => {
              setMode(next);
              setTool(next === 'interact' ? 'hand' : 'select');
              setSelectedId(null);
              setEditingId(null);
            }}
            options={[
              { value: 'design', label: '设计' },
              { value: 'interact', label: '交互' },
            ]}
          />
        </div>
      </div>

      {/* Board */}
      <div
        ref={boardRef}
        tabIndex={0}
        onKeyDown={handleKeyDown}
        onPointerDown={handleBoardPointerDown}
        onPointerMove={handleBoardPointerMove}
        onPointerUp={handleBoardPointerUp}
        onPointerCancel={handleBoardPointerUp}
        className="relative flex-1 min-h-0 overflow-hidden canvas-dot-grid select-none outline-none"
        style={{
          backgroundSize: `${20 * zoom}px ${20 * zoom}px`,
          backgroundPosition: `${pan.x}px ${pan.y}px`,
          cursor: boardCursor,
          touchAction: 'none',
        }}
      >
        {/* Transformed layer */}
        <div
          className="absolute left-0 top-0"
          style={{ transform: `translate(${pan.x}px, ${pan.y}px) scale(${zoom})`, transformOrigin: '0 0' }}
        >
          {/* Soft connector between the first two nodes */}
          {items.length >= 2 &&
            (() => {
              const first = items[0];
              const second = items[1];
              const firstH = first.kind === 'ui-card' ? 162 : 70;
              const startY = first.y + firstH;
              if (second.y <= startY + 8) return null;
              const startX = first.x + first.w * 0.68;
              const endX = second.x + Math.min(64, second.w * 0.38);
              return (
                <svg className="absolute left-0 top-0 overflow-visible pointer-events-none" width={1} height={1}>
                  <path
                    d={`M ${startX} ${startY} C ${startX + 12} ${startY + 26}, ${endX - 8} ${second.y - 24}, ${endX} ${second.y + 2}`}
                    fill="none"
                    stroke="var(--accent)"
                    strokeOpacity="0.35"
                    strokeWidth="1.75"
                    strokeDasharray="4 4"
                  />
                </svg>
              );
            })()}

          {/* Items */}
          {items.map((item) => {
            const isSelected = item.id === selectedId && mode === 'design';
            const isDragging = item.id === draggingId;
            const isEditing = item.id === editingId;
            const isPulsing = item.id === pulseId;

            const cardBg =
              item.kind === 'note'
                ? isDark
                  ? NOTE_DARK_MAP[item.color] ?? '#393322'
                  : item.color
                : item.kind === 'callout'
                ? isDark
                  ? 'var(--bg-surface)'
                  : item.color
                : 'var(--bg-surface)';
            const noteText = item.kind === 'note' && !isDark ? '#3a301c' : 'var(--text-primary)';
            const noteSub = item.kind === 'note' && !isDark ? '#6f6144' : 'var(--text-secondary)';

            return (
              <motion.div
                key={item.id}
                onPointerDown={(e) => handleItemPointerDown(e, item)}
                onPointerMove={(e) => handleItemPointerMove(e, item)}
                onPointerUp={handleItemPointerUp}
                onPointerCancel={handleItemPointerUp}
                onDoubleClick={(e) => {
                  e.stopPropagation();
                  beginEdit(item);
                }}
                onClick={() => {
                  if (mode !== 'interact') return;
                  setPulseId(item.id);
                  window.setTimeout(() => setPulseId((p) => (p === item.id ? null : p)), 700);
                  pushToast(`交互模式：点了「${item.title}」，还没给它绑跳转哦。`, 'neutral');
                }}
                animate={{
                  scale: isDragging ? 1.03 : isPulsing ? 1.04 : 1,
                  rotate: item.kind === 'note' ? (isDragging ? 0 : -1.2) : 0,
                }}
                transition={{ type: 'spring', stiffness: 520, damping: 28 }}
                className={`absolute p-3.5 ${
                  !itemsInteractive
                    ? 'pointer-events-none'
                    : mode === 'interact'
                    ? 'cursor-pointer'
                    : isDragging
                    ? 'cursor-grabbing'
                    : 'cursor-grab'
                } ${isDragging ? 'z-20' : 'z-10'}`}
                style={{
                  left: item.x,
                  top: item.y,
                  width: item.w,
                  backgroundColor: cardBg,
                  borderRadius: 'var(--radius-card)',
                  boxShadow: isDragging
                    ? 'var(--shadow-float)'
                    : isSelected || isPulsing
                    ? 'var(--shadow-card-hover), 0 0 0 2px var(--accent)'
                    : 'var(--shadow-card)',
                }}
              >
                {item.kind === 'ui-card' && (
                  <div className="space-y-2.5">
                    <div className="flex items-center justify-between gap-2">
                      {isEditing ? (
                        <input
                          autoFocus
                          value={item.title}
                          onChange={(e) => updateTitle(item.id, e.target.value)}
                          onBlur={() => endEdit(item)}
                          onKeyDown={(e) => e.key === 'Enter' && endEdit(item)}
                          className="text-[12px] font-semibold font-mono-code bg-transparent outline-none w-full"
                          style={{ color: 'var(--text-primary)' }}
                        />
                      ) : (
                        <span className="text-[12px] font-semibold font-mono-code" style={{ color: 'var(--text-primary)' }}>
                          {item.title}
                        </span>
                      )}
                      {item.tag && (
                        <span
                          className="text-[9.5px] font-mono-code px-1.5 py-[1px] rounded-full shrink-0"
                          style={{ backgroundColor: 'var(--accent-soft)', color: 'var(--accent)' }}
                        >
                          {item.tag}
                        </span>
                      )}
                    </div>
                    {item.subtitle && (
                      <div className="text-[11.5px]" style={{ color: 'var(--text-secondary)' }}>
                        {item.subtitle}
                      </div>
                    )}
                    <div className="space-y-1.5 pt-0.5">
                      <div
                        className="h-6 rounded-[7px] px-2 flex items-center text-[10px]"
                        style={{ backgroundColor: 'var(--bg-sunken)', color: 'var(--text-muted)' }}
                      >
                        name@studio.dev
                      </div>
                      <div
                        className="h-6 rounded-[7px] px-2 flex items-center text-[10px]"
                        style={{ backgroundColor: 'var(--bg-sunken)', color: 'var(--text-muted)' }}
                      >
                        ••••••••
                      </div>
                      <div
                        className="h-7 rounded-[8px] flex items-center justify-center text-[10.5px] font-semibold text-white mt-2"
                        style={{
                          backgroundColor: item.accent ?? 'var(--accent)',
                          boxShadow: '0 4px 10px -2px var(--accent-glow)',
                        }}
                      >
                        继续登录
                      </div>
                    </div>
                  </div>
                )}

                {item.kind === 'note' && (
                  <div>
                    {isEditing ? (
                      <input
                        autoFocus
                        value={item.title}
                        onChange={(e) => updateTitle(item.id, e.target.value)}
                        onBlur={() => endEdit(item)}
                        onKeyDown={(e) => e.key === 'Enter' && endEdit(item)}
                        className="text-[12px] font-semibold bg-transparent outline-none w-full"
                        style={{ color: noteText }}
                      />
                    ) : (
                      <div className="text-[12px] font-semibold" style={{ color: noteText }}>
                        {item.title}
                      </div>
                    )}
                    {item.subtitle && (
                      <p className="text-[11px] leading-relaxed mt-1" style={{ color: noteSub }}>
                        {item.subtitle}
                      </p>
                    )}
                  </div>
                )}

                {item.kind === 'palette' && (
                  <div className="space-y-2">
                    <div className="text-[11.5px] font-semibold" style={{ color: 'var(--text-primary)' }}>
                      {item.title}
                    </div>
                    <div className="flex items-center gap-1.5">
                      {(item.swatches ?? []).map((sw, idx) => (
                        <span
                          key={idx}
                          className="flex-1 h-6 rounded-[6px]"
                          style={{
                            backgroundColor: idx === 3 && sw === '#3b6ef6' ? 'var(--accent)' : sw,
                            boxShadow: 'inset 0 0 0 1px rgba(15,23,42,0.08)',
                          }}
                        />
                      ))}
                    </div>
                  </div>
                )}

                {item.kind === 'callout' && (
                  <div className="space-y-1">
                    <div className="text-[12.5px] font-semibold" style={{ color: item.accent ?? 'var(--accent)' }}>
                      {item.title}
                    </div>
                    {item.subtitle && (
                      <div className="text-[11px] leading-relaxed" style={{ color: 'var(--text-secondary)' }}>
                        {item.subtitle}
                      </div>
                    )}
                  </div>
                )}
              </motion.div>
            );
          })}

          {/* Freehand strokes */}
          <svg className="absolute left-0 top-0 overflow-visible pointer-events-none z-[15]" width={1} height={1}>
            {strokes.map((st) => (
              <path
                key={st.id}
                d={strokeToPath(st.points)}
                fill="none"
                stroke={st.color}
                strokeWidth={st.width}
                strokeLinecap="round"
                strokeLinejoin="round"
              />
            ))}
          </svg>
        </div>

        {/* Empty state */}
        {isEmpty && (
          <div className="absolute inset-0 flex flex-col items-center justify-center text-center px-8 pointer-events-none">
            <div
              className="w-12 h-12 flex items-center justify-center mb-3"
              style={{
                backgroundColor: 'var(--bg-surface)',
                borderRadius: 'var(--radius-card)',
                boxShadow: 'var(--shadow-card)',
                color: 'var(--accent)',
              }}
            >
              <Frame size={20} strokeWidth={1.8} />
            </div>
            <p className="text-[13.5px] font-semibold" style={{ color: 'var(--text-primary)' }}>
              还没有画框
            </p>
            <p className="text-[12px] mt-1 leading-relaxed max-w-[300px]" style={{ color: 'var(--text-muted)' }}>
              用底部工具栏的「画框」在画布上点一下，或者直接告诉 {agentName} 你想设计什么。
            </p>
            <div className="mt-3.5 pointer-events-auto flex items-center gap-2">
              <TactileButton variant="surface" size="xs" onClick={() => placeAtCenter('frame')}>
                <Frame size={12.5} />
                新建画框
              </TactileButton>
              <TactileButton variant="ghost" size="xs" onClick={() => placeAtCenter('note')}>
                <StickyNote size={12.5} />
                贴张便签
              </TactileButton>
            </div>
          </div>
        )}

        {/* Mode hint */}
        <div className="absolute top-2.5 left-2.5 z-20 pointer-events-none">
          <span
            className="px-2.5 py-1 text-[10.5px] font-medium inline-flex items-center gap-1.5"
            style={{
              backgroundColor: 'var(--bg-surface)',
              color: 'var(--text-secondary)',
              borderRadius: '999px',
              boxShadow: 'var(--shadow-pill)',
            }}
          >
            {mode === 'interact' ? (
              <>
                <Sparkles size={11} style={{ color: 'var(--accent)' }} />
                交互模式 · 点元素试试热区
              </>
            ) : tool === 'pen' ? (
              '画笔 · 按住涂鸦'
            ) : tool === 'frame' ? (
              '画框 · 在画布上点一下放置'
            ) : tool === 'note' ? (
              '便签 · 在画布上点一下放置'
            ) : tool === 'hand' ? (
              '抓手 · 拖动平移，Ctrl+滚轮缩放'
            ) : (
              '设计画布 · ext/canvas 已桥接'
            )}
          </span>
        </div>

        {/* Selected node inspector */}
        <AnimatePresence>
          {selectedItem && mode === 'design' && (
            <motion.div
              initial={{ opacity: 0, scale: 0.92, y: -4 }}
              animate={{ opacity: 1, scale: 1, y: 0 }}
              exit={{ opacity: 0, scale: 0.92, y: -4 }}
              onPointerDown={(e) => e.stopPropagation()}
              className="absolute top-2.5 right-2.5 z-20 flex items-center gap-1 pl-2.5 pr-1 py-1"
              style={{
                backgroundColor: 'var(--bg-surface)',
                borderRadius: '999px',
                boxShadow: 'var(--shadow-pill)',
              }}
            >
              <span className="text-[11px] font-medium mr-1 max-w-[110px] truncate" style={{ color: 'var(--text-secondary)' }}>
                {selectedItem.title}
              </span>
              {selectedItem.kind === 'note' &&
                NOTE_COLORS.map((c) => (
                  <button
                    key={c}
                    type="button"
                    onClick={() => recolorSelected(c)}
                    className="w-3.5 h-3.5 rounded-full cursor-pointer transition-transform hover:scale-115"
                    style={{
                      backgroundColor: c,
                      boxShadow:
                        selectedItem.color === c
                          ? '0 0 0 1.5px var(--accent)'
                          : 'inset 0 0 0 1px rgba(0,0,0,0.1)',
                    }}
                  />
                ))}
              <button
                type="button"
                onClick={deleteSelected}
                title="删除 (Delete)"
                className="w-6 h-6 rounded-full flex items-center justify-center cursor-pointer hover:bg-[var(--status-danger-soft)] hover:text-[var(--status-danger)]"
                style={{ color: 'var(--text-muted)' }}
              >
                <Trash2 size={12} />
              </button>
            </motion.div>
          )}
        </AnimatePresence>

        {/* Floating bottom toolbar */}
        <div
          onPointerDown={(e) => e.stopPropagation()}
          className="absolute bottom-3 left-1/2 -translate-x-1/2 z-20 flex items-center gap-0.5 p-1"
          style={{
            backgroundColor: 'var(--bg-surface)',
            borderRadius: 'var(--radius-control)',
            boxShadow: 'var(--shadow-card-hover)',
          }}
        >
          <TactileTooltip content="撤销 (Ctrl+Z)" side="top">
            <button
              type="button"
              onClick={undo}
              disabled={!canUndo}
              className="w-8 h-8 flex items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)] disabled:opacity-35 disabled:cursor-not-allowed"
              style={{ color: 'var(--text-secondary)' }}
            >
              <Undo2 size={14.5} />
            </button>
          </TactileTooltip>
          <TactileTooltip content="重做 (Ctrl+Y)" side="top">
            <button
              type="button"
              onClick={redo}
              disabled={!canRedo}
              className="w-8 h-8 flex items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)] disabled:opacity-35 disabled:cursor-not-allowed"
              style={{ color: 'var(--text-secondary)' }}
            >
              <Redo2 size={14.5} />
            </button>
          </TactileTooltip>

          <span className="w-2" />

          {toolButton('select', <MousePointer2 size={14.5} />, '选择', 'V')}
          {toolButton('hand', <Hand size={14.5} />, '抓手', 'H')}
          {toolButton('frame', <Frame size={14.5} />, '画框', 'F')}
          {toolButton('note', <StickyNote size={14.5} />, '便签', 'N')}
          {toolButton('pen', <Pencil size={14.5} />, '画笔', 'P')}
          {strokes.length > 0 && mode === 'design' && (
            <TactileTooltip content="擦掉所有涂鸦" side="top">
              <button
                type="button"
                onClick={clearStrokes}
                className="w-8 h-8 flex items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--status-danger-soft)] hover:text-[var(--status-danger)]"
                style={{ color: 'var(--text-muted)' }}
              >
                <Eraser size={14.5} />
              </button>
            </TactileTooltip>
          )}

          <span className="w-2" />

          <button
            type="button"
            onClick={() => zoomAroundCenter(1 / 1.2)}
            className="w-8 h-8 flex items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
            style={{ color: 'var(--text-secondary)' }}
            title="缩小"
          >
            <Minus size={14} />
          </button>
          <TactileTooltip content="点击重置视图" side="top">
            <button
              type="button"
              onClick={resetView}
              className="h-8 min-w-[52px] px-2 flex items-center justify-center rounded-[7px] text-[11.5px] font-mono-code font-medium cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
              style={{ backgroundColor: 'var(--bg-sunken)', color: 'var(--text-primary)' }}
            >
              {Math.round(zoom * 100)}%
            </button>
          </TactileTooltip>
          <button
            type="button"
            onClick={() => zoomAroundCenter(1.2)}
            className="w-8 h-8 flex items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
            style={{ color: 'var(--text-secondary)' }}
            title="放大"
          >
            <Plus size={14} />
          </button>
        </div>
      </div>
    </div>
  );
}
