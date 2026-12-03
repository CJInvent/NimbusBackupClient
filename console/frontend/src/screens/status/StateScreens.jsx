import { useTranslation } from '../../i18n/i18nContext'
import Header from '../frame/Header'
import { localizeMessage } from '../../lib/messages'
import { brandOf } from '../../lib/brand'

// The two states that are a sentence and nothing else (docs/V4-GUI-AUDIT.md
// section 2, 3.1): the service is not answering, or this computer is still
// connecting to its management server. No fields, no errors that are not one.

export function ServiceDown({ brand = brandOf(null) }) {
  const { t } = useTranslation()
  return (
    <>
      <Header brand={brand} />
      <div className="container">
        <div className="card state-card" data-state="service-down" role="alert">
          <h2>{t('serviceDownTitle')}</h2>
          <p>{t('serviceDownText')}</p>
        </div>
      </div>
    </>
  )
}

export function Enrolling({ brand, cpStatus }) {
  const { t } = useTranslation()
  const err = cpStatus && cpStatus.last_error
  const every = (cpStatus && cpStatus.checkin_seconds) || 120
  return (
    <>
      <Header brand={brand} />
      <div className="container">
        <div className="card state-card" data-state="enrolling">
          <h2>{t('enrollingTitle')}</h2>
          <p>{t('enrollingText')}</p>
          {err && (
            <p className="state-detail" data-enroll-failed>
              {t('enrollingFailed', { n: every })}
              <br /><span className="hint-text">{localizeMessage(t, err)}</span>
            </p>
          )}
        </div>
      </div>
    </>
  )
}

// A standalone machine's first view: the two ways to set it up (3.1, 3.4,
// 3.5). Both lead to the Setup tab; neither is an error.
export function SetupPanel({ onSetup }) {
  const { t } = useTranslation()
  return (
    <div className="card setup-panel" data-setup-panel>
      <h2>{t('setupPanelTitle')}</h2>
      <p>{t('setupPanelText')}</p>
      <div className="setup-paths">
        <button type="button" className="btn btn-primary" onClick={onSetup}>{t('setupPanelManaged')}</button>
        <button type="button" className="btn" onClick={onSetup}>{t('setupPanelOwnStorage')}</button>
      </div>
    </div>
  )
}
