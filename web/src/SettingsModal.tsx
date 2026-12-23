import { useState } from 'react'
import { api } from './api'
import { Button, Field, Modal, inputClass } from './ui'

export default function SettingsModal({
  scanDirs,
  onClose,
  onSaved,
}: {
  scanDirs: string[]
  onClose: () => void
  onSaved: () => void | Promise<void>
}) {
  const [text, setText] = useState(scanDirs.join('\n'))
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const save = async () => {
    const dirs = text
      .split('\n')
      .map((s) => s.trim())
      .filter(Boolean)
    if (dirs.length === 0) {
      setError('Enter at least one directory')
      return
    }
    setBusy(true)
    setError('')
    try {
      await api.saveSettings(dirs)
      await onSaved()
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Could not save settings')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal title="Scan directories" onClose={onClose}>
      <div className="space-y-3">
        <Field
          label="Local directories"
          hint={
            <>
              One path per line. Supports <span className="font-mono">~</span>. gitdrift walks each directory up to 4
              levels deep looking for <span className="font-mono">.git</span> folders.
            </>
          }
        >
          <textarea
            value={text}
            onChange={(e) => setText(e.target.value)}
            rows={5}
            spellCheck={false}
            className={inputClass + ' h-auto resize-y py-1.5 font-mono leading-6'}
          />
        </Field>
        <p className="text-[11px] text-faint">
          Default is <span className="font-mono">~/Github</span>. The environment variable{' '}
          <span className="font-mono">GITDRIFT_SCAN_DIRS</span> seeds the initial value. Saving rescans immediately.
        </p>
        {error && (
          <div className="rounded-[4px] border border-bad/40 bg-bad/10 px-2.5 py-2 text-[12px] text-bad">{error}</div>
        )}
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" disabled={busy} onClick={() => void save()}>
            {busy ? 'Saving…' : 'Save and scan'}
          </Button>
        </div>
      </div>
    </Modal>
  )
}
