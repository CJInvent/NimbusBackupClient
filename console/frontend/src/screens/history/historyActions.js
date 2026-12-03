import { StartBackup, RunJobNow } from '../../lib/bindings'

// Run again (3.8): the same request. A job's run backs that job up now (the
// organization's or this computer's, through the handshake); a manual run
// sends what it was asked to take. Copy puts a Run ID on the clipboard.
// jobs is useScheduler, run useBackupRun.
export default function makeHistoryActions({ jobs, run }, notify, t) {
  const runAgain = async (row) => {
    try {
      const known = row.jobId && (jobs.scheduledJobs.some(j => j.id === row.jobId) || jobs.managedJobs.some(j => j.id === row.jobId))
      if (known) {
        await RunJobNow(row.jobId)
      } else if (!row.manual && row.jobId) {
        notify.error(t('runAgainJobGone').replace('{name}', row.name))
        return
      } else {
        const machine = row.backupType === 'machine'
        if (machine ? row.diskTargets.length === 0 : row.backupDirs.length === 0) {
          notify.error(t('runAgainNothing'))
          return
        }
        await StartBackup(machine ? 'machine' : 'directory', machine ? [] : row.backupDirs,
          machine ? row.diskTargets : [], machine ? [] : row.excludeList, '', row.useVSS, '')
      }
      run.setProgress(1)
      notify.progress(t('backupStarting'))
    } catch (err) {
      notify.error(err)
    }
  }

  const copyRunId = async (id) => {
    try {
      await navigator.clipboard.writeText(id)
      notify.ok(t('runIdCopied'))
    } catch (e) {
      notify.warn(t('runIdCopyFailed').replace('{id}', id))
    }
  }

  return { runAgain, copyRunId }
}
