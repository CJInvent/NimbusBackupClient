import { useTranslation } from '../../i18n/i18nContext'
import ControlServerCard from './ControlServerCard'
import ServerWelcome from './ServerWelcome'
import ServerForm from './ServerForm'
import ServerTiles from './ServerTiles'
import StatusNotice from '../frame/StatusNotice'

// The Setup tab, standalone only (3.4, 3.5): connect to a management server,
// or set up this computer's own backup storage (one server, CJ's Q2). srv is
// usePbsServers with its actions; cp is the management-server card's state.
export default function SetupScreen({ active, srv, cp, status }) {
  const { t } = useTranslation()
  const none = srv.pbsServers.length === 0
  return (
    <div className={`tab-content ${active ? 'active' : ''}`}>
      <ControlServerCard cpStatus={cp.cpStatus} cpForm={cp.cpForm} setCpForm={cp.setCpForm} onSave={cp.saveControlServer} />
      <h2>{t('storageSetupTitle')}</h2>
      {none && <ServerWelcome />}
      {!none && (
        <ServerTiles
          pbsServers={srv.pbsServers}
          defaultPBSID={srv.defaultPBSID}
          serverStatus={srv.serverStatus}
          onTest={srv.handleTestPBSConnection}
          onEdit={srv.handleEditServer}
          onSetDefault={srv.handleSetDefaultPBS}
          onDelete={srv.handleDeletePBSServer}
        />
      )}
      {(none || srv.editingServer) && (
        <ServerForm
          first={none}
          editingServer={srv.editingServer}
          serverFormData={srv.serverFormData}
          setServerFormData={srv.setServerFormData}
          onAdd={srv.handleAddPBSServer}
          onUpdate={srv.handleUpdatePBSServer}
          onCancel={srv.handleCancelEdit}
        />
      )}
      <StatusNotice status={status} show={active} />
    </div>
  )
}
