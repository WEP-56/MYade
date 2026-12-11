import { useState, useRef, useEffect } from 'react';
import { motion, AnimatePresence } from 'framer-motion';
import { ArrowUpRight, ArrowDownLeft, ChevronRight, Trash2, Radio, SquareTerminal, Loader2 } from 'lucide-react';
import type { DiffFile, LocalAgent, RpcPacket, TerminalLine } from '../../types';
import { AgentIcon } from '../AgentIcons';
import { TactileButton, TactileSegmented, TactileTooltip } from '../ui/Tactile';

type TermView = 'shell' | 'protocol';

interface TerminalTabProps {
  cwd: string;
  lines: TerminalLine[];
  onLinesChange: (updater: (prev: TerminalLine[]) => TerminalLine[]) => void;
  agents: LocalAgent[];
  diffs: DiffFile[];
  rpcLog: RpcPacket[];
}

let lineSeq = 0;
const mk = (kind: TerminalLine['kind'], text: string): TerminalLine => ({
  id: `tl-${Date.now()}-${lineSeq++}`,
  kind,
  text,
});

const QUICK_COMMANDS = ['pnpm test:ui', 'git status', 'pnpm build', 'help'];

export function TerminalTab({ cwd, lines, onLinesChange, agents, diffs, rpcLog }: TerminalTabProps) {
  const [view, setView] = useState<TermView>('shell');
  const [input, setInput] = useState('');
  const [running, setRunning] = useState(false);
  const [history, setHistory] = useState<string[]>([]);
  const [histIdx, setHistIdx] = useState(-1);
  const [expandedRpcId, setExpandedRpcId] = useState<string | null>(null);
  const scrollRef = useRef<HTMLDivElement | null>(null);
  const inputRef = useRef<HTMLInputElement | null>(null);
  const timersRef = useRef<number[]>([]);

  const prompt = `PS ${cwd}>`;
  const agentMap = new Map(agents.map((a) => [a.id, a]));

  useEffect(() => {
    if (scrollRef.current) scrollRef.current.scrollTop = scrollRef.current.scrollHeight;
  }, [lines.length, running, view]);

  useEffect(() => () => timersRef.current.forEach((t) => window.clearTimeout(t)), []);

  const append = (...next: TerminalLine[]) => onLinesChange((prev) => [...prev, ...next]);

  const schedule = (steps: { delay: number; lines: TerminalLine[] }[]) => {
    setRunning(true);
    let total = 0;
    steps.forEach((step) => {
      total += step.delay;
      timersRef.current.push(window.setTimeout(() => append(...step.lines), total));
    });
    timersRef.current.push(
      window.setTimeout(() => {
        setRunning(false);
        inputRef.current?.focus();
      }, total + 40),
    );
  };

  const run = (raw: string) => {
    const cmd = raw.trim();
    if (!cmd || running) return;
    setHistory((h) => [cmd, ...h].slice(0, 40));
    setHistIdx(-1);
    setInput('');

    const lower = cmd.toLowerCase();
    if (lower === 'clear' || lower === 'cls') {
      onLinesChange(() => []);
      return;
    }

    append(mk('cmd', cmd));

    if (lower === 'help') {
      append(
        mk('info', '  我会的不多，但都挺实用：'),
        mk('out', '  pnpm dev | build | test | test:ui     跑本地脚本'),
        mk('out', '  git status | log                        看仓库状态'),
        mk('out', '  ls | dir                                列目录'),
        mk('out', '  codex / claude / pi / opencode --version 查本地 Agent 版本'),
        mk('out', '  clear                                   清屏'),
      );
      return;
    }

    if (lower === 'pnpm dev') {
      schedule([
        { delay: 160, lines: [mk('out', '  VITE v7.3.7  ready in 398 ms')] },
        { delay: 120, lines: [mk('ok', '  ➜  Local:   http://localhost:5173/'), mk('dim', '  ➜  Network: use --host to expose')] },
      ]);
      return;
    }

    if (lower === 'pnpm build' || lower === 'npm run build') {
      schedule([
        { delay: 200, lines: [mk('out', 'vite v7.3.7 building for production...')] },
        { delay: 420, lines: [mk('out', '✓ 212 modules transformed.')] },
        { delay: 260, lines: [mk('out', 'dist/index.html                  0.46 kB │ gzip:  0.30 kB'), mk('out', 'dist/assets/index-Cm9x.js      198.1 kB │ gzip: 61.2 kB')] },
        { delay: 160, lines: [mk('ok', '✓ built in 1.84s')] },
      ]);
      return;
    }

    if (lower.startsWith('pnpm test') || lower.startsWith('vitest')) {
      schedule([
        { delay: 220, lines: [mk('out', ' RUN  v3.2.4  ' + cwd)] },
        { delay: 360, lines: [mk('ok', ' ✓ src/components/LoginCard.test.tsx (4 tests) 212ms')] },
        { delay: 240, lines: [mk('ok', ' ✓ src/hooks/useAsyncData.test.ts (3 tests) 48ms')] },
        { delay: 180, lines: [mk('out', ' Test Files  2 passed (2)'), mk('out', '      Tests  7 passed (7)'), mk('dim', '   Duration  1.02s')] },
      ]);
      return;
    }

    if (lower === 'git status') {
      const pending = diffs.filter((d) => d.status === 'modified');
      const staged = diffs.filter((d) => d.status === 'applied');
      const out: TerminalLine[] = [mk('out', 'On branch feat/login-shadow')];
      if (staged.length) {
        out.push(mk('out', 'Changes to be committed:'));
        staged.forEach((d) => out.push(mk('ok', `        modified:   ${d.path}`)));
      }
      if (pending.length) {
        out.push(mk('out', 'Changes not staged for commit:'));
        pending.forEach((d) => out.push(mk('err', `        modified:   ${d.path}`)));
      }
      if (!pending.length && !staged.length) out.push(mk('ok', 'nothing to commit, working tree clean'));
      append(...out);
      return;
    }

    if (lower === 'git log' || lower.startsWith('git log')) {
      append(
        mk('out', 'a81f2c3 (HEAD -> feat/login-shadow) style(login): soften card radius'),
        mk('out', '5d0e9b1 perf(router): lazy-load settings & analytics routes'),
        mk('out', 'c3b7a90 (origin/main, main) chore: bootstrap lumina-web'),
      );
      return;
    }

    if (lower === 'ls' || lower === 'dir') {
      append(mk('out', '  src/        package.json    README.md    vite.config.ts    node_modules/'));
      return;
    }

    const versionMatch = lower.match(/^(codex|claude|pi|opencode|kiro)(?:-cli)?\s+(--version|-v)$/);
    if (versionMatch) {
      const key = versionMatch[1] === 'claude' ? 'claude-code' : versionMatch[1];
      const agent = agents.find((a) => a.id === key);
      append(agent ? mk('ok', `${agent.name} ${agent.version} · ${agent.protocol} via ${agent.transport}`) : mk('err', `${versionMatch[1]}: 本机还没装这位，去「本地 Agent」里扫一扫？`));
      return;
    }

    if (lower === 'whoami') {
      append(mk('out', 'hangar\\dev'));
      return;
    }

    append(mk('err', `${cmd.split(' ')[0]} : 我还不认识这个命令。输入 help 看看我会什么。`));
  };

  const lineColor = (kind: TerminalLine['kind']) => {
    switch (kind) {
      case 'cmd':
        return 'var(--text-primary)';
      case 'ok':
        return 'var(--status-ok)';
      case 'err':
        return 'var(--status-danger)';
      case 'info':
        return 'var(--accent)';
      case 'dim':
        return 'var(--text-muted)';
      default:
        return 'var(--text-secondary)';
    }
  };

  return (
    <div className="h-full flex flex-col min-w-0">
      {/* Header */}
      <div className="h-[46px] px-3 flex items-center justify-between gap-2 shrink-0">
        <TactileSegmented<TermView>
          layoutId="terminal-view-seg"
          size="sm"
          value={view}
          onChange={setView}
          options={[
            { value: 'shell', label: 'Shell', icon: <SquareTerminal size={13} /> },
            { value: 'protocol', label: '协议流', icon: <Radio size={13} />, badge: rpcLog.length },
          ]}
        />
        <div className="flex items-center gap-1.5">
          <span className="hidden md:inline text-[10.5px] font-mono-code truncate max-w-[200px]" style={{ color: 'var(--text-muted)' }}>
            {cwd}
          </span>
          {view === 'shell' && (
            <TactileTooltip content="清屏 (clear)" side="bottom">
              <TactileButton variant="ghost" size="icon-sm" onClick={() => onLinesChange(() => [])}>
                <Trash2 size={13} />
              </TactileButton>
            </TactileTooltip>
          )}
        </div>
      </div>

      {view === 'shell' ? (
        <div
          className="flex-1 min-h-0 mx-3 mb-3 flex flex-col overflow-hidden cursor-text"
          style={{ backgroundColor: 'var(--bg-code)', borderRadius: 'var(--radius-card)', boxShadow: 'var(--shadow-inset)' }}
          onClick={() => inputRef.current?.focus()}
        >
          <div ref={scrollRef} className="flex-1 soft-scroll px-3.5 pt-3 pb-1 font-mono-code text-[11.5px] leading-[1.75]">
            {lines.map((ln) => (
              <div key={ln.id} className="whitespace-pre-wrap break-words" style={{ color: lineColor(ln.kind) }}>
                {ln.kind === 'cmd' ? (
                  <>
                    <span style={{ color: 'var(--accent)' }}>{prompt}</span> {ln.text}
                  </>
                ) : (
                  ln.text
                )}
              </div>
            ))}

            {/* Prompt */}
            <div className="flex items-center whitespace-pre" style={{ color: 'var(--text-primary)' }}>
              <span style={{ color: 'var(--accent)' }}>{prompt}</span>
              <span> </span>
              {running ? (
                <span className="inline-flex items-center gap-1.5" style={{ color: 'var(--text-muted)' }}>
                  <Loader2 size={12} className="animate-spin" style={{ color: 'var(--accent)' }} />
                  运行中…
                </span>
              ) : (
                <>
                  <input
                    ref={inputRef}
                    value={input}
                    onChange={(e) => setInput(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter') run(input);
                      else if (e.key === 'ArrowUp') {
                        e.preventDefault();
                        const next = Math.min(history.length - 1, histIdx + 1);
                        if (history[next] !== undefined) {
                          setHistIdx(next);
                          setInput(history[next]);
                        }
                      } else if (e.key === 'ArrowDown') {
                        e.preventDefault();
                        const next = Math.max(-1, histIdx - 1);
                        setHistIdx(next);
                        setInput(next === -1 ? '' : history[next]);
                      } else if (e.key === 'l' && e.ctrlKey) {
                        e.preventDefault();
                        onLinesChange(() => []);
                      }
                    }}
                    spellCheck={false}
                    autoComplete="off"
                    autoFocus
                    className="flex-1 min-w-0 bg-transparent outline-none font-mono-code text-[11.5px]"
                    style={{ color: 'var(--text-primary)', caretColor: 'var(--accent)' }}
                  />
                </>
              )}
            </div>
          </div>

          {/* Quick commands */}
          <div className="px-3 pb-2.5 pt-1 flex items-center gap-1.5 flex-wrap" onClick={(e) => e.stopPropagation()}>
            {QUICK_COMMANDS.map((c) => (
              <button
                key={c}
                type="button"
                disabled={running}
                onClick={() => run(c)}
                className="h-6 px-2 text-[10.5px] font-mono-code cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)] disabled:opacity-40"
                style={{ backgroundColor: 'var(--bg-surface)', color: 'var(--text-secondary)', borderRadius: '999px', boxShadow: 'var(--shadow-pill)' }}
              >
                {c}
              </button>
            ))}
          </div>
        </div>
      ) : (
        <div className="flex-1 min-h-0 flex flex-col">
          <div className="flex-1 min-h-0 soft-scroll px-3 pb-2 space-y-2">
            {rpcLog.length === 0 ? (
              <div className="h-full flex flex-col items-center justify-center text-center px-6">
                <Radio size={22} className="mb-2 opacity-40" style={{ color: 'var(--text-muted)' }} />
                <p className="text-[12.5px] font-medium" style={{ color: 'var(--text-secondary)' }}>
                  管道静悄悄的
                </p>
                <p className="text-[11.5px] mt-1" style={{ color: 'var(--text-muted)' }}>
                  发条消息，这里就会实时滚动 ACP / JSON-RPC 2.0 报文。
                </p>
              </div>
            ) : (
              rpcLog.map((pkt) => {
                const ag = agentMap.get(pkt.agentId);
                const open = expandedRpcId === pkt.id;
                return (
                  <div
                    key={pkt.id}
                    onClick={() => setExpandedRpcId(open ? null : pkt.id)}
                    className="p-2.5 cursor-pointer"
                    style={{ backgroundColor: 'var(--bg-surface)', borderRadius: 'var(--radius-control)', boxShadow: 'var(--shadow-pill)' }}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-1.5 min-w-0">
                        <span
                          className="w-5 h-5 rounded-[6px] flex items-center justify-center shrink-0"
                          style={{
                            backgroundColor: pkt.direction === 'out' ? 'var(--accent-soft)' : 'var(--status-ok-soft)',
                            color: pkt.direction === 'out' ? 'var(--accent)' : 'var(--status-ok)',
                          }}
                        >
                          {pkt.direction === 'out' ? <ArrowUpRight size={12} /> : <ArrowDownLeft size={12} />}
                        </span>
                        {ag && <AgentIcon iconKey={ag.iconKey} color={ag.color} size={17} />}
                        <span className="font-mono-code text-[11.5px] font-medium truncate" style={{ color: 'var(--text-primary)' }}>
                          {pkt.method}
                        </span>
                      </div>
                      <div className="flex items-center gap-1 shrink-0">
                        {pkt.latencyMs !== undefined && (
                          <span className="font-mono-code text-[10px]" style={{ color: 'var(--text-muted)' }}>
                            {pkt.latencyMs}ms
                          </span>
                        )}
                        <motion.span animate={{ rotate: open ? 90 : 0 }} className="inline-flex" style={{ color: 'var(--text-muted)' }}>
                          <ChevronRight size={12} />
                        </motion.span>
                      </div>
                    </div>
                    <div className="mt-1 flex items-center justify-between text-[10px] font-mono-code" style={{ color: 'var(--text-muted)' }}>
                      <span>{pkt.protocol}</span>
                      <span>{pkt.time}</span>
                    </div>
                    <AnimatePresence initial={false}>
                      {open && (
                        <motion.pre
                          initial={{ opacity: 0, height: 0, marginTop: 0 }}
                          animate={{ opacity: 1, height: 'auto', marginTop: 8 }}
                          exit={{ opacity: 0, height: 0, marginTop: 0 }}
                          className="p-2 font-mono-code text-[10px] leading-relaxed overflow-x-auto"
                          style={{ backgroundColor: 'var(--bg-code)', color: 'var(--text-secondary)', borderRadius: 'var(--radius-sm)' }}
                        >
                          {JSON.stringify(pkt.payload, null, 2)}
                        </motion.pre>
                      )}
                    </AnimatePresence>
                  </div>
                );
              })
            )}
          </div>
          <div className="pb-2 text-center text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
            直连本地 ACP / JSON-RPC 2.0 管道，没有中间商赚差价。
          </div>
        </div>
      )}
    </div>
  );
}
