import { SaveBackupSettings } from '../../lib/bindings'

// Save this computer's backup settings (standalone): the service merges the
// four keys and refuses anything else (POST /config/save).
export default function makeSaveMachineSettings({ app }, notify, t) {
  return async () => {
    const mbps = Number(app.config.upload_limit_mbps || 0)
    if (!Number.isFinite(mbps) || mbps < 0) {
      notify.error(t('uploadLimitInvalid'))
      return
    }
    try {
      await SaveBackupSettings({
        usevss: !!app.config.usevss,
        upload_limit_mbps: mbps,
        exchange_aware: !!app.config.exchange_aware,
        exchange_log_truncation: !!app.config.exchange_log_truncation,
      })
      notify.ok(t('machineSettingsSaved'))
    } catch (err) {
      notify.error(err)
    }
  }
}
