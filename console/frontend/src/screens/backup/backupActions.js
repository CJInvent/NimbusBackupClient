import { StartBackup, StopBackup, SaveScheduledJob, UpdateScheduledJob } from '../../lib/bindings'

// The backup form's handlers, made per render over the current state:
// f (useBackupForm), run (useBackupRun), jobs (useScheduler), app
// (useAppData).
export default function makeBackupActions({ f, run, jobs, app }, notify, t) {
  const handleStartBackup = async () => {
    if (!StartBackup) {
      notify.error(t('errNoRuntime'))
      return
    }

    // Parse backup directories (one per line)
    const dirList = f.backupDirs.split('\n').map(d => d.trim()).filter(d => d)

    if (f.backupType === 'directory' && dirList.length === 0) {
      notify.error(t('errNeedDirectory'))
      return
    }

    if (f.backupType === 'machine' && f.selectedDrives.length === 0) {
      notify.error(t('errNeedDisk'))
      return
    }

    // Scheduled mode - save or update job instead of executing immediately
    if (f.backupMode === 'scheduled') {
      if (!SaveScheduledJob || !UpdateScheduledJob) {
        notify.error(t('errNoScheduler'))
        return
      }

      const jobData = {
        id: f.editingJobId || Date.now().toString(),
        name: `Backup ${app.config['backup-id'] || app.hostname}`,
        scheduleTime: f.scheduleTime,
        runAtStartup: f.runAtStartup,
        backupDirs: dirList,
        diskTargets: f.selectedDrives,
        backupId: app.config['backup-id'],
        useVSS: app.config.usevss,
        backupType: f.backupType,
        excludeList: f.excludesForType()
      }

      // Save or update to backend
      try {
        if (f.editingJobId) {
          // Update existing job
          await UpdateScheduledJob(jobData)
          jobs.setScheduledJobs(jobs.scheduledJobs.map(j => j.id === f.editingJobId ? jobData : j))
          notify.ok(t('scheduleUpdated').replace('{time}', f.scheduleTime))
          f.setEditingJobId(null)
        } else {
          // Create new job
          await SaveScheduledJob(jobData)
          jobs.setScheduledJobs([...jobs.scheduledJobs, jobData])
          notify.ok(t('scheduleCreated').replace('{time}', f.scheduleTime))
        }
        // Reset form after save
        f.setScheduleTime('02:00')
        f.setRunAtStartup(false)
        f.setBackupDirs('')
      } catch (err) {
        notify.error(`${t('errPrefix')}: ${err}`)
      }
      return
    }

    // One-shot mode - execute immediately
    run.setProgress(5)

    try {
      await StartBackup(
        f.backupType,
        dirList,
        f.selectedDrives,
        f.excludesForType(),
        app.config['backup-id'],
        app.config.usevss,
        ''
      )
      // Backup started in background - progress will be shown via events
    } catch (err) {
      run.setProgress(0)
      notify.error(err)
    }
  }

  const handleStopBackup = async () => {
    if (!StopBackup) {
      notify.error(t('errNoRuntime'))
      return
    }
    // Ask the backend to stop; it winds the engine down cleanly (releases the
    // VSS snapshot, discards the partial index). The tile clears itself when the
    // backup:complete event arrives, so we only surface a one-off "stopping" note.
    try {
      await StopBackup()
      notify.progress(t('statusBackupStopping'))
    } catch (err) {
      notify.error(err)
    }
  }

  // Leave a scheduled job's edit without saving.
  const handleCancelJobEdit = () => {
    f.setEditingJobId(null)
    f.setScheduleTime('02:00')
    f.setRunAtStartup(false)
    f.setBackupDirs('')
    f.setExcludeList('')
    f.setBackupType('directory')
    notify.progress(t('statusEditCancelled'))
  }

  return { handleStartBackup, handleStopBackup, handleCancelJobEdit }
}
