import { useTranslation } from '../i18n/i18nContext'

export { FONT_KEY, applyFont, storedFont, saveFont } from '../lib/font'

// The "Font" group under the text sizes in the A menu (V4-GUI-AUDIT 4.10).
export default function FontChoice({ value, onChange }) {
  const { t } = useTranslation()
  const options = [
    { value: 'default', label: t('fontDefault') },
    { value: 'easyread', label: t('fontEasyRead') },
  ]
  return (
    <div className="nc-font-group" role="group" aria-label={t('fontLabel')}>
      <div className="nc-dd-group">{t('fontLabel')}</div>
      <div className="nc-font-choice">
        {options.map((o) => (
          <button key={o.value} type="button" data-font-option={o.value}
            className={`nc-dd-option ${o.value === value ? 'selected' : ''}`}
            aria-pressed={o.value === value} onClick={() => onChange(o.value)}>
            <span>{o.label}</span>
          </button>
        ))}
      </div>
    </div>
  )
}
