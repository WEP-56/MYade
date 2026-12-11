import { useState, useEffect } from 'react';
import { motion, AnimatePresence } from 'framer-motion';
import {
  Palette,
  Radar,
  Sliders,
  Keyboard,
  X,
  Check,
  RotateCcw,
  Copy,
  Shuffle,
} from 'lucide-react';
import type {
  AppearanceConfig,
  ExtensionSettings,
  FontScalePreset,
  LocalAgent,
  MonoFontPreset,
  PermissionMode,
  ShellMaterial,
  ThemePresetId,
} from '../types';
import { ACCENT_SWATCHES, DEFAULT_APPEARANCE, THEME_PALETTES } from '../data/themes';
import {
  TactileButton,
  TactileSegmented,
  TactileSlider,
  TactileSwitch,
  TactileTooltip,
} from './ui/Tactile';
import { AgentManagerContent } from './AgentHubModal';

export type SettingsTabId = 'appearance' | 'agents' | 'extensions' | 'shortcuts';

interface SettingsModalProps {
  open: boolean;
  initialTab: SettingsTabId;
  appearance: AppearanceConfig;
  extensions: ExtensionSettings;
  agents: LocalAgent[];
  isScanning: boolean;
  onClose: () => void;
  onUpdateAppearance: (patch: Partial<AppearanceConfig>, toastText?: string) => void;
  onResetAppearance: () => void;
  onExportTheme: () => void;
  onUpdateExtensions: (patch: Partial<ExtensionSettings>) => void;
  onScanAgents: () => void;
  onToggleAgent: (id: string, enabled: boolean) => void;
  onUpdateAgentArgs: (id: string, args: string) => void;
  onAddCustomAgent: (agent: Omit<LocalAgent, 'id' | 'status' | 'latencyMs' | 'capabilities'>) => void;
}

const SHORTCUTS = [
  { keys: ['Ctrl', 'K'], label: '打开快捷指令与搜索' },
  { keys: ['Ctrl', 'N'], label: '在当前目录新建对话' },
  { keys: ['Ctrl', '\\'], label: '收起 / 展开左侧项目树' },
  { keys: ['Ctrl', '.'], label: '收起 / 展开工作区（浏览器 · 设计 · 文件 · 变更 · 终端）' },
  { keys: ['Ctrl', ','], label: '打开设置中心' },
  { keys: ['Enter'], label: '发送消息（Shift+Enter 换行）' },
  { keys: ['Esc'], label: '关闭当前弹窗或面板' },
];

export function SettingsModal({
  open,
  initialTab,
  appearance,
  extensions,
  agents,
  isScanning,
  onClose,
  onUpdateAppearance,
  onResetAppearance,
  onExportTheme,
  onUpdateExtensions,
  onScanAgents,
  onToggleAgent,
  onUpdateAgentArgs,
  onAddCustomAgent,
}: SettingsModalProps) {
  const [tab, setTab] = useState<SettingsTabId>(initialTab);

  useEffect(() => {
    if (open) {
      setTab(initialTab);
    }
  }, [open, initialTab]);

  const activeTab = tab;

  const randomizeTheme = () => {
    const themeKeys = Object.keys(THEME_PALETTES) as ThemePresetId[];
    const nextTheme = themeKeys[Math.floor(Math.random() * themeKeys.length)];
    const nextAccent = ACCENT_SWATCHES[Math.floor(Math.random() * ACCENT_SWATCHES.length)];
    const materials: ShellMaterial[] = ['mica', 'solid', 'dots'];
    const nextMaterial = materials[Math.floor(Math.random() * materials.length)];
    const nextTint = [25, 45, 65, 85][Math.floor(Math.random() * 4)];
    onUpdateAppearance(
      {
        theme: nextTheme,
        accent: nextAccent.value,
        material: nextMaterial,
        ambientTint: nextTint,
      },
      `已随机混搭「${THEME_PALETTES[nextTheme].name} × ${nextAccent.name}」——合胃口吗？`,
    );
  };

  const renderAppearanceControls = () => (
    <div className="space-y-4">
      {/* Theme presets */}
      <section
        className="p-4 space-y-3"
        style={{
          backgroundColor: 'var(--bg-surface)',
          borderRadius: 'var(--radius-card)',
          boxShadow: 'var(--shadow-card)',
        }}
      >
        <div className="flex items-center justify-between gap-2">
          <div>
            <h3 className="text-[13.5px] font-semibold" style={{ color: 'var(--text-primary)' }}>
              主题色板
            </h3>
            <p className="text-[11.5px]" style={{ color: 'var(--text-muted)' }}>
              六套无分割线光影配色，点一下就换装
            </p>
          </div>
          <TactileButton variant="soft" size="xs" onClick={randomizeTheme}>
            <Shuffle size={12} />
            随机灵感
          </TactileButton>
        </div>

        <div className="grid gap-2.5 grid-cols-2 sm:grid-cols-3">
          {(Object.keys(THEME_PALETTES) as ThemePresetId[]).map((id) => {
            const p = THEME_PALETTES[id];
            const active = appearance.theme === id;
            return (
              <motion.button
                key={id}
                type="button"
                whileHover={{ y: -2 }}
                whileTap={{ scale: 0.96 }}
                onClick={() =>
                  onUpdateAppearance({ theme: id }, `已换上「${p.name}」——${p.hint}`)
                }
                className="p-2.5 text-left cursor-pointer transition-shadow"
                style={{
                  backgroundColor: 'var(--bg-sunken)',
                  borderRadius: 'var(--radius-control)',
                  boxShadow: active ? '0 0 0 2px var(--accent)' : 'none',
                }}
              >
                <div
                  className="h-11 rounded-[6px] p-1.5 flex items-stretch gap-1 mb-2"
                  style={{ backgroundColor: p.previewSwatches[0] }}
                >
                  <span className="w-1/4 rounded-[4px]" style={{ backgroundColor: p.previewSwatches[1] }} />
                  <span
                    className="flex-1 rounded-[4px] flex items-end justify-end p-1"
                    style={{
                      backgroundColor: p.previewSwatches[2],
                      boxShadow: '0 2px 6px rgba(0,0,0,0.1)',
                    }}
                  >
                    <span className="w-3 h-1.5 rounded-full" style={{ backgroundColor: appearance.accent }} />
                  </span>
                </div>
                <div className="flex items-center justify-between">
                  <span className="text-[12px] font-medium" style={{ color: 'var(--text-primary)' }}>
                    {p.name}
                  </span>
                  {active && <Check size={12.5} style={{ color: 'var(--accent)' }} />}
                </div>
              </motion.button>
            );
          })}
        </div>
      </section>

      {/* Accent Color, Ambient Tint & Background Material */}
      <section
        className="p-4 space-y-4"
        style={{
          backgroundColor: 'var(--bg-surface)',
          borderRadius: 'var(--radius-card)',
          boxShadow: 'var(--shadow-card)',
        }}
      >
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-[13px] font-semibold" style={{ color: 'var(--text-primary)' }}>
              强调色
            </h3>
            <p className="text-[11.5px]" style={{ color: 'var(--text-muted)' }}>
              按钮、选中态和窗体微光都会跟着变色
            </p>
          </div>
          <div className="flex items-center gap-2 flex-wrap">
            {ACCENT_SWATCHES.map((sw) => {
              const active = appearance.accent.toLowerCase() === sw.value.toLowerCase();
              return (
                <TactileTooltip key={sw.value} content={sw.name} side="top">
                  <motion.button
                    type="button"
                    whileHover={{ scale: 1.15 }}
                    whileTap={{ scale: 0.9 }}
                    onClick={() => onUpdateAppearance({ accent: sw.value })}
                    className="w-6 h-6 rounded-full flex items-center justify-center cursor-pointer"
                    style={{
                      backgroundColor: sw.value,
                      boxShadow: active
                        ? `0 0 0 2px var(--bg-surface), 0 0 0 3.8px ${sw.value}`
                        : '0 2px 5px rgba(0,0,0,0.15)',
                    }}
                  >
                    {active && <Check size={12} className="text-white" strokeWidth={3} />}
                  </motion.button>
                </TactileTooltip>
              );
            })}
            <label
              title="自定义任意颜色"
              className="w-6 h-6 rounded-full cursor-pointer overflow-hidden flex items-center justify-center relative"
              style={{
                background: 'conic-gradient(from 0deg, #f43f5e, #f59e0b, #10b981, #3b82f6, #8b5cf6, #f43f5e)',
                boxShadow: '0 2px 5px rgba(0,0,0,0.15)',
              }}
            >
              <input
                type="color"
                value={appearance.accent}
                onChange={(e) => onUpdateAppearance({ accent: e.target.value })}
                className="opacity-0 absolute inset-0 cursor-pointer"
              />
            </label>
          </div>
        </div>

        <TactileSlider
          label="氛围染色浓度"
          hint="往左是纯净中性色，往右给窗体晕开一层强调色微光。"
          min={0}
          max={100}
          step={5}
          value={appearance.ambientTint}
          onChange={(ambientTint) => onUpdateAppearance({ ambientTint })}
          formatValue={(v) => `${v}%`}
        />

        <div className="flex justify-between gap-2.5 flex-col sm:flex-row sm:items-center">
          <div>
            <div className="text-[13px] font-medium" style={{ color: 'var(--text-primary)' }}>
              底板材质
            </div>
            <div className="text-[11.5px]" style={{ color: 'var(--text-muted)' }}>
              决定三栏缝隙里的 Windows 窗体氛围
            </div>
          </div>
          <TactileSegmented<ShellMaterial>
            layoutId="mat-modal"
            size="sm"
            value={appearance.material}
            onChange={(material) => onUpdateAppearance({ material })}
            options={[
              { value: 'mica', label: 'Mica 柔光' },
              { value: 'solid', label: '纯色块' },
              { value: 'dots', label: '细点阵' },
            ]}
          />
        </div>
      </section>

      {/* Typography & Window Frame */}
      <section
        className="p-4 space-y-3.5"
        style={{
          backgroundColor: 'var(--bg-surface)',
          borderRadius: 'var(--radius-card)',
          boxShadow: 'var(--shadow-card)',
        }}
      >
        <div className="flex justify-between gap-2 flex-col sm:flex-row sm:items-center">
          <div>
            <div className="text-[13px] font-medium" style={{ color: 'var(--text-primary)' }}>
              界面字号缩放
            </div>
            <div className="text-[11.5px]" style={{ color: 'var(--text-muted)' }}>
              高分屏或小笔记本都能调到舒服的视距
            </div>
          </div>
          <TactileSegmented<FontScalePreset>
            layoutId="font-modal"
            size="sm"
            value={appearance.fontScale}
            onChange={(fontScale) => onUpdateAppearance({ fontScale })}
            options={[
              { value: 'compact', label: '紧凑' },
              { value: 'normal', label: '标准' },
              { value: 'relaxed', label: '舒展' },
            ]}
          />
        </div>

        <div className="flex justify-between gap-2 flex-col sm:flex-row sm:items-center">
          <div>
            <div className="text-[13px] font-medium" style={{ color: 'var(--text-primary)' }}>
              代码与协议字体
            </div>
            <div className="text-[11.5px]" style={{ color: 'var(--text-muted)' }}>
              作用于内联代码、Diff 视图与协议报文
            </div>
          </div>
          <TactileSegmented<MonoFontPreset>
            layoutId="mono-modal"
            size="sm"
            value={appearance.monoFont}
            onChange={(monoFont) => onUpdateAppearance({ monoFont })}
            options={[
              { value: 'jetbrains', label: 'JetBrains' },
              { value: 'cascadia', label: 'Cascadia' },
              { value: 'consolas', label: 'Consolas' },
            ]}
          />
        </div>

        <div className="flex items-center justify-between gap-3 pt-0.5">
          <div>
            <div className="text-[13px] font-medium" style={{ color: 'var(--text-primary)' }}>
              Windows 悬浮窗体预览
            </div>
            <div className="text-[11.5px]" style={{ color: 'var(--text-muted)' }}>
              还原窗口外围圆角与桌面投影（也可双击标题栏切换）
            </div>
          </div>
          <TactileSwitch
            checked={appearance.floatingWindow}
            onChange={(floatingWindow) => onUpdateAppearance({ floatingWindow })}
          />
        </div>
      </section>

      {/* Bottom Export / Reset actions */}
      <div className="flex justify-between gap-2 pt-1 items-center">
        <span className="text-[11.5px]" style={{ color: 'var(--text-muted)' }}>
          {JSON.stringify(appearance) !== JSON.stringify(DEFAULT_APPEARANCE)
            ? '调花眼了？随时可以装作什么都没发生 →'
            : '当前为出厂默认配方'}
        </span>
        <div className="flex items-center gap-2 shrink-0">
          <TactileButton variant="surface" size="xs" onClick={onExportTheme}>
            <Copy size={12} />
            复制 JSON
          </TactileButton>
          <TactileButton variant="ghost" size="xs" onClick={onResetAppearance}>
            <RotateCcw size={12} />
            还原默认
          </TactileButton>
        </div>
      </div>
    </div>
  );

  const navItems: { id: SettingsTabId; label: string; icon: React.ReactNode }[] = [
    { id: 'appearance', label: '外观主题', icon: <Palette size={15} /> },
    { id: 'agents', label: '本地 Agent', icon: <Radar size={15} /> },
    { id: 'extensions', label: '协议与扩展', icon: <Sliders size={15} /> },
    { id: 'shortcuts', label: '快捷键', icon: <Keyboard size={15} /> },
  ];

  return (
    <AnimatePresence>
      {open && (
        <div key="full-settings-modal" className="fixed inset-0 z-[75] flex items-center justify-center p-4">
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
            transition={{ type: 'spring', stiffness: 460, damping: 30 }}
            className="relative z-10 w-full max-w-[860px] h-[80vh] max-h-[660px] p-[7px] flex gap-[7px] overflow-hidden"
            style={{
              backgroundColor: 'var(--bg-shell)',
              borderRadius: 'var(--radius-pane)',
              boxShadow: 'var(--shadow-float)',
            }}
          >
            {/* Left settings nav island */}
            <nav
              className="w-[186px] shrink-0 p-3 flex flex-col justify-between hidden sm:flex"
              style={{
                backgroundColor: 'var(--bg-pane-side)',
                borderRadius: 'var(--radius-card)',
                boxShadow: 'var(--shadow-pane)',
              }}
            >
              <div>
                <div className="px-2.5 pt-1 pb-3">
                  <h2 className="text-[15px] font-semibold" style={{ color: 'var(--text-primary)' }}>
                    偏好设置
                  </h2>
                  <p className="text-[11px] mt-0.5" style={{ color: 'var(--text-muted)' }}>
                    把 Hangar 捏成你最顺手的样子
                  </p>
                </div>
                <div className="space-y-1">
                  {navItems.map((item) => {
                    const active = activeTab === item.id;
                    return (
                      <button
                        key={item.id}
                        type="button"
                        onClick={() => setTab(item.id)}
                        className="relative w-full h-9 px-3 flex items-center gap-2.5 text-[13px] font-medium cursor-pointer"
                        style={{
                          borderRadius: 'var(--radius-control)',
                          color: active ? 'var(--text-primary)' : 'var(--text-secondary)',
                        }}
                      >
                        {active && (
                          <motion.span
                            layoutId="settings-nav-pill"
                            transition={{ type: 'spring', stiffness: 520, damping: 32 }}
                            className="absolute inset-0"
                            style={{
                              borderRadius: 'var(--radius-control)',
                              backgroundColor: 'var(--bg-surface)',
                              boxShadow: 'var(--shadow-pill)',
                            }}
                          />
                        )}
                        <span
                          className="relative z-10 inline-flex"
                          style={{ color: active ? 'var(--accent)' : 'var(--text-muted)' }}
                        >
                          {item.icon}
                        </span>
                        <span className="relative z-10">{item.label}</span>
                      </button>
                    );
                  })}
                </div>
              </div>

              <div className="px-2.5 text-[10.5px] font-mono-code" style={{ color: 'var(--text-muted)' }}>
                Hangar ADE · v0.4.2-preview
              </div>
            </nav>

            {/* Right content island */}
            <div
              className="flex-1 min-w-0 flex flex-col overflow-hidden"
              style={{
                backgroundColor: 'var(--bg-pane-main)',
                borderRadius: 'var(--radius-card)',
                boxShadow: 'var(--shadow-pane)',
              }}
            >
              <div className="px-5 pt-4 pb-3 flex items-center justify-between gap-2 shrink-0">
                <h3 className="text-[15.5px] font-semibold" style={{ color: 'var(--text-primary)' }}>
                  {navItems.find((n) => n.id === activeTab)?.label}
                </h3>
                <div className="flex items-center gap-1.5">
                  <TactileButton variant="ghost" size="icon" onClick={onClose}>
                    <X size={16} />
                  </TactileButton>
                </div>
              </div>

              {/* Mobile tab bar */}
              <div className="px-5 pb-3 sm:hidden flex gap-1.5 overflow-x-auto">
                {navItems.map((item) => (
                  <TactileButton
                    key={item.id}
                    variant={activeTab === item.id ? 'soft' : 'ghost'}
                    size="xs"
                    onClick={() => setTab(item.id)}
                  >
                    {item.label}
                  </TactileButton>
                ))}
              </div>

              <div className="flex-1 soft-scroll px-5 pb-5">
                <AnimatePresence mode="wait">
                  {activeTab === 'appearance' && (
                    <motion.div
                      key="s-appearance"
                      initial={{ opacity: 0, y: 6 }}
                      animate={{ opacity: 1, y: 0 }}
                      exit={{ opacity: 0, y: -4 }}
                      transition={{ duration: 0.14 }}
                    >
                      {renderAppearanceControls()}
                    </motion.div>
                  )}

                  {activeTab === 'agents' && (
                    <motion.div
                      key="s-agents"
                      initial={{ opacity: 0, y: 6 }}
                      animate={{ opacity: 1, y: 0 }}
                      exit={{ opacity: 0, y: -4 }}
                      transition={{ duration: 0.14 }}
                    >
                      <AgentManagerContent
                        agents={agents}
                        isScanning={isScanning}
                        onScan={onScanAgents}
                        onToggleAgent={onToggleAgent}
                        onUpdateAgentArgs={onUpdateAgentArgs}
                        onAddCustomAgent={onAddCustomAgent}
                      />
                    </motion.div>
                  )}

                  {activeTab === 'extensions' && (
                    <motion.div
                      key="s-extensions"
                      initial={{ opacity: 0, y: 6 }}
                      animate={{ opacity: 1, y: 0 }}
                      exit={{ opacity: 0, y: -4 }}
                      transition={{ duration: 0.14 }}
                      className="space-y-3.5"
                    >
                      <section
                        className="p-4 space-y-4"
                        style={{
                          backgroundColor: 'var(--bg-surface)',
                          borderRadius: 'var(--radius-card)',
                          boxShadow: 'var(--shadow-card)',
                        }}
                      >
                        <div className="flex items-center justify-between gap-4">
                          <div>
                            <div className="text-[13px] font-semibold" style={{ color: 'var(--text-primary)' }}>
                              设计画布协议桥接 (ext/canvas)
                            </div>
                            <div className="text-[11.5px] mt-0.5" style={{ color: 'var(--text-muted)' }}>
                              通过自定义 ACP 扩展方法与本地 MCP 注入，让纯命令行 Agent 也能读写右侧画布。
                            </div>
                          </div>
                          <TactileSwitch
                            checked={extensions.canvasBridge}
                            onChange={(canvasBridge) => onUpdateExtensions({ canvasBridge })}
                          />
                        </div>

                        <div className="flex items-center justify-between gap-4">
                          <div>
                            <div className="text-[13px] font-semibold" style={{ color: 'var(--text-primary)' }}>
                              启动时自动检索本地 Agent
                            </div>
                            <div className="text-[11.5px] mt-0.5" style={{ color: 'var(--text-muted)' }}>
                              自动扫描 Windows PATH、npm、Scoop 与常见 CLI 安装目录。
                            </div>
                          </div>
                          <TactileSwitch
                            checked={extensions.autoScanOnLaunch}
                            onChange={(autoScanOnLaunch) => onUpdateExtensions({ autoScanOnLaunch })}
                          />
                        </div>

                        <div className="flex items-center justify-between gap-4">
                          <div>
                            <div className="text-[13px] font-semibold" style={{ color: 'var(--text-primary)' }}>
                              关闭时最小化至系统托盘
                            </div>
                            <div className="text-[11.5px] mt-0.5" style={{ color: 'var(--text-muted)' }}>
                              后台正在跑的 Agent 会话不会因为顺手点了叉而突然断气。
                            </div>
                          </div>
                          <TactileSwitch
                            checked={extensions.minimizeToTray}
                            onChange={(minimizeToTray) => onUpdateExtensions({ minimizeToTray })}
                          />
                        </div>
                      </section>

                      <section
                        className="p-4 space-y-4"
                        style={{
                          backgroundColor: 'var(--bg-surface)',
                          borderRadius: 'var(--radius-card)',
                          boxShadow: 'var(--shadow-card)',
                        }}
                      >
                        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-2.5">
                          <div>
                            <div className="text-[13px] font-semibold" style={{ color: 'var(--text-primary)' }}>
                              默认 ACP 权限策略
                            </div>
                            <div className="text-[11.5px] mt-0.5" style={{ color: 'var(--text-muted)' }}>
                              新对话默认采用的本地读写与终端执行授权等级。
                            </div>
                          </div>
                          <TactileSegmented<PermissionMode>
                            layoutId="default-perm-seg"
                            size="sm"
                            value={extensions.defaultPermission}
                            onChange={(defaultPermission) => onUpdateExtensions({ defaultPermission })}
                            options={[
                              { value: 'supervised', label: '协作确认' },
                              { value: 'auto', label: '全自动' },
                              { value: 'plan', label: '仅规划' },
                            ]}
                          />
                        </div>

                        <TactileSlider
                          label="JSON-RPC 2.0 握手超时"
                          hint="给冷启动较慢的 CLI 多留几秒热身时间。"
                          min={5000}
                          max={30000}
                          step={1000}
                          value={extensions.rpcTimeoutMs}
                          onChange={(rpcTimeoutMs) => onUpdateExtensions({ rpcTimeoutMs })}
                          formatValue={(v) => `${(v / 1000).toFixed(0)} s`}
                        />
                      </section>
                    </motion.div>
                  )}

                  {activeTab === 'shortcuts' && (
                    <motion.div
                      key="s-shortcuts"
                      initial={{ opacity: 0, y: 6 }}
                      animate={{ opacity: 1, y: 0 }}
                      exit={{ opacity: 0, y: -4 }}
                      transition={{ duration: 0.14 }}
                      className="space-y-2"
                    >
                      {SHORTCUTS.map((sc) => (
                        <div
                          key={sc.label}
                          className="px-4 py-3 flex items-center justify-between gap-3"
                          style={{
                            backgroundColor: 'var(--bg-surface)',
                            borderRadius: 'var(--radius-card)',
                            boxShadow: 'var(--shadow-card)',
                          }}
                        >
                          <span className="text-[13px]" style={{ color: 'var(--text-primary)' }}>
                            {sc.label}
                          </span>
                          <div className="flex items-center gap-1">
                            {sc.keys.map((k) => (
                              <kbd
                                key={k}
                                className="px-2 py-0.5 text-[11px] font-mono-code font-medium"
                                style={{
                                  backgroundColor: 'var(--bg-sunken)',
                                  color: 'var(--text-secondary)',
                                  borderRadius: 'var(--radius-sm)',
                                  boxShadow: 'var(--shadow-pill)',
                                }}
                              >
                                {k}
                              </kbd>
                            ))}
                          </div>
                        </div>
                      ))}
                      <p className="text-center text-[11.5px] pt-3" style={{ color: 'var(--text-muted)' }}>
                        以上快捷键在当前预览里全部可以直接按着玩～
                      </p>
                    </motion.div>
                  )}
                </AnimatePresence>
              </div>
            </div>
          </motion.div>
        </div>
      )}
    </AnimatePresence>
  );
}
