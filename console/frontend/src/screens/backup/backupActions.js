import { StartBackup, StopBackup } from '../../lib/bindings'

// Back up now (Custom) and Stop: now (useTargets for the Back up now form),
// run (useBackupRun), app (useAppData, whose config holds the VSS default).
export default function makeBackupActions({ now, run, app }, notify, t) {
  // The service asks the management server first on an enrolled machine
  // (V4-RUN-AUDIT 1.3a); a refusal is this call's error, coded, and stays on
  // screen until dismissed (GUI audit 3.6, S9). No backup id is sent: the
  // service keys the run, and the server names what PBS sees.
  const backUpNow = async () => {
    if (!StartBackup) {
      notify.error(t('errNoRuntime'))
      return
    }
    const dirs = now.dirList()
    if (now.backupType === 'directory' && dirs.length === 0) {
      notify.error(t('errNeedDirectory'))
      return
    }
    if (now.backupType === 'machine' && now.selectedDrives.length === 0) {
      notify.error(t('errNeedDisk'))
      return
    }
    try {
      await StartBackup(now.backupType, dirs, now.selectedDrives, now.excludesForType(), '', !!app.config.usevss, '')
      run.setProgress(1)
      notify.progress(t('backupStarting'))
    } catch (err) {
      notify.error(err)
    }
  }

  const stopBackup = async () => {
    if (!StopBackup) {
      notify.error(t('errNoRuntime'))
      return
    }
    // The service winds the engine down (releases the VSS snapshot, discards
    // the partial index); the card clears when the run ends.
    try {
      await StopBackup()
      notify.progress(t('statusBackupStopping'))
    } catch (err) {
      notify.error(err)
    }
  }

  return { backUpNow, stopBackup }
}
