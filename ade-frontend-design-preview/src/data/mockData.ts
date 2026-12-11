import type {
  Conversation,
  ExtensionSettings,
  FileNode,
  LocalAgent,
  ProjectFolder,
  TerminalLine,
} from '../types';

export const INITIAL_AGENTS: LocalAgent[] = [
  {
    id: 'claude-code',
    name: 'Claude Code',
    shortName: 'Claude',
    iconKey: 'claude',
    color: '#d97757',
    protocol: 'ACP',
    transport: 'stdio',
    version: 'v1.4.2',
    binaryPath: 'C:\\Users\\Dev\\.local\\bin\\claude.exe',
    launchArgs: '--acp --permission-mode supervised',
    defaultModel: 'claude-sonnet-4.5',
    latencyMs: 6,
    status: 'ready',
    enabled: true,
    capabilities: ['画布桥接', '文件编辑', '终端沙箱', '子任务'],
    tagline: '擅长界面质感、架构梳理和长上下文重构',
  },
  {
    id: 'codex',
    name: 'Codex',
    shortName: 'Codex',
    iconKey: 'codex',
    color: '#10a37f',
    protocol: 'JSON-RPC 2.0',
    transport: 'stdio',
    version: 'v0.9.8',
    binaryPath: 'C:\\Users\\Dev\\AppData\\Roaming\\npm\\codex.cmd',
    launchArgs: 'app-server --rpc stdio',
    defaultModel: 'gpt-5-codex',
    latencyMs: 9,
    status: 'ready',
    enabled: true,
    capabilities: ['画布桥接', '文件编辑', '终端沙箱', 'Diff 审查'],
    tagline: '动手麻利，排查 Bug 和跑测试一把好手',
  },
  {
    id: 'pi',
    name: 'Pi',
    shortName: 'Pi',
    iconKey: 'pi',
    color: '#6e56cf',
    protocol: 'JSON-RPC 2.0',
    transport: 'WebSocket',
    version: 'v0.6.1',
    binaryPath: 'C:\\Users\\Dev\\.nvm\\current\\pi.cmd',
    launchArgs: '--mode rpc --port 4912',
    defaultModel: 'pi-auto',
    latencyMs: 4,
    status: 'ready',
    enabled: true,
    capabilities: ['画布桥接', '文件编辑', '轻量扩展'],
    tagline: '极简轻快，启动速度像按下了开关',
  },
  {
    id: 'opencode',
    name: 'OpenCode',
    shortName: 'OpenCode',
    iconKey: 'opencode',
    color: '#2563eb',
    protocol: 'ACP',
    transport: 'stdio',
    version: 'v1.1.0',
    binaryPath: 'C:\\Users\\Dev\\scoop\\shims\\opencode.exe',
    launchArgs: 'acp --quiet',
    defaultModel: 'deepseek-r1 / custom',
    latencyMs: 11,
    status: 'ready',
    enabled: true,
    capabilities: ['画布桥接', '文件编辑', '多模型路由'],
    tagline: '开源自由派，想接哪家模型都由你定',
  },
];

export const DISCOVERABLE_AGENTS: LocalAgent[] = [
  {
    id: 'kiro',
    name: 'Kiro CLI',
    shortName: 'Kiro',
    iconKey: 'kiro',
    color: '#7c3aed',
    protocol: 'ACP',
    transport: 'stdio',
    version: 'v0.8.4',
    binaryPath: 'C:\\Users\\Dev\\AppData\\Local\\Kiro\\kiro-cli.exe',
    launchArgs: 'acp serve',
    defaultModel: 'kiro-spec',
    latencyMs: 8,
    status: 'ready',
    enabled: true,
    capabilities: ['画布桥接', 'Spec 规划', '文件编辑'],
    tagline: '刚在本地 PATH 角落里翻出来的新伙伴',
  },
];

export const INITIAL_PROJECTS: ProjectFolder[] = [
  {
    id: 'proj-lumina',
    name: 'lumina-web',
    path: 'D:\\Projects\\lumina-web',
    color: '#3b6ef6',
    defaultAgentId: 'claude-code',
    expanded: true,
  },
  {
    id: 'proj-widget',
    name: 'desk-widget',
    path: 'D:\\Projects\\desk-widget',
    color: '#d97757',
    defaultAgentId: 'opencode',
    expanded: true,
  },
  {
    id: 'proj-gateway',
    name: 'api-gateway',
    path: 'D:\\Projects\\api-gateway',
    color: '#10a37f',
    defaultAgentId: 'codex',
    expanded: false,
  },
];

export const INITIAL_CONVERSATIONS: Conversation[] = [
  {
    id: 'conv-login-card',
    projectId: 'proj-lumina',
    title: '登录页光影卡片',
    agentId: 'claude-code',
    pinned: true,
    updatedAt: '刚刚',
    messages: [
      {
        id: 'm-1',
        role: 'user',
        content: '把登录卡片改成无边框的柔和阴影色块，顺便把主按钮圆角调软一点。',
        timestamp: '14:22',
        attachments: [
          {
            id: 'att-1',
            kind: 'canvas',
            label: '设计画布快照',
            meta: '3 个元素',
          },
        ],
      },
      {
        id: 'm-2',
        role: 'agent',
        agentId: 'claude-code',
        content:
          '已移除 `LoginCard` 的 1px 描边，改用满立体感环境阴影和暖白底色块区分层次，卡片圆角统一收至 `13px`，并同步更新了右侧画布草图。',
        timestamp: '14:23',
        toolSteps: [
          {
            id: 'ts-1',
            kind: 'read',
            label: '读取 LoginCard.tsx 与 tokens.css',
            detail: 'src/components/LoginCard.tsx (84 lines)\nsrc/styles/tokens.css (52 lines)',
            durationMs: 42,
            status: 'done',
          },
          {
            id: 'ts-2',
            kind: 'edit',
            label: '替换分割线为阴影色块变量',
            detail: 'Updated --card-shadow & removed border-slate-200 (+16 / -9)',
            durationMs: 118,
            status: 'done',
          },
          {
            id: 'ts-3',
            kind: 'canvas',
            label: '同步节点到设计画布',
            detail: 'canvas/node.upsert → LoginCard (radius: 14px, elevation: soft)',
            durationMs: 19,
            status: 'done',
          },
        ],
        canvasBadge: {
          label: 'LoginCard 已同步至画布',
          nodeCount: 3,
        },
        permission: {
          id: 'perm-1',
          title: '请求运行视觉回归检查',
          command: 'pnpm test:ui --filter LoginCard',
          reason: '确认新阴影层级在浅色与深色主题下对比度正常',
          status: 'pending',
        },
      },
    ],
    canvasItems: [
      {
        id: 'ci-1',
        kind: 'ui-card',
        x: 24,
        y: 52,
        w: 232,
        title: 'LoginCard',
        subtitle: '欢迎回到 Lumina',
        color: '#ffffff',
        accent: '#3b6ef6',
        tag: 'radius: 13px',
      },
      {
        id: 'ci-2',
        kind: 'note',
        x: 148,
        y: 254,
        w: 162,
        title: '不要 1px 线！',
        subtitle: '用底色明暗差 + 软阴影拉开层次就够啦',
        color: '#fff4cc',
      },
      {
        id: 'ci-3',
        kind: 'palette',
        x: 18,
        y: 274,
        w: 118,
        title: '光影色阶',
        color: '#ffffff',
        swatches: ['#e5e9f0', '#f1f4f8', '#ffffff', '#3b6ef6'],
      },
    ],
    canvasStrokes: [],
    diffs: [
      {
        id: 'df-1',
        path: 'src/components/LoginCard.tsx',
        added: 12,
        removed: 7,
        status: 'modified',
        lines: [
          { type: 'ctx', code: 'export function LoginCard() {' },
          { type: 'del', code: '  return <div className="border border-slate-200 rounded-md p-6">' },
          { type: 'add', code: '  return <div className="bg-surface elev-card rounded-[13px] p-7">' },
          { type: 'ctx', code: '      <h2 className="text-lg font-semibold">欢迎回来</h2>' },
          { type: 'del', code: '      <button className="rounded bg-blue-600 h-9">登录</button>' },
          { type: 'add', code: '      <button className="rounded-[14px] bg-accent h-10 elev-pill">登录</button>' },
        ],
      },
      {
        id: 'df-2',
        path: 'src/styles/tokens.css',
        added: 4,
        removed: 2,
        status: 'modified',
        lines: [
          { type: 'ctx', code: ':root {' },
          { type: 'del', code: '  --card-border: 1px solid #e2e8f0;' },
          { type: 'add', code: '  --shadow-card: 0 6px 20px -6px rgba(15, 23, 42, 0.08);' },
          { type: 'add', code: '  --radius-control: 14px;' },
        ],
      },
    ],
    rpcLog: [
      {
        id: 'rpc-1',
        time: '14:22:04',
        direction: 'out',
        agentId: 'claude-code',
        protocol: 'ACP',
        method: 'session/prompt',
        payload: {
          jsonrpc: '2.0',
          id: 41,
          method: 'session/prompt',
          params: {
            sessionId: 'conv-login-card',
            context: [{ type: 'hangar.canvas', nodes: 3 }],
            prompt: '把登录卡片改成无边框的柔和阴影色块...',
          },
        },
      },
      {
        id: 'rpc-2',
        time: '14:22:05',
        direction: 'in',
        agentId: 'claude-code',
        protocol: 'ACP',
        method: 'session/update',
        latencyMs: 6,
        payload: {
          jsonrpc: '2.0',
          method: 'session/update',
          params: {
            kind: 'tool_call',
            tool: 'fs.write',
            target: 'src/components/LoginCard.tsx',
            status: 'completed',
          },
        },
      },
      {
        id: 'rpc-3',
        time: '14:22:06',
        direction: 'in',
        agentId: 'claude-code',
        protocol: 'ACP',
        method: 'ext/canvas.upsert',
        latencyMs: 4,
        payload: {
          jsonrpc: '2.0',
          method: 'ext/canvas.upsert',
          params: {
            nodeId: 'ci-1',
            title: 'LoginCard',
            tag: 'radius: 13px',
          },
        },
      },
      {
        id: 'rpc-4',
        time: '14:23:01',
        direction: 'in',
        agentId: 'claude-code',
        protocol: 'ACP',
        method: 'session/request_permission',
        latencyMs: 8,
        payload: {
          jsonrpc: '2.0',
          id: 42,
          method: 'session/request_permission',
          params: {
            tool: 'terminal.exec',
            command: 'pnpm test:ui --filter LoginCard',
            options: ['allow_once', 'reject'],
          },
        },
      },
    ],
  },
  {
    id: 'conv-router-lazy',
    projectId: 'proj-lumina',
    title: '首屏路由懒加载',
    agentId: 'codex',
    isRunning: true,
    updatedAt: '2 分钟前',
    messages: [
      {
        id: 'm-r1',
        role: 'user',
        content: '帮我拆一下首屏 bundle，设置页和图表模块改成按需加载。',
        timestamp: '14:15',
      },
      {
        id: 'm-r2',
        role: 'agent',
        agentId: 'codex',
        content:
          '已将 `SettingsView` 与 `AnalyticsChart` 切换为 `React.lazy`，主包体积从 `412 KB` 降至 `198 KB`。',
        timestamp: '14:16',
        toolSteps: [
          {
            id: 'ts-r1',
            kind: 'search',
            label: '扫描静态导入依赖图',
            detail: 'Matched 6 heavy route modules in src/router.tsx',
            durationMs: 65,
            status: 'done',
          },
          {
            id: 'ts-r2',
            kind: 'shell',
            label: 'vite build --report',
            detail: 'dist/index.js: 412.4 kB → 198.1 kB (-51.9%)',
            durationMs: 920,
            status: 'done',
          },
        ],
      },
    ],
    canvasItems: [
      {
        id: 'ci-r1',
        kind: 'callout',
        x: 36,
        y: 52,
        w: 240,
        title: '主包瘦身 -51.9%',
        subtitle: '412 KB → 198 KB · 拆分 3 个异步 chunk',
        color: '#e8f7f1',
        accent: '#10a37f',
      },
      {
        id: 'ci-r2',
        kind: 'note',
        x: 68,
        y: 184,
        w: 196,
        title: '预加载时机',
        subtitle: '鼠标悬停设置图标时提前 prefetch，打开零闪烁',
        color: '#eef2ff',
      },
    ],
    canvasStrokes: [],
    diffs: [
      {
        id: 'df-r1',
        path: 'src/router.tsx',
        added: 8,
        removed: 4,
        status: 'modified',
        lines: [
          { type: 'del', code: "import { SettingsView } from './pages/SettingsView';" },
          { type: 'add', code: "const SettingsView = lazy(() => import('./pages/SettingsView'));" },
          { type: 'del', code: "import { AnalyticsChart } from './pages/AnalyticsChart';" },
          { type: 'add', code: "const AnalyticsChart = lazy(() => import('./pages/AnalyticsChart'));" },
        ],
      },
    ],
    rpcLog: [
      {
        id: 'rpc-r1',
        time: '14:15:11',
        direction: 'out',
        agentId: 'codex',
        protocol: 'JSON-RPC 2.0',
        method: 'turn/start',
        payload: { jsonrpc: '2.0', id: 19, method: 'turn/start', params: { cwd: 'D:\\Projects\\lumina-web' } },
      },
      {
        id: 'rpc-r2',
        time: '14:16:02',
        direction: 'in',
        agentId: 'codex',
        protocol: 'JSON-RPC 2.0',
        method: 'item/completed',
        latencyMs: 9,
        payload: { jsonrpc: '2.0', method: 'item/completed', params: { type: 'fileChange', files: 2 } },
      },
    ],
  },
  {
    id: 'conv-theme-check',
    projectId: 'proj-lumina',
    title: '深色模式色阶微调',
    agentId: 'pi',
    updatedAt: '昨天',
    messages: [
      {
        id: 'm-p1',
        role: 'user',
        content: '帮我检查暮色灰主题下三层色块的对比度，不要显得灰蒙蒙一团。',
        timestamp: '昨天',
      },
      {
        id: 'm-p2',
        role: 'agent',
        agentId: 'pi',
        content:
          '在深色模式下将底层与悬浮卡片的明度差拉大至 9%，并补了一层极淡的顶部高光（`inset 0 1px 0 rgba(255,255,255,0.055)`），不用任何边框也能一眼看清层次。',
        timestamp: '昨天',
      },
    ],
    canvasItems: [
      {
        id: 'ci-p1',
        kind: 'palette',
        x: 56,
        y: 80,
        w: 220,
        title: '暮色灰 Mica 色阶',
        color: '#ffffff',
        swatches: ['#13161d', '#1b2029', '#202631', '#282f3c'],
      },
    ],
    canvasStrokes: [],
    diffs: [],
    rpcLog: [
      {
        id: 'rpc-p1',
        time: '21:08:19',
        direction: 'out',
        agentId: 'pi',
        protocol: 'JSON-RPC 2.0',
        method: 'prompt',
        payload: { jsonrpc: '2.0', id: 7, method: 'prompt', params: { transport: 'ws://127.0.0.1:4912' } },
      },
    ],
  },
  {
    id: 'conv-tray-hotkey',
    projectId: 'proj-widget',
    title: 'Windows 托盘快捷键',
    agentId: 'opencode',
    updatedAt: '昨天',
    messages: [
      {
        id: 'm-o1',
        role: 'user',
        content: '给 Windows 桌面小组件加一个全局 Alt+Space 呼出和隐藏逻辑。',
        timestamp: '昨天',
      },
      {
        id: 'm-o2',
        role: 'agent',
        agentId: 'opencode',
        content: '已通过 Tauri `global-shortcut` 注册 `Alt+Space`，并在失去焦点时自动平滑收起到系统托盘。',
        timestamp: '昨天',
      },
    ],
    canvasItems: [
      {
        id: 'ci-o1',
        kind: 'callout',
        x: 42,
        y: 68,
        w: 230,
        title: 'Alt + Space 唤起流程',
        subtitle: '托盘待机 → 弹簧淡入 (140ms) → 失焦归位',
        color: '#eff6ff',
        accent: '#2563eb',
      },
    ],
    canvasStrokes: [],
    diffs: [],
    rpcLog: [],
  },
  {
    id: 'conv-snap-anim',
    projectId: 'proj-widget',
    title: '自定义标题栏拖拽',
    agentId: 'claude-code',
    updatedAt: '3 天前',
    messages: [
      {
        id: 'm-s1',
        role: 'user',
        content: '隐藏原生边框后，双击标题栏要能正常切换最大化和还原。',
        timestamp: '3 天前',
      },
      {
        id: 'm-s2',
        role: 'agent',
        agentId: 'claude-code',
        content: '已为标题栏空白区绑定拖拽与双击还原，同时排除右侧 `— □ ×` 按钮与搜索胶囊。',
        timestamp: '3 天前',
      },
    ],
    canvasItems: [],
    canvasStrokes: [],
    diffs: [],
    rpcLog: [],
  },
  {
    id: 'conv-sse-timeout',
    projectId: 'proj-gateway',
    title: 'SSE 心跳超时排查',
    agentId: 'codex',
    updatedAt: '4 天前',
    messages: [
      {
        id: 'm-g1',
        role: 'user',
        content: '长连接在 60 秒无输出时会被反向代理掐掉，加个轻量 keep-alive。',
        timestamp: '4 天前',
      },
      {
        id: 'm-g2',
        role: 'agent',
        agentId: 'codex',
        content: '已加入 25 秒间隔的 `: ping\\n\\n` 注释帧，不影响客户端事件解析。',
        timestamp: '4 天前',
      },
    ],
    canvasItems: [],
    canvasStrokes: [],
    diffs: [],
    rpcLog: [],
  },
];

export const DEFAULT_EXTENSIONS: ExtensionSettings = {
  canvasBridge: true,
  autoAttachSelection: true,
  rpcTimeoutMs: 15000,
  defaultPermission: 'supervised',
  autoScanOnLaunch: true,
  minimizeToTray: true,
};

/** Playful yet concise greetings shown ONLY before a new session starts */
export const NEW_SESSION_GREETINGS = [
  {
    title: '今天想让哪位本地打工人先上？',
    sub: 'Hangar 本身不养 AI，只把你电脑里的各位请进同一个舒服的房间。',
  },
  {
    title: '说人话就行，协议的脏活我来跑。',
    sub: 'ACP、JSON-RPC 2.0 已经在后台悄悄接好线了。',
  },
  {
    title: '先聊两句，或者去右边画个饼给它看。',
    sub: '随手拖张卡片、圈两笔草图，本地 Agent 都能秒懂。',
  },
  {
    title: '机库已清空，挑一位起飞吧。',
    sub: '全程走你本机的 CLI 与订阅，没有中间商赚差价。',
  },
];

export const STARTER_PROMPTS = [
  {
    id: 'sp-1',
    label: '画个新页面草图',
    prompt: '帮我设计一个清爽的个人设置面板，并先把核心卡片放到右侧设计画布里。',
    emoji: 'layout',
  },
  {
    id: 'sp-2',
    label: '抓一只诡异 Bug',
    prompt: '帮我扫一下当前项目里最容易出问题的异步状态逻辑，给出简洁的修复方案。',
    emoji: 'bug',
  },
  {
    id: 'sp-3',
    label: '给组件加点手感',
    prompt: '帮我优化按钮和弹窗的交互动效，要求短促清脆、不拖泥带水。',
    emoji: 'sparkles',
  },
];

export const CLOSE_WINDOW_TOASTS = [
  '别点啦，这是网页预览，点了我也舍不得走。',
  '已假装关闭了 0.01 秒，是不是很有仪式感？',
  '真想收起来的话，可以试试左边的「—」最小化哦。',
];

/* ------------------------------------------------------------------ */
/* Workspace: project file trees (Files tab)                           */
/* ------------------------------------------------------------------ */

const LOGIN_CARD_SOURCE = `import { useState } from 'react';
import { Button } from './Button';

// 无边框：层次全靠底色明暗差 + 软阴影
export function LoginCard() {
  const [email, setEmail] = useState('');

  return (
    <div className="bg-surface elev-card rounded-[13px] p-7">
      <h2 className="text-lg font-semibold">欢迎回来</h2>
      <p className="text-muted">登录后继续你的 Lumina 工作台</p>

      <input
        value={email}
        onChange={(e) => setEmail(e.target.value)}
        placeholder="name@studio.dev"
        className="input-sunken mt-5"
      />
      <input type="password" placeholder="••••••••" className="input-sunken mt-3" />

      <Button className="mt-6 w-full" size="lg">
        继续登录
      </Button>
    </div>
  );
}
`;

const TOKENS_CSS_SOURCE = `:root {
  /* 色块层级：壳 → 侧栏 → 主面板 → 悬浮卡片 */
  --bg-shell: #e4e8f0;
  --bg-pane: #fafbfd;
  --bg-surface: #ffffff;

  --shadow-card: 0 8px 27px -4px rgba(15, 23, 42, 0.14);
  --radius-control: 13px;
  --accent: #3b6ef6;
}

.elev-card {
  box-shadow: var(--shadow-card);
}

.input-sunken {
  background: #e6ebf2;
  box-shadow: inset 0 1.5px 5px rgba(15, 23, 42, 0.12);
  border-radius: 8px;
  height: 40px;
  padding: 0 14px;
}
`;

const ROUTER_SOURCE = `import { lazy, Suspense } from 'react';
import { createBrowserRouter } from 'react-router-dom';
import { LoginPage } from './pages/LoginPage';

const SettingsView = lazy(() => import('./pages/SettingsView'));
const AnalyticsChart = lazy(() => import('./pages/AnalyticsChart'));

export const router = createBrowserRouter([
  { path: '/', element: <LoginPage /> },
  { path: '/login', element: <LoginPage /> },
  {
    path: '/settings',
    element: (
      <Suspense fallback={null}>
        <SettingsView />
      </Suspense>
    ),
  },
  { path: '/analytics', element: <AnalyticsChart /> },
]);
`;

const USE_ASYNC_DATA_SOURCE = `import { useEffect, useState } from 'react';

export function useAsyncData<T>(url: string) {
  const [data, setData] = useState<T | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    fetch(url, { signal: controller.signal })
      .then((res) => res.json())
      .then(setData)
      .catch(() => {});
    return () => controller.abort();
  }, [url]);

  return data;
}
`;

const PACKAGE_JSON_SOURCE = `{
  "name": "lumina-web",
  "private": true,
  "scripts": {
    "dev": "vite",
    "build": "vite build",
    "test:ui": "vitest --project ui"
  },
  "dependencies": {
    "react": "^19.2.0",
    "react-router-dom": "^7.1.0"
  }
}
`;

const README_SOURCE = `# lumina-web

Lumina 工作台前端。设计原则只有一条：

> 不画分割线，用底色和阴影说话。

- \`pnpm dev\` 启动本地 dev server
- \`pnpm test:ui\` 跑视觉回归
`;

const WIDGET_SOURCE = `import { register } from '@tauri-apps/plugin-global-shortcut';
import { getCurrentWindow } from '@tauri-apps/api/window';

// Alt+Space 唤起 / 收起桌面小组件
export async function bindHotkey() {
  const win = getCurrentWindow();
  await register('Alt+Space', async () => {
    (await win.isVisible()) ? win.hide() : win.show();
  });
}
`;

const GATEWAY_SOURCE = `import { Hono } from 'hono';
import { streamSSE } from 'hono/streaming';

const app = new Hono();

app.get('/health', (c) => c.json({ ok: true, uptime: process.uptime() }));

app.get('/events', (c) =>
  streamSSE(c, async (stream) => {
    // 25s 心跳：防止反向代理掐掉空闲长连接
    const ping = setInterval(() => stream.write(': ping\\n\\n'), 25_000);
    stream.onAbort(() => clearInterval(ping));
  }),
);

export default app;
`;

function folder(path: string, name: string, children: FileNode[]): FileNode {
  return { id: `f-${path}`, name, path, kind: 'folder', children };
}

function file(path: string, language: FileNode['language'], content: string): FileNode {
  const name = path.split('/').pop() ?? path;
  return { id: `f-${path}`, name, path, kind: 'file', language, content };
}

const LUMINA_TREE: FileNode[] = [
  folder('src', 'src', [
    folder('src/components', 'components', [
      file('src/components/LoginCard.tsx', 'tsx', LOGIN_CARD_SOURCE),
      file(
        'src/components/Button.tsx',
        'tsx',
        `export function Button({ className = '', size = 'md', ...rest }) {\n  return <button className={\`btn btn-\${size} \${className}\`} {...rest} />;\n}\n`,
      ),
      file(
        'src/components/NavBar.tsx',
        'tsx',
        `export function NavBar() {\n  return (\n    <nav className="nav">\n      <span className="brand">Lumina</span>\n      <a href="/settings">设置</a>\n    </nav>\n  );\n}\n`,
      ),
    ]),
    folder('src/pages', 'pages', [
      file(
        'src/pages/SettingsView.tsx',
        'tsx',
        `export default function SettingsView() {\n  return <section className="settings">个人设置</section>;\n}\n`,
      ),
      file(
        'src/pages/AnalyticsChart.tsx',
        'tsx',
        `export default function AnalyticsChart() {\n  return <canvas id="analytics" />;\n}\n`,
      ),
    ]),
    folder('src/hooks', 'hooks', [file('src/hooks/useAsyncData.ts', 'ts', USE_ASYNC_DATA_SOURCE)]),
    folder('src/styles', 'styles', [file('src/styles/tokens.css', 'css', TOKENS_CSS_SOURCE)]),
    file('src/router.tsx', 'tsx', ROUTER_SOURCE),
    file(
      'src/main.tsx',
      'tsx',
      `import { createRoot } from 'react-dom/client';\nimport { RouterProvider } from 'react-router-dom';\nimport { router } from './router';\nimport './styles/tokens.css';\n\ncreateRoot(document.getElementById('root')!).render(<RouterProvider router={router} />);\n`,
    ),
  ]),
  file('package.json', 'json', PACKAGE_JSON_SOURCE),
  file('README.md', 'md', README_SOURCE),
  file(
    'vite.config.ts',
    'ts',
    `import { defineConfig } from 'vite';\nimport react from '@vitejs/plugin-react';\n\nexport default defineConfig({ plugins: [react()], server: { port: 5173 } });\n`,
  ),
];

const WIDGET_TREE: FileNode[] = [
  folder('src', 'src', [
    file('src/hotkeys.ts', 'ts', WIDGET_SOURCE),
    file(
      'src/Widget.tsx',
      'tsx',
      `export function Widget() {\n  return (\n    <div className="widget glass">\n      <Clock />\n      <TodayTasks />\n    </div>\n  );\n}\n`,
    ),
    file(
      'src/TitleBar.tsx',
      'tsx',
      `// 自定义标题栏：双击切换最大化 / 还原\nexport function TitleBar() {\n  return <header data-tauri-drag-region className="titlebar" />;\n}\n`,
    ),
  ]),
  folder('src-tauri', 'src-tauri', [
    file(
      'src-tauri/tauri.conf.json',
      'json',
      `{\n  "productName": "Desk Widget",\n  "app": {\n    "windows": [{ "decorations": false, "transparent": true, "width": 360 }]\n  }\n}\n`,
    ),
    file(
      'src-tauri/Cargo.toml',
      'toml',
      `[package]\nname = "desk-widget"\nversion = "0.3.1"\n\n[dependencies]\ntauri = { version = "2", features = ["tray-icon"] }\n`,
    ),
  ]),
  file('package.json', 'json', `{\n  "name": "desk-widget",\n  "scripts": { "dev": "tauri dev", "build": "tauri build" }\n}\n`),
];

const GATEWAY_TREE: FileNode[] = [
  folder('src', 'src', [
    file('src/server.ts', 'ts', GATEWAY_SOURCE),
    folder('src/middleware', 'middleware', [
      file(
        'src/middleware/keepAlive.ts',
        'ts',
        `export const KEEP_ALIVE_MS = 25_000;\n\nexport function keepAliveFrame() {\n  return ': ping\\n\\n';\n}\n`,
      ),
    ]),
    folder('src/routes', 'routes', [
      file(
        'src/routes/agents.ts',
        'ts',
        `import { Hono } from 'hono';\n\nexport const agents = new Hono().get('/', (c) => c.json({ agents: ['codex', 'claude-code'] }));\n`,
      ),
    ]),
  ]),
  file('package.json', 'json', `{\n  "name": "api-gateway",\n  "scripts": { "dev": "tsx watch src/server.ts" },\n  "dependencies": { "hono": "^4.6.0" }\n}\n`),
  file('README.md', 'md', `# api-gateway\n\n本地 Agent 的统一出口。SSE 长连接每 25 秒发一帧注释心跳。\n`),
];

const GENERIC_TREE: FileNode[] = [
  folder('src', 'src', [
    file('src/main.ts', 'ts', `console.log('hello from hangar');\n`),
  ]),
  file('README.md', 'md', `# 新项目\n\n刚建好的目录，还没什么文件。\n`),
];

export const PROJECT_FILE_TREES: Record<string, FileNode[]> = {
  'proj-lumina': LUMINA_TREE,
  'proj-widget': WIDGET_TREE,
  'proj-gateway': GATEWAY_TREE,
};

export function getProjectTree(projectId: string): FileNode[] {
  return PROJECT_FILE_TREES[projectId] ?? GENERIC_TREE;
}

/* ------------------------------------------------------------------ */
/* Workspace: terminal & browser defaults                              */
/* ------------------------------------------------------------------ */

export const INITIAL_TERMINAL_LINES: Record<string, TerminalLine[]> = {
  'proj-lumina': [
    { id: 't-0', kind: 'dim', text: 'Windows PowerShell · Hangar 内置终端 · cwd 跟随当前项目' },
    { id: 't-1', kind: 'cmd', text: 'pnpm dev' },
    { id: 't-2', kind: 'out', text: '  VITE v7.3.7  ready in 412 ms' },
    { id: 't-3', kind: 'ok', text: '  ➜  Local:   http://localhost:5173/' },
    { id: 't-4', kind: 'dim', text: '  ➜  press h + enter to show help' },
  ],
  'proj-widget': [
    { id: 't-0', kind: 'dim', text: 'Windows PowerShell · Hangar 内置终端 · cwd 跟随当前项目' },
    { id: 't-1', kind: 'cmd', text: 'pnpm tauri dev' },
    { id: 't-2', kind: 'out', text: '     Running BeforeDevCommand (`pnpm dev`)' },
    { id: 't-3', kind: 'ok', text: '     Finished dev profile [unoptimized] target(s) in 3.82s' },
  ],
  'proj-gateway': [
    { id: 't-0', kind: 'dim', text: 'Windows PowerShell · Hangar 内置终端 · cwd 跟随当前项目' },
    { id: 't-1', kind: 'cmd', text: 'pnpm dev' },
    { id: 't-2', kind: 'ok', text: '  ⚡ api-gateway listening on http://localhost:8080' },
  ],
};

export const BROWSER_START_URL: Record<string, string> = {
  'proj-lumina': 'http://localhost:5173/login',
  'proj-widget': 'http://localhost:1420/',
  'proj-gateway': 'http://localhost:8080/health',
};
