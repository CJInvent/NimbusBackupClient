import { useTranslation } from '../../i18n/i18nContext'
import { localizeMessage } from '../../lib/messages'

// What this computer found about its own security (3.10): coded by the
// service ([NB-4001] ...), worded here with what to do. The same findings go
// to the management server with the inventory.
export default function SecurityWarnings({ warnings }) {
  const { t } = useTranslation()
  if (!warnings || warnings.length === 0) return null
  return (
    <div className="warn-box security-warning-banner" role="status">
      <strong>{t('securityWarningTitle')}</strong>
      <ul className="security-list">
        {warnings.map((w, i) => <li key={i}>{localizeMessage(t, w)}</li>)}
      </ul>
    </div>
  )
}
