import { useTranslation } from '../../i18n/i18nContext'
import AboutSupport from './AboutSupport'
import BrandMark from '../../components/BrandMark'
import { brandOf } from '../../lib/brand'

// The About tab (docs/V4-GUI-AUDIT.md 3.11, 4.12): the MSP's name, mark and
// support contact on a managed machine, the neutral ones otherwise; the
// version and build (the commit) and this computer's name; and the credit and license the GPL asks
// for. No third-party link, image, offer or marketing list.
export default function AboutScreen({ active, appVersion, appBuild = '', hostname, brand = brandOf(null) }) {
  const { t } = useTranslation()
  return (
    <div className={`tab-content ${active ? 'active' : ''}`}>
      <h2 className="about-title">{t('aboutTitle')}</h2>
      <div className="about-head">
        <BrandMark brand={brand} size={64} />
        <h3>{brand.name}</h3>
        <p className="about-version">{t('version')} {appVersion}{appBuild && ` · ${t('build')} ${appBuild}`}</p>
        {hostname && <p>{t('thisComputer').replace('{name}', hostname)}</p>}
        {brand.org && <p>{t('managedFor', { org: brand.org })}</p>}
      </div>
      <AboutSupport brand={brand} />
      <section className="about-credit">
        <h4>{t('creditsTitle')}</h4>
        <p>{t('basedOn')}<br />{t('license')}</p>
      </section>
    </div>
  )
}
