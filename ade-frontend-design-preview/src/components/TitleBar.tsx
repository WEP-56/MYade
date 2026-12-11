import { motion } from 'framer-motion';
import {
  PanelLeft,
  Search,
  Settings,
} from 'lucide-react';
import { TactileTooltip } from './ui/Tactile';

interface TitleBarProps {
  leftOpen: boolean;
  floatingWindow: boolean;
  onToggleLeft: () => void;
  onOpenCommand: () => void;
  onOpenSettings: () => void;
  onMinimize: () => void;
  onToggleMaximize: () => void;
  onCloseClick: () => void;
}

export function TitleBar({
  leftOpen,
  floatingWindow,
  onToggleLeft,
  onOpenCommand,
  onOpenSettings,
  onMinimize,
  onToggleMaximize,
  onCloseClick,
}: TitleBarProps) {
  return (
    <header
      onDoubleClick={onToggleMaximize}
      className="relative z-30 h-[42px] shrink-0 flex items-center justify-between select-none pl-3"
      style={{ color: 'var(--text-primary)' }}
    >
      {/* Left: project tree toggle */}
      <div className="flex items-center gap-1.5" onDoubleClick={(e) => e.stopPropagation()}>
        <TactileTooltip content={leftOpen ? '收起项目树 (Ctrl+\\)' : '展开项目树 (Ctrl+\\)'} side="bottom">
          <motion.button
            type="button"
            aria-label={leftOpen ? '收起项目树' : '展开项目树'}
            aria-expanded={leftOpen}
            whileHover={{ backgroundColor: 'var(--bg-surface-hover)' }}
            whileTap={{ scale: 0.92 }}
            onClick={onToggleLeft}
            className="w-7 h-7 flex items-center justify-center cursor-pointer transition-colors"
            style={{
              borderRadius: 'var(--radius-sm)',
              color: leftOpen ? 'var(--text-primary)' : 'var(--text-muted)',
            }}
          >
            <PanelLeft size={15} strokeWidth={1.9} />
          </motion.button>
        </TactileTooltip>
      </div>

      {/* Center: Ultra-clean pill command search */}
      <div
        className="absolute left-1/2 -translate-x-1/2 hidden sm:flex items-center"
        onDoubleClick={(e) => e.stopPropagation()}
      >
        <motion.button
          type="button"
          onClick={onOpenCommand}
          whileHover={{ y: -0.5, scale: 1.01 }}
          whileTap={{ scale: 0.98 }}
          transition={{ type: 'spring', stiffness: 520, damping: 30 }}
          className="h-[28px] w-[230px] md:w-[270px] px-3 flex items-center justify-between cursor-pointer theme-smooth"
          style={{
            backgroundColor: 'var(--bg-pane-side)',
            borderRadius: '999px',
            boxShadow: 'var(--shadow-pill)',
            color: 'var(--text-muted)',
          }}
        >
          <span className="inline-flex items-center gap-2 text-[12px]">
            <Search size={13} strokeWidth={2} />
            <span>搜索项目、对话或 Agent</span>
          </span>
          <span
            className="text-[10.5px] font-mono-code px-1.5 py-[1px] rounded-full"
            style={{ backgroundColor: 'var(--bg-sunken)', color: 'var(--text-secondary)' }}
          >
            Ctrl K
          </span>
        </motion.button>
      </div>

      {/* Right: Quick tools + Native Windows 11 Caption Buttons */}
      <div className="flex items-center h-full" onDoubleClick={(e) => e.stopPropagation()}>
        <div className="flex items-center gap-1 mr-2">
          <TactileTooltip content="设置 (Ctrl+,)" side="bottom">
            <motion.button
              type="button"
              aria-label="打开设置"
              whileHover={{ backgroundColor: 'var(--bg-surface-hover)', rotate: 42 }}
              whileTap={{ scale: 0.91 }}
              transition={{ type: 'spring', stiffness: 420, damping: 24 }}
              onClick={onOpenSettings}
              className="w-7 h-7 flex items-center justify-center cursor-pointer"
              style={{ borderRadius: 'var(--radius-sm)', color: 'var(--text-secondary)' }}
            >
              <Settings size={15} strokeWidth={1.9} />
            </motion.button>
          </TactileTooltip>
        </div>

        {/* Windows 11 custom window controls */}
        <div className="flex items-center h-full">
          <button
            type="button"
            title="最小化"
            onClick={onMinimize}
            className="w-[44px] h-full flex items-center justify-center cursor-pointer transition-colors duration-100 hover:bg-[var(--bg-surface-hover)]"
            style={{ color: 'var(--text-secondary)' }}
          >
            <svg width="10" height="10" viewBox="0 0 10 10" fill="none">
              <path d="M0.5 5H9.5" stroke="currentColor" strokeWidth="1.15" strokeLinecap="round" />
            </svg>
          </button>

          <button
            type="button"
            title={floatingWindow ? '最大化' : '还原为悬浮窗体'}
            onClick={onToggleMaximize}
            className="w-[44px] h-full flex items-center justify-center cursor-pointer transition-colors duration-100 hover:bg-[var(--bg-surface-hover)]"
            style={{ color: 'var(--text-secondary)' }}
          >
            {floatingWindow ? (
              <svg width="10" height="10" viewBox="0 0 10 10" fill="none">
                <rect x="1" y="1" width="8" height="8" rx="1" stroke="currentColor" strokeWidth="1.1" />
              </svg>
            ) : (
              <svg width="10" height="10" viewBox="0 0 10 10" fill="none">
                <rect x="0.8" y="2.6" width="6.6" height="6.6" rx="0.9" stroke="currentColor" strokeWidth="1.05" />
                <path
                  d="M2.8 2.6V1.7C2.8 1.2 3.2 0.8 3.7 0.8H8.3C8.8 0.8 9.2 1.2 9.2 1.7V6.3C9.2 6.8 8.8 7.2 8.3 7.2H7.4"
                  stroke="currentColor"
                  strokeWidth="1.05"
                />
              </svg>
            )}
          </button>

          <button
            type="button"
            title="关闭"
            onClick={onCloseClick}
            className="group w-[46px] h-full flex items-center justify-center cursor-pointer transition-colors duration-100 hover:bg-[#e81123]"
            style={{
              color: 'var(--text-secondary)',
              borderTopRightRadius: floatingWindow ? 'var(--radius-pane)' : 0,
            }}
          >
            <svg
              width="10"
              height="10"
              viewBox="0 0 10 10"
              fill="none"
              className="group-hover:text-white transition-colors duration-100"
            >
              <path d="M1.2 1.2L8.8 8.8M8.8 1.2L1.2 8.8" stroke="currentColor" strokeWidth="1.15" strokeLinecap="round" />
            </svg>
          </button>
        </div>
      </div>
    </header>
  );
}
