import { useEffect, useState } from 'react'
import { api } from './api'
import type { RepoDetail, RepoView } from './types'
import { Badge, Button, Dot, relativeTime } from './ui'

export default function RepoDrawer({
  detail,
  error,
  repo,
  onClose,
  onRefresh,
  onAction,
}: {
  detail: RepoDetail | null
  error: string
  repo: RepoView | null
  onClose: () => void
  onRefresh: () => void
  onAction: (label: string, fn: () => Promise<unknown>, done?: string) => Promise<void>
}) {
  const r = detail?.repo ?? repo
  const [command, setCommand] = useState('')
  const [cmdDirty, setCmdDirty] = useState(false)
  const [output, setOutput] = useState('')
  const [runState, setRunState] = useState<'idle' | 'running' | 'done' | 'failed'>('idle')
  const [saving, setSaving] = useState(false)
  const [pullBusy, setPullBusy] = useState(false)

  useEffect(() => {
    if (detail?.repo) {
      setCommand(detail.repo.rebuild_command || '')
      setCmdDirty(false)
    }
  }, [detail?.repo])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  if (!r) {
    return (
      <div className="fixed inset-0 z-40 flex justify-end bg-black/50" onMouseDown={onClose}>
        <aside
          className="flex h-full w-[480px] max-w-full items-center justify-center border-l border-line-strong bg-panel"
          onMouseDown={(e) => e.stopPropagation()}
        >
          <span className="text-[12px] text-bad">{error || 'Loading…'}</span>
        </aside>
      </div>
    )
  }

  const canPull = r.cloned && r.has_upstream && r.dirty === 0 && r.behind > 0
  const path = r.path

  const saveCommand = async () => {
    setSaving(true)
    try {
      await api.rebuildSave(path, command)
      setCmdDirty(false)
      onRefresh()
    } finally {
      setSaving(false)
    }
  }

  const runCommand = async () => {
    setRunState('running')
    setOutput('')
    try {
      const res = await api.rebuildRun(path)
      setOutput(res.output || '(no output)')
      setRunState('done')
    } catch (e) {
      const err = e as Error & { output?: string }
      setOutput((err.output || '') + (err.output ? '\n' : '') + err.message)
      setRunState('failed')
    }
  }

  const doPull = async () => {
    setPullBusy(true)
    try {
      await onAction('Pulling', () => api.pull(path), 'Fast-forward pull complete')
    } finally {
      setPullBusy(false)
    }
  }

  return (
    <div className="fixed inset-0 z-40 flex justify-end bg-black/50" onMouseDown={onClose}>
      <aside
        role="dialog"
        aria-modal="true"
        aria-label={`${r.name} details`}
        className="flex h-full w-[480px] max-w-full flex-col border-l border-line-strong bg-panel shadow-2xl shadow-black/50"
        onMouseDown={(e) => e.stopPropagation()}
      >
        {/* Header */}
        <div className="flex items-start justify-between gap-3 border-b border-line px-4 py-3">
          <div className="min-w-0">
            <div className="flex items-center gap-1.5">
              <h2 className="truncate text-[14px] font-semibold tracking-tight">{r.full_name || r.name}</h2>
              <Badge tone={r.kind === 'mine' ? 'accent' : 'neutral'}>{r.kind === 'mine' ? 'my repo' : 'tool'}</Badge>
            </div>
            <div className="mt-0.5 flex items-center gap-2 font-mono text-[11px] text-faint">
              <span className="truncate" title={r.path}>
                {r.path.replace(/^\/home\/[^/]+/, '~')}
              </span>
              {r.remote_host && (
                <>
                  <span className="text-line-strong">·</span>
                  <span>{r.remote_host}</span>
                </>
              )}
            </div>
          </div>
          <div className="flex shrink-0 items-center gap-1">
            {r.html_url && (
              <a
                href={r.html_url}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex h-7 items-center rounded-[4px] border border-line-strong bg-raised px-2 text-[12px] text-muted hover:bg-hover hover:text-ink"
              >
                GitHub ↗
              </a>
            )}
            <button
              onClick={onClose}
              aria-label="Close details"
              className="flex size-7 items-center justify-center rounded-[4px] text-muted hover:bg-raised hover:text-ink"
            >
              <svg width="12" height="12" viewBox="0 0 12 12" fill="none" aria-hidden="true">
                <path d="M2 2l8 8M10 2l-8 8" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
              </svg>
            </button>
          </div>
        </div>

        {/* Body */}
        <div className="flex-1 space-y-4 overflow-y-auto px-4 py-3.5">
          {error && (
            <div className="rounded-[4px] border border-bad/40 bg-bad/10 px-2.5 py-2 text-[12px] text-bad">{error}</div>
          )}

          {r.error && (
            <div className="rounded-[4px] border border-bad/35 bg-bad/8 px-2.5 py-2 text-[12px] text-bad">
              <span className="font-medium">Last fetch failed:</span> {r.error}
            </div>
          )}

          {r.update_available && (
            <div className="rounded-[4px] border border-warn/35 bg-warn/10 px-2.5 py-2 text-[12px] text-warn">
              <span className="font-medium">New release available:</span>{' '}
              <span className="font-mono">{r.local_tag || 'no local tag'}</span> →{' '}
              <span className="font-mono">{r.latest_release}</span>. Pull the latest commits, then run the rebuild
              command.
            </div>
          )}

          {/* Status grid */}
          <div className="grid grid-cols-2 gap-px overflow-hidden rounded-[5px] border border-line bg-line">
            <Stat label="Branch" value={r.branch || '—'} mono />
            <Stat
              label="Upstream"
              value={!r.cloned ? '—' : r.has_upstream ? `${r.ahead} ahead · ${r.behind} behind` : 'no upstream'}
              mono
            />
            <Stat label="Dirty files" value={r.cloned ? String(r.dirty) : '—'} mono tone={r.dirty > 0 ? 'bad' : undefined} />
            <Stat label="Inspected" value={r.inspected_at ? relativeTime(r.inspected_at) : 'never'} />
            <Stat label="Local tag" value={r.local_tag || '—'} mono />
            <Stat label="Latest release" value={r.latest_release || '—'} mono tone={r.update_available ? 'warn' : undefined} />
            <Stat label="Language" value={r.language || '—'} />
            <Stat label="Visibility" value={r.visibility} />
          </div>

          {/* CI */}
          <div className="flex items-center justify-between rounded-[5px] border border-line bg-bg/40 px-3 py-2">
            <span className="text-[11px] font-medium uppercase tracking-wider text-muted">Latest CI run</span>
            {r.github_cached ? (
              <a
                href={r.ci_url || r.html_url || '#'}
                target="_blank"
                rel="noopener noreferrer"
                className="flex items-center gap-1.5 text-[12px] hover:underline"
              >
                <Dot
                  tone={
                    r.ci_status === 'success'
                      ? 'ok'
                      : r.ci_status === 'failure'
                        ? 'bad'
                        : r.ci_status === 'pending'
                          ? 'warn'
                          : 'muted'
                  }
                />
                <span className="font-mono">{r.ci_status}</span>
              </a>
            ) : (
              <span className="text-[11.5px] text-faint">Sync GitHub to load CI status</span>
            )}
          </div>

          {/* Actions */}
          <div className="flex flex-wrap items-center gap-2">
            <Button variant="primary" disabled={!canPull || pullBusy} onClick={() => void doPull()} title={pullHint(r)}>
              {pullBusy ? 'Pulling…' : 'Pull fast-forward'}
            </Button>
            <Button variant="ghost" onClick={onRefresh}>
              Refresh
            </Button>
            <span className="ml-auto text-[11px] text-faint">
              {r.dirty > 0
                ? 'Pull disabled: commit or stash changes first'
                : r.has_upstream && r.behind === 0
                  ? 'Up to date with upstream'
                  : ''}
            </span>
          </div>

          {/* Incoming commits */}
          <div>
            <div className="mb-1.5 flex items-center justify-between">
              <h3 className="text-[11px] font-medium uppercase tracking-wider text-muted">Incoming commits</h3>
              {detail && <span className="font-mono text-[11px] text-faint">{detail.incoming.length}</span>}
            </div>
            {!detail ? (
              <p className="text-[12px] text-faint">Loading changelog…</p>
            ) : detail.log_error ? (
              <p className="text-[12px] text-faint">{detail.log_error}</p>
            ) : detail.incoming.length === 0 ? (
              <p className="rounded-[4px] border border-line bg-bg/40 px-2.5 py-2 text-[12px] text-faint">
                {r.has_upstream ? 'No new upstream commits.' : 'No upstream configured for this branch.'}
              </p>
            ) : (
              <ul className="max-h-[220px] divide-y divide-line overflow-y-auto rounded-[4px] border border-line bg-bg/40">
                {detail.incoming.map((line, i) => {
                  const sp = line.indexOf(' ')
                  const sha = sp > 0 ? line.slice(0, sp) : line
                  const msg = sp > 0 ? line.slice(sp + 1) : ''
                  return (
                    <li key={i} className="flex items-baseline gap-2 px-2.5 py-1.5 text-[12px]">
                      <span className="shrink-0 font-mono text-[11px] text-accent">{sha}</span>
                      <span className="min-w-0 break-words text-muted">{msg}</span>
                    </li>
                  )
                })}
              </ul>
            )}
          </div>

          {/* Rebuild command */}
          <div>
            <h3 className="mb-1.5 text-[11px] font-medium uppercase tracking-wider text-muted">Rebuild command</h3>
            <div className="flex items-center gap-1.5">
              <input
                value={command}
                onChange={(e) => {
                  setCommand(e.target.value)
                  setCmdDirty(true)
                }}
                placeholder="go build -o ~/.local/bin/tool ."
                spellCheck={false}
                aria-label="Rebuild command"
                className="h-8 flex-1 rounded-[4px] border border-line-strong bg-bg px-2 font-mono text-[12px] placeholder:text-faint focus:border-accent focus:outline-none"
              />
              <Button disabled={!cmdDirty || saving} variant={cmdDirty ? 'primary' : 'default'} onClick={() => void saveCommand()}>
                {saving ? 'Saving…' : 'Save'}
              </Button>
              <Button
                disabled={!r.rebuild_command || runState === 'running'}
                title={r.rebuild_command ? 'Run the saved command in this repo' : 'Save a command first'}
                onClick={() => void runCommand()}
              >
                {runState === 'running' ? 'Running…' : 'Run'}
              </Button>
            </div>
            <p className="mt-1 text-[11px] text-faint">
              Runs with <span className="font-mono">sh -c</span> inside the repo directory. Only save commands you
              trust.
            </p>
            {runState !== 'idle' && (
              <pre
                className={
                  'mt-2 max-h-[180px] overflow-auto whitespace-pre-wrap break-words rounded-[4px] border px-2.5 py-2 font-mono text-[11px] ' +
                  (runState === 'failed'
                    ? 'border-bad/35 bg-bad/8 text-bad'
                    : 'border-line bg-bg text-muted')
                }
              >
                {runState === 'running' ? 'Running…' : output || '(no output)'}
              </pre>
            )}
          </div>

          {/* Remote / metadata */}
          <div className="space-y-1 border-t border-line pt-3 text-[11px] text-faint">
            <div className="flex gap-2">
              <span className="w-[76px] shrink-0 uppercase tracking-wider">Remote</span>
              <span className="min-w-0 break-all font-mono">{r.remote_url || '—'}</span>
            </div>
            {r.topics.length > 0 && (
              <div className="flex gap-2">
                <span className="w-[76px] shrink-0 uppercase tracking-wider">Topics</span>
                <span className="flex flex-wrap gap-1">
                  {r.topics.map((t) => (
                    <Badge key={t}>{t}</Badge>
                  ))}
                </span>
              </div>
            )}
            {r.pushed_at && (
              <div className="flex gap-2">
                <span className="w-[76px] shrink-0 uppercase tracking-wider">Last push</span>
                <span className="font-mono">{new Date(r.pushed_at).toLocaleString()}</span>
              </div>
            )}
          </div>
        </div>
      </aside>
    </div>
  )
}

function pullHint(r: RepoView): string {
  if (r.dirty > 0) return 'Working tree is dirty; commit or stash changes before pulling'
  if (!r.has_upstream) return 'No upstream configured'
  if (r.behind === 0) return 'Nothing to pull'
  return 'Fast-forward to upstream (git pull --ff-only)'
}

function Stat({
  label,
  value,
  mono,
  tone,
}: {
  label: string
  value: string
  mono?: boolean
  tone?: 'bad' | 'warn'
}) {
  const toneClass = tone === 'bad' ? 'text-bad' : tone === 'warn' ? 'text-warn' : 'text-ink'
  return (
    <div className="bg-panel px-2.5 py-2">
      <div className="text-[10.5px] uppercase tracking-wider text-faint">{label}</div>
      <div className={'mt-0.5 truncate text-[12.5px] ' + (mono ? 'font-mono ' : '') + toneClass} title={value}>
        {value}
      </div>
    </div>
  )
}
