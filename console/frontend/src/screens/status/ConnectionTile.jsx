import { useTranslation } from '../../i18n/i18nContext'

// One connection: a state with words beside the dot (never color alone), its
// lines, and optional details behind a disclosure (the management server's
// address and last error, 3.2 and 3.4).
export default function ConnectionTile({ title, state, lines, details }) {
  const { t } = useTranslation()
  const label = state === 'ok' ? t('panelOnline')
    : state === 'down' ? t('panelOffline')
      : t('panelUnknown')
  const icon = state === 'ok' ? '●' : state === 'down' ? '●' : '○'
  const more = (details || []).filter(Boolean)

  return (
    <div className={`panel-tile panel-tile-${state}`}>
      <div className="panel-tile-head">
        <span className="panel-tile-dot" aria-hidden="true">{icon}</span>
        <span className="panel-tile-title">{title}</span>
        <span className="panel-tile-state">{label}</span>
      </div>
      {lines.filter(Boolean).map((l, i) => (
        <div className="panel-tile-line" key={i}>{l}</div>
      ))}
      {more.length > 0 && (
        <details className="panel-tile-details">
          <summary>{t('panelDetails')}</summary>
          {more.map((l, i) => <div className="panel-tile-line" key={i}>{l}</div>)}
        </details>
      )}
    </div>
  )
}
