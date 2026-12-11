import type { AppearanceConfig, MonoFontPreset, ThemePresetId } from '../types';

export interface ThemePalette {
  id: ThemePresetId;
  name: string;
  hint: string;
  isDark: boolean;
  shell: string;
  paneSide: string;
  paneMain: string;
  surface: string;
  surfaceAlt: string;
  surfaceHover: string;
  sunken: string;
  activeRow: string;
  userBubble: string;
  codeBg: string;
  textPrimary: string;
  textSecondary: string;
  textMuted: string;
  shadowRgb: string;
  shadowBaseAlpha: number;
  innerLightAlpha: number;
  dotColor: string;
  canvasDot: string;
  backdrop: string;
  previewSwatches: [string, string, string];
}

/** Fixed design constants per user specification */
export const FIXED_RADIUS = 13; // 13px
export const FIXED_PANE_GAP = 7; // 7px
export const FIXED_SHADOW_DEPTH = 1.8; // Full (满值)
export const FIXED_SURFACE_CONTRAST = 1.0; // 100%

export const BOUNCY_SPRING = {
  type: 'spring' as const,
  stiffness: 460,
  damping: 28,
  mass: 0.72,
};

export const THEME_PALETTES: Record<ThemePresetId, ThemePalette> = {
  'mica-light': {
    id: 'mica-light',
    name: '晨雾白',
    hint: '清透柔和，像刚擦净的毛玻璃窗',
    isDark: false,
    shell: '#e4e8f0',
    paneSide: '#f1f4f8',
    paneMain: '#fafbfd',
    surface: '#ffffff',
    surfaceAlt: '#e9edf4',
    surfaceHover: '#e1e6f0',
    sunken: '#e6ebf2',
    activeRow: '#ffffff',
    userBubble: '#edf2fb',
    codeBg: '#f0f3f8',
    textPrimary: '#171b24',
    textSecondary: '#545f70',
    textMuted: '#8691a2',
    shadowRgb: '15, 23, 42',
    shadowBaseAlpha: 1,
    innerLightAlpha: 0.85,
    dotColor: 'rgba(23, 27, 36, 0.085)',
    canvasDot: 'rgba(23, 27, 36, 0.11)',
    backdrop: 'rgba(15, 23, 42, 0.24)',
    previewSwatches: ['#e4e8f0', '#f1f4f8', '#ffffff'],
  },
  'warm-paper': {
    id: 'warm-paper',
    name: '暖砂纸',
    hint: '低蓝光纸感，写到半夜也不刺眼',
    isDark: false,
    shell: '#e8e3da',
    paneSide: '#f4f0ea',
    paneMain: '#fcfaf7',
    surface: '#fffefb',
    surfaceAlt: '#ece6dc',
    surfaceHover: '#e4ddd2',
    sunken: '#eae4db',
    activeRow: '#fffefb',
    userBubble: '#f2ece2',
    codeBg: '#f2ede6',
    textPrimary: '#231f1a',
    textSecondary: '#655c52',
    textMuted: '#968d82',
    shadowRgb: '58, 43, 26',
    shadowBaseAlpha: 1.05,
    innerLightAlpha: 0.88,
    dotColor: 'rgba(58, 43, 26, 0.09)',
    canvasDot: 'rgba(58, 43, 26, 0.12)',
    backdrop: 'rgba(35, 28, 20, 0.25)',
    previewSwatches: ['#e8e3da', '#f4f0ea', '#fffefb'],
  },
  'sky-mist': {
    id: 'sky-mist',
    name: '晴空青',
    hint: '微凉的氧气感，适合夏天敲代码',
    isDark: false,
    shell: '#dfeaee',
    paneSide: '#eef4f7',
    paneMain: '#f9fcfd',
    surface: '#ffffff',
    surfaceAlt: '#e4eef2',
    surfaceHover: '#dbe7ec',
    sunken: '#e2ecf0',
    activeRow: '#ffffff',
    userBubble: '#e7f2f8',
    codeBg: '#ebf2f5',
    textPrimary: '#152028',
    textSecondary: '#50626e',
    textMuted: '#8295a2',
    shadowRgb: '14, 34, 48',
    shadowBaseAlpha: 1.02,
    innerLightAlpha: 0.88,
    dotColor: 'rgba(14, 34, 48, 0.085)',
    canvasDot: 'rgba(14, 34, 48, 0.11)',
    backdrop: 'rgba(14, 34, 48, 0.24)',
    previewSwatches: ['#dfeaee', '#eef4f7', '#ffffff'],
  },
  'slate-dark': {
    id: 'slate-dark',
    name: '暮色灰',
    hint: 'Windows 11 深色 Mica 的温柔版本',
    isDark: true,
    shell: '#13161d',
    paneSide: '#1b2029',
    paneMain: '#202631',
    surface: '#282f3c',
    surfaceAlt: '#232935',
    surfaceHover: '#2f3747',
    sunken: '#161a22',
    activeRow: '#2b3342',
    userBubble: '#29344a',
    codeBg: '#171b24',
    textPrimary: '#eef2f7',
    textSecondary: '#a4afc0',
    textMuted: '#6d788b',
    shadowRgb: '0, 0, 0',
    shadowBaseAlpha: 3.1,
    innerLightAlpha: 0.065,
    dotColor: 'rgba(238, 242, 247, 0.065)',
    canvasDot: 'rgba(238, 242, 247, 0.1)',
    backdrop: 'rgba(5, 7, 12, 0.5)',
    previewSwatches: ['#13161d', '#1b2029', '#282f3c'],
  },
  'obsidian-dark': {
    id: 'obsidian-dark',
    name: '午夜墨',
    hint: '沉稳深邃，给 OLED 屏幕省点电',
    isDark: true,
    shell: '#0b0c0f',
    paneSide: '#13151a',
    paneMain: '#181a20',
    surface: '#21242c',
    surfaceAlt: '#1b1e25',
    surfaceHover: '#282c36',
    sunken: '#0f1115',
    activeRow: '#252933',
    userBubble: '#242834',
    codeBg: '#111318',
    textPrimary: '#f2f4f7',
    textSecondary: '#9ca3b0',
    textMuted: '#646b78',
    shadowRgb: '0, 0, 0',
    shadowBaseAlpha: 3.8,
    innerLightAlpha: 0.07,
    dotColor: 'rgba(255, 255, 255, 0.055)',
    canvasDot: 'rgba(255, 255, 255, 0.09)',
    backdrop: 'rgba(0, 0, 0, 0.6)',
    previewSwatches: ['#0b0c0f', '#13151a', '#21242c'],
  },
  'deep-ocean': {
    id: 'deep-ocean',
    name: '深海夜',
    hint: '静谧蓝调夜航，看久了眼睛也很放松',
    isDark: true,
    shell: '#0d131d',
    paneSide: '#141d2b',
    paneMain: '#192334',
    surface: '#212e42',
    surfaceAlt: '#1b2738',
    surfaceHover: '#28374f',
    sunken: '#101824',
    activeRow: '#25344b',
    userBubble: '#243652',
    codeBg: '#121b28',
    textPrimary: '#edf3fa',
    textSecondary: '#9fb0c7',
    textMuted: '#687b96',
    shadowRgb: '0, 4, 12',
    shadowBaseAlpha: 3.3,
    innerLightAlpha: 0.07,
    dotColor: 'rgba(220, 235, 255, 0.065)',
    canvasDot: 'rgba(220, 235, 255, 0.1)',
    backdrop: 'rgba(4, 8, 16, 0.54)',
    previewSwatches: ['#0d131d', '#141d2b', '#212e42'],
  },
};

export const ACCENT_SWATCHES = [
  { name: '钴蓝', value: '#3b6ef6' },
  { name: '陶土', value: '#d96b43' },
  { name: '苔绿', value: '#25906a' },
  { name: '鸢尾', value: '#6d5ce7' },
  { name: '莓果', value: '#d44d7a' },
  { name: '湖青', value: '#0d9488' },
  { name: '琥珀', value: '#d97706' },
];

export const DEFAULT_APPEARANCE: AppearanceConfig = {
  theme: 'mica-light',
  accent: '#3b6ef6',
  ambientTint: 45,
  material: 'mica',
  fontScale: 'normal',
  monoFont: 'jetbrains',
  floatingWindow: false,
};

const MONO_FONT_MAP: Record<MonoFontPreset, string> = {
  jetbrains: "'JetBrains Mono', 'Cascadia Code', 'Consolas', monospace",
  cascadia: "'Cascadia Code', 'JetBrains Mono', 'Consolas', monospace",
  consolas: "'Consolas', 'Cascadia Mono', 'JetBrains Mono', monospace",
};

function hexToRgb(hex: string): [number, number, number] {
  const clean = hex.replace('#', '').trim();
  const full = clean.length === 3 ? clean.split('').map((c) => c + c).join('') : clean;
  const num = parseInt(full, 16);
  if (Number.isNaN(num)) return [59, 110, 246];
  return [(num >> 16) & 255, (num >> 8) & 255, num & 255];
}

function rgbToHex(r: number, g: number, b: number): string {
  const clamp = (n: number) => Math.max(0, Math.min(255, Math.round(n)));
  return (
    '#' +
    [clamp(r), clamp(g), clamp(b)]
      .map((v) => v.toString(16).padStart(2, '0'))
      .join('')
  );
}

function mixHex(a: string, b: string, weightB: number): string {
  const [ar, ag, ab] = hexToRgb(a);
  const [br, bg, bb] = hexToRgb(b);
  return rgbToHex(
    ar * (1 - weightB) + br * weightB,
    ag * (1 - weightB) + bg * weightB,
    ab * (1 - weightB) + bb * weightB,
  );
}

export function applyAppearanceToRoot(config: AppearanceConfig) {
  const palette = THEME_PALETTES[config.theme] || THEME_PALETTES['mica-light'];
  const root = document.documentElement;
  const s = root.style;

  const tintFactor = Math.max(0, Math.min(1, config.ambientTint / 100));
  const shell = mixHex(palette.shell, config.accent, palette.isDark ? tintFactor * 0.08 : tintFactor * 0.045);
  const paneSide = mixHex(palette.paneSide, config.accent, palette.isDark ? tintFactor * 0.05 : tintFactor * 0.025);
  const userBubble = mixHex(
    palette.userBubble,
    config.accent,
    (palette.isDark ? 0.12 : 0.07) + tintFactor * 0.08,
  );

  // Surface contrast fixed at 100%
  s.setProperty('--bg-shell', shell);
  s.setProperty('--bg-pane-side', paneSide);
  s.setProperty('--bg-pane-main', palette.paneMain);
  s.setProperty('--bg-surface', palette.surface);
  s.setProperty('--bg-surface-alt', palette.surfaceAlt);
  s.setProperty('--bg-surface-hover', palette.surfaceHover);
  s.setProperty('--bg-sunken', palette.sunken);
  s.setProperty('--bg-active-row', palette.activeRow);
  s.setProperty('--bg-user-bubble', userBubble);
  s.setProperty('--bg-code', palette.codeBg);

  s.setProperty('--text-primary', palette.textPrimary);
  s.setProperty('--text-secondary', palette.textSecondary);
  s.setProperty('--text-muted', palette.textMuted);

  const [ar, ag, ab] = hexToRgb(config.accent);
  const hoverAccent = mixHex(config.accent, '#000000', 0.11);
  s.setProperty('--accent', config.accent);
  s.setProperty('--accent-hover', hoverAccent);
  s.setProperty('--accent-soft', `rgba(${ar}, ${ag}, ${ab}, ${palette.isDark ? 0.2 : 0.11})`);
  s.setProperty('--accent-glow', `rgba(${ar}, ${ag}, ${ab}, ${palette.isDark ? 0.38 : 0.26})`);

  const glowScale = 0.25 + tintFactor * 1.15;
  s.setProperty(
    '--mica-glow-1',
    `rgba(${ar}, ${ag}, ${ab}, ${((palette.isDark ? 0.16 : 0.11) * glowScale).toFixed(3)})`,
  );
  s.setProperty(
    '--mica-glow-2',
    `rgba(${Math.min(255, ar + 50)}, ${Math.max(0, ag - 15)}, ${Math.min(255, ab + 35)}, ${(
      (palette.isDark ? 0.1 : 0.07) * glowScale
    ).toFixed(3)})`,
  );

  // Fixed curvature 13px & fixed 3-pane gap 7px
  const r = FIXED_RADIUS;
  s.setProperty('--radius-pane', `${r}px`);
  s.setProperty('--radius-card', `${Math.round(r * 0.8)}px`); // 10px
  s.setProperty('--radius-control', `${Math.round(r * 0.62)}px`); // 8px
  s.setProperty('--radius-sm', `${Math.round(r * 0.46)}px`); // 6px
  s.setProperty('--pane-gap', `${FIXED_PANE_GAP}px`);

  const fontScaleVal = config.fontScale === 'compact' ? 0.94 : config.fontScale === 'relaxed' ? 1.06 : 1;
  s.setProperty('--font-scale', String(fontScaleVal));
  s.setProperty('--font-mono', MONO_FONT_MAP[config.monoFont] ?? MONO_FONT_MAP.jetbrains);

  // Shadow depth fixed at max value (1.8)
  const d = FIXED_SHADOW_DEPTH;
  const k = palette.shadowBaseAlpha * d;
  const rgb = palette.shadowRgb;
  const topLight = palette.isDark
    ? `, inset 0 1px 0 rgba(255, 255, 255, ${(palette.innerLightAlpha * 1.25).toFixed(3)})`
    : `, inset 0 1px 0 rgba(255, 255, 255, ${palette.innerLightAlpha.toFixed(3)})`;

  s.setProperty(
    '--shadow-pane',
    `0 ${(3 * d).toFixed(1)}px ${(14 * d).toFixed(1)}px -3px rgba(${rgb}, ${Math.min(0.55, 0.068 * k).toFixed(3)}), 0 1px ${(3.5 * d).toFixed(1)}px rgba(${rgb}, ${Math.min(0.38, 0.036 * k).toFixed(3)})${topLight}`,
  );
  s.setProperty(
    '--shadow-card',
    `0 ${(4.5 * d).toFixed(1)}px ${(15 * d).toFixed(1)}px -4px rgba(${rgb}, ${Math.min(0.6, 0.08 * k).toFixed(3)}), 0 1px ${(3.5 * d).toFixed(1)}px rgba(${rgb}, ${Math.min(0.4, 0.042 * k).toFixed(3)})${topLight}`,
  );
  s.setProperty(
    '--shadow-card-hover',
    `0 ${(9 * d).toFixed(1)}px ${(24 * d).toFixed(1)}px -6px rgba(${rgb}, ${Math.min(0.68, 0.12 * k).toFixed(3)}), 0 2px ${(7 * d).toFixed(1)}px rgba(${rgb}, ${Math.min(0.45, 0.055 * k).toFixed(3)})${topLight}`,
  );
  s.setProperty(
    '--shadow-pill',
    `0 ${(2 * d).toFixed(1)}px ${(8 * d).toFixed(1)}px -1.5px rgba(${rgb}, ${Math.min(0.55, 0.085 * k).toFixed(3)}), 0 1px 2px rgba(${rgb}, ${Math.min(0.38, 0.042 * k).toFixed(3)})${topLight}`,
  );
  s.setProperty(
    '--shadow-float',
    `0 ${(18 * d).toFixed(1)}px ${(48 * d).toFixed(1)}px -12px rgba(${rgb}, ${Math.min(0.75, 0.19 * k).toFixed(3)}), 0 4px 14px -4px rgba(${rgb}, ${Math.min(0.5, 0.08 * k).toFixed(3)})${topLight}`,
  );
  s.setProperty(
    '--shadow-inset',
    `inset 0 1.5px ${(3 * d).toFixed(1)}px rgba(${rgb}, ${Math.min(0.45, 0.068 * k).toFixed(3)})`,
  );

  s.setProperty('--dot-color', palette.dotColor);
  s.setProperty('--canvas-dot', palette.canvasDot);
  s.setProperty('--backdrop-overlay', palette.backdrop);
  s.setProperty('--is-dark', palette.isDark ? '1' : '0');
}
