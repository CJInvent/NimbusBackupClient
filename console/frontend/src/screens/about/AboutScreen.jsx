import { useTranslation } from '../../i18n/i18nContext'
import AboutLists from './AboutLists'
import AboutSupport from './AboutSupport'
import BrandMark from '../../components/BrandMark'
import { brandOf } from '../../lib/brand'

// The About tab (docs/V4-GUI-AUDIT.md 3.11, 4.12): the MSP's name, mark and
// support contact on a managed machine, the neutral ones otherwise; the
// version; and the credit and license the GPL asks for. No third-party link,
// image or offer.
export default function AboutScreen({ active, appVersion, brand = brandOf(null) }) {
  const { t } = useTranslation()
  return (
    <div className={`tab-content ${active ? 'active' : ''}`}>
      <h2 className="about-title">{t('aboutTitle')}</h2>
      <div className="about-head">
        <BrandMark brand={brand} size={64} />
        <h3>{brand.name}</h3>
        <p className="about-version">{t('version')} {appVersion}</p>
        {brand.org && <p>{t('managedFor', { org: brand.org })}</p>}
      </div>
      <AboutSupport brand={brand} />
      <AboutLists />
      <p className="about-credit">
        {t('basedOn')}<br />
        {t('license')}<br />
        {t('techStack')}
      </p>
    </div>
  )
}
