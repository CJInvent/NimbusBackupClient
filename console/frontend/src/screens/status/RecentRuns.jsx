import { useTranslation } from '../../i18n/i18nContext'
import { fmtDuration, rollupByDay } from './statusFormat'
import { formatDateTime } from '../../lib/format'
import { localizeMessage } from '../../lib/messages'
import { triggerLabel } from '../../lib/context'

// A machine backing up hourly has ~168 runs in a week: a per-day rollup in
// this computer's own days with the worst outcome of each, and the most
// recent runs in full, as tiles (no table with a scrollbar of its own).
const DETAIL_ROWS = 10

export default function RecentRuns({ recent }) {
  const { t, language } = useTranslation()
  const days = rollupByDay(recent)
  const detail = recent.slice(0, DETAIL_ROWS)
  const result = (r) => (r.state !== 'done' ? t('panelInProgress')
    : r.warning ? `${t('panelIncomplete')} · ${localizeMessage(t, r.message || '')}`
    : r.success ? t('panelSucceeded') : (r.error ? localizeMessage(t, r.error) : t('panelFailed')))
  return (
    <section className="panel-section">
      <h2 className="panel-h2">{t('panelSevenDays')}</h2>
      {days.length === 0 ? (
        <div className="panel-empty">{t('panelNoRuns')}</div>
      ) : (
        <div className="panel-days">
          {days.map(d => (
            <div className={`panel-day ${d.running ? 'is-running' : d.failed ? 'is-failed' : d.warnings ? 'is-warning' : 'is-ok'}`} key={d.key} data-day={d.key}>
              <div className="panel-day-date">{d.key}</div>
              <div className="panel-day-count">
                {d.failed > 0 ? t('panelDayFailed', { failed: d.failed, total: d.total })
                  : d.warnings > 0 ? t('panelDayIncomplete', { incomplete: d.warnings, total: d.total }) : t('panelDayOk', { total: d.total })}
              </div>
            </div>
          ))}
        </div>
      )}

      {detail.length > 0 && (
        <div className="panel-run-tiles">
          {detail.map(r => (
            <div className={`panel-run-tile ${r.state !== 'done' ? 'is-running' : r.warning ? 'is-warning' : r.success ? 'is-ok' : 'is-failed'}`} key={r.run_id}>
              <div className="panel-run-title">{r.job_name || t('manualBackup')}</div>
              <div className="panel-run-line">{formatDateTime(r.started_at, language)} · {triggerLabel(t, r.trigger)}</div>
              <div className="panel-run-line">
                {r.state !== 'done' ? '' : `${t('panelDuration')} ${fmtDuration((Date.parse(r.ended_at) - Date.parse(r.started_at)) / 1000)} · `}
                {result(r)}
              </div>
            </div>
          ))}
        </div>
      )}
    </section>
  )
}
