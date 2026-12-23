import { useState } from 'react'
import { api } from './api'
import type { AuthStatus } from './types'
import { Button, Card, Field, Pill, SectionHead, inputClass, selectClass } from './ui'
import { safeUrl } from './lib'

export default function SettingsView({
  scanDirs,
  pollInterval,
  auth,
  onOpenAuth,
  onScan,
  onChanged,
  onNotify,
}: {
  scanDirs: string[]
  pollInterval: number
  auth: AuthStatus | undefined
  onOpenAuth: () => void
  onScan: () => Promise<void>
  onChanged: () => void | Promise<void>
  onNotify: (tone: 'ok' | 'error', text: string) => void
}) {
  const [dirsText, setDirsText] = useState(scanDirs.join('\n'))
  const [poll, setPoll] = useState(String(pollInterval || 15))
  const [savingDirs, setSavingDirs] = useState(false)
  const [savingPoll, setSavingPoll] = useState(false)
  const [error, setError] = useState('')
  const [loggingOut, setLoggingOut] = useState(false)

  const saveDirs = async () => {
    const dirs = dirsText
      .split('\n')
      .map((s) => s.trim())
      .filter(Boolean)
    if (dirs.length === 0) {
      setError('Enter at least one scan directory')
      return
    }
    setSavingDirs(true)
    setError('')
    try {
      await api.saveSettings({ scan_dirs: dirs })
      await onChanged()
      await onScan()
      onNotify('ok', 'Scan directories saved and rescanned')
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Could not save scan directories')
    } finally {
      setSavingDirs(false)
    }
  }

  const savePoll = async () => {
    const n = Number(poll)
    if (!Number.isFinite(n) || n < 5 || n > 3600) {
      setError('Poll interval must be between 5 and 3600 seconds')
      return
    }
    setSavingPoll(true)
    setError('')
    try {
      await api.saveSettings({ poll_interval: Math.round(n) })
      await onChanged()
      onNotify('ok', `Poll interval set to ${Math.round(n)} seconds`)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Could not save poll interval')
    } finally {
      setSavingPoll(false)
    }
  }

  const disconnect = async () => {
    setLoggingOut(true)
    setError('')
    try {
      await api.logout()
      await onChanged()
      onNotify('ok', 'Disconnected GitHub')
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Logout failed')
    } finally {
      setLoggingOut(false)
    }
  }

  return (
    <div className="max-w-[760px] space-y-4">
      {error && (
        <div className="rounded-[8px] border border-bad/25 bg-bad-soft px-3 py-2 text-[12px] text-bad">{error}</div>
      )}

      <Card>
        <SectionHead title="Scan directories" subtitle="Local folders walked up to 4 levels deep for .git folders." />
        <Field
          label="Directories, one per line"
          hint={
            <>
              Supports ~ paths. Default is ~/Github. The environment variable GITDRIFT_SCAN_DIRS seeds the initial
              value.
            </>
          }
        >
          <textarea
            value={dirsText}
            onChange={(e) => setDirsText(e.target.value)}
            rows={4}
            spellCheck={false}
            className={inputClass + ' h-auto resize-y py-2 font-mono leading-6'}
          />
        </Field>
        <div className="mt-3 flex flex-wrap items-center gap-2">
          <Button variant="primary" disabled={savingDirs} onClick={() => void saveDirs()}>
            {savingDirs ? 'Saving' : 'Save and scan'}
          </Button>
          <Button disabled={savingDirs} onClick={() => void onScan()}>
            Scan now
          </Button>
        </div>
      </Card>

      <Card>
        <SectionHead title="Polling" subtitle="How often the dashboard refreshes cached state from the server." />
        <div className="flex flex-wrap items-end gap-2">
          <div className="w-[180px]">
            <Field label="Refresh interval, seconds" hint="Between 5 and 3600 seconds. Default 15.">
              <select value={poll} onChange={(e) => setPoll(e.target.value)} className={selectClass + ' w-full'}>
                {['5', '10', '15', '30', '60', '120', '300'].map((v) => (
                  <option key={v} value={v}>
                    {v} seconds
                  </option>
                ))}
                {!['5', '10', '15', '30', '60', '120', '300'].includes(poll) && (
                  <option value={poll}>{poll} seconds</option>
                )}
              </select>
            </Field>
          </div>
          <Button disabled={savingPoll} onClick={() => void savePoll()}>
            {savingPoll ? 'Saving' : 'Save interval'}
          </Button>
        </div>
      </Card>

      <Card>
        <SectionHead title="GitHub connection" subtitle="OAuth Device Flow, no client secret required." />
        {auth?.authenticated ? (
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex min-w-0 items-center gap-3">
              {auth.avatar_url ? (
                <img src={safeUrl(auth.avatar_url)} alt="" className="size-9 rounded-full border border-line-strong" />
              ) : (
                <span className="flex size-9 items-center justify-center rounded-full border border-line-strong bg-raised font-mono text-[12px]">
                  {(auth.login || 'gh').slice(0, 2)}
                </span>
              )}
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <span className="truncate text-[13px] font-medium">{auth.login || 'Connected'}</span>
                  <Pill tone="ok">{auth.source === 'pat' ? 'Personal token' : 'OAuth'}</Pill>
                </div>
                <div className="mt-0.5 text-[11.5px] text-muted">
                  {auth.source === 'pat'
                    ? 'Using GITHUB_TOKEN from the server environment'
                    : auth.token_expires_at > 0
                      ? 'Expiring user token refreshes automatically'
                      : 'Token stored encrypted at rest'}
                </div>
              </div>
            </div>
            <div className="flex items-center gap-2">
              <Button size="sm" onClick={onOpenAuth}>
                Manage
              </Button>
              {auth.source === 'oauth' && (
                <Button size="sm" variant="danger" disabled={loggingOut} onClick={() => void disconnect()}>
                  {loggingOut ? 'Disconnecting' : 'Disconnect'}
                </Button>
              )}
            </div>
          </div>
        ) : (
          <div className="flex flex-wrap items-center justify-between gap-3">
            <p className="text-[12.5px] text-muted">
              Connect GitHub to sync private repositories, releases, and Actions status.
            </p>
            <Button variant="primary" onClick={onOpenAuth}>
              Connect GitHub
            </Button>
          </div>
        )}
      </Card>
    </div>
  )
}
