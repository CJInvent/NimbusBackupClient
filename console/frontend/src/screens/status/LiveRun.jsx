import { useTranslation } from '../../i18n/i18nContext'
import { fmtBytes, fmtDuration } from './statusFormat'
import { triggerLabel } from '../../lib/context'

// The run in flight (3.2): its name (never the backup id), percent, data and
// elapsed time as the headline; how it started, in words; the Run ID, short
// and copyable; the chunk counters under Details.
export default function LiveRun({ run, serverTime }) {
  const { t } = useTranslation()
  if (!run) return <div className="panel-idle">{t('panelNoRunNow')}</div>

  const started = Date.parse(run.started_at)
  const now = Date.parse(serverTime) || Date.now()
  const elapsed = Number.isNaN(started) ? null : (now - started) / 1000
  const pct = Math.max(0, Math.min(100, Math.round(run.percent || 0)))
  const id = run.run_id || ''

  return (
    <div className="panel-live">
      <div className="panel-live-head">
        <span className="panel-live-name">{run.job_name || t('manualBackup')}</span>
        <span className="panel-live-pct">{pct}%</span>
      </div>
      <div className="panel-bar"><div className="panel-bar-fill" style={{ width: `${pct}%` }} /></div>
      <div className="panel-live-msg">{run.message || ''}</div>
      <div className="panel-live-grid">
        <div><span>{t('panelData')}</span> {fmtBytes(run.bytes_done)}{run.bytes_total ? ` / ${fmtBytes(run.bytes_total)}` : ''}</div>
        <div><span>{t('panelElapsed')}</span> {fmtDuration(elapsed)}</div>
        <div><span>{t('panelTrigger')}</span> {triggerLabel(t, run.trigger)}</div>
        {id && <div><span>{t('runIdLabel')}</span> <code title={id} data-run-id={id}>{id.slice(0, 8)}</code></div>}
      </div>
      {run.current_dir ? <div className="panel-live-dir">{run.current_dir}</div> : null}
      <details className="panel-tile-details">
        <summary>{t('panelDetails')}</summary>
        <div>{t('panelChunks')} {(run.new_chunks || 0)} / {(run.reused_chunks || 0)}</div>
      </details>
    </div>
  )
}
