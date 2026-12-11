import { motion, AnimatePresence } from 'framer-motion';
import { CheckCircle2, Sparkles, Info, AlertCircle } from 'lucide-react';
import type { ToastItem } from '../types';

interface ToastContainerProps {
  toasts: ToastItem[];
  onDismiss: (id: string) => void;
}

export function ToastContainer({ toasts, onDismiss }: ToastContainerProps) {
  return (
    <div className="fixed bottom-4 left-1/2 -translate-x-1/2 z-[100] flex flex-col items-center gap-2 pointer-events-none px-4">
      <AnimatePresence>
        {toasts.map((t) => {
          const icon =
            t.tone === 'success' ? (
              <CheckCircle2 size={14.5} style={{ color: 'var(--status-ok)' }} />
            ) : t.tone === 'accent' ? (
              <Sparkles size={14.5} style={{ color: 'var(--accent)' }} />
            ) : t.tone === 'warn' ? (
              <AlertCircle size={14.5} style={{ color: 'var(--status-warn)' }} />
            ) : (
              <Info size={14.5} style={{ color: 'var(--accent)' }} />
            );

          return (
            <motion.button
              key={t.id}
              type="button"
              layout
              initial={{ opacity: 0, y: 16, scale: 0.92 }}
              animate={{ opacity: 1, y: 0, scale: 1 }}
              exit={{ opacity: 0, y: 8, scale: 0.94 }}
              transition={{ type: 'spring', stiffness: 520, damping: 30 }}
              onClick={() => onDismiss(t.id)}
              className="pointer-events-auto inline-flex items-center gap-2 px-4 py-2 text-[12.5px] font-medium cursor-pointer max-w-[90vw]"
              style={{
                backgroundColor: 'var(--bg-surface)',
                color: 'var(--text-primary)',
                borderRadius: '999px',
                boxShadow: 'var(--shadow-float)',
              }}
            >
              <span className="shrink-0 inline-flex">{icon}</span>
              <span className="truncate">{t.text}</span>
            </motion.button>
          );
        })}
      </AnimatePresence>
    </div>
  );
}
