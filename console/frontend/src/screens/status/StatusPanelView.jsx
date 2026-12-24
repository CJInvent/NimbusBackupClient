import { useTranslation } from '../../i18n/i18nContext'
import ConnectionTile from './ConnectionTile'
import LiveRun from './LiveRun'
import RecentRuns from './RecentRuns'
import StorageTiles from './StorageTiles'
import { formatDateTime } from '../../lib/format'
import { localizeMessage } from '../../lib/messages'

// The status page (3.2): the Status tab of every state, and all a locked
// console shows. On a managed machine it names no backup server, datastore,
// namespace or backup id (R1): storage is one "Backup storage" tile.
export default function StatusPanelView({ version, hostname, conns, active, recent, serviceUp, managed, locked }) {
  const { t, language } = useTranslation()
  const pbs = (conns && conns.pbs) || []
  const cp = (conns && conns.control_plane) || {}

  return (
    <div className="panel">
      <header className="panel-head">
        <div>
          <h1 className="panel-title">{t('panelTitle')}</h1>
          <div className="panel-sub">{hostname || ''}{version ? ` · ${version}` : ''}</div>
        </div>
        {locked && <div className="panel-managed">{t('panelManagedNotice')}</div>}
      </header>

      <section className="panel-section">
        <h2 className="panel-h2">{t('panelConnections')}</h2>
        <div className="panel-tiles">
          <ConnectionTile
            title={t('panelService')}
            state={serviceUp ? 'ok' : 'down'}
            lines={[serviceUp ? t('panelServiceRunning') : t('panelServiceDown')]}
          />
          <ConnectionTile
            title={t('panelMgmtServer')}
            state={!cp.configured ? 'unknown' : cp.connected ? 'ok' : 'down'}
            lines={[
              !cp.configured ? t('panelNotManaged') : cp.connected ? t('panelConnected') : t('panelNotConnected'),
              cp.configured && cp.last_success ? `${t('panelLastCheckin')} ${formatDateTime(cp.last_success, language)}` : null,
            ]}
            details={cp.configured ? [cp.server_host, cp.last_error ? localizeMessage(t, cp.last_error) : null] : null}
          />
          <StorageTiles pbs={pbs} managed={managed} proxyMode={!!(conns && conns.proxy_mode)} />
        </div>
      </section>

      <section className="panel-section">
        <h2 className="panel-h2">{t('panelRunningNow')}</h2>
        <LiveRun run={active} serverTime={conns && conns.server_time} />
      </section>

      <RecentRuns recent={recent} />
    </div>
  )
}
