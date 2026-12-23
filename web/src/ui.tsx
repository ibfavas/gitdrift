import { useEffect, type ReactNode } from 'react'
import { IconRefresh } from './icons'

export function cx(...parts: Array<string | false | null | undefined>): string {
  return parts.filter(Boolean).join(' ')
}

export function Spinner({ className, width, height }: { className?: string; width?: number; height?: number }) {
  return <IconRefresh className={cx('gd-spin', className)} width={width} height={height} />
}

export function Button({
  children,
  onClick,
  variant = 'default',
  disabled,
  title,
  type = 'button',
  className,
  ariaLabel,
  size = 'md',
  autoFocus,
}: {
  children: ReactNode
  onClick?: () => void
  variant?: 'default' | 'primary' | 'ghost' | 'danger' | 'success'
  disabled?: boolean
  title?: string
  type?: 'button' | 'submit'
  className?: string
  ariaLabel?: string
  size?: 'sm' | 'md'
  autoFocus?: boolean
}) {
  const base =
    'inline-flex items-center justify-center gap-1.5 rounded-[6px] border font-medium transition-[background-color,border-color,color,transform] duration-150 ease-out active:scale-[0.98] disabled:opacity-45 disabled:cursor-not-allowed disabled:active:scale-100 select-none whitespace-nowrap'
  const sizes = {
    sm: 'h-7 px-2.5 text-[12px]',
    md: 'h-8 px-3 text-[13px]',
  }
  const styles: Record<string, string> = {
    default: 'border-line-strong bg-panel text-ink hover:bg-hover active:bg-line',
    primary: 'border-primary bg-primary text-primary-ink hover:bg-primary-hover active:bg-primary-hover',
    success: 'border-ok/40 bg-ok-soft text-ok hover:bg-ok/15',
    ghost: 'border-transparent bg-transparent text-muted hover:bg-hover hover:text-ink',
    danger: 'border-bad/35 bg-bad-soft text-bad hover:bg-bad/15',
  }
  return (
    <button
      type={type}
      title={title}
      aria-label={ariaLabel}
      disabled={disabled}
      autoFocus={autoFocus}
      onClick={onClick}
      className={cx(base, sizes[size], styles[variant], className)}
    >
      {children}
    </button>
  )
}

export function IconButton({
  children,
  onClick,
  title,
  disabled,
  ariaLabel,
  tone = 'neutral',
}: {
  children: ReactNode
  onClick?: () => void
  title: string
  disabled?: boolean
  ariaLabel?: string
  tone?: 'neutral' | 'accent' | 'warn' | 'bad'
}) {
  const tones: Record<string, string> = {
    neutral: 'text-muted hover:text-ink hover:border-line-strong',
    accent: 'text-accent hover:bg-accent-soft hover:border-accent/40',
    warn: 'text-warn hover:bg-warn-soft hover:border-warn/40',
    bad: 'text-bad hover:bg-bad-soft hover:border-bad/40',
  }
  return (
    <button
      type="button"
      title={title}
      aria-label={ariaLabel ?? title}
      disabled={disabled}
      onClick={onClick}
      className={cx(
        'inline-flex size-7 items-center justify-center rounded-[6px] border border-transparent transition-colors disabled:opacity-35 disabled:cursor-not-allowed',
        tones[tone],
      )}
    >
      {children}
    </button>
  )
}

export type PillTone = 'neutral' | 'ok' | 'warn' | 'bad' | 'accent'

export function Pill({
  children,
  tone = 'neutral',
  mono,
  title,
  className,
}: {
  children: ReactNode
  tone?: PillTone
  mono?: boolean
  title?: string
  className?: string
}) {
  const tones: Record<PillTone, string> = {
    neutral: 'border-transparent bg-pill-neutral-soft text-pill-neutral-ink',
    ok: 'border-transparent bg-ok-soft text-ok',
    warn: 'border-transparent bg-warn-soft text-warn',
    bad: 'border-transparent bg-bad-soft text-bad',
    accent: 'border-transparent bg-accent-soft text-accent',
  }
  return (
    <span
      title={title}
      className={cx(
        'inline-flex h-[22px] items-center gap-1 rounded-[5px] border px-1.5 text-[11.5px] font-medium leading-none whitespace-nowrap',
        mono && 'font-mono',
        tones[tone],
        className,
      )}
    >
      {children}
    </span>
  )
}

export function Card({
  children,
  className,
  padded = true,
}: {
  children: ReactNode
  className?: string
  padded?: boolean
}) {
  return (
    <div className={cx('rounded-[10px] border border-line bg-panel', padded && 'p-4', className)}>{children}</div>
  )
}

export function SectionHead({
  title,
  count,
  action,
  subtitle,
}: {
  title: string
  count?: number | string
  action?: ReactNode
  subtitle?: string
}) {
  return (
    <div className="mb-2.5 flex items-end justify-between gap-3">
      <div className="min-w-0">
        <div className="flex items-baseline gap-2">
          <h2 className="text-[14px] font-semibold tracking-[-0.01em] text-ink">{title}</h2>
          {count !== undefined && <span className="font-mono text-[11.5px] text-faint">{count}</span>}
        </div>
        {subtitle && <p className="mt-0.5 text-[11.5px] text-faint">{subtitle}</p>}
      </div>
      {action}
    </div>
  )
}

export function Modal({
  title,
  onClose,
  children,
  width = 'max-w-[480px]',
}: {
  title: string
  onClose: () => void
  children: ReactNode
  width?: string
}) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        // Close only the top-most dialog, not an underlying drawer.
        e.stopImmediatePropagation()
        onClose()
      }
    }
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [onClose])
  return (
    <div
      className="fixed inset-0 z-50 flex items-start justify-center bg-black/40 px-4 pt-[10vh] backdrop-blur-[2px]"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose()
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={title}
        className={cx('gd-fade w-full rounded-[10px] border border-line-strong bg-panel shadow-xl shadow-black/15', width)}
      >
        <div className="flex h-11 items-center justify-between border-b border-line px-4">
          <h2 className="text-[13.5px] font-semibold tracking-[-0.01em]">{title}</h2>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close dialog"
            className="flex size-7 items-center justify-center rounded-[5px] text-muted hover:bg-hover hover:text-ink"
          >
            <svg width="12" height="12" viewBox="0 0 12 12" fill="none" aria-hidden="true">
              <path d="M2 2l8 8M10 2l-8 8" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
            </svg>
          </button>
        </div>
        <div className="p-4">{children}</div>
      </div>
    </div>
  )
}

export function Field({ label, children, hint }: { label: string; children: ReactNode; hint?: ReactNode }) {
  return (
    <label className="block">
      <span className="mb-1 block text-[12px] font-medium text-muted">{label}</span>
      {children}
      {hint && <span className="mt-1 block text-[11.5px] text-faint">{hint}</span>}
    </label>
  )
}

export const inputClass =
  'h-8 w-full rounded-[6px] border border-line-strong bg-panel px-2.5 text-[12.5px] text-ink placeholder:text-faint focus:border-accent focus:outline-none'

export const selectClass =
  'h-8 rounded-[6px] border border-line-strong bg-panel px-2 text-[12px] text-muted focus:border-accent focus:outline-none'

export function relativeTime(unix: number): string {
  if (!unix) return 'never'
  const diff = Math.floor(Date.now() / 1000) - unix
  if (diff < 10) return 'just now'
  if (diff < 60) return `${diff}s ago`
  if (diff < 3600) return `${Math.floor(diff / 60)}m ago`
  if (diff < 86400) return `${Math.floor(diff / 3600)}h ago`
  if (diff < 30 * 86400) return `${Math.floor(diff / 86400)}d ago`
  return new Date(unix * 1000).toLocaleDateString()
}

export function clockTime(unix: number): string {
  if (!unix) return ''
  return new Date(unix * 1000).toLocaleString(undefined, {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}
