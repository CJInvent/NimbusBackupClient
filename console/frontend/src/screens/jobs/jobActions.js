import { SaveScheduledJob, UpdateScheduledJob, DeleteScheduledJob, RunJobNow } from '../../lib/bindings'
import { compileSchedule } from '../../lib/schedule'

// The jobs: run one now (the organization's or this computer's), and create,
// edit and delete this computer's own. jobs is useScheduler, editor
// useJobEditor, run useBackupRun; ask is the in-app dialog.
export default function makeJobActions({ jobs, editor, run }, notify, t, ask) {
  const runJob = async (job) => {
    try {
      await RunJobNow(job.id)
      run.setProgress(1)
      notify.progress(t('jobStarting').replace('{name}', job.name))
    } catch (err) {
      notify.error(err)
    }
  }

  const saveJob = async () => {
    const g = editor.targets
    const name = editor.name.trim()
    if (!name) {
      notify.error(t('jobNameRequired'))
      return
    }
    const dirs = g.dirList()
    if (g.backupType === 'directory' && dirs.length === 0) {
      notify.error(t('errNeedDirectory'))
      return
    }
    if (g.backupType === 'machine' && g.selectedDrives.length === 0) {
      notify.error(t('errNeedDisk'))
      return
    }
    let schedule
    try {
      schedule = compileSchedule(editor.schedule)
    } catch (e) {
      notify.error(t('jobTimeInvalid'))
      return
    }
    const isNew = editor.editing === 'new'
    const job = {
      id: isNew ? '' : editor.editing,
      name,
      schedule,
      scheduleTime: '',
      runAtStartup: editor.schedule.preset === 'startup' || editor.runAtStartup,
      backupType: g.backupType,
      backupDirs: g.backupType === 'directory' ? dirs : [],
      diskTargets: g.backupType === 'machine' ? g.selectedDrives : [],
      excludeList: g.excludesForType(),
      useVSS: editor.useVSS,
    }
    try {
      if (isNew) await SaveScheduledJob(job)
      else await UpdateScheduledJob(job)
      editor.close()
      await jobs.reloadJobs()
      notify.ok(t(isNew ? 'jobCreated' : 'jobUpdated').replace('{name}', name))
    } catch (err) {
      notify.error(err)
    }
  }

  const deleteJob = async (job) => {
    const yes = await ask({
      title: t('deleteJobTitle').replace('{name}', job.name),
      message: t('deleteJobConfirm'),
      confirmLabel: t('deleteJob'),
      danger: true,
    })
    if (!yes) return
    try {
      await DeleteScheduledJob(job.id)
      if (editor.editing === job.id) editor.close()
      await jobs.reloadJobs()
      notify.ok(t('jobDeleted').replace('{name}', job.name))
    } catch (err) {
      notify.error(err)
    }
  }

  return { runJob, saveJob, deleteJob, newJob: () => editor.open(null), editJob: (job) => editor.open(job), cancelEdit: editor.close }
}
