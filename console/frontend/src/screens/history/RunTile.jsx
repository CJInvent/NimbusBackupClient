import { useTranslation } from '../../i18n/i18nContext'
import { localizeMessage } from '../../lib/messages'
import { formatDateTime, formatBytes, fmtDuration } from '../../lib/format'
import { triggerLabel } from '../../lib/context'
import { runSeconds } from '../../lib/history'
import Sym from '../../components/Sym'

const STATE_SYM = { success: 'success', warning: 'warning', failed: 'failure', running: 'running' }

// One run in the history (3.8): its state, name and time; opened, when it
// started and ended, how long, how it started, what was sent, the result,
// and its Run ID with Copy. Run again sends the same request, for any run
// that has finished.
export default function RunTile({ run, open, onToggle, onRunAgain, onCopy, busy }) {
  const { t, language } = useTranslation()
  const secs = runSeconds(run)
  const name = run.manual ? t('manualBackup') : run.name
  return (
    <div className={`run-tile run-${run.status}`}>
      <button type="button" className="run-head" onClick={() => onToggle(run.id)} aria-expanded={open}>
        <Sym name={STATE_SYM[run.status] || 'running'} />
        <span className="run-name">{name}</span>
        <span className="run-when">{formatDateTime(run.timestamp, language)}</span>
      </button>
      {(run.status === 'failed' || run.status === 'warning') && run.message && !open && <div className="run-msg">{localizeMessage(t, run.message)}</div>}
      {open && (
        <dl className="run-detail">
          <dt>{t('runStarted')}</dt><dd>{formatDateTime(run.startedAt, language)}</dd>
          {run.endedAt && <><dt>{t('runEnded')}</dt><dd>{formatDateTime(run.endedAt, language)}</dd></>}
          {secs !== null && <><dt>{t('runDuration')}</dt><dd>{fmtDuration(secs)}</dd></>}
          <dt>{t('runHow')}</dt><dd>{triggerLabel(t, run.trigger)}</dd>
          {run.bytes > 0 && <><dt>{t('runData')}</dt><dd>{formatBytes(run.bytes)}</dd></>}
          {run.status !== 'running' && (
            <><dt>{t('runResult')}</dt><dd className="run-result">{run.status === 'success' ? t('runSucceeded') : localizeMessage(t, run.message || t('runFailed'))}</dd></>
          )}
          <dt>{t('runId')}</dt>
          <dd className="run-id">
            <code className="mono">{run.runId}</code>
            <button type="button" className="btn run-copy" onClick={() => onCopy(run.runId)}>{t('copy')}</button>
          </dd>
        </dl>
      )}
      {run.status !== 'running' && (
        <div className="job-actions">
          <button type="button" className="btn" onClick={() => onRunAgain(run)} disabled={busy}>{t('runAgain')}</button>
        </div>
      )}
    </div>
  )
}
