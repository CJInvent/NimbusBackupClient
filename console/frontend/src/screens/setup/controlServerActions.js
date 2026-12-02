import { SaveControlServerConfig, GetControlServerStatus } from '../../lib/bindings'

// Save the control-server form (address, one-time token, fingerprint) and
// read the status back.
export default function makeSaveControlServer({ cpForm, setCpForm, setCpStatus }, notify, t) {
  return async () => {
    if (!SaveControlServerConfig) return
    try {
      await SaveControlServerConfig((cpForm.url || '').trim(), (cpForm.token || '').trim(), (cpForm.fp || '').trim())
      setCpForm(f => ({ ...f, token: '' })) // one-time token never lingers in the form
      notify.ok(t('controlServerSaved'))
      const st = await GetControlServerStatus()
      setCpStatus(st)
    } catch (e) {
      notify.error((e && e.message ? e.message : String(e)))
    }
  }
}
