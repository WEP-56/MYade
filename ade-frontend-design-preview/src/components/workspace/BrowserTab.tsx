import { useState, useRef, useEffect, type ReactNode } from 'react';
import { motion, AnimatePresence } from 'framer-motion';
import {
  ArrowLeft,
  ArrowRight,
  RotateCw,
  Lock,
  Monitor,
  Tablet,
  Smartphone,
  MousePointerClick,
  ExternalLink,
  Loader2,
} from 'lucide-react';
import type { ProjectFolder } from '../../types';
import { BROWSER_START_URL } from '../../data/mockData';
import { TactileTooltip } from '../ui/Tactile';

type Device = 'desktop' | 'tablet' | 'phone';

interface BrowserTabProps {
  project: ProjectFolder | undefined;
  accentColor: string;
  onPickElement: (name: string, file: string) => void;
  pushToast: (text: string, tone?: 'neutral' | 'success' | 'accent' | 'warn') => void;
}

interface PickContextValue {
  picking: boolean;
  hovered: string | null;
  setHovered: (name: string | null) => void;
  pick: (name: string, file: string) => void;
}

const DEVICE_WIDTH: Record<Device, string> = {
  desktop: '100%',
  tablet: '640px',
  phone: '340px',
};

const DEVICE_LABEL: Record<Device, string> = {
  desktop: '1280 × 720',
  tablet: '768 × 1024',
  phone: '390 × 844',
};

/** Element wrapper that becomes selectable in "pick" mode */
function Pickable({
  name,
  file,
  ctx,
  className = '',
  children,
}: {
  name: string;
  file: string;
  ctx: PickContextValue;
  className?: string;
  children: ReactNode;
}) {
  const active = ctx.picking && ctx.hovered === name;
  return (
    <div
      className={`relative ${className}`}
      onMouseEnter={() => ctx.picking && ctx.setHovered(name)}
      onMouseLeave={() => ctx.picking && ctx.setHovered(null)}
      onClick={(e) => {
        if (!ctx.picking) return;
        e.stopPropagation();
        e.preventDefault();
        ctx.pick(name, file);
      }}
      style={{
        cursor: ctx.picking ? 'crosshair' : undefined,
        boxShadow: active ? '0 0 0 2px var(--accent), 0 0 0 6px var(--accent-soft)' : undefined,
        borderRadius: active ? 10 : undefined,
        transition: 'box-shadow 120ms ease',
      }}
    >
      {children}
      {active && (
        <span
          className="absolute -top-2.5 left-2 z-10 px-1.5 py-[1px] text-[10px] font-mono-code font-medium text-white"
          style={{ backgroundColor: 'var(--accent)', borderRadius: 5 }}
        >
          {`<${name}/>`}
        </span>
      )}
    </div>
  );
}

/* ---------------- Mock pages served by the local dev server ---------------- */

function LuminaNav({ ctx }: { ctx: PickContextValue }) {
  return (
    <Pickable name="NavBar" file="src/components/NavBar.tsx" ctx={ctx}>
      <nav className="h-12 px-6 flex items-center justify-between">
        <span className="text-[14px] font-semibold tracking-[-0.01em]" style={{ color: '#1b2130' }}>
          Lumina
        </span>
        <span className="flex items-center gap-4 text-[12px]" style={{ color: '#6b7380' }}>
          <span>产品</span>
          <span>定价</span>
          <span>设置</span>
        </span>
      </nav>
    </Pickable>
  );
}

function LuminaLoginPage({ ctx, accent }: { ctx: PickContextValue; accent: string }) {
  return (
    <div className="preview-page min-h-full flex flex-col">
      <LuminaNav ctx={ctx} />
      <div className="flex-1 flex items-center justify-center px-6 py-10">
        <Pickable name="LoginCard" file="src/components/LoginCard.tsx" ctx={ctx} className="w-full max-w-[340px]">
          <div
            className="p-7 bg-white"
            style={{ borderRadius: 13, boxShadow: '0 8px 27px -4px rgba(15,23,42,0.14), 0 1px 6px rgba(15,23,42,0.07)' }}
          >
            <h2 className="text-[18px] font-semibold" style={{ color: '#1b2130' }}>
              欢迎回来
            </h2>
            <p className="text-[12.5px] mt-1" style={{ color: '#7a8392' }}>
              登录后继续你的 Lumina 工作台
            </p>
            <div
              className="mt-5 h-10 px-3.5 flex items-center text-[12.5px]"
              style={{ backgroundColor: '#e6ebf2', borderRadius: 8, color: '#8a93a3', boxShadow: 'inset 0 1.5px 5px rgba(15,23,42,0.12)' }}
            >
              name@studio.dev
            </div>
            <div
              className="mt-3 h-10 px-3.5 flex items-center text-[12.5px]"
              style={{ backgroundColor: '#e6ebf2', borderRadius: 8, color: '#8a93a3', boxShadow: 'inset 0 1.5px 5px rgba(15,23,42,0.12)' }}
            >
              ••••••••
            </div>
            <Pickable name="Button" file="src/components/Button.tsx" ctx={ctx} className="mt-6">
              <div
                className="h-10 flex items-center justify-center text-[13px] font-semibold text-white"
                style={{ backgroundColor: accent, borderRadius: 13, boxShadow: `0 6px 16px -4px ${accent}88` }}
              >
                继续登录
              </div>
            </Pickable>
            <p className="text-center text-[11px] mt-4" style={{ color: '#9aa3b2' }}>
              还没有账号？<span style={{ color: accent }}>免费注册</span>
            </p>
          </div>
        </Pickable>
      </div>
    </div>
  );
}

function LuminaSettingsPage({ ctx, accent }: { ctx: PickContextValue; accent: string }) {
  return (
    <div className="preview-page min-h-full flex flex-col">
      <LuminaNav ctx={ctx} />
      <div className="flex-1 px-6 py-8 max-w-[640px] w-full mx-auto space-y-3">
        <h1 className="text-[18px] font-semibold">个人设置</h1>
        <Pickable name="ProfilePanel" file="src/pages/SettingsView.tsx" ctx={ctx}>
          <div className="p-5 bg-white space-y-3" style={{ borderRadius: 13, boxShadow: '0 8px 27px -4px rgba(15,23,42,0.12)' }}>
            {['显示名称', '邮箱通知', '两步验证'].map((label, i) => (
              <div key={label} className="flex items-center justify-between text-[12.5px]">
                <span>{label}</span>
                <span
                  className="w-9 h-5 rounded-full p-[2px] flex"
                  style={{ backgroundColor: i === 2 ? '#e6ebf2' : accent, justifyContent: i === 2 ? 'flex-start' : 'flex-end' }}
                >
                  <span className="w-4 h-4 rounded-full bg-white" style={{ boxShadow: '0 1px 3px rgba(0,0,0,0.2)' }} />
                </span>
              </div>
            ))}
          </div>
        </Pickable>
      </div>
    </div>
  );
}

function LuminaLandingPage({ ctx, accent }: { ctx: PickContextValue; accent: string }) {
  return (
    <div className="preview-page min-h-full flex flex-col">
      <LuminaNav ctx={ctx} />
      <div className="flex-1 flex flex-col items-center justify-center text-center px-6 py-12">
        <Pickable name="Hero" file="src/pages/LoginPage.tsx" ctx={ctx}>
          <h1 className="text-[28px] font-semibold tracking-[-0.02em] max-w-[420px]">把灵感直接做成界面</h1>
          <p className="text-[13px] mt-3 max-w-[380px]" style={{ color: '#6b7380' }}>
            Lumina 是一块不画分割线的工作台，层次全靠光影说话。
          </p>
          <div
            className="mt-6 inline-flex h-10 px-5 items-center text-[13px] font-semibold text-white"
            style={{ backgroundColor: accent, borderRadius: 13, boxShadow: `0 6px 16px -4px ${accent}88` }}
          >
            立即开始
          </div>
        </Pickable>
      </div>
    </div>
  );
}

function WidgetPage({ ctx, accent }: { ctx: PickContextValue; accent: string }) {
  return (
    <div className="preview-page min-h-full flex items-center justify-center p-8" style={{ background: 'linear-gradient(135deg,#dbe4f3,#eef2fa)' }}>
      <Pickable name="Widget" file="src/Widget.tsx" ctx={ctx} className="w-full max-w-[320px]">
        <div className="p-5 bg-white/80 backdrop-blur" style={{ borderRadius: 16, boxShadow: '0 12px 32px -8px rgba(15,23,42,0.2)' }}>
          <div className="text-[34px] font-semibold tracking-[-0.03em]">14:23</div>
          <div className="text-[12px]" style={{ color: '#6b7380' }}>
            周四 · 多云转晴 · 22°
          </div>
          <div className="mt-4 space-y-2">
            {['给 LoginCard 去掉 1px 线', '验证 Alt+Space 唤起', '合并 feat/tray-hotkey'].map((t, i) => (
              <div key={t} className="flex items-center gap-2 text-[12px]">
                <span
                  className="w-4 h-4 rounded-full flex items-center justify-center"
                  style={{ backgroundColor: i === 0 ? accent : '#e6ebf2' }}
                >
                  {i === 0 && <span className="w-1.5 h-1.5 rounded-full bg-white" />}
                </span>
                <span style={{ textDecoration: i === 0 ? 'line-through' : undefined, color: i === 0 ? '#9aa3b2' : '#1b2130' }}>
                  {t}
                </span>
              </div>
            ))}
          </div>
        </div>
      </Pickable>
    </div>
  );
}

function GatewayJsonPage({ ctx, path }: { ctx: PickContextValue; path: string }) {
  const body =
    path === '/health'
      ? `{\n  "ok": true,\n  "uptime": 8421.37,\n  "agents": ["codex", "claude-code", "pi", "opencode"],\n  "sse": { "keepAliveMs": 25000 }\n}`
      : `{\n  "agents": ["codex", "claude-code"]\n}`;
  return (
    <div className="preview-page min-h-full p-6">
      <Pickable name="JsonResponse" file="src/server.ts" ctx={ctx}>
        <pre className="font-mono-code text-[12px] leading-relaxed p-4 bg-white" style={{ borderRadius: 10, boxShadow: '0 8px 27px -4px rgba(15,23,42,0.1)' }}>
          {body}
        </pre>
      </Pickable>
      <p className="text-[11px] mt-3" style={{ color: '#9aa3b2' }}>
        200 OK · content-type: application/json · 1.2 KB
      </p>
    </div>
  );
}

function NotFoundPage({ path }: { path: string }) {
  return (
    <div className="preview-page min-h-full flex flex-col items-center justify-center text-center p-8">
      <div className="text-[40px] font-semibold tracking-[-0.04em]" style={{ color: '#c3cad6' }}>
        404
      </div>
      <p className="text-[13px] mt-1">
        <span className="font-mono-code">{path}</span> 这条路还没铺好。
      </p>
      <p className="text-[12px] mt-1" style={{ color: '#9aa3b2' }}>
        在对话里说一句，让 Agent 顺手把它写出来。
      </p>
    </div>
  );
}

function renderPage(projectId: string, path: string, ctx: PickContextValue, accent: string) {
  if (projectId === 'proj-lumina') {
    if (path === '/' || path === '') return <LuminaLandingPage ctx={ctx} accent={accent} />;
    if (path.startsWith('/login')) return <LuminaLoginPage ctx={ctx} accent={accent} />;
    if (path.startsWith('/settings')) return <LuminaSettingsPage ctx={ctx} accent={accent} />;
    return <NotFoundPage path={path} />;
  }
  if (projectId === 'proj-widget') {
    if (path === '/' || path === '') return <WidgetPage ctx={ctx} accent={accent} />;
    return <NotFoundPage path={path} />;
  }
  if (projectId === 'proj-gateway') {
    if (path.startsWith('/health') || path.startsWith('/agents')) return <GatewayJsonPage ctx={ctx} path={path} />;
    return <NotFoundPage path={path} />;
  }
  if (path === '/' || path === '') return <LuminaLandingPage ctx={ctx} accent={accent} />;
  return <NotFoundPage path={path} />;
}

function parseUrl(raw: string): { origin: string; path: string } {
  const trimmed = raw.trim();
  const withProto = /^https?:\/\//.test(trimmed) ? trimmed : `http://${trimmed}`;
  try {
    const u = new URL(withProto);
    return { origin: `${u.protocol}//${u.host}`, path: u.pathname || '/' };
  } catch {
    return { origin: 'http://localhost:5173', path: '/' };
  }
}

export function BrowserTab({ project, accentColor, onPickElement, pushToast }: BrowserTabProps) {
  const projectId = project?.id ?? 'proj-lumina';
  const startUrl = BROWSER_START_URL[projectId] ?? 'http://localhost:5173/';

  const [history, setHistory] = useState<string[]>([startUrl]);
  const [index, setIndex] = useState(0);
  const [draft, setDraft] = useState(startUrl);
  const [device, setDevice] = useState<Device>('desktop');
  const [picking, setPicking] = useState(false);
  const [hovered, setHovered] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [reloadTick, setReloadTick] = useState(0);
  const inputRef = useRef<HTMLInputElement | null>(null);

  // Project switch → navigate to that project's dev server
  useEffect(() => {
    setHistory([startUrl]);
    setIndex(0);
    setDraft(startUrl);
    setPicking(false);
  }, [startUrl]);

  const current = history[index] ?? startUrl;
  const { origin, path } = parseUrl(current);

  const navigate = (raw: string) => {
    const { origin: o, path: p } = parseUrl(raw);
    const next = `${o}${p}`;
    setHistory((h) => [...h.slice(0, index + 1), next]);
    setIndex((i) => i + 1);
    setDraft(next);
    setLoading(true);
    window.setTimeout(() => setLoading(false), 420);
  };

  const go = (delta: number) => {
    const next = Math.max(0, Math.min(history.length - 1, index + delta));
    if (next === index) return;
    setIndex(next);
    setDraft(history[next]);
  };

  const reload = () => {
    setLoading(true);
    setReloadTick((t) => t + 1);
    window.setTimeout(() => setLoading(false), 380);
  };

  const ctx: PickContextValue = {
    picking,
    hovered,
    setHovered,
    pick: (name, file) => {
      onPickElement(name, file);
      setPicking(false);
      setHovered(null);
    },
  };

  const quickLinks =
    projectId === 'proj-lumina'
      ? ['/', '/login', '/settings']
      : projectId === 'proj-gateway'
      ? ['/health', '/agents']
      : ['/'];

  return (
    <div className="h-full flex flex-col min-w-0">
      {/* Browser chrome */}
      <div className="h-[46px] px-2.5 flex items-center gap-1.5 shrink-0">
        <button
          type="button"
          onClick={() => go(-1)}
          disabled={index === 0}
          className="w-7 h-7 flex items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)] disabled:opacity-35 disabled:cursor-not-allowed"
          style={{ color: 'var(--text-secondary)' }}
          title="后退"
        >
          <ArrowLeft size={14.5} />
        </button>
        <button
          type="button"
          onClick={() => go(1)}
          disabled={index >= history.length - 1}
          className="w-7 h-7 flex items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)] disabled:opacity-35 disabled:cursor-not-allowed"
          style={{ color: 'var(--text-secondary)' }}
          title="前进"
        >
          <ArrowRight size={14.5} />
        </button>
        <button
          type="button"
          onClick={reload}
          className="w-7 h-7 flex items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
          style={{ color: 'var(--text-secondary)' }}
          title="刷新"
        >
          {loading ? <Loader2 size={14} className="animate-spin" /> : <RotateCw size={13.5} />}
        </button>

        {/* URL pill */}
        <form
          className="flex-1 min-w-0 h-8 pl-2.5 pr-2 flex items-center gap-2"
          style={{
            backgroundColor: 'var(--bg-surface)',
            borderRadius: '999px',
            boxShadow: 'var(--shadow-pill)',
          }}
          onSubmit={(e) => {
            e.preventDefault();
            navigate(draft);
            inputRef.current?.blur();
          }}
        >
          <Lock size={11.5} className="shrink-0" style={{ color: 'var(--status-ok)' }} />
          <input
            ref={inputRef}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onFocus={(e) => e.target.select()}
            onBlur={() => setDraft(current)}
            spellCheck={false}
            className="flex-1 min-w-0 bg-transparent outline-none text-[12px] font-mono-code"
            style={{ color: 'var(--text-primary)' }}
          />
          <span
            className="hidden md:inline-flex items-center gap-1 text-[10px] font-medium px-1.5 py-[1px] rounded-full shrink-0"
            style={{ backgroundColor: 'var(--status-ok-soft)', color: 'var(--status-ok)' }}
          >
            <span className="w-1.5 h-1.5 rounded-full animate-soft-pulse" style={{ backgroundColor: 'var(--status-ok)' }} />
            HMR
          </span>
        </form>

        {/* Device switch */}
        <div
          className="flex items-center p-0.5 gap-0.5"
          style={{ backgroundColor: 'var(--bg-surface-alt)', borderRadius: 'var(--radius-control)' }}
        >
          {(
            [
              ['desktop', <Monitor key="d" size={13.5} />, '桌面'],
              ['tablet', <Tablet key="t" size={13.5} />, '平板'],
              ['phone', <Smartphone key="p" size={13.5} />, '手机'],
            ] as [Device, ReactNode, string][]
          ).map(([key, icon, label]) => (
            <TactileTooltip key={key} content={`${label} · ${DEVICE_LABEL[key]}`} side="bottom">
              <button
                type="button"
                onClick={() => setDevice(key)}
                className="w-7 h-7 flex items-center justify-center rounded-[6px] cursor-pointer transition-colors"
                style={{
                  backgroundColor: device === key ? 'var(--bg-surface)' : 'transparent',
                  color: device === key ? 'var(--text-primary)' : 'var(--text-muted)',
                  boxShadow: device === key ? 'var(--shadow-pill)' : 'none',
                }}
              >
                {icon}
              </button>
            </TactileTooltip>
          ))}
        </div>

        <TactileTooltip content={picking ? '退出拾取' : '拾取元素并引用到对话'} side="bottom">
          <button
            type="button"
            onClick={() => {
              setPicking((v) => !v);
              setHovered(null);
            }}
            className="w-8 h-8 flex items-center justify-center cursor-pointer transition-colors"
            style={{
              borderRadius: 'var(--radius-control)',
              backgroundColor: picking ? 'var(--accent)' : 'transparent',
              color: picking ? '#fff' : 'var(--text-secondary)',
              boxShadow: picking ? '0 4px 12px -2px var(--accent-glow)' : 'none',
            }}
          >
            <MousePointerClick size={15} />
          </button>
        </TactileTooltip>

        <TactileTooltip content="在系统浏览器打开" side="bottom">
          <button
            type="button"
            onClick={() => pushToast(`桌面端会用系统默认浏览器打开 ${origin}${path}`, 'neutral')}
            className="w-8 h-8 flex items-center justify-center rounded-[var(--radius-control)] cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
            style={{ color: 'var(--text-secondary)' }}
          >
            <ExternalLink size={14.5} />
          </button>
        </TactileTooltip>
      </div>

      {/* Viewport */}
      <div className="relative flex-1 min-h-0 px-2.5 pb-2.5">
        <div className="h-full w-full flex justify-center">
          <motion.div
            layout
            transition={{ type: 'spring', stiffness: 460, damping: 32 }}
            className="h-full overflow-hidden"
            style={{
              width: DEVICE_WIDTH[device],
              maxWidth: '100%',
              borderRadius: device === 'desktop' ? 'var(--radius-card)' : 22,
              boxShadow: device === 'desktop' ? 'var(--shadow-inset)' : 'var(--shadow-card-hover)',
              backgroundColor: '#f5f7fb',
            }}
          >
            <AnimatePresence mode="wait">
              <motion.div
                key={`${current}-${reloadTick}`}
                initial={{ opacity: 0 }}
                animate={{ opacity: loading ? 0.55 : 1 }}
                exit={{ opacity: 0 }}
                transition={{ duration: 0.16 }}
                className="h-full soft-scroll"
                onClick={() => picking && hovered === null && setPicking(false)}
              >
                {device === 'phone' && (
                  <div className="h-7 flex items-center justify-center" style={{ backgroundColor: '#f5f7fb' }}>
                    <span className="w-20 h-4 rounded-full" style={{ backgroundColor: '#1b2130' }} />
                  </div>
                )}
                {renderPage(projectId, path, ctx, accentColor)}
              </motion.div>
            </AnimatePresence>
          </motion.div>
        </div>

        {/* Pick-mode banner */}
        <AnimatePresence>
          {picking && (
            <motion.div
              initial={{ opacity: 0, y: 8 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: 6 }}
              className="absolute bottom-5 left-1/2 -translate-x-1/2 px-3.5 py-1.5 text-[11.5px] font-medium inline-flex items-center gap-2 pointer-events-none"
              style={{
                backgroundColor: 'var(--text-primary)',
                color: 'var(--bg-surface)',
                borderRadius: '999px',
                boxShadow: 'var(--shadow-float)',
              }}
            >
              <MousePointerClick size={13} />
              {hovered ? `点一下引用 <${hovered}/>` : '移到页面元素上，点一下就能 @ 给 Agent'}
            </motion.div>
          )}
        </AnimatePresence>
      </div>

      {/* Footer: quick routes + viewport size */}
      <div className="h-7 px-3.5 pb-1 flex items-center justify-between text-[10.5px] shrink-0" style={{ color: 'var(--text-muted)' }}>
        <div className="flex items-center gap-1">
          {quickLinks.map((p) => (
            <button
              key={p}
              type="button"
              onClick={() => navigate(`${origin}${p}`)}
              className="px-1.5 py-[1px] rounded-full font-mono-code cursor-pointer transition-colors hover:bg-[var(--bg-surface-hover)]"
              style={{ color: path === p ? 'var(--accent)' : 'var(--text-muted)' }}
            >
              {p}
            </button>
          ))}
        </div>
        <span className="font-mono-code">{DEVICE_LABEL[device]}</span>
      </div>
    </div>
  );
}
