import { useTranslation } from '../../i18n/i18nContext'

// Whom to call: the MSP's support contact, each line only when it is set.
// Nothing at all on a standalone machine (there is no MSP to name).
export default function AboutSupport({ brand }) {
  const { t } = useTranslation()
  if (!brand.email && !brand.phone && !brand.url) {
    return null
  }
  return (
    <div className="card about-support">
      <h3>{t('supportTitle')}</h3>
      <ul>
        {brand.email && <li>{t('supportEmail')}: <a href={`mailto:${brand.email}`}>{brand.email}</a></li>}
        {brand.phone && <li>{t('supportPhone')}: <a href={`tel:${brand.phone.replace(/[^+0-9]/g, '')}`}>{brand.phone}</a></li>}
        {brand.url && <li>{t('supportWeb')}: <a href={brand.url} target="_blank" rel="noopener noreferrer">{brand.url}</a></li>}
      </ul>
    </div>
  )
}
