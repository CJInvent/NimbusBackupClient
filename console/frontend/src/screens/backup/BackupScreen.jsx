import { useTranslation } from '../../i18n/i18nContext'
import BackupProgressCard from './BackupProgressCard'
import BackupNow from './BackupNow'
import JobsSection from '../jobs/JobsSection'
import JobHistory from '../history/JobHistory'

// The Back up tab (3.6, 3.7): the run in flight with Stop, Back up now, the
// jobs, and the history. On a managed machine whose organization restricts
// unmanaged backups (and knows it does), neither Back up now with a choice
// made here nor this computer's own jobs are drawn: only the organization's
// jobs can be run (UX 8.1 rule 4). ctx is lib/context.js; now is useTargets
// for Back up now; editor is useJobEditor; jobs is useScheduler.
export default function BackupScreen({ active, ctx, now, editor, run, jobs, app, act, elevation, onElevate }) {
  const { t } = useTranslation()
  const busy = run.progress > 0 && run.progress < 100
  const allowLocal = !(ctx.managed && ctx.restrictUnmanaged)
  const lastRunOf = (name) => {
    const r = jobs.jobHistory.find(h => h.name === name && h.status !== 'running')
    return r ? r.timestamp : null
  }
  return (
    <div className={`tab-content ${active ? 'active' : ''}`}>
      <h2>{t('backupTitle')}</h2>

      {busy && (
        <BackupProgressCard progress={run.progress} backupStats={run.backupStats} backupPhase={run.backupPhase} onStop={act.stopBackup} />
      )}

      {allowLocal && (
        <BackupNow
          g={now}
          useVSS={app.config.usevss}
          setUseVSS={(v) => app.setConfig({ ...app.config, usevss: v })}
          managed={ctx.managed}
          busy={busy}
          onStart={act.backUpNow}
        />
      )}

      <JobsSection
        managedJobs={jobs.managedJobs}
        localJobs={jobs.scheduledJobs}
        allowLocal={allowLocal}
        editor={editor}
        busy={busy}
        lastRunOf={lastRunOf}
        act={act}
        elevation={elevation}
        onElevate={onElevate}
      />

      {jobs.jobHistory.length > 0 && <JobHistory jobHistory={jobs.jobHistory} onRunAgain={act.runAgain} onCopy={act.copyRunId} busy={busy} />}
    </div>
  )
}
