import { useTranslation } from '../../i18n/i18nContext'

const STATE = { testing: 'statusTesting', online: 'statusOnline', offline: 'statusOffline' }

// The configured storage server, one tile each (3.5: tiles, not a table). A
// standalone machine has one; an older configuration may hold more, and then
// "Use for backups" picks which one backups go to.
export default function ServerTiles({ pbsServers, defaultPBSID, serverStatus, onTest, onEdit, onSetDefault, onDelete }) {
  const { t } = useTranslation()
  const many = pbsServers.length > 1
  return (
    <div className="server-tiles">
      {pbsServers.map((server) => {
        const st = serverStatus[server.id]
        return (
          <div className={`card server-tile server-${st || 'untested'}`} key={server.id} data-server={server.id}>
            <h3>{server.name}{many && server.id === defaultPBSID ? ` · ${t('inUse')}` : ''}</h3>
            <div className="server-line">{server.baseurl}</div>
            <div className="server-line">{t('datastore')}: {server.datastore}{server.namespace ? ` / ${server.namespace}` : ''}</div>
            <div className="server-line">{t(STATE[st] || 'statusNotTested')}</div>
            <div className="form-actions">
              <button type="button" onClick={() => onTest(server.id)}>{t('testBtn')}</button>
              <button type="button" onClick={() => onEdit(server)}>{t('editBtn')}</button>
              {many && server.id !== defaultPBSID && (
                <button type="button" className="btn btn-secondary" onClick={() => onSetDefault(server.id)}>{t('useForBackups')}</button>
              )}
              <button type="button" className="btn btn-danger" onClick={() => onDelete(server.id)}>{t('deleteBtn')}</button>
            </div>
          </div>
        )
      })}
    </div>
  )
}
