import { useTranslation } from '../../i18n/i18nContext'

// The standalone machine's backup storage (3.5, CJ's Q2): name, address, API
// token ID and secret, datastore; namespace and certificate fingerprint under
// Advanced. No Server ID (generated from the name) and no description.
// `first` is the form shown while none is configured, with the token tip.
export default function ServerForm({ first, editingServer, serverFormData, setServerFormData, onAdd, onUpdate, onCancel }) {
  const { t } = useTranslation()
  const set = (field) => (e) => setServerFormData({ ...serverFormData, [field]: e.target.value })
  const field = (key, label, type = 'text', placeholder = '') => (
    <div className="form-group">
      <label htmlFor={`srv-${key}`}>{t(label)}</label>
      <input id={`srv-${key}`} type={type} value={serverFormData[key] || ''} onChange={set(key)} placeholder={placeholder} />
    </div>
  )
  return (
    <div className="card">
      <h3>{editingServer ? t('editServer') : t('addYourServer')}</h3>
      {field('name', 'serverName', 'text', t('phServerName'))}
      {field('baseurl', 'serverURL', 'text', 'https://pbs.example.com:8007')}
      {field('authid', 'apiTokenId', 'text', 'backup@pbs!token-name')}
      {field('secret', 'secret', 'password', serverFormData.secret_set ? t('secretKeepPh') : 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx')}
      {field('datastore', 'datastore', 'text', 'backups')}
      <details className="form-advanced">
        <summary>{t('advanced')}</summary>
        {field('namespace', 'namespace', 'text', 'clients')}
        {field('certfingerprint', 'certFingerprint', 'text', 'AA:BB:CC:DD:...')}
      </details>
      <div className="form-actions">
        {editingServer ? (
          <>
            <button type="button" onClick={onUpdate}>{t('update')}</button>
            <button type="button" className="btn btn-secondary" onClick={onCancel}>{t('cancel')}</button>
          </>
        ) : (
          <button type="button" onClick={onAdd}>{t('addFirstServer')}</button>
        )}
      </div>
      {first && (
        <div className="info-box form-tip">
          <strong>{t('tipTitle')}</strong> {t('tipAPIToken')}<br />
          {t('tipAPITokenPath')}
        </div>
      )}
    </div>
  )
}
