import { useTranslation } from '../../i18n/i18nContext'
import ExchangeOptions from './ExchangeOptions'

// This computer's backup settings, standalone only (3.6, S8): the upload
// cap and, where Exchange is installed, its post-backup tasks. On a managed
// machine they are the organization's (check-in policy), so this card is not
// there. They were on the Backup tab before and were never saved.
export default function MachineSettings({ config, setConfig, exchangeStatus, exchangeLogMode, onSave }) {
  const { t } = useTranslation()
  return (
    <section className="card machine-settings">
      <h3 className="card-title">{t('machineSettingsTitle')}</h3>
      <div className="form-group">
        <label>{t('uploadLimitLabel')}</label>
        <input
          type="number"
          min="0"
          step="1"
          value={config.upload_limit_mbps || 0}
          onChange={(e) => setConfig({ ...config, upload_limit_mbps: e.target.value })}
        />
        <div className="hint">{t('uploadLimitHint')}</div>
      </div>
      {exchangeStatus.installed && (
        <ExchangeOptions config={config} setConfig={setConfig} exchangeStatus={exchangeStatus} exchangeLogMode={exchangeLogMode} />
      )}
      <button type="button" className="btn btn-primary" onClick={onSave}>{t('machineSettingsSave')}</button>
    </section>
  )
}
