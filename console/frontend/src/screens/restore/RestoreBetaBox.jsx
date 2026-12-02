import { useTranslation } from '../../i18n/i18nContext'
import Sym from '../../components/Sym'

// BETA Warning
export default function RestoreBetaBox() {
  const { t } = useTranslation()
  return (
    <div className="warn-box" style={{marginBottom: '20px'}}>
      <strong>{t('restoreBetaTitle')}</strong>
      <p style={{margin: '8px 0 0 0', fontSize: '14px'}}>
        {t('restoreBetaIntro')}
        <br/><Sym name="success" /> {t('restoreBetaFilesDirs')}
        <br/><Sym name="success" /> {t('restoreBetaSelective')}
        <br/><Sym name="success" /> {t('restoreBetaTimestamps')}
        <br/><Sym name="failure" /> {t('restoreBetaACLs')}
      </p>
    </div>
  )
}
