import { useTranslation } from '../../i18n/i18nContext'

// Shown while no storage server is configured (a standalone machine). The
// upstream vendor's storage offer that stood here is gone (V4-GUI-AUDIT S3).
export default function ServerWelcome() {
  const { t } = useTranslation()
  return (
    <div className="info-box welcome-box">
      <strong>{t('welcomeMessage')}</strong> {t('welcomeText')}
    </div>
  )
}
