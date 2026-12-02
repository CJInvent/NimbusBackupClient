import { useTranslation } from '../../i18n/i18nContext'
import { formatDateTime } from '../../lib/format'
import { localizeMessage } from '../../lib/messages'

// Connecting this computer to a management server (3.4). Only a standalone
// machine has the Setup tab, so this is the hand-install path: the address
// and the one-time enrollment token, the fingerprint under Advanced. Once it
// is enrolled there is nothing here to change (re-enrollment is the portal's).
export default function ControlServerCard({ cpStatus, cpForm, setCpForm, onSave }) {
  const { t, language } = useTranslation()
  const cp = cpStatus || {}
  return (
    <div className="card cp-card">
      <h3>{t('mgmtServerTitle')}</h3>
      <div className="hint-text">{t('mgmtServerHint')}</div>
      {cp.configured && (
        <div className="cp-status">
          <span className={'cp-dot ' + (cp.connected ? 'ok' : 'err')}></span>
          <span>{cp.connected ? t('panelConnected') : t('panelNotConnected')}</span>
          {cp.last_checkin && <span className="hint-text">{t('panelLastCheckin')} {formatDateTime(cp.last_checkin, language)}</span>}
          {!cp.connected && cp.last_error && <span className="hint-text">{localizeMessage(t, cp.last_error)}</span>}
        </div>
      )}
      <div className="form-group">
        <label htmlFor="cp-url">{t('controlServerUrlLabel')}</label>
        <input id="cp-url" type="text" placeholder="https://nimbus.example.com" value={cpForm.url} onChange={(e) => setCpForm({ ...cpForm, url: e.target.value })} />
      </div>
      <div className="form-group">
        <label htmlFor="cp-token">{t('controlServerTokenLabel')}</label>
        <input id="cp-token" type="password" placeholder={t('controlServerTokenPh')} value={cpForm.token} onChange={(e) => setCpForm({ ...cpForm, token: e.target.value })} />
      </div>
      <details className="form-advanced">
        <summary>{t('advanced')}</summary>
        <div className="form-group">
          <label htmlFor="cp-fp">{t('controlServerFpLabel')}</label>
          <input id="cp-fp" type="text" placeholder={t('controlServerFpPh')} value={cpForm.fp} onChange={(e) => setCpForm({ ...cpForm, fp: e.target.value })} />
        </div>
      </details>
      <div className="form-actions">
        <button type="button" className="btn btn-secondary" onClick={onSave}>{t('controlServerSave')}</button>
      </div>
    </div>
  )
}
