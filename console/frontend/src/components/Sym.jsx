import { useTranslation } from '../i18n/i18nContext'
import { SYMBOLS } from '../lib/symbols'

// One symbol from lib/symbols.js, with its label for screen readers.
export default function Sym({ name }) {
  const { t } = useTranslation()
  const s = SYMBOLS[name]
  if (!s) return null
  return <span className="sym" role="img" aria-label={t(s.label)}>{s.glyph}</span>
}
