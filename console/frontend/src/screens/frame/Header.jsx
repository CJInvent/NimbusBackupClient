import { useTranslation } from '../../i18n/i18nContext'
import HeaderControls from '../../components/HeaderControls'
import BrandMark from '../../components/BrandMark'
import { brandOf } from '../../lib/brand'

// The window's header: the MSP's name and mark on a managed machine, the
// neutral ones otherwise; under it, whose computer this is.
export default function Header({ brand = brandOf(null), elevated = false }) {
  const { t } = useTranslation()
  return (
    <div className="header">
      <div className="header-row">
        <div className="header-brand">
          <BrandMark brand={brand} size={36} />
          <div>
            <h1>{brand.name}</h1>
            <p>{brand.org ? t('managedFor', { org: brand.org }) : t('appSubtitle')}</p>
          </div>
        </div>
        {elevated && <span className="badge badge-admin">{t('adminBadge')}</span>}
        <HeaderControls brand={brand} />
      </div>
    </div>
  )
}
