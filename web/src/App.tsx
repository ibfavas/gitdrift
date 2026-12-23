import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api, ApiError } from './api'
import type { Activity, DrawerTab, RepoView, RepoTab, StatePayload, View } from './types'
import { attentionCount, behindCount, ciFailCount, dirtyCount, greeting, plural, updatesCount } from './lib'
import {
  IconActivity,
  IconAlert,
  IconChevron,
  IconClose,
  IconDashboard,
  IconFetch,
  IconGitHub,
  IconMenu,
  IconMine,
  IconMoon,
  IconPull,
  IconRepo,
  IconSettings,
  IconSun,
  IconSync,
  IconTool,
  IconUpdates,
  IconCopy,
  IconCheck,
} from './icons'
import { Button, Card, Pill, SectionHead, Spinner, cx, relativeTime } from './ui'
import { safeUrl } from './lib'
import DashboardView, { ActivityRow } from './DashboardView'
import { AttentionList, attentionRepos, type PullOutcome } from './AttentionList'
import ReposView from './ReposView'
import RepoDrawer from './RepoDrawer'
import SettingsView from './SettingsView'
import AuthModal from './AuthModal'
import ActionConfirm, { type ConfirmActionKind } from './ActionConfirm'

type DrawerState = { repoId: string; tab: DrawerTab } | null
type PendingAction = { kind: ConfirmActionKind; repo: RepoView; resolve: (r: PullOutcome) => void }

const THEME_KEY = 'gitdrift-theme'
const UPDATE_CMD = 'curl -fsSL https://raw.githubusercontent.com/ibfavas/gitdrift/main/install.sh | bash'

export default function App() {
  const [state, setState] = useState<StatePayload | null>(null)
  const [loadError, setLoadError] = useState('')
  const [errorBanner, setErrorBanner] = useState('')
  const [toast, setToast] = useState<string | null>(null)
  const [copiedUpdate, setCopiedUpdate] = useState(false)
  const [busy, setBusy] = useState('')
  const [view, setView] = useState<View>('dashboard')
  const [repoTab, setRepoTab] = useState<RepoTab>('all')
  const [drawer, setDrawer] = useState<DrawerState>(null)
  const [showAuth, setShowAuth] = useState(false)
  const [pendingAction, setPendingAction] = useState<PendingAction | null>(null)
  const [actionBusy, setActionBusy] = useState(false)
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const [theme, setTheme] = useState<'light' | 'dark'>(() => {
    try {
      return localStorage.getItem(THEME_KEY) === 'dark' ? 'dark' : 'light'
    } catch {
      return 'light'
    }
  })
  const busyRef = useRef(false)
  const loadingRef = useRef(false)
  const toastTimer = useRef<number | null>(null)

  const showToast = useCallback((text: string) => {
    setToast(text)
    if (toastTimer.current !== null) window.clearTimeout(toastTimer.current)
    toastTimer.current = window.setTimeout(() => setToast(null), 3500)
  }, [])

  useEffect(() => {
    return () => {
      if (toastTimer.current !== null) window.clearTimeout(toastTimer.current)
    }
  }, [])

  useEffect(() => {
    document.documentElement.classList.toggle('dark', theme === 'dark')
    try {
      localStorage.setItem(THEME_KEY, theme)
    } catch {
      /* storage unavailable */
    }
  }, [theme])

  const load = useCallback(async () => {
    if (loadingRef.current) return
    loadingRef.current = true
    try {
      const next = await api.state()
      setState(next)
      setLoadError('')
    } catch (e) {
      setLoadError(e instanceof Error ? e.message : 'Failed to load state')
    } finally {
      loadingRef.current = false
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const pollMs = Math.max(5, state?.poll_interval || 15) * 1000
  useEffect(() => {
    const t = window.setInterval(() => {
      if (!busyRef.current && !showAuth) void load()
    }, pollMs)
    return () => window.clearInterval(t)
  }, [pollMs, load, showAuth])

  const anyJob = !!state && (state.jobs.scanning || state.jobs.syncing || state.jobs.fetching)
  useEffect(() => {
    if (!anyJob) return
    const t = window.setInterval(() => void load(), 2000)
    return () => window.clearInterval(t)
  }, [anyJob, load])

  const notify = useCallback(
    (tone: 'ok' | 'error', text: string) => {
      if (tone === 'error') setErrorBanner(text)
      else showToast(text)
    },
    [showToast],
  )

  const run = useCallback(
    async (label: string, fn: () => Promise<unknown>, done?: string) => {
      busyRef.current = true
      setBusy(label)
      setErrorBanner('')
      try {
        await fn()
        if (done) showToast(done)
      } catch (e) {
        setErrorBanner(e instanceof Error ? e.message : `${label} failed`)
      } finally {
        busyRef.current = false
        setBusy('')
        await load()
      }
    },
    [load, showToast],
  )

  const fetchAll = () => void run('Fetching all', api.fetch, 'Fetched every local repository')
  const syncGitHub = () => void run('Syncing GitHub', api.sync, 'GitHub cache refreshed')
  const scanPromise = useCallback(async () => {
    await run('Scanning', api.scan, 'Local clones rescanned')
  }, [run])

  const pullAllClean = async () => {
    busyRef.current = true
    setBusy('Pulling clean')
    setErrorBanner('')
    try {
      const s = await api.pullAll()
      const skipped = s.skipped_dirty.length + s.skipped_diverged.length + s.skipped_no_upstream.length
      let text = `${s.pulled.length} pulled, ${s.up_to_date.length} up to date, ${skipped} skipped`
      if (s.failed.length > 0) {
        text += `, ${s.failed.length} failed (${s.failed.map((f) => f.name).join(', ')})`
        setErrorBanner(`Pull clean: ${text}`)
      } else {
        showToast(`Pull clean: ${text}`)
      }
    } catch (e) {
      setErrorBanner(e instanceof Error ? e.message : 'Pull clean failed')
    } finally {
      busyRef.current = false
      setBusy('')
      await load()
    }
  }

  const outcome = useCallback(
    async (fn: () => Promise<unknown>): Promise<PullOutcome> => {
      try {
        await fn()
        await load()
        return { ok: true }
      } catch (e) {
        const err = e as ApiError
        await load()
        return {
          ok: false,
          message: err instanceof Error ? err.message : 'Action failed',
          dirtyFiles: err instanceof ApiError ? (err.data?.dirty_files ?? []) : [],
        }
      }
    },
    [load],
  )

  const pullRepo = useCallback((repo: RepoView) => outcome(() => api.pull(repo.id)), [outcome])
  const cloneRepo = useCallback((repo: RepoView) => outcome(() => api.clone(repo.id)), [outcome])
  const requestConfirm = useCallback(
    (kind: ConfirmActionKind, repo: RepoView) =>
      new Promise<PullOutcome>((resolve) => {
        setPendingAction({ kind, repo, resolve })
      }),
    [],
  )
  const pushRepo = useCallback((repo: RepoView) => requestConfirm('push', repo), [requestConfirm])
  const stashRepo = useCallback(
    (repo: RepoView, action: 'push' | 'pop') => requestConfirm(action === 'pop' ? 'pop' : 'stash', repo),
    [requestConfirm],
  )

  const cancelPending = useCallback(() => {
    const pending = pendingAction
    if (!pending) return
    pending.resolve({ ok: false, cancelled: true, message: '', dirtyFiles: [] })
    setPendingAction(null)
  }, [pendingAction])

  const confirmPending = useCallback(
    async (stashMessage: string) => {
      const pending = pendingAction
      if (!pending || actionBusy) return
      setActionBusy(true)
      try {
        const res =
          pending.kind === 'push'
            ? await outcome(() => api.push(pending.repo.id))
            : await outcome(() =>
                api.stash(pending.repo.id, pending.kind === 'pop' ? 'pop' : 'push', stashMessage),
              )
        pending.resolve(res)
        setPendingAction(null)
      } finally {
        setActionBusy(false)
      }
    },
    [pendingAction, actionBusy, outcome],
  )

  const pinRepo = useCallback(
    async (repo: RepoView) => {
      try {
        await api.pin(repo.id, !repo.pinned)
        await load()
      } catch (e) {
        notify('error', e instanceof Error ? e.message : 'Could not update pin')
      }
    },
    [load, notify],
  )

  const openDrawer = useCallback((repo: RepoView, tab: DrawerTab) => {
    setDrawer({ repoId: repo.id, tab })
    setSidebarOpen(false)
  }, [])

  const repos = state?.repos ?? []
  const auth = state?.auth
  const jobs = state?.jobs

  const counts = useMemo(
    () => ({
      all: repos.length,
      yours: repos.filter((r) => r.ownership === 'yours').length,
      forks: repos.filter((r) => r.ownership === 'fork').length,
      tools: repos.filter((r) => r.cloned && r.ownership === 'clone').length,
      local: repos.filter((r) => r.presence === 'local_only').length,
      github: repos.filter((r) => r.presence === 'github_only').length,
      updates: updatesCount(repos),
      attention: attentionCount(repos),
    }),
    [repos],
  )

  useEffect(() => {
    let title = 'GitDrift | Dashboard'
    if (view === 'attention') {
      title = `GitDrift | Needs Attention${counts.attention > 0 ? ` (${counts.attention})` : ''}`
    } else if (view === 'activity') {
      title = 'GitDrift | Activity'
    } else if (view === 'repos') {
      title = 'GitDrift | Repositories'
    } else if (view === 'settings') {
      title = 'GitDrift | Settings'
    }
    document.title = title
  }, [view, counts.attention])

  const drawerRepo = useMemo(
    () => (drawer ? (repos.find((r) => r.id === drawer.repoId) ?? null) : null),
    [drawer, repos],
  )

  const go = (v: View, tab?: RepoTab) => {
    setView(v)
    if (tab) setRepoTab(tab)
    setSidebarOpen(false)
  }

  const reposForTab = useMemo(() => {
    switch (repoTab) {
      case 'yours':
        return repos.filter((r) => r.ownership === 'yours')
      case 'forks':
        return repos.filter((r) => r.ownership === 'fork')
      case 'tools':
        return repos.filter((r) => r.cloned && r.ownership === 'clone')
      case 'local':
        return repos.filter((r) => r.presence === 'local_only')
      case 'github':
        return repos.filter((r) => r.presence === 'github_only')
      case 'updates':
        return repos.filter((r) => r.behind > 0 || r.update_available)
      default:
        return repos
    }
  }, [repos, repoTab])

  const repoTitle: Record<RepoTab, string> = {
    all: 'All repos',
    yours: 'Yours',
    forks: 'Forks',
    tools: 'Cloned tools',
    local: 'Local only',
    github: 'GitHub only',
    updates: 'Updates available',
  }
  const repoSubtitle: Record<RepoTab, string> = {
    all: 'All synced and local repositories',
    yours: 'Owned by you',
    forks: 'Your forks',
    tools: 'Cloned third-party repos',
    local: 'Local clones without a GitHub match',
    github: 'Not cloned yet',
    updates: 'Behind upstream or newer release',
  }

  const title =
    view === 'dashboard'
      ? greeting()
      : view === 'attention'
        ? 'Needs attention'
        : view === 'activity'
          ? 'Activity'
          : view === 'settings'
            ? 'Settings'
            : repoTitle[repoTab]

  const subtitle =
    view === 'dashboard'
      ? `${plural(counts.all, 'repo')} · ${plural(repos.filter((r) => r.cloned).length, 'local')}${counts.attention > 0 ? ` · ${counts.attention} need attention` : ''}`
      : view === 'attention'
        ? plural(counts.attention, 'repo') + ' flagged'
        : view === 'activity'
          ? 'Last 200 actions'
          : view === 'settings'
            ? 'Paths, polling, GitHub'
            : repoSubtitle[repoTab]

  const syncing = busy === 'Syncing GitHub' || !!jobs?.syncing
  const fetching = busy === 'Fetching all' || !!jobs?.fetching
  const scanning = busy === 'Scanning' || !!jobs?.scanning
  const pullingClean = busy === 'Pulling clean'

  const navItems: Array<{
    section: string
    items: Array<{ key: string; label: string; icon: React.ReactNode; count?: number; active: boolean; onClick: () => void }>
  }> = [
    {
      section: 'Overview',
      items: [
        { key: 'dashboard', label: 'Dashboard', icon: <IconDashboard />, active: view === 'dashboard', onClick: () => go('dashboard') },
        {
          key: 'attention',
          label: 'Needs Attention',
          icon: <IconAlert />,
          count: counts.attention,
          active: view === 'attention',
          onClick: () => go('attention'),
        },
        { key: 'activity', label: 'Activity', icon: <IconActivity />, active: view === 'activity', onClick: () => go('activity') },
      ],
    },
    {
      section: 'Repositories',
      items: [
        { key: 'all', label: 'All', icon: <IconRepo />, count: counts.all, active: view === 'repos' && repoTab === 'all', onClick: () => go('repos', 'all') },
        { key: 'yours', label: 'Yours', icon: <IconMine />, count: counts.yours, active: view === 'repos' && repoTab === 'yours', onClick: () => go('repos', 'yours') },
        { key: 'forks', label: 'Forks', icon: <IconBranchNav />, count: counts.forks, active: view === 'repos' && repoTab === 'forks', onClick: () => go('repos', 'forks') },
        { key: 'tools', label: 'Cloned Tools', icon: <IconTool />, count: counts.tools, active: view === 'repos' && repoTab === 'tools', onClick: () => go('repos', 'tools') },
        { key: 'local', label: 'Local Only', icon: <IconRepo />, count: counts.local, active: view === 'repos' && repoTab === 'local', onClick: () => go('repos', 'local') },
        { key: 'github', label: 'GitHub Only', icon: <IconGitHub />, count: counts.github, active: view === 'repos' && repoTab === 'github', onClick: () => go('repos', 'github') },
        {
          key: 'updates',
          label: 'Updates Available',
          icon: <IconUpdates />,
          count: counts.updates,
          active: view === 'repos' && repoTab === 'updates',
          onClick: () => go('repos', 'updates'),
        },
      ],
    },
    {
      section: 'System',
      items: [{ key: 'settings', label: 'Settings', icon: <IconSettings />, active: view === 'settings', onClick: () => go('settings') }],
    },
  ]

  const sidebar = (
    <div className="flex h-full flex-col">
      <div className="flex h-14 items-center justify-between border-b border-line px-4">
        <button type="button" onClick={() => go('dashboard')} className="flex items-center gap-2.5 text-left">
          <span className="brand-logo-tile flex size-8 shrink-0 items-center justify-center rounded-[7px]">
            <img src="/gitdrift.svg" alt="" width={26} height={26} className="size-[26px]" />
          </span>
          <span className="text-[15.5px] font-semibold tracking-[-0.02em]">GitDrift</span>
        </button>
        <button
          type="button"
          onClick={() => setSidebarOpen(false)}
          aria-label="Close navigation"
          className="flex size-7 items-center justify-center rounded-[6px] text-muted hover:bg-hover lg:hidden"
        >
          <IconClose />
        </button>
      </div>

      <nav className="flex-1 overflow-y-auto px-2.5 py-3" aria-label="Main navigation">
        {navItems.map((group) => (
          <div key={group.section} className="mb-4 last:mb-0">
            <div className="px-2 pb-1.5 text-[11px] font-medium text-faint">{group.section}</div>
            <ul className="space-y-0.5">
              {group.items.map((item) => (
                <li key={item.key}>
                  <button
                    type="button"
                    onClick={item.onClick}
                    aria-current={item.active ? 'page' : undefined}
                    className={cx(
                      'flex h-9 w-full items-center gap-2.5 rounded-[6px] px-2 text-left text-[13.5px] transition-colors duration-150 ease-out',
                      item.active ? 'bg-accent-soft font-medium text-ink' : 'text-muted hover:bg-hover hover:text-ink',
                    )}
                  >
                    <span className={cx('shrink-0', item.active ? 'text-accent' : 'text-faint')}>{item.icon}</span>
                    <span className="min-w-0 flex-1 truncate">{item.label}</span>
                    {item.count !== undefined && (
                      <span
                        className={cx(
                          'rounded-[5px] px-1.5 py-0.5 font-mono text-[10.5px] leading-none',
                          item.active ? 'bg-panel text-ink' : 'text-faint',
                          item.key === 'attention' && (item.count ?? 0) > 0 && 'bg-warn-soft text-warn',
                          item.key === 'updates' && (item.count ?? 0) > 0 && 'bg-accent-soft text-accent',
                        )}
                      >
                        {item.count}
                      </span>
                    )}
                  </button>
                </li>
              ))}
            </ul>
          </div>
        ))}
      </nav>

      <div className="border-t border-line px-3 py-3">
        {state?.update?.update_available && (
          <UpdateCard
            latest={state.update.latest_version}
            releaseUrl={state.update.release_url}
            copied={copiedUpdate}
            onCopy={async () => {
              try {
                await navigator.clipboard.writeText(UPDATE_CMD)
                setCopiedUpdate(true)
                window.setTimeout(() => setCopiedUpdate(false), 1500)
              } catch {
                /* clipboard unavailable */
              }
            }}
          />
        )}
        {auth?.authenticated ? (
          <button
            type="button"
            onClick={() => setShowAuth(true)}
            className="flex w-full items-center gap-2.5 rounded-[6px] px-1.5 py-1.5 text-left hover:bg-hover"
            title={auth.source === 'pat' ? 'Connected with GITHUB_TOKEN' : 'Connected with GitHub OAuth'}
          >
            {auth.avatar_url ? (
              <img src={safeUrl(auth.avatar_url)} alt="" className="size-7 rounded-full border border-line-strong" />
            ) : (
              <span className="flex size-7 items-center justify-center rounded-full border border-line-strong bg-raised font-mono text-[11px]">
                {(auth.login || 'gh').slice(0, 2)}
              </span>
            )}
            <span className="min-w-0 flex-1">
              <span className="block truncate font-mono text-[11.5px] text-ink">{auth.login || 'Connected'}</span>
              <span className="block truncate text-[10.5px] text-faint">
                {auth.source === 'pat' ? 'Personal token' : 'GitHub OAuth'}
              </span>
            </span>
            <Pill tone="ok">Live</Pill>
          </button>
        ) : (
          <Button variant="default" size="sm" className="w-full" onClick={() => setShowAuth(true)}>
            <IconGitHub /> Connect GitHub
          </Button>
        )}

        <div className="mt-2 flex items-center justify-between gap-2">
          <button
            type="button"
            onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')}
            className="flex h-7 shrink-0 items-center gap-1.5 whitespace-nowrap rounded-[6px] px-1.5 text-[11.5px] text-muted hover:bg-hover hover:text-ink"
            aria-label={theme === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'}
          >
            {theme === 'dark' ? <IconSun width={12} height={12} /> : <IconMoon width={12} height={12} />}
            {theme === 'dark' ? 'Light mode' : 'Dark mode'}
          </button>
          <span className="shrink-0 whitespace-nowrap rounded-[5px] border border-line px-1.5 py-0.5 font-mono text-[10.5px] text-faint">
            gitdrift v{state?.update?.current_version || '0.1.2'}
          </span>
        </div>
      </div>
    </div>
  )

  return (
    <div className="flex h-screen overflow-hidden bg-bg text-ink">
      <aside className="hidden w-[232px] shrink-0 border-r border-line bg-sidebar lg:block">{sidebar}</aside>

      {sidebarOpen && (
        <div className="fixed inset-0 z-50 flex lg:hidden" role="dialog" aria-modal="true" aria-label="Navigation">
          <div className="absolute inset-0 bg-black/40" onMouseDown={() => setSidebarOpen(false)} />
          <aside className="relative h-full w-[248px] max-w-[82vw] border-r border-line-strong bg-sidebar shadow-xl">{sidebar}</aside>
        </div>
      )}

      <div className="flex min-w-0 flex-1 flex-col overflow-hidden">
        <header className="shrink-0 border-b border-line bg-bg/95 backdrop-blur">
          <div className="flex flex-wrap items-center justify-between gap-2 px-4 py-3 lg:px-6">
            <div className="flex min-w-0 items-center gap-2.5">
              <button
                type="button"
                onClick={() => setSidebarOpen(true)}
                aria-label="Open navigation"
                className="flex size-8 items-center justify-center rounded-[6px] border border-line-strong bg-panel text-muted hover:text-ink lg:hidden"
              >
                <IconMenu />
              </button>
              <div className="min-w-0">
                <h1 className="truncate text-[17px] font-semibold tracking-[-0.02em]">{title}</h1>
                <p className="hidden truncate text-[12px] text-muted sm:block">{subtitle}</p>
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              {jobs?.last_sync ? (
                <span
                  className="mr-1 hidden text-[11.5px] text-faint md:inline"
                  title={new Date(jobs.last_sync * 1000).toLocaleString()}
                >
                  Synced {relativeTime(jobs.last_sync)}
                </span>
              ) : null}
              <Button size="sm" disabled={!!busy} onClick={() => void pullAllClean()} title="Fast-forward every clean repo that is behind">
                {pullingClean ? <Spinner /> : <IconPull />}
                {pullingClean ? 'Pulling' : 'Pull clean'}
              </Button>
              <Button size="sm" disabled={!!busy || scanning} onClick={fetchAll} title="git fetch --quiet in every local repo">
                {fetching ? <Spinner /> : <IconFetch />}
                {fetching ? 'Fetching' : 'Fetch All'}
              </Button>
              <Button
                size="sm"
                variant="primary"
                disabled={!!busy || syncing || !auth?.authenticated}
                title={auth?.authenticated ? 'Sync repositories, releases, and CI from GitHub' : 'Connect GitHub to sync'}
                onClick={syncGitHub}
              >
                {syncing ? <Spinner /> : <IconSync />}
                {syncing ? 'Syncing' : 'Sync GitHub'}
              </Button>
            </div>
          </div>

          {(errorBanner || loadError) && (
            <div className="flex items-start justify-between gap-3 border-t border-bad/20 bg-bad-soft px-4 py-2 text-[12.5px] text-bad lg:px-6">
              <span className="min-w-0 flex-1 break-words">{loadError || errorBanner}</span>
              <button
                type="button"
                onClick={() => {
                  setErrorBanner('')
                  setLoadError('')
                }}
                className="shrink-0 text-[11.5px] underline underline-offset-2 opacity-80 hover:opacity-100"
              >
                Dismiss
              </button>
            </div>
          )}
        </header>

        <main className="flex-1 overflow-y-auto">
          <div className="mx-auto w-full max-w-[1360px] px-4 py-5 lg:px-6">
            {!state ? (
              <div className="flex items-center gap-2 py-10 text-[12.5px] text-muted">
                <Spinner /> Loading repositories
              </div>
            ) : view === 'dashboard' ? (
              <DashboardView
                repos={repos}
                activity={state.activity}
                onOpenDrawer={openDrawer}
                onPull={pullRepo}
                onPush={pushRepo}
                onStash={stashRepo}
                onClone={cloneRepo}
                onGo={(v, tab) => go(v === 'repos' ? 'repos' : v, tab as RepoTab | undefined)}
              />
            ) : view === 'attention' ? (
              <Card padded={false}>
                <div className="px-4 pt-3.5">
                  <SectionHead
                    title="Needs attention"
                    count={counts.attention}
                    subtitle={`${dirtyCount(repos)} dirty trees, ${behindCount(repos)} behind upstream, ${ciFailCount(repos)} CI failing, ${counts.github} GitHub only`}
                    action={
                      <Button size="sm" variant="ghost" onClick={() => go('repos', 'all')}>
                        All repos <IconChevron width={11} height={11} />
                      </Button>
                    }
                  />
                </div>
                <div className="px-4 pb-3.5">
                  <AttentionList
                    repos={attentionRepos(repos)}
                    onOpenDrawer={openDrawer}
                    onPull={pullRepo}
                    onPush={pushRepo}
                    onStash={stashRepo}
                    onClone={cloneRepo}
                  />
                </div>
              </Card>
            ) : view === 'activity' ? (
              <Card>
                <SectionHead title="Recorded actions" count={state.activity.length} subtitle="Newest first, kept to the last 200 entries." />
                {state.activity.length === 0 ? (
                  <p className="py-4 text-[12.5px] text-muted">No activity yet. Use Fetch All or Pull to record actions.</p>
                ) : (
                  <ul className="space-y-3">
                    {state.activity.map((a: Activity) => (
                      <ActivityRow key={a.id} item={a} />
                    ))}
                  </ul>
                )}
              </Card>
            ) : view === 'settings' ? (
              <SettingsView
                scanDirs={state.scan_dirs}
                pollInterval={state.poll_interval}
                auth={auth}
                onOpenAuth={() => setShowAuth(true)}
                onScan={scanPromise}
                onChanged={load}
                onNotify={notify}
              />
            ) : (
              <ReposView
                repos={reposForTab}
                onOpenDrawer={openDrawer}
                onPull={pullRepo}
                onPush={pushRepo}
                onClone={cloneRepo}
                onPin={pinRepo}
                onNotify={notify}
              />
            )}
          </div>
        </main>
      </div>

      {drawer && drawerRepo && (
        <RepoDrawer
          repo={drawerRepo}
          initialTab={drawer.tab}
          onClose={() => setDrawer(null)}
          onChanged={load}
          onPull={pullRepo}
          onPush={pushRepo}
          onStash={stashRepo}
          onPin={pinRepo}
        />
      )}
      {pendingAction && (
        <ActionConfirm
          kind={pendingAction.kind}
          repo={pendingAction.repo}
          busy={actionBusy}
          onCancel={cancelPending}
          onConfirm={confirmPending}
        />
      )}
      {drawer && !drawerRepo && (
        <div className="fixed inset-0 z-40 flex justify-end bg-black/40" onMouseDown={() => setDrawer(null)}>
          <aside className="flex h-full w-[420px] max-w-full items-center justify-center border-l border-line-strong bg-panel">
            <span className="text-[12px] text-muted">Repository no longer available. Close to continue.</span>
          </aside>
        </div>
      )}

      {showAuth && <AuthModal auth={auth} onClose={() => setShowAuth(false)} onChanged={() => void load()} />}

      {toast && (
        <div
          role="status"
          aria-live="polite"
          className="gd-toast-in fixed bottom-4 right-4 z-[60] flex max-w-[360px] items-start gap-2 rounded-[8px] border border-line-strong bg-panel px-3.5 py-2.5 text-[12.5px] text-ink shadow-lg shadow-black/15"
        >
          <Pill tone="ok">done</Pill>
          <span className="min-w-0 flex-1 break-words">{toast}</span>
          <button
            type="button"
            onClick={() => setToast(null)}
            aria-label="Dismiss notification"
            className="shrink-0 text-muted hover:text-ink"
          >
            <IconClose width={12} height={12} />
          </button>
        </div>
      )}
    </div>
  )
}

function UpdateCard({
  latest,
  releaseUrl,
  copied,
  onCopy,
}: {
  latest: string
  releaseUrl: string
  copied: boolean
  onCopy: () => void
}) {
  const href = safeUrl(releaseUrl)
  return (
    <div className="mb-2 rounded-[8px] border border-accent/25 bg-accent-soft p-2">
      {href ? (
        <a
          href={href}
          target="_blank"
          rel="noopener noreferrer"
          className="block truncate text-[12px] font-semibold text-accent hover:underline"
        >
          Update available: {latest}
        </a>
      ) : (
        <span className="block truncate text-[12px] font-semibold text-accent">Update available: {latest}</span>
      )}
      <div className="mt-1.5 flex items-center gap-1">
        <code
          className="min-w-0 flex-1 truncate rounded-[4px] border border-accent/20 bg-panel px-1.5 py-1 font-mono text-[10px] text-muted"
          title={UPDATE_CMD}
        >
          {UPDATE_CMD}
        </code>
        <button
          type="button"
          onClick={onCopy}
          title="Copy update command"
          aria-label="Copy update command"
          className="flex size-6 shrink-0 items-center justify-center rounded-[4px] border border-accent/25 bg-panel text-accent hover:bg-hover"
        >
          {copied ? <IconCheck width={12} height={12} /> : <IconCopy width={12} height={12} />}
        </button>
      </div>
    </div>
  )
}

function IconBranchNav() {
  return (
    <svg width={14} height={14} viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth={1.4} strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <circle cx="4.2" cy="3.4" r="1.6" />
      <circle cx="4.2" cy="12.6" r="1.6" />
      <circle cx="11.8" cy="6" r="1.6" />
      <path d="M4.2 5v6" />
      <path d="M11.8 7.6c0 2.8-3.6 2.2-7.6 3.4" />
    </svg>
  )
}

