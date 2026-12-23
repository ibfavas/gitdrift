import { useEffect, type ReactNode } from 'react'

export function cx(...parts: Array<string | false | null | undefined>): string {
  return parts.filter(Boolean).join(' ')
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
}: {
  children: ReactNode
  onClick?: () => void
  variant?: 'default' | 'primary' | 'ghost' | 'danger'
  disabled?: boolean
  title?: string
  type?: 'button' | 'submit'
  className?: string
  ariaLabel?: string
}) {
  const base =
    'inline-flex h-7 items-center gap-1.5 rounded-[4px] border px-2.5 text-[12px] font-medium transition-colors disabled:opacity-45 disabled:cursor-not-allowed select-none'
  const styles: Record<string, string> = {
    default: 'border-line-strong bg-raised text-ink hover:bg-hover active:bg-line',
    primary: 'border-accent/50 bg-accent/15 text-accent hover:bg-accent/25 active:bg-accent/30',
    ghost: 'border-transparent bg-transparent text-muted hover:bg-raised hover:text-ink',
    danger: 'border-bad/40 bg-bad/10 text-bad hover:bg-bad/20',
  }
  return (
    <button
      type={type}
      title={title}
      aria-label={ariaLabel}
      disabled={disabled}
      onClick={onClick}
      className={cx(base, styles[variant], className)}
    >
      {children}
    </button>
  )
}

export function Badge({
  children,
  tone = 'neutral',
  mono,
  title,
}: {
  children: ReactNode
  tone?: 'neutral' | 'ok' | 'warn' | 'bad' | 'accent'
  mono?: boolean
  title?: string
}) {
  const tones: Record<string, string> = {
    neutral: 'border-line-strong text-muted',
    ok: 'border-ok/35 text-ok bg-ok/10',
    warn: 'border-warn/35 text-warn bg-warn/10',
    bad: 'border-bad/40 text-bad bg-bad/10',
    accent: 'border-accent/35 text-accent bg-accent/10',
  }
  return (
    <span
      title={title}
      className={cx(
        'inline-flex h-[18px] items-center rounded-[3px] border px-1.5 text-[10.5px] font-medium leading-none whitespace-nowrap',
        mono && 'font-mono',
        tones[tone],
      )}
    >
      {children}
    </span>
  )
}

export function Dot({ tone }: { tone: 'ok' | 'warn' | 'bad' | 'muted' | 'accent' }) {
  const tones: Record<string, string> = {
    ok: 'bg-ok',
    warn: 'bg-warn',
    bad: 'bg-bad',
    muted: 'bg-faint',
    accent: 'bg-accent',
  }
  return <span className={cx('inline-block size-[7px] shrink-0 rounded-full', tones[tone])} />
}

export function Modal({
  title,
  onClose,
  children,
  width = 'max-w-[460px]',
}: {
  title: string
  onClose: () => void
  children: ReactNode
  width?: string
}) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])
  return (
    <div
      className="fixed inset-0 z-50 flex items-start justify-center bg-black/60 px-4 pt-[12vh]"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose()
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={title}
        className={cx('w-full rounded-[5px] border border-line-strong bg-panel shadow-2xl shadow-black/50', width)}
      >
        <div className="flex h-10 items-center justify-between border-b border-line px-3.5">
          <h2 className="text-[13px] font-semibold tracking-tight">{title}</h2>
          <button
            onClick={onClose}
            aria-label="Close dialog"
            className="flex size-6 items-center justify-center rounded-[3px] text-muted hover:bg-raised hover:text-ink"
          >
            <svg width="12" height="12" viewBox="0 0 12 12" fill="none" aria-hidden="true">
              <path d="M2 2l8 8M10 2l-8 8" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
            </svg>
          </button>
        </div>
        <div className="p-3.5">{children}</div>
      </div>
    </div>
  )
}

export function Field({ label, children, hint }: { label: string; children: ReactNode; hint?: ReactNode }) {
  return (
    <label className="block">
      <span className="mb-1 block text-[11px] font-medium uppercase tracking-wider text-muted">{label}</span>
      {children}
      {hint && <span className="mt-1 block text-[11px] text-faint">{hint}</span>}
    </label>
  )
}

export const inputClass =
  'h-7 w-full rounded-[4px] border border-line-strong bg-bg px-2 text-[12px] text-ink placeholder:text-faint focus:border-accent focus:outline-none'

export function relativeTime(unix: number): string {
  if (!unix) return 'never'
  const diff = Math.floor(Date.now() / 1000) - unix
  if (diff < 60) return 'just now'
  if (diff < 3600) return `${Math.floor(diff / 60)}m ago`
  if (diff < 86400) return `${Math.floor(diff / 3600)}h ago`
  if (diff < 30 * 86400) return `${Math.floor(diff / 86400)}d ago`
  return new Date(unix * 1000).toLocaleDateString()
}

export function shortDate(iso: string): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' })
}
