import { useTranslation } from '../i18n/i18nContext'
import Sym from './Sym'

// "Elevate permissions" (docs/V4-LOCAL-API.md 6.1), with the line saying what
// changes. Hidden, not disabled, when this window is already elevated or the
// service has not yet said who it is: a control a person may not use is not
// drawn (rule 10). The service refuses the work either way; this only offers
// the way to ask for the rights. `tab` is the tab the elevated window shows;
// `settings` swaps the line for the one that fits the Setup and Jobs tabs.
export default function ElevateButton({ elevation, tab, settings = false, onElevate }) {
  const { t } = useTranslation()
  if (!elevation || !elevation.known || elevation.elevated) return null
  return (
    <div className="elevate">
      <button type="button" className="btn" onClick={() => onElevate(tab)}>
        <Sym name="shield" /> {t('elevateButton')}
      </button>
      <p className="hint">{t(settings ? 'elevateHintSettings' : 'elevateHint')}</p>
    </div>
  )
}
