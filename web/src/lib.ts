import type { RepoView } from './types'

export function needsAttention(r: RepoView): boolean {
  if (!r.cloned) return r.update_available
  return r.dirty > 0 || r.behind > 0 || !!r.error || (r.github_cached && r.ci_status === 'failure') || r.update_available
}

export function attentionCount(repos: RepoView[]): number {
  return repos.filter(needsAttention).length
}

export function updatesCount(repos: RepoView[]): number {
  return repos.filter((r) => r.behind > 0 || r.update_available).length
}

export function dirtyCount(repos: RepoView[]): number {
  return repos.filter((r) => r.cloned && r.dirty > 0).length
}

export function behindCount(repos: RepoView[]): number {
  return repos.filter((r) => r.cloned && r.behind > 0).length
}

export function ciFailCount(repos: RepoView[]): number {
  return repos.filter((r) => r.cloned && r.github_cached && r.ci_status === 'failure').length
}

export function cleanCount(repos: RepoView[]): number {
  return repos.filter(
    (r) => r.cloned && r.dirty === 0 && r.behind === 0 && r.ahead === 0 && r.has_upstream && !r.error,
  ).length
}

export function aheadCount(repos: RepoView[]): number {
  return repos.filter((r) => r.cloned && r.ahead > 0).length
}

export function noUpstreamCount(repos: RepoView[]): number {
  return repos.filter((r) => r.cloned && !r.has_upstream).length
}

export function relPath(p: string): string {
  return p.replace(/^\/home\/[^/]+/, '~')
}

export function upstreamLabel(r: RepoView): string {
  const branch = r.branch || 'branch'
  return r.has_upstream ? `origin/${branch}` : `origin/${r.default_branch || 'main'}`
}

export function canPull(r: RepoView): boolean {
  return r.cloned && r.dirty === 0 && r.behind > 0 && r.branch !== 'HEAD' && !!r.branch
}

export function pullBlockedReason(r: RepoView): string {
  if (!r.cloned) return 'Not cloned locally'
  if (r.dirty > 0) return `Commit or stash ${r.dirty} local ${r.dirty === 1 ? 'change' : 'changes'} before pulling`
  if (r.branch === 'HEAD' || !r.branch) return 'Detached HEAD: check out a branch first'
  if (r.behind === 0) return 'Already up to date with upstream'
  return ''
}

export function ciLabel(status: string, cached: boolean): { label: string; tone: 'ok' | 'bad' | 'warn' | 'neutral' } {
  if (!cached) return { label: 'CI unknown', tone: 'neutral' }
  switch (status) {
    case 'success':
      return { label: 'CI passing', tone: 'ok' }
    case 'failure':
      return { label: 'CI failing', tone: 'bad' }
    case 'pending':
      return { label: 'CI pending', tone: 'warn' }
    default:
      return { label: 'No CI', tone: 'neutral' }
  }
}

export function greeting(): string {
  const h = new Date().getHours()
  if (h < 5) return 'Late night'
  if (h < 12) return 'Good morning'
  if (h < 17) return 'Good afternoon'
  return 'Good evening'
}

export function plural(n: number, one: string, many?: string): string {
  return `${n} ${n === 1 ? one : (many ?? one + 's')}`
}

export function issueSummary(r: RepoView): string[] {
  const parts: string[] = []
  if (r.dirty > 0) parts.push(`${plural(r.dirty, 'uncommitted change')}`)
  if (r.behind > 0) parts.push(`${r.behind} behind ${upstreamLabel(r)}`)
  if (r.ahead > 0) parts.push(`${r.ahead} ahead`)
  if (r.github_cached && r.ci_status === 'failure') parts.push('CI failing')
  if (r.error) parts.push('last fetch failed')
  if (r.latest_release && r.local_tag !== r.latest_release && r.cloned) {
    parts.push(`release ${r.latest_release} (local ${r.local_tag || 'untagged'})`)
  }
  return parts
}

export type BadgeTone = 'neutral' | 'ok' | 'warn' | 'bad' | 'accent'

export function presenceLabel(r: RepoView): string {
  if (!r.cloned) return 'GITHUB ONLY'
  return r.github_cached ? 'LOCAL + GH' : 'LOCAL ONLY'
}

export function presenceTone(r: RepoView): BadgeTone {
  if (!r.cloned) return 'accent'
  return r.github_cached ? 'ok' : 'neutral'
}

export function ownershipLabel(r: RepoView): string {
  if (r.ownership === 'yours') return 'YOURS'
  if (r.ownership === 'fork') return 'FORK'
  return 'CLONE'
}

export function ownershipTone(r: RepoView): BadgeTone {
  if (r.ownership === 'yours') return 'accent'
  if (r.ownership === 'fork') return 'warn'
  return 'neutral'
}

export function syncBadges(r: RepoView): Array<{ label: string; tone: BadgeTone }> {
  if (!r.cloned) return []
  const out: Array<{ label: string; tone: BadgeTone }> = []
  if (r.dirty > 0) {
    out.push({ label: `Dirty (${plural(r.dirty, 'file')})`, tone: 'warn' })
  }
  if (r.ahead > 0 && r.behind > 0) {
    out.push({ label: '↕ Diverged', tone: 'bad' })
  } else if (r.behind > 0) {
    out.push({ label: `↓ ${r.behind} behind ${upstreamLabel(r)}`, tone: 'warn' })
  } else if (r.ahead > 0) {
    out.push({ label: `↑ ${r.ahead} ahead`, tone: 'accent' })
  }
  if (out.length === 0) {
    if (r.has_upstream) out.push({ label: 'Synced', tone: 'ok' })
    else out.push({ label: 'No upstream', tone: 'neutral' })
  }
  if (r.error) out.push({ label: 'Fetch failed', tone: 'bad' })
  return out
}

export function canPush(r: RepoView): boolean {
  return r.cloned && (r.ownership === 'yours' || r.ownership === 'fork') && r.ahead > 0 && !!r.branch && r.branch !== 'HEAD'
}

export function formatBytes(n: number): string {
  if (!n || n <= 0) return ''
  const units = ['B', 'KB', 'MB', 'GB']
  let v = n
  let i = 0
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${v >= 10 || i === 0 ? v.toFixed(0) : v.toFixed(1)} ${units[i]}`
}
