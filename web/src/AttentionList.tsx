import { memo, useState } from 'react'
import type { RepoView } from './types'
import {
  canPull,
  canPush,
  formatBytes,
  needsAttention,
  ownershipLabel,
  ownershipTone,
  presenceLabel,
  presenceTone,
  relPath,
  safeUrl,
  syncBadges,
  upstreamLabel,
} from './lib'
import { IconDiff, IconExternal, IconLogs, IconPull, IconPush, IconRebuild, IconRepo, IconStash } from './icons'
import { Button, Pill, Spinner } from './ui'

export type PullOutcome = { ok: true } | { ok: false; message: string; dirtyFiles: string[] }

function priority(r: RepoView): number {
  if (!r.cloned) return 6
  if (r.dirty > 0) return 0
  if (r.error) return 1
  if (r.github_cached && r.ci_status === 'failure') return 2
  if (r.behind > 0) return 3
  if (r.update_available) return 4
  return 5
}

export function attentionRepos(repos: RepoView[]): RepoView[] {
  return repos
    .filter(needsAttention)
    .sort((a, b) => Number(b.pinned) - Number(a.pinned) || priority(a) - priority(b) || a.name.localeCompare(b.name))
}

export function RepoBadges({ repo: r }: { repo: RepoView }) {
  return (
    <div className="flex flex-wrap items-center gap-1">
      <Pill tone={presenceTone(r)} className="font-semibold tracking-[0.02em]">
        {presenceLabel(r)}
      </Pill>
      <Pill tone={ownershipTone(r)} className="font-semibold tracking-[0.02em]">
        {ownershipLabel(r)}
      </Pill>
      {syncBadges(r).map((b) => (
        <Pill key={b.label} tone={b.tone}>
          {b.label}
        </Pill>
      ))}
    </div>
  )
}

export function AttentionList({
  repos,
  limit,
  onOpenDrawer,
  onPull,
  onPush,
  onStash,
  onClone,
}: {
  repos: RepoView[]
  limit?: number
  onOpenDrawer: (repo: RepoView, tab: 'diff' | 'rebuild', autoRun?: boolean) => void
  onPull: (repo: RepoView) => Promise<PullOutcome>
  onPush: (repo: RepoView) => Promise<PullOutcome>
  onStash: (repo: RepoView, action: 'push' | 'pop') => Promise<PullOutcome>
  onClone: (repo: RepoView) => Promise<PullOutcome>
}) {
  const list = attentionRepos(repos)
  const shown = limit ? list.slice(0, limit) : list
  if (shown.length === 0) {
    return (
      <div className="rounded-[8px] border border-dashed border-line-strong px-4 py-6 text-center">
        <p className="text-[12.5px] font-medium text-ink">Nothing needs attention</p>
        <p className="mt-0.5 text-[11.5px] text-muted">All tracked clones are clean and up to date.</p>
      </div>
    )
  }
  return (
    <ul className="divide-y divide-line">
      {shown.map((r) => (
        <AttentionRow
          key={r.id}
          repo={r}
          onOpenDrawer={onOpenDrawer}
          onPull={onPull}
          onPush={onPush}
          onStash={onStash}
          onClone={onClone}
        />
      ))}
    </ul>
  )
}

function AttentionRowInner({
  repo: r,
  onOpenDrawer,
  onPull,
  onPush,
  onStash,
  onClone,
}: {
  repo: RepoView
  onOpenDrawer: (repo: RepoView, tab: 'diff' | 'rebuild', autoRun?: boolean) => void
  onPull: (repo: RepoView) => Promise<PullOutcome>
  onPush: (repo: RepoView) => Promise<PullOutcome>
  onStash: (repo: RepoView, action: 'push' | 'pop') => Promise<PullOutcome>
  onClone: (repo: RepoView) => Promise<PullOutcome>
}) {
  const [busy, setBusy] = useState('')
  const [error, setError] = useState<{ message: string; files: string[] } | null>(null)
  const pullable = canPull(r)
  const meta = [
    r.branch || 'detached HEAD',
    formatBytes(r.size_bytes),
    r.last_commit_at ? `last commit ${relativeShort(r.last_commit_at)}` : '',
  ]
    .filter(Boolean)
    .join(' · ')

  const act = async (label: string, fn: () => Promise<PullOutcome>) => {
    setBusy(label)
    setError(null)
    const res = await fn()
    if (!res.ok) setError({ message: res.message, files: res.dirtyFiles })
    setBusy('')
  }

  return (
    <li className="py-2.5 first:pt-0 last:pb-0">
      <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
        <div className="min-w-0 flex-1 basis-[240px]">
          <div className="flex flex-wrap items-center gap-1.5">
            {r.pinned && (
              <span title="Pinned" className="text-accent">
                ★
              </span>
            )}
            <button
              type="button"
              onClick={() => {
                if (r.cloned) onOpenDrawer(r, 'diff')
                else {
                  const html = safeUrl(r.html_url)
                  if (html) window.open(html, '_blank', 'noopener,noreferrer')
                }
              }}
              className="max-w-full truncate text-left text-[14px] font-semibold text-ink transition-colors duration-150 hover:text-accent"
            >
              {r.ownership !== 'clone' ? r.name : r.full_name || r.name}
            </button>
          </div>
          {r.cloned && (
            <>
              <div className="mt-0.5 truncate font-mono text-[12.5px] text-muted" title={r.path}>
                {relPath(r.path)}
              </div>
              <div className="mt-0.5 truncate text-[12px] text-faint">{meta}</div>
            </>
          )}
          <div className="mt-1.5">
            <RepoBadges repo={r} />
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          {r.cloned ? (
            <>
              <Button size="sm" onClick={() => onOpenDrawer(r, 'diff')} title="Inspect working tree changes">
                <IconDiff /> View diff
              </Button>
              {r.behind > 0 && (
                <Button
                  size="sm"
                  variant={pullable ? 'primary' : 'default'}
                  disabled={busy === 'pull' || (!pullable && r.dirty === 0)}
                  title={
                    pullable
                      ? `Fast-forward to ${upstreamLabel(r)}`
                      : r.dirty > 0
                        ? 'Will be refused: resolve local changes first (use Stash)'
                        : 'Nothing to pull'
                  }
                  onClick={() => void act('pull', () => onPull(r))}
                >
                  {busy === 'pull' ? <Spinner /> : <IconPull />}
                  {busy === 'pull' ? 'Pulling' : 'Pull'}
                </Button>
              )}
              {canPush(r) && (
                <Button
                  size="sm"
                  disabled={busy === 'push'}
                  title="Push commits to upstream (never force-push)"
                  onClick={() => void act('push', () => onPush(r))}
                >
                  {busy === 'push' ? <Spinner /> : <IconPush />}
                  {busy === 'push' ? 'Pushing' : 'Push'}
                </Button>
              )}
              {r.dirty > 0 && (
                <Button
                  size="sm"
                  disabled={busy === 'stash'}
                  title="Stash local changes (including untracked files) to unblock Pull"
                  onClick={() => void act('stash', () => onStash(r, 'push'))}
                >
                  {busy === 'stash' ? <Spinner /> : <IconStash />}
                  {busy === 'stash' ? 'Stashing' : 'Stash'}
                </Button>
              )}
            </>
          ) : (
            <Button
              size="sm"
              variant="primary"
              disabled={busy === 'clone'}
              title="Clone into the first configured scan directory"
              onClick={() => void act('clone', () => onClone(r))}
            >
              {busy === 'clone' ? <Spinner /> : <IconRepo />}
              {busy === 'clone' ? 'Cloning' : 'Clone'}
            </Button>
          )}
          {r.cloned && (r.ci_url || r.rebuild_command) && (
            <Button
              size="sm"
              onClick={() => {
                const ci = safeUrl(r.ci_url)
                if (ci) window.open(ci, '_blank', 'noopener,noreferrer')
                else onOpenDrawer(r, 'rebuild')
              }}
              title={r.ci_url ? 'Open latest CI run' : 'Open rebuild logs'}
            >
              {r.ci_url ? <IconExternal /> : <IconLogs />} Logs
            </Button>
          )}
          {r.cloned && (
            <Button
              size="sm"
              onClick={() => onOpenDrawer(r, 'rebuild', true)}
              title={r.rebuild_command ? 'Run saved rebuild command' : 'Set and run a rebuild command'}
            >
              <IconRebuild /> Rebuild
            </Button>
          )}
        </div>
      </div>

      {error && (
        <div className="mt-2 rounded-[6px] border border-bad/25 bg-bad-soft px-2.5 py-2 text-[11.5px] text-bad">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="font-medium">Action refused: {error.message}</span>
            {r.cloned && (
              <button
                type="button"
                onClick={() => onOpenDrawer(r, 'diff')}
                className="font-medium underline underline-offset-2 hover:text-ink"
              >
                View diff
              </button>
            )}
          </div>
          {error.files.length > 0 && (
            <ul className="mt-1 space-y-0.5 font-mono text-[11px]">
              {error.files.slice(0, 6).map((f) => (
                <li key={f} className="truncate" title={f}>
                  {f}
                </li>
              ))}
              {error.files.length > 6 && <li>and {error.files.length - 6} more</li>}
            </ul>
          )}
        </div>
      )}
    </li>
  )
}

const AttentionRow = memo(AttentionRowInner)

function relativeShort(unix: number): string {
  if (!unix) return 'never'
  const diff = Math.floor(Date.now() / 1000) - unix
  if (diff < 60) return 'just now'
  if (diff < 3600) return `${Math.floor(diff / 60)}m ago`
  if (diff < 86400) return `${Math.floor(diff / 3600)}h ago`
  if (diff < 30 * 86400) return `${Math.floor(diff / 86400)}d ago`
  return new Date(unix * 1000).toLocaleDateString()
}
