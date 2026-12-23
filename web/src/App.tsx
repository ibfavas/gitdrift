import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api } from './api'
import type { FilterTab, RepoDetail, RepoView, StatePayload } from './types'
import { Badge, Button, Dot, relativeTime } from './ui'
import RepoDrawer from './RepoDrawer'
import AuthModal from './AuthModal'
import SettingsModal from './SettingsModal'

type StatusFilter = '' | 'dirty' | 'behind' | 'ahead' | 'clean' | 'no-upstream' | 'ci-fail' | 'error'

const TABS: Array<{ id: FilterTab; label: string }> = [
  { id: 'all', label: 'All' },
  { id: 'mine', label: 'My Repos' },
  { id: 'tools', label: 'Cloned Tools' },
  { id: 'updates', label: 'Updates Available' },
]

export default function App() {
  const [state, setState] = useState<StatePayload | null>(null)
  const [loadError, setLoadError] = useState('')
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [busy, setBusy] = useState('')
  const [tab, setTab] = useState<FilterTab>('all')
  const [query, setQuery] = useState('')
  const [lang, setLang] = useState('')
  const [vis, setVis] = useState('')
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('')
  const [selectedPath, setSelectedPath] = useState('')
  const [detail, setDetail] = useState<RepoDetail | null>(null)
  const [detailError, setDetailError] = useState('')
  const [showAuth, setShowAuth] = useState(false)
  const [showSettings, setShowSettings] = useState(false)
  const busyRef = useRef(false)

  const load = useCallback(async () => {
    try {
      const next = await api.state()
      setState(next)
      setLoadError('')
    } catch (e) {
      setLoadError(e instanceof Error ? e.message : 'Failed to load state')
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  useEffect(() => {
    const t = window.setInterval(() => {
      if (!busyRef.current && !showAuth && !showSettings) void load()
    }, 15000)
    return () => window.clearInterval(t)
  }, [load, showAuth, showSettings])

  useEffect(() => {
    if (showSettings) void load()
  }, [showSettings, load])

  const run = useCallback(
    async (label: string, fn: () => Promise<unknown>, done?: string) => {
      busyRef.current = true
      setBusy(label)
      setError('')
      setNotice('')
      try {
        await fn()
        if (done) setNotice(done)
      } catch (e) {
        setError(e instanceof Error ? e.message : `${label} failed`)
      } finally {
        busyRef.current = false
        setBusy('')
        await load()
      }
    },
    [load],
  )

  const openDetail = useCallback(async (path: string) => {
    setSelectedPath(path)
    setDetail(null)
    setDetailError('')
    try {
      setDetail(await api.repoDetail(path))
    } catch (e) {
      setDetailError(e instanceof Error ? e.message : 'Failed to load details')
    }
  }, [])

  const refreshDetail = useCallback(async () => {
    if (!selectedPath) return
    try {
      setDetail(await api.repoDetail(selectedPath))
    } catch (e) {
      setDetailError(e instanceof Error ? e.message : 'Failed to load details')
    }
  }, [selectedPath])

  const repos = state?.repos ?? []
  const auth = state?.auth
  const jobs = state?.jobs

  const counts = useMemo(() => {
    const cloned = repos.filter((r) => r.cloned)
    return {
      all: repos.length,
      mine: repos.filter((r) => r.kind === 'mine').length,
      tools: repos.filter((r) => r.kind === 'tool').length,
      updates: repos.filter((r) => r.update_available).length,
      dirty: cloned.filter((r) => r.dirty > 0).length,
      behind: cloned.filter((r) => r.behind > 0).length,
      ciFail: repos.filter((r) => r.github_cached && r.ci_status === 'failure').length,
      fetchErr: cloned.filter((r) => r.error).length,
    }
  }, [repos])

  const languages = useMemo(() => {
    const set = new Set<string>()
    for (const r of repos) if (r.language) set.add(r.language)
    return Array.from(set).sort((a, b) => a.localeCompare(b))
  }, [repos])

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    return repos.filter((r) => {
      if (tab === 'mine' && r.kind !== 'mine') return false
      if (tab === 'tools' && r.kind !== 'tool') return false
      if (tab === 'updates' && !r.update_available) return false
      if (lang && r.language !== lang) return false
      if (vis && r.visibility !== vis) return false
      if (statusFilter) {
        const ok = matchStatus(r, statusFilter)
        if (!ok) return false
      }
      if (!q) return true
      const hay = [r.name, r.full_name, r.owner, r.language, r.path, r.remote_host, ...(r.topics || [])]
        .join(' ')
        .toLowerCase()
      return hay.includes(q)
    })
  }, [repos, tab, lang, vis, statusFilter, query])

  const attention = [
    counts.dirty > 0 && { key: 'dirty', tone: 'warn' as const, text: `${counts.dirty} dirty`, onClick: () => setStatusFilter('dirty') },
    counts.behind > 0 && { key: 'behind', tone: 'accent' as const, text: `${counts.behind} behind upstream`, onClick: () => setStatusFilter('behind') },
    counts.ciFail > 0 && { key: 'ci', tone: 'bad' as const, text: `${counts.ciFail} failing CI`, onClick: () => setStatusFilter('ci-fail') },
    counts.updates > 0 && { key: 'updates', tone: 'warn' as const, text: `${counts.updates} new release`, onClick: () => setTab('updates') },
    counts.fetchErr > 0 && { key: 'fetch', tone: 'bad' as const, text: `${counts.fetchErr} fetch failed`, onClick: () => setStatusFilter('error') },
  ].filter(Boolean) as Array<{ key: string; tone: 'warn' | 'bad' | 'accent'; text: string; onClick: () => void }>

  const anyJob = !!jobs && (jobs.scanning || jobs.syncing || jobs.fetching)

  useEffect(() => {
    if (!anyJob) return
    const t = window.setInterval(() => void load(), 2000)
    return () => window.clearInterval(t)
  }, [anyJob, load])

  const selectedRepo = useMemo(() => repos.find((r) => r.path === selectedPath) ?? null, [repos, selectedPath])

  return (
    <div className="flex min-h-full flex-col bg-bg">
      <header className="sticky top-0 z-30 border-b border-line bg-bg/95 backdrop-blur">
        <div className="flex min-h-12 flex-wrap items-center justify-between gap-x-3 gap-y-2 px-4 py-1.5">
          <div className="flex items-center gap-2.5">
            <LogoMark />
            <span className="text-[14px] font-semibold tracking-tight">gitdrift</span>
            <span className="hidden items-center gap-1.5 text-[11px] text-muted sm:flex">
              <span className="text-line-strong">/</span>
              <span className="font-mono">{counts.all}</span> repos
              <span className="text-line-strong">·</span>
              <span className="font-mono">{repos.filter((r) => r.cloned).length}</span> cloned
            </span>
            {anyJob && (
              <Badge tone="accent" mono>
                {jobs?.syncing ? 'syncing' : jobs?.fetching ? 'fetching' : 'scanning'}…
              </Badge>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-1.5">
            <Button
              variant="primary"
              disabled={!!busy || !auth?.authenticated}
              title={auth?.authenticated ? 'Sync repositories, releases and CI from GitHub' : 'Connect GitHub to sync'}
              onClick={() => void run('Syncing GitHub', api.sync, 'GitHub cache refreshed')}
            >
              <SyncIcon />
              {busy === 'Syncing GitHub' ? 'Syncing…' : 'Sync GitHub'}
            </Button>
            <Button
              disabled={!!busy}
              title="git fetch --quiet in every cloned repo, then recompute drift"
              onClick={() => void run('Fetching all', api.fetch, 'Fetched all repositories')}
            >
              <FetchIcon />
              {busy === 'Fetching all' ? 'Fetching…' : 'Fetch All'}
            </Button>
            <Button
              variant="ghost"
              disabled={!!busy}
              title="Rescan local directories for git clones"
              onClick={() => void run('Scanning local clones', api.scan, 'Local directories rescanned')}
            >
              <ScanIcon />
              Scan
            </Button>
            <div className="mx-1 h-5 w-px bg-line" />
            <Button variant="ghost" title="Settings" onClick={() => setShowSettings(true)} className="px-2" ariaLabel="Settings">
              <GearIcon />
            </Button>
            {auth?.authenticated ? (
              <button
                onClick={() => setShowAuth(true)}
                className="flex h-7 items-center gap-2 rounded-[4px] border border-line-strong bg-raised px-2 text-[12px] hover:bg-hover"
                title={auth.source === 'pat' ? 'Connected via GITHUB_TOKEN' : 'Connected via GitHub OAuth'}
              >
                <Dot tone="ok" />
                <span className="max-w-[110px] truncate font-mono">{auth.login || 'connected'}</span>
              </button>
            ) : (
              <Button variant="default" onClick={() => setShowAuth(true)}>
                <GitHubIcon />
                Connect GitHub
              </Button>
            )}
          </div>
        </div>

        {(error || notice) && (
          <div
            className={
              'flex items-center justify-between gap-3 border-t px-4 py-1.5 text-[12px] ' +
              (error ? 'border-bad/30 bg-bad/10 text-bad' : 'border-ok/25 bg-ok/10 text-ok')
            }
          >
            <span className="truncate">{error || notice}</span>
            <button
              className="shrink-0 text-[11px] opacity-75 hover:opacity-100"
              onClick={() => {
                setError('')
                setNotice('')
              }}
            >
              Dismiss
            </button>
          </div>
        )}
      </header>

      <main className="mx-auto flex w-full max-w-[1440px] flex-1 flex-col gap-3 px-4 py-3">
        {loadError && (
          <div className="rounded-[4px] border border-bad/40 bg-bad/10 px-3 py-2 text-[12px] text-bad">
            {loadError}
          </div>
        )}

        {/* Needs Attention */}
        <section
          aria-label="Needs attention"
          className="flex min-h-[34px] flex-wrap items-center gap-x-3 gap-y-1.5 rounded-[5px] border border-line bg-panel px-3 py-1.5"
        >
          <span className="text-[10.5px] font-semibold uppercase tracking-[0.08em] text-faint">Needs attention</span>
          {attention.length === 0 ? (
            <span className="flex items-center gap-1.5 text-[12px] text-muted">
              <Dot tone="ok" /> No issues detected
              {jobs?.last_scan ? <span className="text-faint">· scanned {relativeTime(jobs.last_scan)}</span> : null}
            </span>
          ) : (
            <div className="flex flex-wrap items-center gap-1.5">
              {attention.map((a) => (
                <button
                  key={a.key}
                  onClick={a.onClick}
                  className="flex h-6 items-center gap-1.5 rounded-[4px] border border-line-strong bg-raised px-2 text-[12px] text-ink hover:border-accent/40 hover:bg-hover"
                >
                  <Dot tone={a.tone} />
                  {a.text}
                </button>
              ))}
            </div>
          )}
          <span className="ml-auto hidden items-center gap-2 text-[11px] text-faint md:flex">
            {jobs?.last_sync ? <>synced {relativeTime(jobs.last_sync)}</> : <>GitHub not synced yet</>}
          </span>
        </section>

        {/* Tabs + filters */}
        <div className="flex flex-wrap items-center gap-2">
          <nav className="flex max-w-full items-center gap-0.5 overflow-x-auto rounded-[5px] border border-line bg-panel p-0.5" aria-label="Repository filters">
            {TABS.map((t) => {
              const count = counts[t.id]
              const active = tab === t.id
              return (
                <button
                  key={t.id}
                  onClick={() => setTab(t.id)}
                  aria-current={active ? 'page' : undefined}
                  className={
                    'flex h-7 shrink-0 items-center gap-1.5 whitespace-nowrap rounded-[4px] px-2.5 text-[12px] font-medium transition-colors ' +
                    (active ? 'bg-raised text-ink' : 'text-muted hover:text-ink')
                  }
                >
                  {t.label}
                  <span className={'font-mono text-[11px] ' + (active ? 'text-accent' : 'text-faint')}>{count}</span>
                </button>
              )
            })}
          </nav>

          <div className="relative ml-auto">
            <SearchIcon className="pointer-events-none absolute left-2 top-1/2 -translate-y-1/2 text-faint" />
            <input
              type="search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search repositories…"
              aria-label="Search repositories"
              className="h-7 w-[200px] rounded-[4px] border border-line-strong bg-panel pl-7 pr-2 text-[12px] placeholder:text-faint focus:border-accent focus:outline-none sm:w-[240px]"
            />
          </div>
          <select
            aria-label="Filter by language"
            value={lang}
            onChange={(e) => setLang(e.target.value)}
            className="h-7 rounded-[4px] border border-line-strong bg-panel px-2 text-[12px] text-muted focus:border-accent focus:outline-none"
          >
            <option value="">All languages</option>
            {languages.map((l) => (
              <option key={l} value={l}>
                {l}
              </option>
            ))}
          </select>
          <select
            aria-label="Filter by visibility"
            value={vis}
            onChange={(e) => setVis(e.target.value)}
            className="h-7 rounded-[4px] border border-line-strong bg-panel px-2 text-[12px] text-muted focus:border-accent focus:outline-none"
          >
            <option value="">Any visibility</option>
            <option value="public">Public</option>
            <option value="private">Private</option>
            <option value="local">Local</option>
          </select>
          <select
            aria-label="Filter by status"
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value as StatusFilter)}
            className="h-7 rounded-[4px] border border-line-strong bg-panel px-2 text-[12px] text-muted focus:border-accent focus:outline-none"
          >
            <option value="">Any status</option>
            <option value="dirty">Dirty tree</option>
            <option value="behind">Behind upstream</option>
            <option value="ahead">Ahead of upstream</option>
            <option value="clean">Up to date</option>
            <option value="no-upstream">No upstream</option>
            <option value="ci-fail">Failing CI</option>
            <option value="error">Fetch error</option>
          </select>
          {(query || lang || vis || statusFilter || tab !== 'all') && (
            <button
              className="h-7 px-1 text-[11px] text-muted underline-offset-2 hover:text-ink hover:underline"
              onClick={() => {
                setQuery('')
                setLang('')
                setVis('')
                setStatusFilter('')
                setTab('all')
              }}
            >
              Reset
            </button>
          )}
        </div>

        {/* Repo table */}
        <section className="overflow-hidden rounded-[5px] border border-line bg-panel">
          <div className="hidden grid-cols-[minmax(220px,1.7fr)_minmax(170px,1.1fr)_minmax(150px,0.95fr)_minmax(92px,0.55fr)_minmax(96px,0.6fr)_minmax(92px,0.55fr)_18px] items-center gap-3 border-b border-line bg-raised/50 px-3 py-1.5 text-[10.5px] font-semibold uppercase tracking-[0.07em] text-faint lg:grid">
            <span>Repository</span>
            <span>Git state</span>
            <span>Release</span>
            <span>CI</span>
            <span>Language</span>
            <span>Updated</span>
            <span />
          </div>

          {!state ? (
            <div className="px-4 py-10 text-center text-muted">Loading…</div>
          ) : filtered.length === 0 ? (
            <EmptyState
              hasRepos={repos.length > 0}
              auth={auth?.authenticated ?? false}
              scanDirs={state.scan_dirs}
              onConnect={() => setShowAuth(true)}
              onSettings={() => setShowSettings(true)}
              onScan={() => void run('Scanning local clones', api.scan, 'Local directories rescanned')}
            />
          ) : (
            <ul className="divide-y divide-line">
              {filtered.map((r) => (
                <RepoRow
                  key={r.cloned ? r.path : 'gh:' + r.full_name}
                  repo={r}
                  onOpen={() => {
                    if (r.cloned) void openDetail(r.path)
                    else if (r.html_url) window.open(r.html_url, '_blank', 'noopener,noreferrer')
                  }}
                />
              ))}
            </ul>
          )}
        </section>

        <footer className="flex items-center justify-between px-1 pb-1 text-[11px] text-faint">
          <span>
            Showing <span className="font-mono text-muted">{filtered.length}</span> of{' '}
            <span className="font-mono text-muted">{repos.length}</span>
          </span>
          <span className="hidden sm:block">
            local scan dirs:{' '}
            <span className="font-mono">
              {state?.scan_dirs.map((d) => d.replace(/^\/home\/[^/]+/, '~')).join(', ') || '—'}
            </span>
          </span>
        </footer>
      </main>

      {(selectedPath || detailError) && (
        <RepoDrawer
          detail={detail}
          error={detailError}
          repo={selectedRepo}
          onClose={() => {
            setSelectedPath('')
            setDetail(null)
            setDetailError('')
          }}
          onRefresh={() => {
            void refreshDetail()
            void load()
          }}
          onAction={async (label, fn, done) => {
            await run(label, fn, done)
            await refreshDetail()
          }}
        />
      )}

      {showAuth && (
        <AuthModal
          auth={auth}
          onClose={() => setShowAuth(false)}
          onChanged={() => void load()}
        />
      )}
      {showSettings && (
        <SettingsModal
          scanDirs={state?.scan_dirs ?? []}
          onClose={() => setShowSettings(false)}
          onSaved={async () => {
            setShowSettings(false)
            await run('Scanning local clones', api.scan, 'Scan directories updated and rescanned')
          }}
        />
      )}
    </div>
  )
}

function matchStatus(r: RepoView, f: StatusFilter): boolean {
  switch (f) {
    case 'dirty':
      return r.cloned && r.dirty > 0
    case 'behind':
      return r.cloned && r.behind > 0
    case 'ahead':
      return r.cloned && r.ahead > 0
    case 'clean':
      return r.cloned && r.dirty === 0 && r.behind === 0 && r.has_upstream
    case 'no-upstream':
      return r.cloned && !r.has_upstream
    case 'ci-fail':
      return r.github_cached && r.ci_status === 'failure'
    case 'error':
      return r.cloned && !!r.error
  }
  return true
}

function RepoRow({ repo: r, onOpen }: { repo: RepoView; onOpen: () => void }) {
  const dotTone: 'ok' | 'warn' | 'bad' | 'muted' =
    r.dirty > 0 || (r.github_cached && r.ci_status === 'failure') || r.error
      ? 'bad'
      : r.behind > 0 || r.update_available
        ? 'warn'
        : r.cloned
          ? 'muted'
          : 'muted'
  return (
    <li>
      <button
        onClick={onOpen}
        className="grid w-full grid-cols-[1fr_auto] items-center gap-3 px-3 py-2 text-left transition-colors hover:bg-hover/70 lg:grid-cols-[minmax(220px,1.7fr)_minmax(170px,1.1fr)_minmax(150px,0.95fr)_minmax(92px,0.55fr)_minmax(96px,0.6fr)_minmax(92px,0.55fr)_18px]"
      >
        <span className="flex min-w-0 items-center gap-2">
          <Dot tone={dotTone} />
          <span className="min-w-0">
            <span className="flex items-center gap-1.5">
              <span className="truncate text-[13px] font-medium text-ink">{r.name}</span>
              {r.kind === 'tool' && <Badge>tool</Badge>}
              {!r.cloned && <Badge>remote only</Badge>}
              {r.visibility === 'private' && <LockIcon />}
            </span>
            <span className="block truncate font-mono text-[11px] text-faint" title={r.path || r.remote_url}>
              {r.cloned ? r.path.replace(/^\/home\/[^/]+/, '~') : r.full_name}
            </span>
          </span>
        </span>

        <span className="hidden min-w-0 flex-col gap-0.5 lg:flex">
          {r.cloned ? (
            <>
              <span className="flex items-center gap-1.5 font-mono text-[11.5px]">
                <span className="truncate text-muted">{r.branch || '—'}</span>
                {r.ahead > 0 && <span className="text-ok">↑{r.ahead}</span>}
                {r.behind > 0 && <span className="text-warn">↓{r.behind}</span>}
                {r.dirty > 0 && <span className="text-bad">●{r.dirty}</span>}
                {r.has_upstream && r.ahead === 0 && r.behind === 0 && r.dirty === 0 && (
                  <span className="text-faint">clean</span>
                )}
                {!r.has_upstream && <span className="text-faint">no upstream</span>}
              </span>
              {r.error && (
                <span className="truncate text-[11px] text-bad" title={r.error}>
                  fetch: {r.error}
                </span>
              )}
            </>
          ) : (
            <span className="text-[11px] text-faint">not cloned</span>
          )}
        </span>

        <span className="hidden min-w-0 flex-col gap-0.5 lg:flex">
          {r.latest_release ? (
            <>
              <span className="truncate font-mono text-[11.5px] text-ink">{r.latest_release}</span>
              {r.update_available && (
                <span className="truncate font-mono text-[10.5px] text-warn">
                  local {r.local_tag || 'none'}
                </span>
              )}
            </>
          ) : r.local_tag ? (
            <span className="truncate font-mono text-[11.5px] text-muted">{r.local_tag}</span>
          ) : (
            <span className="text-[11px] text-faint">—</span>
          )}
        </span>

        <span className="hidden items-center gap-1.5 lg:flex">
          <CIStatus status={r.ci_status} cached={r.github_cached} />
        </span>

        <span className="hidden truncate text-[12px] text-muted lg:block">{r.language || '—'}</span>

        <span className="hidden font-mono text-[11px] text-faint lg:block">
          {r.pushed_at ? new Date(r.pushed_at).toLocaleDateString(undefined, { month: 'short', day: 'numeric' }) : '—'}
        </span>

        <span className="flex items-center justify-end gap-1 text-faint">
          <span className="hidden flex-wrap items-center justify-end gap-1 lg:hidden xl:flex">
            {r.update_available && <Badge tone="warn">update</Badge>}
          </span>
          <ChevronIcon />
        </span>
      </button>
    </li>
  )
}

function CIStatus({ status, cached }: { status: string; cached: boolean }) {
  if (!cached) return <span className="text-[11px] text-faint">—</span>
  const map: Record<string, { tone: 'ok' | 'bad' | 'warn' | 'muted'; label: string }> = {
    success: { tone: 'ok', label: 'passing' },
    failure: { tone: 'bad', label: 'failing' },
    pending: { tone: 'warn', label: 'pending' },
    none: { tone: 'muted', label: 'none' },
  }
  const s = map[status] ?? map.none
  return (
    <span className="flex items-center gap-1.5 text-[11.5px] text-muted">
      <Dot tone={s.tone} />
      {s.label}
    </span>
  )
}

function EmptyState({
  hasRepos,
  auth,
  scanDirs,
  onConnect,
  onSettings,
  onScan,
}: {
  hasRepos: boolean
  auth: boolean
  scanDirs: string[]
  onConnect: () => void
  onSettings: () => void
  onScan: () => void
}) {
  if (hasRepos) {
    return (
      <div className="flex flex-col items-center gap-2 px-4 py-10 text-center">
        <p className="text-[13px] text-ink">No repositories match these filters</p>
        <p className="text-[12px] text-muted">Adjust the search or reset the filter set.</p>
      </div>
    )
  }
  return (
    <div className="flex flex-col items-center gap-3 px-4 py-12 text-center">
      <LogoMark size={28} />
      <div>
        <p className="text-[14px] font-medium text-ink">No repositories yet</p>
        <p className="mt-1 max-w-[440px] text-[12px] text-muted">
          gitdrift scans {scanDirs.join(', ') || 'your local directories'} for .git folders. Connect GitHub to
          enrich clones with releases, CI status and private repos.
        </p>
      </div>
      <div className="flex items-center gap-2">
        {!auth && (
          <Button variant="primary" onClick={onConnect}>
            <GitHubIcon /> Connect GitHub
          </Button>
        )}
        <Button onClick={onSettings}>Change scan directories</Button>
        <Button variant="ghost" onClick={onScan}>
          Rescan now
        </Button>
      </div>
    </div>
  )
}

function LogoMark({ size = 18 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 18 18" fill="none" aria-hidden="true">
      <rect x="1" y="1" width="16" height="16" rx="3.5" stroke="var(--color-line-strong)" />
      <path d="M4.5 6h6.2M4.5 9h9M4.5 12h4.4" stroke="var(--color-accent)" strokeWidth="1.4" strokeLinecap="round" />
      <circle cx="12.5" cy="6" r="1.4" fill="var(--color-ok)" />
      <circle cx="10.4" cy="12" r="1.4" fill="var(--color-warn)" />
    </svg>
  )
}

function SyncIcon() {
  return (
    <svg width="12" height="12" viewBox="0 0 12 12" fill="none" aria-hidden="true">
      <path d="M10.2 5A4.2 4.2 0 0 0 3 3.2L2 4.2M1.8 7a4.2 4.2 0 0 0 7.2 1.8l1-1" stroke="currentColor" strokeWidth="1.2" strokeLinecap="round" />
      <path d="M2 1.8v2.4h2.4M10 10.2V7.8H7.6" stroke="currentColor" strokeWidth="1.2" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}

function FetchIcon() {
  return (
    <svg width="12" height="12" viewBox="0 0 12 12" fill="none" aria-hidden="true">
      <path d="M6 1.5v6.5M3.6 5.9 6 8.3l2.4-2.4M2 10.2h8" stroke="currentColor" strokeWidth="1.2" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}

function ScanIcon() {
  return (
    <svg width="12" height="12" viewBox="0 0 12 12" fill="none" aria-hidden="true">
      <path d="M2 4V2h2M8 2h2v2M10 8v2H8M4 10H2V8" stroke="currentColor" strokeWidth="1.2" strokeLinecap="round" strokeLinejoin="round" />
      <circle cx="6" cy="6" r="1.5" stroke="currentColor" strokeWidth="1.2" />
    </svg>
  )
}

function GearIcon() {
  return (
    <svg width="13" height="13" viewBox="0 0 14 14" fill="none" aria-hidden="true">
      <circle cx="7" cy="7" r="2.1" stroke="currentColor" strokeWidth="1.2" />
      <path d="M7 1.6v1.3M7 11.1v1.3M1.6 7h1.3M11.1 7h1.3M3.2 3.2l.9.9M9.9 9.9l.9.9M10.8 3.2l-.9.9M4.1 9.9l-.9.9" stroke="currentColor" strokeWidth="1.2" strokeLinecap="round" />
    </svg>
  )
}

function GitHubIcon() {
  return (
    <svg width="12" height="12" viewBox="0 0 12 12" fill="currentColor" aria-hidden="true">
      <path d="M6 .6a5.4 5.4 0 0 0-1.7 10.5c.3 0 .4-.1.4-.3v-.9c-1.5.3-1.8-.7-1.8-.7-.2-.6-.6-.7-.6-.7-.5-.3 0-.3 0-.3.6 0 .9.6.9.6.5.9 1.3.6 1.7.5 0-.4.2-.7.3-.8-1.2-.1-2.5-.6-2.5-2.7 0-.6.2-1.1.6-1.5-.1-.1-.3-.7.1-1.5 0 0 .4-.1 1.5.6a5 5 0 0 1 2.6 0c1-.7 1.5-.6 1.5-.6.4.8.2 1.4.1 1.5.4.4.5.9.5 1.5 0 2.1-1.3 2.6-2.5 2.7.2.2.4.5.4 1v1.5c0 .2.1.4.4.3A5.4 5.4 0 0 0 6 .6Z" />
    </svg>
  )
}

function LockIcon() {
  return (
    <svg width="10" height="10" viewBox="0 0 10 10" fill="none" className="text-faint" aria-label="Private" role="img">
      <rect x="2" y="4.5" width="6" height="4" rx="1" stroke="currentColor" />
      <path d="M3.3 4.5V3.2a1.7 1.7 0 0 1 3.4 0v1.3" stroke="currentColor" />
    </svg>
  )
}

function ChevronIcon() {
  return (
    <svg width="12" height="12" viewBox="0 0 12 12" fill="none" aria-hidden="true">
      <path d="M4.5 2.5 8 6l-3.5 3.5" stroke="currentColor" strokeWidth="1.3" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}

function SearchIcon({ className }: { className?: string }) {
  return (
    <svg width="12" height="12" viewBox="0 0 12 12" fill="none" className={className} aria-hidden="true">
      <circle cx="5.2" cy="5.2" r="3.4" stroke="currentColor" strokeWidth="1.3" />
      <path d="m8 8 2.5 2.5" stroke="currentColor" strokeWidth="1.3" strokeLinecap="round" />
    </svg>
  )
}
