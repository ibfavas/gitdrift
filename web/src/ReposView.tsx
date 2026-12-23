import { memo, useMemo, useState } from 'react'
import type { RepoView } from './types'
import type { PullOutcome } from './AttentionList'
import { RepoBadges } from './AttentionList'
import { canPull, canPush, ciLabel, formatBytes, relPath, safeUrl, upstreamLabel } from './lib'
import { Button, IconButton, Pill, Spinner, selectClass } from './ui'
import {
  IconBranch,
  IconChevron,
  IconCopy,
  IconDiff,
  IconExternal,
  IconLock,
  IconPin,
  IconPull,
  IconPush,
  IconRebuild,
  IconRepo,
  IconSearch,
} from './icons'

type StatusFilter = '' | 'dirty' | 'behind' | 'ahead' | 'clean' | 'no-upstream' | 'ci-fail' | 'error'

export default function ReposView({
  repos,
  onOpenDrawer,
  onPull,
  onPush,
  onClone,
  onPin,
  onNotify,
}: {
  repos: RepoView[]
  onOpenDrawer: (repo: RepoView, tab: 'incoming' | 'diff' | 'rebuild', autoRun?: boolean) => void
  onPull: (repo: RepoView) => Promise<PullOutcome>
  onPush: (repo: RepoView) => Promise<PullOutcome>
  onClone: (repo: RepoView) => Promise<PullOutcome>
  onPin: (repo: RepoView) => Promise<void>
  onNotify: (tone: 'ok' | 'error', text: string) => void
}) {
  const [query, setQuery] = useState('')
  const [lang, setLang] = useState('')
  const [vis, setVis] = useState('')
  const [status, setStatus] = useState<StatusFilter>('')

  const languages = useMemo(() => {
    const s = new Set<string>()
    for (const r of repos) if (r.language) s.add(r.language)
    return Array.from(s).sort((a, b) => a.localeCompare(b))
  }, [repos])

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    return repos.filter((r) => {
      if (lang && r.language !== lang) return false
      if (vis && r.visibility !== vis) return false
      if (status && !matchesStatus(r, status)) return false
      if (!q) return true
      const hay = [r.name, r.full_name, r.owner, r.language, r.path, r.remote_host, ...(r.topics || [])]
        .join(' ')
        .toLowerCase()
      return hay.includes(q)
    })
  }, [repos, query, lang, vis, status])

  const hasFilters = !!(query || lang || vis || status)

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <div className="relative min-w-[180px] flex-1 sm:max-w-[280px]">
          <IconSearch className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-faint" />
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search repos, paths, languages"
            aria-label="Search repositories"
            className="h-8 w-full rounded-[6px] border border-line-strong bg-panel pl-8 pr-2.5 text-[12.5px] placeholder:text-faint focus:border-accent focus:outline-none"
          />
        </div>
        <select aria-label="Filter by language" value={lang} onChange={(e) => setLang(e.target.value)} className={selectClass}>
          <option value="">All languages</option>
          {languages.map((l) => (
            <option key={l} value={l}>
              {l}
            </option>
          ))}
        </select>
        <select aria-label="Filter by status" value={status} onChange={(e) => setStatus(e.target.value as StatusFilter)} className={selectClass}>
          <option value="">Any status</option>
          <option value="dirty">Dirty</option>
          <option value="behind">Behind upstream</option>
          <option value="ahead">Ahead of upstream</option>
          <option value="clean">Clean and synced</option>
          <option value="no-upstream">No upstream</option>
          <option value="ci-fail">CI failing</option>
          <option value="error">Fetch error</option>
        </select>
        <select aria-label="Filter by visibility" value={vis} onChange={(e) => setVis(e.target.value)} className={selectClass}>
          <option value="">Any visibility</option>
          <option value="public">Public</option>
          <option value="private">Private</option>
          <option value="local">Local only</option>
        </select>
        {hasFilters && (
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              setQuery('')
              setLang('')
              setVis('')
              setStatus('')
            }}
          >
            Clear filters
          </Button>
        )}
        <span className="ml-auto font-mono text-[11.5px] text-faint">
          {filtered.length} of {repos.length}
        </span>
      </div>

      <div className="overflow-hidden rounded-[10px] border border-line bg-panel">
        <div className="hidden grid-cols-[minmax(0,1.55fr)_minmax(0,1.45fr)_86px_minmax(0,0.85fr)_178px] items-center gap-3 border-b border-line bg-raised px-4 py-2.5 text-[12px] font-semibold text-muted lg:grid">
          <span>Repository</span>
          <span>Badges and drift</span>
          <span>CI</span>
          <span>Release</span>
          <span className="text-right">Actions</span>
        </div>

        {filtered.length === 0 ? (
          <div className="px-4 py-10 text-center">
            <p className="text-[12.5px] font-medium text-ink">No repositories match</p>
            <p className="mt-1 text-[11.5px] text-muted">Try a different search or clear the filters.</p>
          </div>
        ) : (
          <ul className="divide-y divide-line">
            {filtered.map((r) => (
              <MemoRepoRow
                key={r.cloned ? r.path : `gh:${r.full_name}`}
                repo={r}
                onOpenDrawer={onOpenDrawer}
                onPull={onPull}
                onPush={onPush}
                onClone={onClone}
                onPin={onPin}
                onNotify={onNotify}
              />
            ))}
          </ul>
        )}
      </div>
    </div>
  )
}

function matchesStatus(r: RepoView, f: StatusFilter): boolean {
  switch (f) {
    case 'dirty':
      return r.cloned && r.dirty > 0
    case 'behind':
      return r.cloned && r.behind > 0
    case 'ahead':
      return r.cloned && r.ahead > 0
    case 'clean':
      return r.cloned && r.dirty === 0 && r.behind === 0 && r.ahead === 0 && r.has_upstream && !r.error
    case 'no-upstream':
      return r.cloned && !r.has_upstream
    case 'ci-fail':
      return r.github_cached && r.ci_status === 'failure'
    case 'error':
      return r.cloned && !!r.error
  }
  return true
}

function RepoRow({
  repo: r,
  onOpenDrawer,
  onPull,
  onPush,
  onClone,
  onPin,
  onNotify,
}: {
  repo: RepoView
  onOpenDrawer: (repo: RepoView, tab: 'incoming' | 'diff' | 'rebuild', autoRun?: boolean) => void
  onPull: (repo: RepoView) => Promise<PullOutcome>
  onPush: (repo: RepoView) => Promise<PullOutcome>
  onClone: (repo: RepoView) => Promise<PullOutcome>
  onPin: (repo: RepoView) => Promise<void>
  onNotify: (tone: 'ok' | 'error', text: string) => void
}) {
  const [busy, setBusy] = useState(false)
  const ci = ciLabel(r.ci_status, r.github_cached)
  const pullable = canPull(r)
  const pushable = canPush(r)
  const htmlUrl = safeUrl(r.html_url)
  const ciUrl = safeUrl(r.ci_url)
  const releaseUrl = safeUrl(r.latest_release_url)

  const runAction = async (label: string, fn: () => Promise<PullOutcome>, okText: string) => {
    setBusy(true)
    const res = await fn()
    setBusy(false)
    if (!res.ok) {
      if (res.dirtyFiles.length > 0) {
        onNotify(
          'error',
          `Pull refused: ${res.message} (${res.dirtyFiles.slice(0, 3).join(', ')}${res.dirtyFiles.length > 3 ? ', …' : ''})`,
        )
        onOpenDrawer(r, 'diff')
      } else {
        onNotify('error', `${label} failed: ${res.message}`)
      }
    } else {
      onNotify('ok', okText)
    }
  }

  const openRepo = () => {
    if (r.cloned) onOpenDrawer(r, 'incoming')
    else if (htmlUrl) window.open(htmlUrl, '_blank', 'noopener,noreferrer')
  }

  const pathLine = r.cloned ? relPath(r.path) : r.full_name
  const metaLine = r.cloned
    ? [
        r.branch || 'detached HEAD',
        formatBytes(r.size_bytes),
        r.last_commit_at ? `last commit ${relativeShort(r.last_commit_at)}` : '',
      ]
        .filter(Boolean)
        .join(' · ')
    : ''

  return (
    <li className="grid grid-cols-1 gap-2 px-4 py-3.5 transition-colors duration-150 ease-out hover:bg-raised lg:grid-cols-[minmax(0,1.55fr)_minmax(0,1.45fr)_86px_minmax(0,0.85fr)_178px] lg:items-center lg:gap-3">
      {/* Repository */}
      <div className="flex min-w-0 items-start gap-2">
        <div className="mt-0.5 text-faint">
          <IconBranch width={13} height={13} />
        </div>
        <div className="min-w-0">
          <div className="flex items-center gap-1.5">
            {r.pinned && (
              <span title="Pinned" className="text-accent">
                ★
              </span>
            )}
            <button
              type="button"
              onClick={openRepo}
              className="truncate text-left text-[14px] font-semibold text-ink hover:text-accent"
              title={r.cloned ? 'Open repository details' : 'Open on GitHub'}
            >
              {r.name}
            </button>
            {r.visibility === 'private' && (
              <span title="Private repository" className="text-faint">
                <IconLock />
              </span>
            )}
          </div>
          <div className="mt-0.5 truncate font-mono text-[12.5px] text-muted" title={r.cloned ? r.path : r.remote_url}>
            {pathLine}
          </div>
          {metaLine && <div className="mt-0.5 truncate text-[12px] text-faint">{metaLine}</div>}
          <div className="mt-1 lg:hidden">
            <RepoBadges repo={r} />
          </div>
          {r.upstream_remote && (
            <div className="mt-0.5 truncate text-[12px] text-faint">fork of {r.upstream_remote}</div>
          )}
        </div>
      </div>

      {/* Badges and drift */}
      <div className="hidden min-w-0 lg:block">
        <RepoBadges repo={r} />
        {r.error && (
          <div className="mt-1 truncate text-[11px] text-bad" title={r.error}>
            {r.error}
          </div>
        )}
      </div>

      {/* CI */}
      <div className="hidden lg:block">
        {r.github_cached ? (
          ciUrl ? (
            <a href={ciUrl} target="_blank" rel="noopener noreferrer" title="Open latest CI run">
              <Pill tone={ci.tone}>{ci.label}</Pill>
            </a>
          ) : (
            <Pill tone={ci.tone}>{ci.label}</Pill>
          )
        ) : (
          <span className="text-[11.5px] text-faint">Not synced</span>
        )}
      </div>

      {/* Release */}
      <div className="hidden min-w-0 lg:block">
        {r.latest_release ? (
          <div className="flex flex-col gap-0.5">
            {releaseUrl ? (
              <a
                href={releaseUrl}
                target="_blank"
                rel="noopener noreferrer"
                className="truncate font-mono text-[12.5px] text-accent hover:underline"
                title="Open release notes"
              >
                {r.latest_release}
              </a>
            ) : (
              <span className="truncate font-mono text-[12.5px] text-ink">{r.latest_release}</span>
            )}
            {r.cloned && <span className="truncate font-mono text-[12px] text-faint">local {r.local_tag || 'none'}</span>}
          </div>
        ) : r.local_tag ? (
          <span className="truncate font-mono text-[12.5px] text-muted">local {r.local_tag}</span>
        ) : (
          <span className="text-[12px] text-faint">No releases</span>
        )}
        {r.update_available && (
          <div className="mt-1">
            <Pill tone="accent">update available</Pill>
          </div>
        )}
      </div>

      {/* Actions */}
      <div className="flex flex-wrap items-center justify-end gap-0.5">
        {r.cloned ? (
          <>
            <IconButton
              title={pullable ? `Pull fast-forward from ${upstreamLabel(r)}` : r.behind > 0 ? 'Pull blocked by local changes' : 'Nothing to pull'}
              disabled={!pullable || busy}
              onClick={() => void runAction('Pull', () => onPull(r), `Pulled ${r.name}`)}
              tone={pullable ? 'accent' : 'neutral'}
            >
              {busy ? <Spinner /> : <IconPull />}
            </IconButton>
            <IconButton
              title={pushable ? 'Push commits to upstream (never force-push)' : 'No local commits to push'}
              disabled={!pushable || busy}
              onClick={() => void runAction('Push', () => onPush(r), `Pushed ${r.name}`)}
              tone={pushable ? 'accent' : 'neutral'}
            >
              <IconPush />
            </IconButton>
            <IconButton title="View working tree diff" onClick={() => onOpenDrawer(r, 'diff')}>
              <IconDiff />
            </IconButton>
            <IconButton
              title={r.rebuild_command ? 'Open rebuild logs' : 'Set a rebuild command'}
              onClick={() => onOpenDrawer(r, 'rebuild', !!r.rebuild_command)}
            >
              <IconRebuild />
            </IconButton>
            <IconButton
              title={r.pinned ? 'Unpin from top' : 'Pin to top of dashboard'}
              onClick={() => void onPin(r)}
              tone={r.pinned ? 'accent' : 'neutral'}
            >
              <IconPin />
            </IconButton>
            <IconButton title="Open repository details" onClick={() => onOpenDrawer(r, 'incoming')}>
              <IconChevron />
            </IconButton>
          </>
        ) : (
          <>
            <Button
              size="sm"
              variant="primary"
              disabled={busy}
              onClick={() => void runAction('Clone', () => onClone(r), `Cloned ${r.name}`)}
              title="Clone into the first scan directory"
            >
              {busy ? <Spinner /> : <IconRepo />} Clone
            </Button>
            <IconButton title="Copy full name" onClick={() => void navigator.clipboard?.writeText(r.full_name)}>
              <IconCopy />
            </IconButton>
            {htmlUrl && (
              <IconButton title="Open on GitHub" onClick={() => window.open(htmlUrl, '_blank', 'noopener,noreferrer')}>
                <IconExternal />
              </IconButton>
            )}
          </>
        )}
      </div>
    </li>
  )
}

const MemoRepoRow = memo(RepoRow)

function relativeShort(unix: number): string {
  if (!unix) return 'never'
  const diff = Math.floor(Date.now() / 1000) - unix
  if (diff < 60) return 'just now'
  if (diff < 3600) return `${Math.floor(diff / 60)}m ago`
  if (diff < 86400) return `${Math.floor(diff / 3600)}h ago`
  if (diff < 30 * 86400) return `${Math.floor(diff / 86400)}d ago`
  return new Date(unix * 1000).toLocaleDateString()
}
