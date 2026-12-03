import { useState } from 'react'
import { useTranslation } from '../i18n/i18nContext'
import { formatBytes } from '../lib/format'
import { localizeMessage } from '../lib/messages'

// This computer's disks as backup targets (3.10). Three states:
//   awaiting  nothing approved yet: neutral, never an error (ENR R3/R4)
//   approved  a revision applied: one quiet line, the evidence collapsed
//   error     a real fault (ENR R4): open, in the window's language
// A managed computer's disks are approved by its administrator; a standalone
// one approves them here. onApprove reaches the service (useMachineContext);
// the panel only renders (4.11).
export default function StorageIdentityPanel({ status, onApprove, readOnly = false }) {
  const { t } = useTranslation()
  const [selected, setSelected] = useState([])
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  if (!status) return null
  const devices = status.devices || []
  const state = status.error ? 'error' : status.revision > 0 ? 'approved' : 'awaiting'
  const canApprove = !status.joined && !readOnly && !!onApprove
  const approve = async () => {
    setBusy(true); setError('')
    try {
      const bindings = devices.filter(d => selected.includes(d.boot ? 'boot' : 'device:' + d.id))
        .map(d => ({ target: d.boot ? 'boot' : 'device:' + d.id, device: d }))
      await onApprove({ revision: (status.revision || 0) + 1, observation: status.observation, bindings })
      setSelected([])
    } catch (e) { setError(localizeMessage(t, e && e.message ? e.message : String(e))) } finally { setBusy(false) }
  }
  const title = { error: 'storageError', approved: 'storageApprovedTitle', awaiting: 'storageAwaitingTitle' }[state]
  return (
    <details className={`card storage-panel storage-${state}`} open={state === 'error' || (state === 'awaiting' && canApprove)}>
      <summary>{t(title)}{state === 'approved' ? ` · ${t('storageApprovedRevision').replace('{n}', status.revision)}` : ''}</summary>
      {state === 'error' && <p role="alert" className="err-box">{localizeMessage(t, status.error)}</p>}
      <p>{t(status.joined ? 'storageWhoApprovesManaged' : (canApprove ? 'storageReview' : 'storageWhoApprovesHere'))}</p>
      {devices.map(d => {
        const target = d.boot ? 'boot' : 'device:' + d.id
        return (
          <div key={d.id + d.path} className="storage-device">
            <label className="check-line">
              {canApprove && <input type="checkbox" checked={selected.includes(target)} disabled={busy}
                onChange={e => setSelected(e.target.checked ? [...selected, target] : selected.filter(v => v !== target))} />}
              {d.boot ? t('storageBoot') : t('storageDevice')} {d.model ? d.model + ' · ' : ''}{formatBytes(d.size_bytes)}
            </label>
            <details><summary>{t('storageEvidence')}</summary>
              <p>{d.identity_strength === 'strong' ? t('storageIdentityStrong') : d.identity_strength === 'weak' ? t('storageIdentityWeak') : t('storageIdentityNone')}</p>
              <p><code>{d.id}</code></p>
              <p><code>{d.disk_id}</code></p>
              {(d.partitions || []).map(p => <p key={p.id}><code>{p.id}</code></p>)}
            </details>
          </div>
        )
      })}
      {canApprove && <button type="button" className="btn btn-primary" onClick={approve} disabled={busy || selected.length === 0}>{t('storageApprove')}</button>}
      {error && <p role="alert" className="err-box">{error}</p>}
    </details>
  )
}
