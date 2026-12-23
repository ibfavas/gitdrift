import { useEffect, useState, type ReactNode } from 'react'
import { api } from './api'
import type { PushPreview, RepoView, StashPreview, StatusFile } from './types'
import { Button, Field, Modal, Pill, Spinner, inputClass } from './ui'

export type ConfirmActionKind = 'push' | 'stash' | 'pop'

export function ConfirmDialog({
  title,
  confirmLabel,
  busy,
  confirmDisabled,
  onCancel,
  onConfirm,
  children,
  note,
}: {
  title: string
  confirmLabel: string
  busy: boolean
  confirmDisabled?: boolean
  onCancel: () => void
  onConfirm: () => void | Promise<void>
  children: ReactNode
  note?: ReactNode
}) {
  const close = () => {
    if (!busy) onCancel()
  }
  return (
    <Modal title={title} onClose={close} width="max-w-[500px]">
      <div className="space-y-3">
        <div className="space-y-3 text-[12.5px] text-ink">{children}</div>
        {note && (
          <p className="rounded-[6px] border border-line bg-raised px-3 py-2 text-[11.5px] leading-relaxed text-muted">
            {note}
          </p>
        )}
        <div className="flex items-center justify-end gap-2 border-t border-line pt-3">
          <Button size="sm" onClick={close} disabled={busy} autoFocus>
            Cancel
          </Button>
          <Button size="sm" variant="primary" onClick={() => void onConfirm()} disabled={busy || confirmDisabled}>
            {busy && <Spinner />}
            {confirmLabel}
          </Button>
        </div>
      </div>
    </Modal>
  )
}

function fileTone(status: string): 'ok' | 'warn' | 'bad' | 'accent' | 'neutral' {
  const c = status.slice(0, 2)
  if (c.includes('U')) return 'bad'
  if (c === '??' || c.includes('D')) return 'warn'
  if (c.includes('A')) return 'ok'
  if (c.includes('R')) return 'accent'
  return 'neutral'
}

function FileList({ files }: { files: StatusFile[] }) {
  if (files.length === 0) return <p className="text-[12px] text-faint">No changed files.</p>
  return (
    <ul className="max-h-[180px] overflow-y-auto rounded-[6px] border border-line bg-raised py-1 font-mono text-[11.5px]">
      {files.map((f) => (
        <li key={`${f.status}:${f.path}`} className="flex items-center gap-2 px-2 py-0.5">
          <Pill tone={fileTone(f.status)} mono className="h-[18px] px-1 text-[10.5px]">
            {f.status}
          </Pill>
          <span className="min-w-0 truncate text-ink" title={f.path}>
            {f.path}
          </span>
        </li>
      ))}
    </ul>
  )
}

function DetailRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-[104px_minmax(0,1fr)] items-start gap-3">
      <dt className="pt-0.5 text-[11.5px] font-medium text-muted">{label}</dt>
      <dd className="min-w-0 text-[12.5px] text-ink">{children}</dd>
    </div>
  )
}

export default function ActionConfirm({
  kind,
  repo,
  busy,
  onCancel,
  onConfirm,
}: {
  kind: ConfirmActionKind
  repo: RepoView
  busy: boolean
  onCancel: () => void
  onConfirm: (stashMessage: string) => void | Promise<void>
}) {
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [push, setPush] = useState<PushPreview | null>(null)
  const [stash, setStash] = useState<StashPreview | null>(null)
  const [message, setMessage] = useState('')
  const [reloadKey, setReloadKey] = useState(0)

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setError('')
    setPush(null)
    setStash(null)
    const load = kind === 'push' ? api.pushPreview(repo.id) : api.stashPreview(repo.id, kind === 'pop' ? 'pop' : 'push')
    void load
      .then((res) => {
        if (cancelled) return
        if (kind === 'push') setPush(res as PushPreview)
        else setStash(res as StashPreview)
      })
      .catch((e) => {
        if (cancelled) return
        setError(e instanceof Error ? e.message : 'Could not load action preview')
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [kind, repo.id, reloadKey])

  const title = kind === 'push' ? 'Push commits' : kind === 'stash' ? 'Stash changes' : 'Pop stash'
  const confirmLabel = kind === 'push' ? 'Confirm Push' : kind === 'stash' ? 'Stash Changes' : 'Pop Stash'

  const previewBody = () => {
    if (loading) {
      return (
        <div className="flex items-center gap-2 py-3 text-[12.5px] text-muted">
          <Spinner /> Loading preview…
        </div>
      )
    }
    if (error) {
      return (
        <div className="space-y-2">
          <div className="rounded-[6px] border border-bad/30 bg-bad-soft px-3 py-2 text-[12px] text-bad">{error}</div>
          <Button size="sm" onClick={() => setReloadKey((k) => k + 1)}>
            Retry
          </Button>
        </div>
      )
    }
    if (kind === 'push' && push) {
      const visLabel = push.visibility === 'private' ? 'Private' : push.visibility === 'public' ? 'Public' : 'Unknown'
      return (
        <>
          <dl className="space-y-1.5 rounded-[8px] border border-line bg-raised px-3 py-2.5">
            <DetailRow label="Target">
              <span className="font-mono break-all">{push.target}</span>
            </DetailRow>
            <DetailRow label="Branch">
              <span className="font-mono break-all">{push.branch}</span>
            </DetailRow>
            <DetailRow label="Visibility">
              <Pill tone={push.visibility === 'public' ? 'accent' : 'neutral'}>{visLabel}</Pill>
            </DetailRow>
            <DetailRow label="Ahead">
              <span>
                <span className="font-mono font-semibold">{push.ahead}</span>{' '}
                {push.new_branch
                  ? `commit${push.ahead === 1 ? '' : 's'} to publish`
                  : `commit${push.ahead === 1 ? '' : 's'} ahead of ${push.target}`}
              </span>
            </DetailRow>
          </dl>
          {push.new_branch && (
            <p className="text-[12px] text-muted">
              No upstream is set for this branch. GitDrift will run{' '}
              <span className="font-mono text-ink">git push -u origin refs/heads/{push.branch}:refs/heads/{push.branch}</span>.
            </p>
          )}
          <div>
            <div className="mb-1 flex items-center justify-between">
              <span className="text-[12px] font-medium text-muted">Commit summary</span>
              <span className="font-mono text-[11px] text-faint">
                {push.commits.length} of {push.ahead}
              </span>
            </div>
            {push.commits.length > 0 ? (
              <ul className="max-h-[190px] overflow-y-auto rounded-[6px] border border-line bg-raised py-1 font-mono text-[11.5px]">
                {push.commits.map((c, i) => (
                  <li key={`${i}:${c}`} className="truncate px-2 py-0.5 text-ink" title={c}>
                    {c}
                  </li>
                ))}
              </ul>
            ) : (
              <p className="text-[12px] text-faint">No commit summary available.</p>
            )}
            {push.ahead > push.commits.length && push.commits.length > 0 && (
              <p className="mt-1 text-[11.5px] text-faint">
                Showing the latest {push.commits.length} of {push.ahead} commits.
              </p>
            )}
          </div>
        </>
      )
    }
    if (kind === 'stash' && stash) {
      return (
        <>
          <div>
            <div className="mb-1.5 flex items-center justify-between">
              <span className="text-[12px] font-medium text-muted">Files to stash</span>
              <span className="font-mono text-[11px] text-faint">{stash.files.length}</span>
            </div>
            {stash.files.length > 0 ? (
              <FileList files={stash.files} />
            ) : (
              <p className="rounded-[6px] border border-line bg-raised px-3 py-2 text-[12px] text-muted">
                Working tree is clean; nothing to stash.
              </p>
            )}
          </div>
          <Field label="Stash message (optional)" hint="Defaults to “gitdrift stash”. Stashes tracked and untracked changes with git stash push --include-untracked.">
            <input
              value={message}
              onChange={(e) => setMessage(e.target.value)}
              maxLength={200}
              spellCheck={false}
              placeholder="gitdrift stash"
              aria-label="Stash message"
              className={inputClass}
            />
          </Field>
        </>
      )
    }
    if (kind === 'pop' && stash) {
      return (
        <>
          {stash.top ? (
            <dl className="space-y-1.5 rounded-[8px] border border-line bg-raised px-3 py-2.5">
              <DetailRow label="Top stash">
                <span className="font-mono">{stash.top.ref}</span>
              </DetailRow>
              <DetailRow label="Message">
                <span className="break-words">{stash.top.message || '(no message)'}</span>
              </DetailRow>
              <DetailRow label="Stash list">
                <span>
                  <span className="font-mono font-semibold">{stash.stash_count}</span>{' '}
                  {stash.stash_count === 1 ? 'entry' : 'entries'}
                </span>
              </DetailRow>
            </dl>
          ) : (
            <p className="rounded-[6px] border border-line bg-raised px-3 py-2 text-[12px] text-muted">
              No stash entries found.
            </p>
          )}
          <p className="text-[12px] text-muted">
            Applies <span className="font-mono text-ink">git stash pop</span> to the working tree. If applying the stash
            conflicts, Git keeps the stash entry and marks conflicts in your files; resolve them before continuing.
          </p>
        </>
      )
    }
    return null
  }

  const noPreview = loading || !!error || (kind === 'push' ? !push : !stash)
  const confirmDisabled =
    noPreview ||
    (kind === 'stash' && (stash?.files.length ?? 0) === 0) ||
    (kind === 'pop' && !stash?.top)

  const note =
    kind === 'push'
      ? 'Non-force push. GitDrift never runs --force or --force-with-lease.'
      : kind === 'stash'
        ? 'Stashing includes untracked files and clears the working tree.'
        : 'The newest stash entry is applied and removed only when pop succeeds cleanly.'

  return (
    <ConfirmDialog
      title={title}
      confirmLabel={confirmLabel}
      busy={busy}
      confirmDisabled={confirmDisabled}
      onCancel={onCancel}
      onConfirm={() => onConfirm(kind === 'stash' ? message : '')}
      note={note}
    >
      {previewBody()}
    </ConfirmDialog>
  )
}
