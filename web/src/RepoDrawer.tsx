import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { api, ApiError } from './api'
import type { BranchesInfo, DrawerTab, IncomingInfo, RepoDiff, RepoView, StatusFile } from './types'
import type { PullOutcome } from './AttentionList'
import {
  canPull,
  canPush,
  ciLabel,
  formatBytes,
  ownershipLabel,
  ownershipTone,
  presenceLabel,
  presenceTone,
  pullBlockedReason,
  relPath,
  safeUrl,
  syncBadges,
  upstreamLabel,
} from './lib'
import { Button, Pill, Spinner, cx } from './ui'
import { ConfirmDialog } from './ActionConfirm'
import {
  IconBranch,
  IconCheck,
  IconClose,
  IconCopy,
  IconDiff,
  IconExternal,
  IconFetch,
  IconLogs,
  IconPin,
  IconPull,
  IconPush,
  IconRebuild,
  IconStash,
} from './icons'

export default function RepoDrawer({
  repo,
  initialTab,
  onClose,
  onChanged,
  onPull,
  onPush,
  onStash,
  onPin,
}: {
  repo: RepoView
  initialTab: DrawerTab
  onClose: () => void
  onChanged: () => void | Promise<void>
  onPull: (repo: RepoView) => Promise<PullOutcome>
  onPush: (repo: RepoView) => Promise<PullOutcome>
  onStash: (repo: RepoView, action: 'push' | 'pop') => Promise<PullOutcome>
  onPin: (repo: RepoView) => Promise<void>
}) {
  const [tab, setTab] = useState<DrawerTab>(initialTab)
  const [branches, setBranches] = useState<BranchesInfo | null>(null)
  const [incoming, setIncoming] = useState<IncomingInfo | null>(null)
  const [diff, setDiff] = useState<RepoDiff | null>(null)
  const [diffError, setDiffError] = useState('')
  const [incomingError, setIncomingError] = useState('')
  const [loadingDiff, setLoadingDiff] = useState(false)
  const [loadingIncoming, setLoadingIncoming] = useState(false)
  const [busy, setBusy] = useState('')
  const [pullError, setPullError] = useState<{ message: string; files: string[] } | null>(null)
  const [actionError, setActionError] = useState('')
  const [note, setNote] = useState('')
  const [copied, setCopied] = useState(false)

  const [command, setCommand] = useState(repo.rebuild_command || '')
  const [cmdDirty, setCmdDirty] = useState(false)
  const [savingCmd, setSavingCmd] = useState(false)
  const [running, setRunning] = useState(false)
  const [runOutput, setRunOutput] = useState('')
  const [runExit, setRunExit] = useState<number | null>(null)
  const [runError, setRunError] = useState('')
  const [confirmRebuild, setConfirmRebuild] = useState(false)

  useEffect(() => {
    setCommand(repo.rebuild_command || '')
    setCmdDirty(false)
  }, [repo.rebuild_command])

  useEffect(() => {
    setTab(initialTab)
  }, [initialTab, repo.id])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !confirmRebuild) onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose, confirmRebuild])

  const loadBranches = useCallback(async () => {
    try {
      setBranches(await api.branches(repo.id))
    } catch {
      setBranches(null)
    }
  }, [repo.id])

  const loadIncoming = useCallback(async () => {
    setLoadingIncoming(true)
    setIncomingError('')
    try {
      setIncoming(await api.incoming(repo.id))
    } catch (e) {
      setIncomingError(e instanceof Error ? e.message : 'Could not load incoming commits')
    } finally {
      setLoadingIncoming(false)
    }
  }, [repo.id])

  const loadDiff = useCallback(async () => {
    setLoadingDiff(true)
    setDiffError('')
    try {
      setDiff(await api.diff(repo.id))
    } catch (e) {
      setDiffError(e instanceof Error ? e.message : 'Could not load diff')
    } finally {
      setLoadingDiff(false)
    }
  }, [repo.id])

  const reloadAll = useCallback(async () => {
    await Promise.all([loadBranches(), loadIncoming(), loadDiff()])
  }, [loadBranches, loadIncoming, loadDiff])

  useEffect(() => {
    void loadBranches()
    void loadIncoming()
  }, [loadBranches, loadIncoming])

  useEffect(() => {
    if (tab === 'diff' && !diff && !loadingDiff) void loadDiff()
    if (tab === 'incoming' && !incoming && !loadingIncoming) void loadIncoming()
  }, [tab, diff, loadingDiff, loadDiff, incoming, loadingIncoming, loadIncoming])

  useEffect(() => {
    if (repo.dirty > 0 && !diff && !loadingDiff) void loadDiff()
  }, [repo.dirty, diff, loadingDiff, loadDiff])

  const runRebuild = useCallback(async () => {
    setRunning(true)
    setRunError('')
    setRunOutput('')
    setRunExit(null)
    try {
      const res = await api.rebuildRun(repo.id)
      setRunOutput(res.output || '')
      setRunExit(res.exit_code ?? 0)
    } catch (e) {
      const err = e as ApiError & { data?: { output?: string; exit_code?: number } }
      setRunOutput(err.data?.output || '')
      if (typeof err.data?.exit_code === 'number') setRunExit(err.data.exit_code)
      setRunError(err.message || 'Rebuild failed')
    } finally {
      setRunning(false)
      await onChanged()
    }
  }, [repo.id, onChanged])

  const act = async (label: string, fn: () => Promise<PullOutcome>, okNote: string) => {
    setBusy(label)
    setActionError('')
    setNote('')
    if (label === 'pull') setPullError(null)
    const res = await fn()
    if (!res.ok) {
      if (!res.cancelled) {
        if (label === 'pull') setPullError({ message: res.message, files: res.dirtyFiles })
        else setActionError(res.message)
      }
    } else {
      setNote(okNote)
      await reloadAll()
    }
    setBusy('')
  }

  const fetchOne = async () => {
    setBusy('fetch')
    setActionError('')
    setNote('')
    try {
      await api.fetchOne(repo.id)
      setNote('Fetched from upstream')
      await reloadAll()
      await onChanged()
    } catch (e) {
      setActionError(e instanceof Error ? e.message : 'Fetch failed')
    } finally {
      setBusy('')
    }
  }

  const saveCommand = async () => {
    setSavingCmd(true)
    setActionError('')
    try {
      await api.rebuildSave(repo.path, command)
      setCmdDirty(false)
      setNote('Rebuild command saved')
      await onChanged()
    } catch (e) {
      setActionError(e instanceof Error ? e.message : 'Could not save command')
    } finally {
      setSavingCmd(false)
    }
  }

  const copyPath = async () => {
    try {
      await navigator.clipboard.writeText(repo.path)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1500)
    } catch {
      setActionError('Clipboard unavailable')
    }
  }

  const ci = ciLabel(repo.ci_status, repo.github_cached)
  const pullable = canPull(repo)
  const pushable = canPush(repo)
  const dirtyCount = repo.dirty
  const stashCount = branches?.stash_count ?? 0
  const synced = syncBadges(repo)
  const htmlUrl = safeUrl(repo.html_url)
  const releaseUrl = safeUrl(repo.latest_release_url)
  const ciUrl = safeUrl(repo.ci_url)

  return (
    <>
      <div className="gd-fade fixed inset-0 z-40 flex justify-end bg-black/40" onMouseDown={onClose}>
      <aside
        role="dialog"
        aria-modal="true"
        aria-label={`${repo.name} details`}
        className="gd-drawer-in flex h-full w-full max-w-[640px] flex-col border-l border-line-strong bg-panel shadow-2xl shadow-black/20"
        onMouseDown={(e) => e.stopPropagation()}
      >
        {/* Header */}
        <div className="border-b border-line px-5 py-4">
          <div className="flex items-start justify-between gap-3">
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-1.5">
                {repo.pinned && (
                  <span title="Pinned" className="text-accent">
                    ★
                  </span>
                )}
                <h2 className="truncate text-[16px] font-semibold tracking-[-0.015em]">{repo.full_name || repo.name}</h2>
                <Pill tone={presenceTone(repo)} className="font-semibold tracking-[0.02em]">
                  {presenceLabel(repo)}
                </Pill>
                <Pill tone={ownershipTone(repo)} className="font-semibold tracking-[0.02em]">
                  {ownershipLabel(repo)}
                </Pill>
              </div>
              <div className="mt-1 truncate font-mono text-[12.5px] text-muted" title={repo.path}>
                {relPath(repo.path)}
                {repo.size_bytes > 0 ? ` · ${formatBytes(repo.size_bytes)}` : ''}
              </div>
            </div>
            <div className="flex shrink-0 items-center gap-1.5">
              <button
                type="button"
                onClick={onClose}
                aria-label="Close details"
                className="flex size-8 items-center justify-center rounded-[6px] text-muted hover:bg-hover hover:text-ink"
              >
                <IconClose />
              </button>
            </div>
          </div>

          {/* Branch row */}
          <div className="mt-3 flex flex-wrap items-center gap-x-2 gap-y-1.5">
            <span className="inline-flex items-center gap-1.5 text-muted">
              <IconBranch width={13} height={13} />
              <span className="text-[11.5px]">Branch</span>
            </span>
            {branches?.detached ? (
              <Pill tone="warn" mono>
                detached HEAD {branches.head ? `@ ${branches.head}` : ''}
              </Pill>
            ) : (
              <Pill tone="accent" mono>
                {branches?.current || repo.branch || 'unknown'}
              </Pill>
            )}
            {branches?.upstream && <span className="font-mono text-[11px] text-faint">upstream {branches.upstream}</span>}
            {stashCount > 0 && (
              <Pill tone="warn" title="Stashes saved in this repository">
                {stashCount} stash{stashCount === 1 ? '' : 'es'}
              </Pill>
            )}
            {branches && branches.branches.length > 1 && (
              <div className="flex flex-wrap items-center gap-1">
                {branches.branches
                  .filter((b) => b !== branches.current)
                  .slice(0, 8)
                  .map((b) => (
                    <Pill key={b} mono title={`Local branch ${b}`}>
                      {b}
                    </Pill>
                  ))}
              </div>
            )}
          </div>

          {/* Sync / metadata pills */}
          <div className="mt-2.5 flex flex-wrap items-center gap-1">
            {synced.map((b) => (
              <Pill key={b.label} tone={b.tone}>
                {b.label}
              </Pill>
            ))}
            {ciUrl ? (
              <a href={ciUrl} target="_blank" rel="noopener noreferrer" title="Open latest CI run">
                <Pill tone={ci.tone}>
                  {ci.label} ↗
                </Pill>
              </a>
            ) : (
              <Pill tone={ci.tone}>{ci.label}</Pill>
            )}
            {repo.latest_release &&
              (releaseUrl ? (
                <a href={releaseUrl} target="_blank" rel="noopener noreferrer">
                  <Pill tone={repo.update_available ? 'accent' : 'neutral'} mono>
                    latest {repo.latest_release} ↗
                  </Pill>
                </a>
              ) : (
                <Pill tone={repo.update_available ? 'accent' : 'neutral'} mono>
                  latest {repo.latest_release}
                </Pill>
              ))}
            {repo.local_tag && (
              <Pill tone="neutral" mono>
                local {repo.local_tag}
              </Pill>
            )}
            {repo.language && <Pill>{repo.language}</Pill>}
            {repo.upstream_remote && <Pill title="Detected upstream remote">fork of {repo.upstream_remote}</Pill>}
          </div>

          {/* Primary actions */}
          <div className="mt-3 flex flex-wrap items-center gap-1.5">
            <Button size="sm" onClick={() => void fetchOne()} disabled={!!busy}>
              {busy === 'fetch' ? <Spinner /> : <IconFetch />}
              {busy === 'fetch' ? 'Fetching' : 'Fetch'}
            </Button>
            <Button
              size="sm"
              variant={pullable ? 'primary' : 'default'}
              disabled={busy === 'pull' || repo.behind === 0}
              title={
                pullable
                  ? `Fast-forward to ${upstreamLabel(repo)}`
                  : repo.behind === 0
                    ? pullBlockedReason(repo)
                    : repo.dirty > 0
                      ? 'Will be refused: working tree has uncommitted changes'
                      : pullBlockedReason(repo)
              }
              onClick={() => void act('pull', () => onPull(repo), 'Fast-forward pull complete')}
            >
              {busy === 'pull' ? <Spinner /> : <IconPull />}
              {busy === 'pull' ? 'Pulling' : 'Pull'}
            </Button>
            {(pushable || repo.ahead > 0 || repo.ownership === 'yours' || repo.ownership === 'fork') && (
              <Button
                size="sm"
                variant={pushable ? 'primary' : 'default'}
                disabled={busy === 'push' || !pushable}
                title={pushable ? 'Push commits to upstream (never force-push)' : 'No local commits to push'}
                onClick={() => void act('push', () => onPush(repo), 'Pushed commits to upstream')}
              >
                {busy === 'push' ? <Spinner /> : <IconPush />}
                {busy === 'push' ? 'Pushing' : 'Push'}
              </Button>
            )}
            {dirtyCount > 0 && (
              <Button
                size="sm"
                disabled={busy === 'stash'}
                title="Stash tracked and untracked changes"
                onClick={() => void act('stash', () => onStash(repo, 'push'), 'Changes stashed')}
              >
                {busy === 'stash' ? <Spinner /> : <IconStash />}
                {busy === 'stash' ? 'Stashing' : 'Stash'}
              </Button>
            )}
            {stashCount > 0 && (
              <Button
                size="sm"
                disabled={busy === 'pop'}
                title="Pop the most recent stash"
                onClick={() => void act('pop', () => onStash(repo, 'pop'), 'Stash popped')}
              >
                {busy === 'pop' ? <Spinner /> : <IconStash />}
                {busy === 'pop' ? 'Popping' : 'Pop stash'}
              </Button>
            )}
            <Button size="sm" variant="ghost" onClick={() => void copyPath()} title="Copy local path">
              {copied ? <IconCheck width={12} height={12} /> : <IconCopy width={12} height={12} />}
              {copied ? 'Copied' : 'Copy path'}
            </Button>
            <Button
              size="sm"
              variant="ghost"
              onClick={() => void onPin(repo)}
              title={repo.pinned ? 'Unpin from top' : 'Pin to top of dashboard'}
            >
              <IconPin width={12} height={12} />
              {repo.pinned ? 'Unpin' : 'Pin'}
            </Button>
            {htmlUrl && (
              <Button size="sm" variant="ghost" onClick={() => window.open(htmlUrl, '_blank', 'noopener,noreferrer')} title="Open on GitHub">
                <IconExternal width={12} height={12} /> GitHub
              </Button>
            )}
          </div>

          {actionError && (
            <div className="mt-2 rounded-[6px] border border-bad/25 bg-bad-soft px-2.5 py-2 text-[11.5px] text-bad">
              {actionError}
            </div>
          )}
          {note && (
            <div className="mt-2 flex items-center gap-1.5 rounded-[6px] border border-ok/25 bg-ok-soft px-2.5 py-2 text-[11.5px] text-ok">
              <IconCheck width={12} height={12} /> {note}
            </div>
          )}
        </div>

        {/* Tabs */}
        <div className="flex items-center gap-1 border-b border-line px-5">
          <TabButton active={tab === 'incoming'} onClick={() => setTab('incoming')}>
            Incoming
            {repo.behind > 0 && <Pill tone="warn">{repo.behind}</Pill>}
          </TabButton>
          <TabButton active={tab === 'diff'} onClick={() => setTab('diff')}>
            <IconDiff width={12} height={12} /> Working tree
            {repo.dirty > 0 && <Pill tone="warn">{repo.dirty}</Pill>}
          </TabButton>
          <TabButton active={tab === 'rebuild'} onClick={() => setTab('rebuild')}>
            <IconLogs width={12} height={12} /> Rebuild logs
          </TabButton>
        </div>

        {/* Body */}
        <div className="flex-1 overflow-y-auto px-5 py-4">
          {tab === 'incoming' && (
            <IncomingTab
              repo={repo}
              dirtyFiles={diff?.files ?? []}
              incoming={incoming}
              loading={loadingIncoming}
              error={incomingError}
              busy={busy}
              pullError={pullError}
              onPull={() => void act('pull', () => onPull(repo), 'Fast-forward pull complete')}
              onShowDiff={() => setTab('diff')}
              onReload={() => void loadIncoming()}
            />
          )}
          {tab === 'diff' && (
            <DiffTab
              diff={diff}
              loading={loadingDiff}
              error={diffError}
              onReload={() => void loadDiff()}
              onShowIncoming={() => setTab('incoming')}
            />
          )}
          {tab === 'rebuild' && (
            <RebuildTab
              repo={repo}
              command={command}
              cmdDirty={cmdDirty}
              saving={savingCmd}
              running={running}
              output={runOutput}
              exitCode={runExit}
              error={runError}
              onCommand={(v) => {
                setCommand(v)
                setCmdDirty(true)
              }}
              onSave={() => void saveCommand()}
              onRun={() => setConfirmRebuild(true)}
            />
          )}
        </div>
      </aside>
    </div>
    {confirmRebuild && (
        <ConfirmDialog
          title="Run rebuild"
          confirmLabel="Run Rebuild"
          busy={running}
          confirmDisabled={!repo.rebuild_command}
          onCancel={() => setConfirmRebuild(false)}
          onConfirm={async () => {
            await runRebuild()
            setConfirmRebuild(false)
          }}
          note="Executes via sh -c in the repository directory with a 5-minute timeout. Secret env vars (GITHUB_*, GH_*, GITDRIFT_*, GIT_ASKPASS, SSH_ASKPASS) are stripped."
        >
          <dl className="space-y-1.5 rounded-[8px] border border-line bg-raised px-3 py-2.5">
            <div className="grid grid-cols-[104px_minmax(0,1fr)] items-start gap-3">
              <dt className="pt-0.5 text-[11.5px] font-medium text-muted">Command</dt>
              <dd className="min-w-0">
                <pre className="overflow-x-auto whitespace-pre-wrap break-all rounded-[5px] border border-line bg-panel px-2 py-1.5 font-mono text-[11.5px] text-ink">
                  {repo.rebuild_command || '(no saved command)'}
                </pre>
              </dd>
            </div>
            <div className="grid grid-cols-[104px_minmax(0,1fr)] items-start gap-3">
              <dt className="pt-0.5 text-[11.5px] font-medium text-muted">Working dir</dt>
              <dd className="min-w-0 break-all font-mono text-[11.5px] text-ink">{repo.path}</dd>
            </div>
          </dl>
        </ConfirmDialog>
    )}
  </>
  )
}

function TabButton({
  active,
  onClick,
  children,
}: {
  active: boolean
  onClick: () => void
  children: ReactNode
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-current={active ? 'page' : undefined}
      className={cx(
        'flex h-10 items-center gap-1.5 border-b-2 px-2 text-[13px] font-medium transition-colors duration-150 ease-out',
        active ? 'border-accent text-ink' : 'border-transparent text-muted hover:text-ink',
      )}
    >
      {children}
    </button>
  )
}

function IncomingTab({
  repo,
  dirtyFiles,
  incoming,
  loading,
  error,
  busy,
  pullError,
  onPull,
  onShowDiff,
  onReload,
}: {
  repo: RepoView
  dirtyFiles: StatusFile[]
  incoming: IncomingInfo | null
  loading: boolean
  error: string
  busy: string
  pullError: { message: string; files: string[] } | null
  onPull: () => void
  onShowDiff: () => void
  onReload: () => void
}) {
  if (loading && !incoming) return <Loading label="Loading incoming commits" />
  if (error) return <ErrorBox message={error} onRetry={onReload} />
  if (!incoming) return null
  const canTryPull = repo.dirty === 0 ? canPull(repo) : repo.behind > 0

  return (
    <div className="space-y-4">
      {pullError && (
        <div className="rounded-[8px] border border-bad/25 bg-bad-soft px-3 py-2.5 text-[12.5px] text-bad">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="font-medium">Pull refused: {pullError.message}</span>
            <Button size="sm" onClick={onShowDiff}>
              <IconDiff /> View diff
            </Button>
          </div>
          {pullError.files.length > 0 && (
            <ul className="mt-1.5 space-y-0.5 font-mono text-[11px]">
              {pullError.files.slice(0, 10).map((f) => (
                <li key={f} className="truncate" title={f}>
                  {f}
                </li>
              ))}
              {pullError.files.length > 10 && <li>and {pullError.files.length - 10} more</li>}
            </ul>
          )}
        </div>
      )}

      {repo.dirty > 0 && (
        <div className="rounded-[8px] border border-warn/25 bg-warn-soft px-3 py-2 text-[12.5px] text-warn">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="font-medium">
              Pull blocked: working tree has {repo.dirty} uncommitted {repo.dirty === 1 ? 'change' : 'changes'}.
            </span>
            <Button size="sm" onClick={onShowDiff}>
              <IconDiff /> View diff
            </Button>
          </div>
          {dirtyFiles.length > 0 && (
            <ul className="mt-1.5 space-y-0.5 font-mono text-[11px]">
              {dirtyFiles.slice(0, 8).map((f) => (
                <li key={f.path} className="truncate" title={f.path}>
                  <span className="font-semibold">{f.status}</span> {f.path}
                </li>
              ))}
              {dirtyFiles.length > 8 && <li>and {dirtyFiles.length - 8} more</li>}
            </ul>
          )}
        </div>
      )}

      {!incoming.has_upstream && (
        <div className="rounded-[8px] border border-line bg-raised px-3 py-2 text-[12.5px] text-muted">
          No upstream branch is tracked. Pull will try <span className="font-mono">origin/{repo.default_branch || 'main'}</span> if
          that remote branch exists.
        </div>
      )}

      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 className="text-[12.5px] font-semibold text-ink">What you are pulling</h3>
          <p className="mt-0.5 text-[11.5px] text-faint">
            {incoming.has_upstream ? (
              <>
                <span className="font-mono">{incoming.commits.length}</span> commit
                {incoming.commits.length === 1 ? '' : 's'} behind <span className="font-mono">{incoming.upstream || upstreamLabel(repo)}</span>
              </>
            ) : (
              <>No upstream commits available</>
            )}
          </p>
        </div>
        <Button
          size="sm"
          variant={canTryPull ? 'primary' : 'default'}
          disabled={!canTryPull || busy === 'pull'}
          title={repo.dirty > 0 ? 'Will be refused: working tree has uncommitted changes' : pullBlockedReason(repo)}
          onClick={onPull}
        >
          {busy === 'pull' ? <Spinner /> : <IconPull />}
          {busy === 'pull' ? 'Pulling' : 'Pull changes'}
        </Button>
      </div>

      {incoming.commits.length === 0 ? (
        <p className="rounded-[8px] border border-dashed border-line-strong px-3 py-4 text-center text-[12.5px] text-muted">
          No incoming commits. You are up to date with the tracked upstream.
        </p>
      ) : (
        <div>
          <div className="mb-1.5 text-[11.5px] font-medium text-muted">Commits</div>
          <ul className="divide-y divide-line overflow-hidden rounded-[8px] border border-line bg-raised">
            {incoming.commits.map((line, i) => {
              const sp = line.indexOf(' ')
              const sha = sp > 0 ? line.slice(0, sp) : line
              const msg = sp > 0 ? line.slice(sp + 1) : ''
              return (
                <li key={i} className="flex items-baseline gap-2.5 px-3 py-2 text-[12.5px]">
                  <span className="shrink-0 font-mono text-[11px] text-accent">{sha}</span>
                  <span className="min-w-0 break-words text-ink">{msg}</span>
                </li>
              )
            })}
          </ul>
        </div>
      )}

      {incoming.stat && (
        <div>
          <div className="mb-1.5 text-[11.5px] font-medium text-muted">Diff stat</div>
          <pre className="overflow-x-auto rounded-[8px] border border-line bg-raised px-3 py-2.5 font-mono text-[11.5px] leading-relaxed text-muted">
            {incoming.stat}
          </pre>
        </div>
      )}
    </div>
  )
}

type DiffSection = { path: string; lines: string[] }

function parseDiff(diff: string): DiffSection[] {
  const sections: DiffSection[] = []
  let cur: DiffSection | null = null
  for (const line of diff.split('\n')) {
    if (line.startsWith('diff --git ')) {
      const m = line.match(/ b\/(.+)$/)
      cur = { path: m ? m[1] : line.slice(11), lines: [] }
      sections.push(cur)
    } else if (cur) {
      cur.lines.push(line)
    }
  }
  return sections
}

function DiffTab({
  diff,
  loading,
  error,
  onReload,
  onShowIncoming,
}: {
  diff: RepoDiff | null
  loading: boolean
  error: string
  onReload: () => void
  onShowIncoming: () => void
}) {
  const [selectedPath, setSelectedPath] = useState<string>('')
  const sections = useMemo(() => (diff ? parseDiff(diff.diff) : []), [diff])

  useEffect(() => {
    setSelectedPath('')
  }, [diff])

  if (loading && !diff) return <Loading label="Loading working tree diff" />
  if (error) return <ErrorBox message={error} onRetry={onReload} />
  if (!diff) return null

  if (diff.files.length === 0 && sections.length === 0) {
    return (
      <div className="rounded-[8px] border border-dashed border-line-strong px-4 py-8 text-center">
        <p className="text-[12.5px] font-medium text-ink">Working tree is clean</p>
        <p className="mt-1 text-[11.5px] text-muted">No staged, unstaged, or untracked changes in this repository.</p>
        <div className="mt-3 flex justify-center">
          <Button size="sm" variant="ghost" onClick={onShowIncoming}>
            View incoming commits
          </Button>
        </div>
      </div>
    )
  }

  const shown = selectedPath ? sections.filter((s) => s.path === selectedPath) : sections
  const untracked = diff.files.filter((f) => f.status === '??')

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 className="text-[12.5px] font-semibold text-ink">Working tree changes</h3>
          <p className="mt-0.5 text-[11.5px] text-faint">
            {diff.files.length} {diff.files.length === 1 ? 'file' : 'files'} changed, staged and unstaged against HEAD
          </p>
        </div>
        <Button size="sm" variant="ghost" onClick={onReload}>
          <IconFetch /> Refresh diff
        </Button>
      </div>

      {diff.files.length > 0 && (
        <div>
          <div className="mb-1.5 text-[11.5px] font-medium text-muted">Files</div>
          <div className="flex max-h-[112px] flex-wrap gap-1 overflow-y-auto pr-1">
            {diff.files.map((f) => (
              <Pill
                key={f.path}
                mono
                tone={f.status === '??' ? 'accent' : 'warn'}
                title={`${f.status} ${f.path}`}
                className="max-w-full truncate"
              >
                <span className="font-semibold">{f.status}</span> {f.path}
              </Pill>
            ))}
          </div>
        </div>
      )}

      {sections.length > 0 ? (
        <div>
          <div className="mb-1.5 flex flex-wrap items-center gap-1.5">
            <span className="text-[11.5px] font-medium text-muted">Diff</span>
            {sections.length > 1 && (
              <>
                <button
                  type="button"
                  onClick={() => setSelectedPath('')}
                  className={cx(
                    'rounded-[5px] px-1.5 py-0.5 font-mono text-[11px]',
                    selectedPath === '' ? 'bg-accent-soft text-accent' : 'text-muted hover:bg-hover',
                  )}
                >
                  all files
                </button>
                {sections.map((s) => (
                  <button
                    key={s.path}
                    type="button"
                    onClick={() => setSelectedPath(s.path)}
                    className={cx(
                      'max-w-[220px] truncate rounded-[5px] px-1.5 py-0.5 font-mono text-[11px]',
                      selectedPath === s.path ? 'bg-accent-soft text-accent' : 'text-muted hover:bg-hover',
                    )}
                    title={s.path}
                  >
                    {s.path}
                  </button>
                ))}
              </>
            )}
          </div>
          <div className="overflow-hidden rounded-[8px] border border-line">
            <div className="overflow-x-auto bg-panel py-1.5">
              {shown.map((sec) => (
                <div key={sec.path}>
                  <div className="bg-raised px-3 py-1 font-mono text-[11px] font-medium text-muted">{sec.path}</div>
                  {sec.lines.map((line, i) => (
                    <DiffLine key={i} line={line} />
                  ))}
                </div>
              ))}
            </div>
          </div>
          {selectedPath === '' && sections.length > 0 && untracked.length > 0 && (
            <p className="mt-1.5 text-[11px] text-faint">
              Untracked files have no unified diff until they are staged with <span className="font-mono">git add</span>.
            </p>
          )}
          {diff.truncated && (
            <p className="mt-1.5 text-[11px] text-warn">
              Diff output was truncated because it exceeded the display limit.
            </p>
          )}
        </div>
      ) : (
        <p className="rounded-[8px] border border-line bg-raised px-3 py-3 text-[12.5px] text-muted">
          Only untracked files changed. Stage them with <span className="font-mono">git add</span> to see a diff.
        </p>
      )}
    </div>
  )
}

function DiffLine({ line }: { line: string }) {
  let cls = 'text-ink'
  if (line.startsWith('+') && !line.startsWith('+++')) {
    cls = 'bg-[var(--diff-add)] text-[var(--diff-add-ink)]'
  } else if (line.startsWith('-') && !line.startsWith('---')) {
    cls = 'bg-[var(--diff-del)] text-[var(--diff-del-ink)]'
  } else if (line.startsWith('@@')) {
    cls = 'bg-[var(--diff-hunk)] text-[var(--diff-hunk-ink)]'
  } else if (line.startsWith('diff --git') || line.startsWith('index ') || line.startsWith('--- ') || line.startsWith('+++ ')) {
    cls = 'text-faint'
  }
  return <div className={cx('whitespace-pre px-3 font-mono text-[11.5px] leading-[1.6]', cls)}>{line || ' '}</div>
}

function RebuildTab({
  repo,
  command,
  cmdDirty,
  saving,
  running,
  output,
  exitCode,
  error,
  onCommand,
  onSave,
  onRun,
}: {
  repo: RepoView
  command: string
  cmdDirty: boolean
  saving: boolean
  running: boolean
  output: string
  exitCode: number | null
  error: string
  onCommand: (v: string) => void
  onSave: () => void
  onRun: () => void
}) {
  const suggestion = repo.suggested_rebuild
  return (
    <div className="space-y-4">
      <div>
        <h3 className="text-[12.5px] font-semibold text-ink">Saved rebuild command</h3>
        <p className="mt-0.5 text-[11.5px] text-faint">
          Runs with <span className="font-mono">sh -c</span> inside {relPath(repo.path)}. Only save commands you trust.
        </p>

        {suggestion && suggestion !== repo.rebuild_command && (
          <div className="mt-2 flex flex-wrap items-center justify-between gap-2 rounded-[8px] border border-accent/25 bg-accent-soft px-3 py-2 text-[11.5px] text-accent">
            <span className="min-w-0">
              Suggested from project files: <span className="font-mono">{suggestion}</span>
            </span>
            <Button size="sm" onClick={() => onCommand(suggestion)}>
              Use suggestion
            </Button>
          </div>
        )}

        <div className="mt-2 flex flex-wrap items-center gap-1.5">
          <input
            value={command}
            onChange={(e) => onCommand(e.target.value)}
            placeholder={suggestion || 'go build -o ~/.local/bin/tool .'}
            spellCheck={false}
            aria-label="Rebuild command"
            className="h-8 min-w-[200px] flex-1 rounded-[6px] border border-line-strong bg-panel px-2.5 font-mono text-[12.5px] placeholder:text-faint focus:border-accent focus:outline-none"
          />
          <Button size="sm" disabled={!cmdDirty || saving} variant={cmdDirty ? 'primary' : 'default'} onClick={onSave}>
            {saving ? <Spinner /> : null}
            {saving ? 'Saving' : 'Save'}
          </Button>
          <Button
            size="sm"
            variant="primary"
            disabled={running || (!repo.rebuild_command && !command.trim())}
            title={repo.rebuild_command ? 'Run the saved command' : 'Save a command first'}
            onClick={onRun}
          >
            {running ? <Spinner /> : <IconRebuild width={12} height={12} />}
            {running ? 'Running' : 'Run rebuild'}
          </Button>
        </div>
        {!repo.rebuild_command && !cmdDirty && (
          <p className="mt-1.5 text-[11px] text-faint">
            {suggestion ? 'No command saved yet. Click Use suggestion, then Save.' : 'No command saved yet. Enter one above and click Save.'}
          </p>
        )}
      </div>

      <div>
        <div className="mb-1.5 flex flex-wrap items-center justify-between gap-2">
          <span className="text-[11.5px] font-medium text-muted">Build logs</span>
          <div className="flex items-center gap-1.5">
            {running && (
              <Pill tone="accent">
                <Spinner width={10} height={10} /> running
              </Pill>
            )}
            {exitCode !== null && (
              <Pill tone={exitCode === 0 ? 'ok' : 'bad'} mono>
                exit {exitCode}
              </Pill>
            )}
            {running && <span className="text-[11px] text-faint">streaming output on completion</span>}
          </div>
        </div>
        {error && !output && (
          <div className="mb-1.5 rounded-[6px] border border-bad/25 bg-bad-soft px-2.5 py-2 text-[11.5px] text-bad">{error}</div>
        )}
        <div className="max-h-[360px] overflow-auto rounded-[8px] border border-line bg-raised p-3">
          {output ? (
            <pre className="whitespace-pre-wrap break-words font-mono text-[11.5px] leading-[1.6] text-ink">{output}</pre>
          ) : running ? (
            <p className="font-mono text-[11.5px] text-muted">Running command...</p>
          ) : (
            <p className="text-[11.5px] text-faint">
              {repo.rebuild_command ? 'Logs will appear here after a run.' : 'Save a rebuild command, then run it.'}
            </p>
          )}
        </div>
      </div>
    </div>
  )
}

function Loading({ label }: { label: string }) {
  return (
    <div className="flex items-center gap-2 py-6 text-[12.5px] text-muted">
      <Spinner /> {label}
    </div>
  )
}

function ErrorBox({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <div className="rounded-[8px] border border-bad/25 bg-bad-soft px-3 py-2.5 text-[12.5px] text-bad">
      <div>{message}</div>
      <button type="button" onClick={onRetry} className="mt-1 text-[11.5px] underline underline-offset-2 hover:text-ink">
        Try again
      </button>
    </div>
  )
}
