import type { AgentIconKey } from '../types';

/** Hangar minimalist brand emblem — an inviting rounded hangar arch cradling a subtle spark dot */
export function HangarLogo({ size = 20, className = '' }: { size?: number; className?: string }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 28 28"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      className={className}
    >
      <rect width="28" height="28" rx="8.5" fill="var(--accent)" />
      <path
        d="M7.2 19.2V13.8C7.2 9.95 10.25 7.2 14 7.2C17.75 7.2 20.8 9.95 20.8 13.8V19.2"
        stroke="#FFFFFF"
        strokeWidth="2.4"
        strokeLinecap="round"
      />
      <path
        d="M10.8 19.2V15.4C10.8 13.65 12.22 12.25 14 12.25C15.78 12.25 17.2 13.65 17.2 15.4V19.2"
        stroke="#FFFFFF"
        strokeOpacity="0.6"
        strokeWidth="2"
        strokeLinecap="round"
      />
      <circle cx="14" cy="18.2" r="1.75" fill="#FFFFFF" />
    </svg>
  );
}

interface AgentIconProps {
  iconKey: AgentIconKey;
  color: string;
  size?: number;
  withBadge?: boolean;
  className?: string;
}

export function AgentIcon({
  iconKey,
  color,
  size = 18,
  withBadge = true,
  className = '',
}: AgentIconProps) {
  const glyphSize = withBadge ? Math.round(size * 0.64) : size;

  const renderGlyph = () => {
    switch (iconKey) {
      case 'claude':
        // Warm geometric asterisk / sunburst mark
        return (
          <svg width={glyphSize} height={glyphSize} viewBox="0 0 24 24" fill="none">
            <path
              d="M12 3.2V20.8M3.2 12H20.8M5.8 5.8L18.2 18.2M18.2 5.8L5.8 18.2"
              stroke={color}
              strokeWidth="2.5"
              strokeLinecap="round"
            />
            <circle cx="12" cy="12" r="2.2" fill={color} />
          </svg>
        );
      case 'codex':
        // Crisp hex-knot / code node emblem
        return (
          <svg width={glyphSize} height={glyphSize} viewBox="0 0 24 24" fill="none">
            <path
              d="M12 3.4L19.4 7.7V16.3L12 20.6L4.6 16.3V7.7L12 3.4Z"
              stroke={color}
              strokeWidth="2.25"
              strokeLinejoin="round"
            />
            <path
              d="M9.5 10L12.2 12L9.5 14M13.2 14.2H15.6"
              stroke={color}
              strokeWidth="2.1"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
        );
      case 'pi':
        // Refined minimalist mathematical Pi emblem
        return (
          <svg width={glyphSize} height={glyphSize} viewBox="0 0 24 24" fill="none">
            <path
              d="M5 7.6C6.4 6.6 8 6.4 10 6.4H19"
              stroke={color}
              strokeWidth="2.5"
              strokeLinecap="round"
            />
            <path
              d="M9.6 6.6L8.2 17.8M14.8 6.6V15.4C14.8 17 15.8 17.8 17.4 17.4"
              stroke={color}
              strokeWidth="2.5"
              strokeLinecap="round"
            />
          </svg>
        );
      case 'opencode':
        // Sleek split square-bracket open emblem
        return (
          <svg width={glyphSize} height={glyphSize} viewBox="0 0 24 24" fill="none">
            <path
              d="M9.5 5.5H6.2C5.5 5.5 5 6 5 6.7V17.3C5 18 5.5 18.5 6.2 18.5H9.5"
              stroke={color}
              strokeWidth="2.4"
              strokeLinecap="round"
            />
            <path
              d="M14.5 5.5H17.8C18.5 5.5 19 6 19 6.7V17.3C19 18 18.5 18.5 17.8 18.5H14.5"
              stroke={color}
              strokeWidth="2.4"
              strokeLinecap="round"
            />
            <rect x="10.1" y="10.1" width="3.8" height="3.8" rx="1" fill={color} />
          </svg>
        );
      case 'kiro':
        // Friendly geometric ghost-spark emblem
        return (
          <svg width={glyphSize} height={glyphSize} viewBox="0 0 24 24" fill="none">
            <path
              d="M7 18.5V10.8C7 7.6 9.2 5.2 12.2 5.2C15.2 5.2 17.4 7.6 17.4 10.8V18.5L14.5 16.5L12.2 18.5L9.9 16.5L7 18.5Z"
              stroke={color}
              strokeWidth="2.2"
              strokeLinejoin="round"
            />
            <circle cx="10.6" cy="11.2" r="1.2" fill={color} />
            <circle cx="14" cy="11.2" r="1.2" fill={color} />
          </svg>
        );
      case 'gemini':
        return (
          <svg width={glyphSize} height={glyphSize} viewBox="0 0 24 24" fill="none">
            <path
              d="M12 3C12.8 8.2 15.8 11.2 21 12C15.8 12.8 12.8 15.8 12 21C11.2 15.8 8.2 12.8 3 12C8.2 11.2 11.2 8.2 12 3Z"
              fill={color}
            />
          </svg>
        );
      default:
        // Custom ACP / RPC node mark
        return (
          <svg width={glyphSize} height={glyphSize} viewBox="0 0 24 24" fill="none">
            <circle cx="7" cy="12" r="2.8" stroke={color} strokeWidth="2.2" />
            <circle cx="17" cy="7.5" r="2.5" stroke={color} strokeWidth="2.1" />
            <circle cx="17" cy="16.5" r="2.5" stroke={color} strokeWidth="2.1" />
            <path
              d="M9.6 10.8L14.6 8.5M9.6 13.2L14.6 15.5"
              stroke={color}
              strokeWidth="2"
              strokeLinecap="round"
            />
          </svg>
        );
    }
  };

  if (!withBadge) {
    return <span className={`inline-flex items-center justify-center shrink-0 ${className}`}>{renderGlyph()}</span>;
  }

  return (
    <span
      className={`inline-flex items-center justify-center shrink-0 select-none ${className}`}
      style={{
        width: size,
        height: size,
        borderRadius: Math.max(5, Math.round(size * 0.3)),
        backgroundColor: `${color}1f`,
      }}
    >
      {renderGlyph()}
    </span>
  );
}
