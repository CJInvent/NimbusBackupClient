import { useTranslation } from '../../i18n/i18nContext'
import { formatDateTime } from '../../lib/format'
import { describeSchedule, describeManagedSchedule } from '../../lib/schedule'

// One job (3.7): whose it is, when it runs, what it takes, when it last ran
// and runs next, and what may be done with it. The organization's jobs are
// read-only here: Back up now only.
export default function JobTile({ job, managed, lastRun, busy, onRun, onEdit, onDelete }) {
  const { t, language } = useTranslation()
  const what = job.backupType === 'machine'
    ? t('jobWholeDisks').replace('{n}', (job.diskTargets || []).length)
    : (job.backupDirs || []).join(', ')
  return (
    <div className="job-tile" data-job={managed ? 'managed' : 'local'}>
      <div className="job-head">
        <h4 className="job-name">{job.name}</h4>
        <span className={`job-owner ${managed ? 'job-owner-org' : ''}`}>{t(managed ? 'jobSetByOrg' : 'jobCreatedHere')}</span>
      </div>
      <div className="job-meta">{managed ? describeManagedSchedule(t, job) : describeSchedule(t, job)}</div>
      <div className="job-meta job-what" title={what}>{what}</div>
      <div className="job-meta">
        {t('jobLastRun').replace('{when}', lastRun ? formatDateTime(lastRun, language) : t('jobNever'))}
        {job.nextRun ? ` · ${t('jobNextRun').replace('{when}', formatDateTime(job.nextRun, language))}` : ''}
      </div>
      <div className="job-actions">
        <button type="button" className="btn btn-primary" onClick={() => onRun(job)} disabled={busy}>{t('backUpNow')}</button>
        {!managed && <button type="button" className="btn" onClick={() => onEdit(job)}>{t('editJob')}</button>}
        {!managed && <button type="button" className="btn btn-secondary" onClick={() => onDelete(job)}>{t('deleteJob')}</button>}
      </div>
    </div>
  )
}
