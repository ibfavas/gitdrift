import { useMemo } from 'react'
import type { Activity, RepoView } from './types'
import type { PullOutcome } from './AttentionList'
import { AttentionList, attentionRepos } from './AttentionList'
import {
  aheadCount,
  attentionCount,
  behindCount,
  ciFailCount,
  cleanCount,
  dirtyCount,
  noUpstreamCount,
  updatesCount,
} from './lib'
import { Button, Card, SectionHead, Pill, clockTime, cx, relativeTime } from './ui'
import { IconAlert, IconChevron, IconUpdates } from './icons'

export default function DashboardView({
  repos,
  activity,
  onOpenDrawer,
  onPull,
  onPush,
  onStash,
  onClone,
  onGo,
}: {
  repos: RepoView[]
  activity: Activity[]
  onOpenDrawer: (repo: RepoView, tab: 'diff' | 'rebuild', autoRun?: boolean) => void
  onPull: (repo: RepoView) => Promise<PullOutcome>
  onPush: (repo: RepoView) => Promise<PullOutcome>
  onStash: (repo: RepoView, action: 'push' | 'pop') => Promise<PullOutcome>
  onClone: (repo: RepoView) => Promise<PullOutcome>
  onGo: (view: 'attention' | 'activity' | 'repos', tab?: 'all' | 'updates') => void
}) {
  const cloned = repos.filter((r) => r.cloned)
  const attn = attentionCount(repos)
  const updates = updatesCount(repos)
  const dirty = dirtyCount(repos)
  const behind = behindCount(repos)
  const ciFail = ciFailCount(repos)
  const attentionList = useMemo(() => attentionRepos(repos), [repos])

  return (
    <div className="space-y-5">
      <div className="grid grid-cols-2 gap-3 xl:grid-cols-4">
        <KpiCard
          label="Tracked repos"
          value={repos.length}
          sub={`${cloned.length} local ${cloned.length === 1 ? 'clone' : 'clones'}`}
          tone="neutral"
          onClick={() => onGo('repos', 'all')}
        />
        <KpiCard
          label="Needs attention"
          value={attn}
          sub={
            [dirty > 0 ? `${dirty} dirty` : '', behind > 0 ? `${behind} behind` : '', ciFail > 0 ? `${ciFail} CI failing` : '']
              .filter(Boolean)
              .join(', ') || 'All clear'
          }
          tone="warn"
          onClick={() => onGo('attention')}
        />
        <KpiCard
          label="Updates available"
          value={updates}
          sub={`${behind} behind upstream · ${repos.filter((r) => r.update_available).length} new releases`}
          tone="accent"
          onClick={() => onGo('repos', 'updates')}
        />
        <KpiCard
          label="Dirty trees"
          value={dirty}
          sub={dirty > 0 ? 'Uncommitted local changes' : 'No local changes'}
          tone="bad"
          onClick={() => onGo('repos', 'all')}
        />
      </div>

      <div className="grid grid-cols-1 gap-4 xl:grid-cols-[minmax(0,1.55fr)_minmax(0,1fr)]">
        <Card padded={false} className="min-w-0">
          <div className="px-4 pt-3.5">
            <SectionHead
              title="Needs attention"
              count={attn}
              action={
                attn > 0 ? (
                  <Button size="sm" variant="ghost" onClick={() => onGo('attention')}>
                    View all <IconChevron width={11} height={11} />
                  </Button>
                ) : undefined
              }
            />
          </div>
          <div className="px-4 pb-3.5">
            <AttentionList
              repos={attentionList.slice(0, 5)}
              onOpenDrawer={onOpenDrawer}
              onPull={onPull}
              onPush={onPush}
              onStash={onStash}
              onClone={onClone}
            />
          </div>
        </Card>

        <div className="space-y-4">
          <Card>
            <SectionHead title="Repo health" count={`${cloned.length} local`} />
            <HealthBars repos={repos} />
          </Card>

          <Card>
            <SectionHead
              title="Recent activity"
              action={
                activity.length > 0 ? (
                  <Button size="sm" variant="ghost" onClick={() => onGo('activity')}>
                    All activity <IconChevron width={11} height={11} />
                  </Button>
                ) : undefined
              }
            />
            {activity.length === 0 ? (
              <p className="py-2 text-[12.5px] text-faint">No actions recorded yet.</p>
            ) : (
              <ul className="space-y-2">
                {activity.slice(0, 6).map((a) => (
                  <ActivityRow key={a.id} item={a} compact />
                ))}
              </ul>
            )}
          </Card>
        </div>
      </div>

    </div>
  )
}

function KpiCard({
  label,
  value,
  sub,
  tone,
  onClick,
}: {
  label: string
  value: number
  sub: string
  tone: 'neutral' | 'warn' | 'accent' | 'bad'
  onClick: () => void
}) {
  const underline: Record<string, string> = {
    neutral: 'bg-line-strong',
    warn: 'bg-warn',
    accent: 'bg-accent',
    bad: 'bg-bad',
  }
  const valueColor: Record<string, string> = {
    neutral: 'text-ink',
    warn: value > 0 ? 'text-warn' : 'text-ink',
    accent: value > 0 ? 'text-accent' : 'text-ink',
    bad: value > 0 ? 'text-bad' : 'text-ink',
  }
  return (
    <button
      type="button"
      onClick={onClick}
      className="group overflow-hidden rounded-[10px] border border-line bg-panel text-left transition-colors hover:border-line-strong hover:bg-raised"
    >
      <div className="px-4 py-3.5">
        <div className="flex items-center justify-between gap-2">
          <span className="text-[13px] font-medium text-muted">{label}</span>
          {tone === 'warn' && value > 0 ? (
            <IconAlert width={13} height={13} className="text-warn" />
          ) : tone === 'accent' && value > 0 ? (
            <IconUpdates width={13} height={13} className="text-accent" />
          ) : null}
        </div>
        <div className={cx('mt-1 font-mono text-[28px] font-semibold leading-none tracking-[-0.02em]', valueColor[tone])}>
          {value}
        </div>
        <div className="mt-1.5 truncate text-[12px] text-faint" title={sub}>
          {sub}
        </div>
      </div>
      <div className={cx('h-[3px] w-full', underline[tone], value === 0 && 'opacity-30')} />
    </button>
  )
}

function HealthBars({ repos }: { repos: RepoView[] }) {
  const cloned = repos.filter((r) => r.cloned).length || 1
  const rows: Array<{ label: string; n: number; color: string }> = [
    { label: 'Clean and synced', n: cleanCount(repos), color: 'bg-ok' },
    { label: 'Ahead of upstream', n: aheadCount(repos), color: 'bg-accent' },
    { label: 'Behind upstream', n: behindCount(repos), color: 'bg-warn' },
    { label: 'Dirty working trees', n: dirtyCount(repos), color: 'bg-bad' },
    { label: 'No upstream', n: noUpstreamCount(repos), color: 'bg-line-strong' },
    { label: 'Failing CI', n: ciFailCount(repos), color: 'bg-bad' },
  ]
  return (
    <div className="space-y-2">
      {rows.map((row) => (
        <div key={row.label} className="grid grid-cols-[minmax(0,1fr)_34px] items-center gap-2">
          <div className="min-w-0">
            <div className="flex items-center justify-between gap-2 text-[12.5px]">
              <span className="truncate text-muted">{row.label}</span>
            </div>
            <div className="mt-1 h-[5px] overflow-hidden rounded-full bg-raised">
              <div
                className={cx('h-full rounded-full', row.color)}
                style={{ width: `${Math.min(100, Math.round((row.n / cloned) * 100))}%` }}
              />
            </div>
          </div>
          <span className="text-right font-mono text-[12.5px] text-ink">{row.n}</span>
        </div>
      ))}
    </div>
  )
}

export function ActivityRow({ item, compact }: { item: Activity; compact?: boolean }) {
  const kindTone: Record<string, 'neutral' | 'accent' | 'ok'> = {
    pull: 'accent',
    push: 'accent',
    clone: 'accent',
    fetch: 'neutral',
    sync: 'neutral',
    rebuild: 'neutral',
    stash: 'neutral',
    scan: 'neutral',
  }
  return (
    <li className="flex items-start gap-2.5">
      <Pill tone={item.ok ? (kindTone[item.kind] ?? 'neutral') : 'bad'}>{item.kind}</Pill>
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-baseline gap-x-2">
          {item.repo && <span className="truncate text-[13px] font-medium text-ink">{item.repo}</span>}
          <span className={cx('text-[12px]', item.ok ? 'text-muted' : 'text-bad')}>{item.message}</span>
        </div>
        {!compact && (
          <span className="mt-0.5 block text-[11px] text-faint" title={clockTime(item.created_at)}>
            {clockTime(item.created_at)} · {relativeTime(item.created_at)}
          </span>
        )}
      </div>
      {compact && (
        <span className="shrink-0 text-[11.5px] text-faint" title={clockTime(item.created_at)}>
          {relativeTime(item.created_at)}
        </span>
      )}
    </li>
  )
}
