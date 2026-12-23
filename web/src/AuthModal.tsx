import { useCallback, useEffect, useRef, useState } from 'react'
import { api } from './api'
import type { AuthStatus, DeviceStatus } from './types'
import { Button, Modal, Pill, Spinner } from './ui'
import { safeUrl } from './lib'
import { IconCopy } from './icons'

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
          <div className="flex items-center gap-3 rounded-[8px] border border-line bg-raised px-3 py-2.5">
            {auth?.avatar_url ? (
              <img src={safeUrl(auth.avatar_url)} alt="" className="size-9 rounded-full border border-line-strong" />
            ) : (
              <span className="flex size-9 items-center justify-center rounded-full border border-line-strong bg-panel font-mono text-[12px]">
                {(auth?.login || 'gh').slice(0, 2)}
              </span>
            )}
            <div className="min-w-0 flex-1">
              <div className="truncate text-[13px] font-medium">{auth?.login || 'GitHub account'}</div>
              <div className="mt-0.5 text-[11.5px] text-muted">
                {auth?.source === 'pat' ? (
                  <>Using GITHUB_TOKEN from the environment</>
                ) : (
                  <>Connected with OAuth Device Flow · tokens refresh automatically</>
                )}
              </div>
            </div>
            <Pill tone="ok">Connected</Pill>
          </div>
          <div className="flex items-center justify-end gap-2">
            {auth?.source === 'oauth' && (
              <Button variant="danger" disabled={loggingOut} onClick={() => void logout()}>
                {loggingOut ? 'Disconnecting' : 'Disconnect'}
              </Button>
            )}
            <Button onClick={onClose}>Done</Button>
          </div>
        </div>
      ) : (
        <div className="space-y-3">
          <p className="text-[12.5px] leading-relaxed text-muted">
            Connect with GitHub's device flow. gitdrift requests a short code, opens no callback URL, and polls until you
            approve it in the browser. No client secret is involved.
          </p>

          {!auth?.client_id_set && (
            <div className="rounded-[8px] border border-warn/25 bg-warn-soft px-3 py-2 text-[12px] text-warn">
              No OAuth client id is configured. Set the GITHUB_CLIENT_ID environment variable or build with{' '}
              <span className="font-mono">-ldflags "-X gitdrift/internal/auth.DefaultClientID=&lt;id&gt;"</span>. A
              personal token via GITHUB_TOKEN also works headless.
            </div>
          )}

          {error && (
            <div className="rounded-[8px] border border-bad/25 bg-bad-soft px-3 py-2 text-[12px] text-bad">{error}</div>
          )}

          {!device && (
            <div className="flex justify-end gap-2">
              <Button variant="ghost" onClick={onClose}>
                Cancel
              </Button>
              <Button variant="primary" disabled={busy || !auth?.client_id_set} onClick={() => void start()}>
                {busy ? <Spinner /> : null}
                {busy ? 'Requesting code' : 'Connect GitHub'}
              </Button>
            </div>
          )}

          {device && (pending || complete) && (
            <div className="space-y-3 rounded-[8px] border border-line bg-raised p-4">
              <div className="text-[12px] font-medium text-muted">Enter this code at GitHub</div>
              <div className="flex items-center gap-2">
                <code className="flex-1 rounded-[6px] border border-line-strong bg-panel px-3 py-2.5 text-center font-mono text-[24px] font-semibold tracking-[0.16em] text-ink select-all">
                  {device.user_code}
                </code>
                <Button onClick={() => void copyCode()} className="h-[46px]">
                  {copied ? 'Copied' : <><IconCopy /> Copy</>}
                </Button>
              </div>
              <a
                href={safeUrl(device.verification_uri) || 'https://github.com/login/device'}
                target="_blank"
                rel="noopener noreferrer"
                className="block break-all text-[12.5px] font-medium text-accent underline underline-offset-2 hover:opacity-80"
              >
                {device.verification_uri || 'https://github.com/login/device'}
              </a>
              <div className="flex items-center justify-between border-t border-line pt-2.5 text-[12px]">
                <span className="flex items-center gap-2 text-muted">
                  {complete ? <Pill tone="ok">Approved</Pill> : <Spinner />}
                  {complete ? 'Connected. Loading repositories.' : 'Waiting for authorization'}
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
              <div className="rounded-[8px] border border-bad/25 bg-bad-soft px-3 py-2 text-[12px] text-bad">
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
