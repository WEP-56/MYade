import { useState, useRef, type ReactNode, type CSSProperties } from 'react';
import { motion, AnimatePresence } from 'framer-motion';

interface TactileButtonProps {
  children?: ReactNode;
  onClick?: (e: React.MouseEvent<HTMLButtonElement>) => void;
  variant?: 'primary' | 'surface' | 'soft' | 'ghost' | 'danger';
  size?: 'xs' | 'sm' | 'md' | 'icon-sm' | 'icon';
  disabled?: boolean;
  className?: string;
  title?: string;
  type?: 'button' | 'submit' | 'reset';
  style?: CSSProperties;
}

export function TactileButton({
  children,
  onClick,
  variant = 'surface',
  size = 'md',
  disabled = false,
  className = '',
  title,
  type = 'button',
  style,
}: TactileButtonProps) {
  const sizeClasses: Record<NonNullable<TactileButtonProps['size']>, string> = {
    xs: 'h-7 px-2.5 text-xs gap-1.5',
    sm: 'h-8 px-3 text-[12.5px] gap-1.5',
    md: 'h-9 px-3.5 text-[13px] gap-2',
    'icon-sm': 'h-7 w-7 p-0 justify-center',
    icon: 'h-8 w-8 p-0 justify-center',
  };

  const variantStyle: CSSProperties =
    variant === 'primary'
      ? {
          backgroundColor: 'var(--accent)',
          color: 'var(--text-on-accent)',
          boxShadow: '0 4px 12px -2px var(--accent-glow)',
        }
      : variant === 'surface'
      ? {
          backgroundColor: 'var(--bg-surface)',
          color: 'var(--text-primary)',
          boxShadow: 'var(--shadow-pill)',
        }
      : variant === 'soft'
      ? {
          backgroundColor: 'var(--accent-soft)',
          color: 'var(--accent)',
        }
      : variant === 'danger'
      ? {
          backgroundColor: 'var(--status-danger-soft)',
          color: 'var(--status-danger)',
        }
      : {
          backgroundColor: 'transparent',
          color: 'var(--text-secondary)',
        };

  return (
    <motion.button
      type={type}
      title={title}
      disabled={disabled}
      onClick={onClick}
      whileHover={
        disabled
          ? undefined
          : {
              y: variant === 'ghost' ? 0 : -1,
              backgroundColor:
                variant === 'ghost'
                  ? 'var(--bg-surface-hover)'
                  : variant === 'primary'
                  ? 'var(--accent-hover)'
                  : undefined,
            }
      }
      whileTap={disabled ? undefined : { scale: 0.95, y: 0 }}
      transition={{ type: 'spring', stiffness: 520, damping: 28, mass: 0.55 }}
      className={`inline-flex items-center justify-center font-medium select-none cursor-pointer disabled:opacity-45 disabled:cursor-not-allowed whitespace-nowrap ${sizeClasses[size]} ${className}`}
      style={{
        borderRadius: 'var(--radius-control)',
        ...variantStyle,
        ...style,
      }}
    >
      {children}
    </motion.button>
  );
}

interface TactileSwitchProps {
  checked: boolean;
  onChange: (next: boolean) => void;
  disabled?: boolean;
  size?: 'sm' | 'md';
}

export function TactileSwitch({ checked, onChange, disabled = false, size = 'md' }: TactileSwitchProps) {
  const trackW = size === 'sm' ? 34 : 40;
  const trackH = size === 'sm' ? 20 : 22;
  const thumb = size === 'sm' ? 14 : 16;
  const offset = trackW - thumb - 6;

  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      disabled={disabled}
      onClick={() => !disabled && onChange(!checked)}
      className="relative inline-flex items-center shrink-0 cursor-pointer disabled:opacity-45 disabled:cursor-not-allowed p-[3px] transition-colors duration-150"
      style={{
        width: trackW,
        height: trackH,
        borderRadius: 999,
        backgroundColor: checked ? 'var(--accent)' : 'var(--bg-sunken)',
        boxShadow: checked ? '0 2px 8px -1px var(--accent-glow)' : 'var(--shadow-inset)',
      }}
    >
      <motion.span
        animate={{ x: checked ? offset : 0, scale: checked ? 1.03 : 1 }}
        whileTap={{ width: thumb + 4 }}
        transition={{ type: 'spring', stiffness: 560, damping: 30, mass: 0.5 }}
        className="block rounded-full bg-white"
        style={{
          width: thumb,
          height: thumb,
          boxShadow: '0 1.5px 4px rgba(15, 23, 42, 0.22)',
        }}
      />
    </button>
  );
}

interface TactileSliderProps {
  value: number;
  min: number;
  max: number;
  step?: number;
  onChange: (val: number) => void;
  formatValue?: (val: number) => string;
  label?: string;
  hint?: string;
}

export function TactileSlider({
  value,
  min,
  max,
  step = 1,
  onChange,
  formatValue,
  label,
  hint,
}: TactileSliderProps) {
  const pct = Math.max(0, Math.min(100, ((value - min) / (max - min)) * 100));

  return (
    <div className="space-y-1.5">
      {(label || formatValue) && (
        <div className="flex items-baseline justify-between gap-3">
          <div>
            {label && <div className="text-[13px] font-medium" style={{ color: 'var(--text-primary)' }}>{label}</div>}
            {hint && <div className="text-[11.5px] mt-0.5" style={{ color: 'var(--text-muted)' }}>{hint}</div>}
          </div>
          {formatValue && (
            <span
              className="text-[11.5px] font-mono-code font-medium px-2 py-0.5 shrink-0"
              style={{
                borderRadius: 'var(--radius-sm)',
                backgroundColor: 'var(--bg-sunken)',
                color: 'var(--text-secondary)',
              }}
            >
              {formatValue(value)}
            </span>
          )}
        </div>
      )}
      <div className="relative flex items-center h-[22px]">
        <div
          className="absolute inset-x-0 h-[6px] rounded-full overflow-hidden pointer-events-none"
          style={{
            backgroundColor: 'var(--bg-sunken)',
            boxShadow: 'var(--shadow-inset)',
          }}
        >
          <div
            className="h-full rounded-full"
            style={{
              width: `${pct}%`,
              backgroundColor: 'var(--accent)',
            }}
          />
        </div>
        <input
          type="range"
          className="tactile-range relative z-10"
          min={min}
          max={max}
          step={step}
          value={value}
          onChange={(e) => onChange(parseFloat(e.target.value))}
        />
      </div>
    </div>
  );
}

export interface SegmentedOption<T extends string> {
  value: T;
  label: string;
  icon?: ReactNode;
  badge?: number;
}

interface TactileSegmentedProps<T extends string> {
  options: SegmentedOption<T>[];
  value: T;
  onChange: (value: T) => void;
  layoutId: string;
  size?: 'sm' | 'md';
  fullWidth?: boolean;
}

export function TactileSegmented<T extends string>({
  options,
  value,
  onChange,
  layoutId,
  size = 'md',
  fullWidth = false,
}: TactileSegmentedProps<T>) {
  return (
    <div
      className={`inline-flex items-center p-1 gap-0.5 select-none ${fullWidth ? 'w-full' : ''}`}
      style={{
        backgroundColor: 'var(--bg-sunken)',
        borderRadius: 'var(--radius-control)',
        boxShadow: 'var(--shadow-inset)',
      }}
    >
      {options.map((opt) => {
        const active = opt.value === value;
        return (
          <button
            key={opt.value}
            type="button"
            onClick={() => onChange(opt.value)}
            className={`relative flex items-center justify-center gap-1.5 font-medium cursor-pointer transition-colors duration-150 ${
              fullWidth ? 'flex-1' : ''
            } ${size === 'sm' ? 'h-7 px-2.5 text-[12px]' : 'h-8 px-3 text-[12.5px]'}`}
            style={{
              borderRadius: 'calc(var(--radius-control) - 3px)',
              color: active ? 'var(--text-primary)' : 'var(--text-secondary)',
            }}
          >
            {active && (
              <motion.span
                layoutId={layoutId}
                transition={{ type: 'spring', stiffness: 520, damping: 34, mass: 0.65 }}
                className="absolute inset-0"
                style={{
                  borderRadius: 'calc(var(--radius-control) - 3px)',
                  backgroundColor: 'var(--bg-surface)',
                  boxShadow: 'var(--shadow-pill)',
                }}
              />
            )}
            <span className="relative z-10 inline-flex items-center gap-1.5">
              {opt.icon}
              <span>{opt.label}</span>
              {typeof opt.badge === 'number' && opt.badge > 0 && (
                <span
                  className="text-[10.5px] font-mono-code px-1.5 py-[1px] rounded-full"
                  style={{
                    backgroundColor: active ? 'var(--accent-soft)' : 'rgba(128,136,152,0.14)',
                    color: active ? 'var(--accent)' : 'var(--text-muted)',
                  }}
                >
                  {opt.badge}
                </span>
              )}
            </span>
          </button>
        );
      })}
    </div>
  );
}

interface TactileBadgeProps {
  children: ReactNode;
  tone?: 'neutral' | 'accent' | 'ok' | 'warn' | 'mono';
  className?: string;
}

export function TactileBadge({ children, tone = 'neutral', className = '' }: TactileBadgeProps) {
  const style: CSSProperties =
    tone === 'accent'
      ? { backgroundColor: 'var(--accent-soft)', color: 'var(--accent)' }
      : tone === 'ok'
      ? { backgroundColor: 'var(--status-ok-soft)', color: 'var(--status-ok)' }
      : tone === 'warn'
      ? { backgroundColor: 'var(--status-warn-soft)', color: 'var(--status-warn)' }
      : { backgroundColor: 'var(--bg-sunken)', color: 'var(--text-secondary)' };

  return (
    <span
      className={`inline-flex items-center gap-1 px-2 py-0.5 text-[11px] font-medium select-none ${
        tone === 'mono' ? 'font-mono-code' : ''
      } ${className}`}
      style={{
        borderRadius: 'var(--radius-sm)',
        ...style,
      }}
    >
      {children}
    </span>
  );
}

interface TactileTooltipProps {
  content: string;
  children: ReactNode;
  side?: 'top' | 'bottom' | 'left' | 'right';
}

export function TactileTooltip({ content, children, side = 'top' }: TactileTooltipProps) {
  const [open, setOpen] = useState(false);
  const timer = useRef<number | null>(null);

  const handleEnter = () => {
    timer.current = window.setTimeout(() => setOpen(true), 280);
  };
  const handleLeave = () => {
    if (timer.current) window.clearTimeout(timer.current);
    setOpen(false);
  };

  const posClass =
    side === 'bottom'
      ? 'top-full mt-2 left-1/2 -translate-x-1/2'
      : side === 'left'
      ? 'right-full mr-2 top-1/2 -translate-y-1/2'
      : side === 'right'
      ? 'left-full ml-2 top-1/2 -translate-y-1/2'
      : 'bottom-full mb-2 left-1/2 -translate-x-1/2';

  return (
    <span className="relative inline-flex" onMouseEnter={handleEnter} onMouseLeave={handleLeave}>
      {children}
      <AnimatePresence>
        {open && (
          <motion.span
            initial={{ opacity: 0, scale: 0.94, y: side === 'bottom' ? -3 : 3 }}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            exit={{ opacity: 0, scale: 0.94 }}
            transition={{ duration: 0.13, ease: 'easeOut' }}
            className={`pointer-events-none absolute z-[80] whitespace-nowrap px-2.5 py-1.5 text-[11.5px] font-medium ${posClass}`}
            style={{
              backgroundColor: 'var(--text-primary)',
              color: 'var(--bg-surface)',
              borderRadius: 'var(--radius-sm)',
              boxShadow: '0 8px 20px -4px rgba(0,0,0,0.28)',
            }}
          >
            {content}
          </motion.span>
        )}
      </AnimatePresence>
    </span>
  );
}

interface ConfirmDialogProps {
  open: boolean;
  title: string;
  description: string;
  confirmLabel?: string;
  cancelLabel?: string;
  tone?: 'danger' | 'primary';
  onConfirm: () => void;
  onClose: () => void;
}

export function ConfirmDialog({
  open,
  title,
  description,
  confirmLabel = '确定',
  cancelLabel = '再想想',
  tone = 'danger',
  onConfirm,
  onClose,
}: ConfirmDialogProps) {
  return (
    <AnimatePresence>
      {open && (
        <div className="fixed inset-0 z-[90] flex items-center justify-center p-4">
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.16 }}
            onClick={onClose}
            className="absolute inset-0"
            style={{ backgroundColor: 'var(--backdrop-overlay)', backdropFilter: 'blur(4px)' }}
          />
          <motion.div
            initial={{ opacity: 0, scale: 0.93, y: 8 }}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            exit={{ opacity: 0, scale: 0.95, y: 6 }}
            transition={{ type: 'spring', stiffness: 480, damping: 30 }}
            className="relative z-10 w-full max-w-[360px] p-5"
            style={{
              backgroundColor: 'var(--bg-surface)',
              borderRadius: 'var(--radius-pane)',
              boxShadow: 'var(--shadow-float)',
            }}
          >
            <h3 className="text-[15px] font-semibold" style={{ color: 'var(--text-primary)' }}>
              {title}
            </h3>
            <p className="text-[13px] leading-relaxed mt-1.5" style={{ color: 'var(--text-secondary)' }}>
              {description}
            </p>
            <div className="flex items-center justify-end gap-2 mt-5">
              <TactileButton variant="ghost" size="sm" onClick={onClose}>
                {cancelLabel}
              </TactileButton>
              <TactileButton
                variant={tone === 'danger' ? 'danger' : 'primary'}
                size="sm"
                onClick={() => {
                  onConfirm();
                  onClose();
                }}
              >
                {confirmLabel}
              </TactileButton>
            </div>
          </motion.div>
        </div>
      )}
    </AnimatePresence>
  );
}
