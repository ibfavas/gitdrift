import { useCallback, useEffect, useRef, useState } from 'react'
import { api } from './api'
import type { AuthStatus, DeviceStatus } from './types'
import { Button, Modal } from './ui'

export default function AuthModal({
  auth,
  onClose,
  onChanged,
}: {
  auth: AuthStatus | undefined
  onClose: () => void
  onChanged: () => void
}) {
  const [device, setDevice] = useState<DeviceStatus | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [copied, setCopied] = useState(false)
  const [loggingOut, setLoggingOut] = useState(false)
  const timerRef = useRef<number | null>(null)
  const closedRef = useRef(false)

  const clearTimer = () => {
    if (timerRef.current !== null) {
      window.clearInterval(timerRef.current)
      timerRef.current = null
    }
  }

  useEffect(() => {
    return () => {
      closedRef.current = true
      clearTimer()
    }
  }, [])

  const start = useCallback(async () => {
    setBusy(true)
    setError('')
    setDevice(null)
    setCopied(false)
    try {
      const st = await api.deviceStart()
      setDevice(st)
      const intervalMs = Math.max(5, st.interval || 5) * 1000
      clearTimer()
      timerRef.current = window.setInterval(async () => {
        try {
          const next = await api.deviceStatus()
          if (closedRef.current) return
          setDevice(next)
          if (next.state === 'complete') {
            clearTimer()
            onChanged()
          } else if (next.state === 'denied' || next.state === 'expired' || next.state === 'error') {
            clearTimer()
          }
        } catch (e) {
          clearTimer()
          setError(e instanceof Error ? e.message : 'Polling failed')
        }
      }, intervalMs)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Could not start device login')
    } finally {
      setBusy(false)
    }
  }, [onChanged])

  const copyCode = async () => {
    if (!device?.user_code) return
    try {
      await navigator.clipboard.writeText(device.user_code)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1500)
    } catch {
      setError('Clipboard unavailable; select and copy the code manually')
    }
  }

  const logout = async () => {
    setLoggingOut(true)
    setError('')
    try {
      await api.logout()
      onChanged()
      onClose()
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Logout failed')
    } finally {
      setLoggingOut(false)
    }
  }

  const connected = auth?.authenticated
  const pending = device?.state === 'pending'
  const complete = device?.state === 'complete'

  return (
    <Modal title="GitHub connection" onClose={onClose}>
      {connected && !device ? (
        <div className="space-y-3">
          <div className="flex items-center gap-3 rounded-[4px] border border-line bg-bg/50 px-3 py-2.5">
            {auth?.avatar_url ? (
              <img src={auth.avatar_url} alt="" className="size-8 rounded-full border border-line-strong" />
            ) : (
              <span className="flex size-8 items-center justify-center rounded-full border border-line-strong bg-raised font-mono text-[12px]">
                {(auth?.login || 'gh').slice(0, 2)}
              </span>
            )}
            <div className="min-w-0">
              <div className="truncate text-[13px] font-medium">{auth?.login || 'GitHub account'}</div>
              <div className="text-[11px] text-muted">
                {auth?.source === 'pat' ? (
                  <>Using <span className="font-mono">GITHUB_TOKEN</span> from the environment</>
                ) : (
                  <>OAuth Device Flow{auth?.token_expires_at ? ' · auto-refreshing token' : ''}</>
                )}
              </div>
            </div>
          </div>
          <div className="flex items-center justify-end gap-2">
            {auth?.source === 'oauth' && (
              <Button variant="danger" disabled={loggingOut} onClick={() => void logout()}>
                {loggingOut ? 'Disconnecting…' : 'Disconnect'}
              </Button>
            )}
            <Button onClick={onClose}>Done</Button>
          </div>
        </div>
      ) : (
        <div className="space-y-3">
          <p className="text-[12.5px] leading-relaxed text-muted">
            Sign in with GitHub&apos;s device flow. No client secret is used; gitdrift polls GitHub until you approve
            the code in your browser.
          </p>

          {!auth?.client_id_set && (
            <div className="rounded-[4px] border border-warn/35 bg-warn/10 px-2.5 py-2 text-[12px] text-warn">
              No OAuth client id is configured. Set the public{' '}
              <span className="font-mono">GITHUB_CLIENT_ID</span> environment variable, or build with{' '}
              <span className="font-mono">-ldflags &quot;-X gitdrift/internal/auth.DefaultClientID=&lt;id&gt;&quot;</span>
              . A personal token via <span className="font-mono">GITHUB_TOKEN</span> also works for headless use.
            </div>
          )}

          {error && (
            <div className="rounded-[4px] border border-bad/40 bg-bad/10 px-2.5 py-2 text-[12px] text-bad">{error}</div>
          )}

          {!device && (
            <div className="flex justify-end gap-2">
              <Button variant="ghost" onClick={onClose}>
                Cancel
              </Button>
              <Button variant="primary" disabled={busy || !auth?.client_id_set} onClick={() => void start()}>
                {busy ? 'Requesting code…' : 'Connect GitHub'}
              </Button>
            </div>
          )}

          {device && (pending || complete) && (
            <div className="space-y-3 rounded-[5px] border border-line bg-bg/50 p-3">
              <div className="text-[11px] font-medium uppercase tracking-wider text-muted">Enter this code on GitHub</div>
              <div className="flex items-center gap-2">
                <code className="flex-1 rounded-[4px] border border-line-strong bg-panel px-3 py-2 text-center font-mono text-[22px] font-semibold tracking-[0.18em] text-ink select-all">
                  {device.user_code}
                </code>
                <Button onClick={() => void copyCode()} className="h-[42px]">
                  {copied ? 'Copied' : 'Copy'}
                </Button>
              </div>
              <a
                href={device.verification_uri || 'https://github.com/login/device'}
                target="_blank"
                rel="noopener noreferrer"
                className="block break-all text-[12.5px] text-accent underline underline-offset-2 hover:text-ink"
              >
                {device.verification_uri || 'https://github.com/login/device'}
              </a>
              <div className="flex items-center justify-between border-t border-line pt-2.5 text-[12px]">
                <span className="flex items-center gap-2 text-muted">
                  <span className="inline-block size-2 animate-pulse rounded-full bg-accent" />
                  {complete ? 'Approved. Loading repositories…' : 'Waiting for authorization…'}
                </span>
                {!complete && typeof device.expires_in === 'number' && (
                  <span className="font-mono text-[11px] text-faint">
                    expires in {Math.max(0, Math.floor(device.expires_in / 60))}m
                  </span>
                )}
              </div>
              {complete && (
                <div className="flex justify-end">
                  <Button variant="primary" onClick={onClose}>
                    Done
                  </Button>
                </div>
              )}
            </div>
          )}

          {device && (device.state === 'denied' || device.state === 'expired' || device.state === 'error') && (
            <div className="space-y-2">
              <div className="rounded-[4px] border border-bad/40 bg-bad/10 px-2.5 py-2 text-[12px] text-bad">
                {device.state === 'denied'
                  ? 'Authorization was denied on GitHub.'
                  : device.state === 'expired'
                    ? 'The device code expired. Start again for a fresh code.'
                    : `Login failed${device.detail ? ': ' + device.detail : '.'}`}
              </div>
              <div className="flex justify-end gap-2">
                <Button variant="ghost" onClick={onClose}>
                  Cancel
                </Button>
                <Button variant="primary" disabled={busy} onClick={() => void start()}>
                  Try again
                </Button>
              </div>
            </div>
          )}

          {device && device.state === 'idle' && (
            <div className="flex justify-end gap-2">
              <Button variant="ghost" onClick={onClose}>
                Cancel
              </Button>
              <Button variant="primary" disabled={busy} onClick={() => void start()}>
                Start again
              </Button>
            </div>
          )}
        </div>
      )}
    </Modal>
  )
}
