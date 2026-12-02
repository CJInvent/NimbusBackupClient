import { useState } from 'react'
import { useTranslation } from '../../i18n/i18nContext'
import TargetFields from './TargetFields'

// Back up now, with a choice made here (3.6, "Custom"): what to take, open
// files through VSS, and the button. On a managed machine pressing it asks
// the management server first, so the button says so while it waits (S9).
export default function BackupNow({ g, useVSS, setUseVSS, managed, busy, onStart }) {
  const { t } = useTranslation()
  const [asking, setAsking] = useState(false)
  const start = async () => {
    setAsking(true)
    try { await onStart() } finally { setAsking(false) }
  }
  return (
    <section className="card backup-now">
      <h3 className="card-title">{t('backUpNowTitle')}</h3>
      <TargetFields g={g} />
      <div className="form-group">
        <label>
          <input type="checkbox" checked={!!useVSS} onChange={(e) => setUseVSS(e.target.checked)} />
          {t('useVSSOpenFiles')}
        </label>
      </div>
      <button type="button" className="btn btn-primary" onClick={start} disabled={asking || busy}>
        {asking ? t(managed ? 'askingServer' : 'startingBackup') : t('backUpNow')}
      </button>
      {busy && <p className="hint">{t('backupBusyHint')}</p>}
    </section>
  )
}
