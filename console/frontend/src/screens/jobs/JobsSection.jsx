import { useTranslation } from '../../i18n/i18nContext'
import JobTile from './JobTile'
import JobEditor from './JobEditor'
import ElevateButton from '../../components/ElevateButton'

// The jobs (3.7): the organization's (managed machines, read-only) and this
// computer's own, each a tile; a local job is edited in place of its tile.
// Local jobs exist on a managed machine only while its organization does not
// restrict unmanaged backups (Q4): otherwise allowLocal is false and they are
// not drawn. lastRunOf(name) is the end of the job's newest run.
export default function JobsSection({ managedJobs, localJobs, allowLocal, editor, busy, lastRunOf, act, elevation, onElevate }) {
  const { t } = useTranslation()
  const none = managedJobs.length === 0 && (!allowLocal || localJobs.length === 0) && !editor.editing
  return (
    <section className="card jobs">
      <h3 className="card-title">{t('jobsTitle')}</h3>
      {allowLocal && <ElevateButton elevation={elevation} tab="backup" settings onElevate={onElevate} />}
      {none && <p className="hint">{t(allowLocal ? 'jobsNoneLocal' : 'jobsNoneOrg')}</p>}
      <div className="job-tiles">
        {managedJobs.map(job => (
          <JobTile key={job.id} job={job} managed lastRun={lastRunOf(job.name)} busy={busy} onRun={act.runJob} />
        ))}
        {allowLocal && localJobs.map(job => (editor.editing === job.id
          ? <JobEditor key={job.id} e={editor} onSave={act.saveJob} onCancel={act.cancelEdit} />
          : <JobTile key={job.id} job={job} lastRun={lastRunOf(job.name)} busy={busy}
              onRun={act.runJob} onEdit={act.editJob} onDelete={act.deleteJob} />
        ))}
        {allowLocal && editor.editing === 'new' && <JobEditor e={editor} onSave={act.saveJob} onCancel={act.cancelEdit} />}
      </div>
      {allowLocal && !editor.editing && (
        <button type="button" className="btn" onClick={act.newJob}>{t('jobNew')}</button>
      )}
    </section>
  )
}
