// Load a past run's folders back into the Back up now form (its redesign as
// "Run again" is GUI audit S11).
export default function makeHistoryActions({ now }, notify, t) {
  const handleRerun = (job) => {
    now.load({ backupType: 'directory', backupDirs: job.backupDirs })
    notify.ok(t('configLoaded'))
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }
  return { handleRerun }
}
