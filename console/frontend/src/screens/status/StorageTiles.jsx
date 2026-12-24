import { useTranslation } from '../../i18n/i18nContext'
import ConnectionTile from './ConnectionTile'
import { reachabilityState } from './statusFormat'
import { formatDateTime } from '../../lib/format'

// Where backups go. Managed: ONE "Backup storage" tile with a state and when
// it was last checked, and nothing that names the server (R1); "not assigned
// yet" is neutral, not an error (ENR R3). Standalone: the servers this
// person configured, by name and host.
export default function StorageTiles({ pbs, managed, proxyMode }) {
  const { t, language } = useTranslation()
  const checked = (p) => (p.checked_at ? `${t('panelChecked')} ${formatDateTime(p.checked_at, language)}` : t('panelNeverChecked'))
  if (managed) {
    if (proxyMode) {
      return <ConnectionTile title={t('panelStorage')} state="unknown" lines={[t('panelStorageProxyUnknown')]} />
    }
    if (pbs.length === 0) {
      return <ConnectionTile title={t('panelStorage')} state="unknown" lines={[t('panelStorageNotAssigned')]} />
    }
    const states = pbs.map((p) => reachabilityState(p.reachable))
    const state = states.includes('down') ? 'down' : states.every((s) => s === 'ok') ? 'ok' : 'unknown'
    const newest = pbs.filter((p) => p.checked_at).sort((a, b) => String(b.checked_at).localeCompare(String(a.checked_at)))[0]
    const word = state === 'ok' ? t('panelStorageReachable') : state === 'down' ? t('panelStorageUnreachable') : t('panelStorageUnchecked')
    return <ConnectionTile title={t('panelStorage')} state={state} lines={[word, newest ? checked(newest) : null]} />
  }
  if (pbs.length === 0) return <div className="panel-empty">{t('panelNoDestinations')}</div>
  return pbs.map((p) => (
    <ConnectionTile key={p.id} title={p.name || p.id} state={reachabilityState(p.reachable)} lines={[p.host, p.datastore, checked(p)]} />
  ))
}
