import {
  ListPBSServers, GetDefaultPBSID, AddPBSServer, UpdatePBSServer, DeletePBSServer,
  SetDefaultPBSServer, TestPBSConnection, GetServerFingerprint, PinPBSServerFingerprint,
} from '../../lib/bindings'
import { emptyServerForm } from '../../hooks/usePbsServers'

// True when a connection failure is an unverified-certificate error (self-signed
// PBS with no fingerprint pinned). These are recoverable via trust-on-first-use.
// The service says so with NB-1011 (the console's TestPBSConnection); this
// used to match words in the TLS error.
const isCertError = (err) => /\[NB-1011\]/.test(String(err))

// The storage-server handlers, made per render over the current state
// (s: usePbsServers) as they were when they lived in App.jsx.
export default function makeServerActions(s, notify, t, ask) {
  const loadPBSServers = async () => {
    try {
      if (ListPBSServers) {
        const servers = await ListPBSServers()
        s.setPbsServers(servers || [])
      }
      if (GetDefaultPBSID) {
        const defaultID = await GetDefaultPBSID()
        s.setDefaultPBSID(defaultID || '')
      }
    } catch (err) {
      console.error('Failed to load PBS servers:', err)
      notify.error(`${t('statusServerLoadError')} ${err}`)
    }
  }

  const handleAddPBSServer = async () => {
    if (!AddPBSServer) {
      notify.error(t('errNoRuntime'))
      return
    }

    try {
      // Generate ID from name if not provided
      if (!s.serverFormData.id) {
        s.serverFormData.id = s.serverFormData.name.toLowerCase().replace(/[^a-z0-9]/g, '-')
      }

      await AddPBSServer(s.serverFormData)
      notify.ok(t('statusServerAdded'))

      // Reset form and reload
      s.setServerFormData(emptyServerForm())
      s.setEditingServer(null)
      await loadPBSServers()
    } catch (err) {
      notify.error(`${t('errPrefix')}: ${err}`)
    }
  }

  const handleUpdatePBSServer = async () => {
    if (!UpdatePBSServer) {
      notify.error(t('errNoRuntime'))
      return
    }

    try {
      await UpdatePBSServer(s.serverFormData)
      notify.ok(t('statusServerUpdated'))

      // Reset form and reload
      s.setServerFormData(emptyServerForm())
      s.setEditingServer(null)
      await loadPBSServers()
    } catch (err) {
      notify.error(`${t('errPrefix')}: ${err}`)
    }
  }

  const handleDeletePBSServer = async (id) => {
    if (!DeletePBSServer) {
      notify.error(t('errNoRuntime'))
      return
    }

    const yes = await ask({
      title: t('deleteServerTitle'),
      message: t('confirmDeleteServer').replace('{id}', id),
      confirmLabel: t('deleteServerGo'),
      danger: true,
    })
    if (!yes) {
      return
    }

    try {
      await DeletePBSServer(id)
      notify.ok(t('statusServerDeleted'))
      await loadPBSServers()
    } catch (err) {
      notify.error(`${t('errPrefix')}: ${err}`)
    }
  }

  const handleSetDefaultPBS = async (id) => {
    if (!SetDefaultPBSServer) {
      notify.error(t('errNoRuntime'))
      return
    }

    try {
      await SetDefaultPBSServer(id)
      s.setDefaultPBSID(id)
      notify.ok(t('statusServerSetDefault').replace('{id}', id))
    } catch (err) {
      notify.error(`${t('errPrefix')}: ${err}`)
    }
  }

  const handleTestPBSConnection = async (id) => {
    if (!TestPBSConnection) {
      notify.error(t('errNoRuntime'))
      return
    }

    try {
      s.setServerStatus(prev => ({ ...prev, [id]: 'testing' }))
      await TestPBSConnection(id)
      s.setServerStatus(prev => ({ ...prev, [id]: 'online' }))
      notify.ok(t('statusConnectionSuccess').replace('{id}', id))
    } catch (err) {
      const server = s.pbsServers.find(x => x.id === id)
      // Self-signed cert + no fingerprint yet: offer to discover and pin it (TOFU).
      if (isCertError(err) && server && !(server.certfingerprint || '').trim() &&
          GetServerFingerprint && PinPBSServerFingerprint) {
        try {
          const fp = await GetServerFingerprint(server.baseurl)
          const pin = await ask({
            title: t('tofuTitle'),
            message: t('tofuConfirm').replace('{host}', server.baseurl).replace('{fp}', fp),
            confirmLabel: t('tofuPin'),
          })
          if (pin) {
            await PinPBSServerFingerprint(id, fp)
            await loadPBSServers()
            await TestPBSConnection(id)
            s.setServerStatus(prev => ({ ...prev, [id]: 'online' }))
            notify.ok(t('statusFingerprintPinned'))
            return
          }
        } catch (fpErr) {
          notify.error(`${t('statusFingerprintFailed')} ${fpErr}`)
          s.setServerStatus(prev => ({ ...prev, [id]: 'offline' }))
          return
        }
      }
      s.setServerStatus(prev => ({ ...prev, [id]: 'offline' }))
      notify.error(`${t('statusConnectionFailed')} ${err}`)
    }
  }

  const handleEditServer = (server) => {
    // A listed server carries no secret at all (the service's list cannot),
    // so the form starts from the empty one: the secret field is '' and an
    // unchanged form keeps the stored token.
    s.setServerFormData({ ...emptyServerForm(), ...server })
    s.setEditingServer(server.id)
  }

  const handleCancelEdit = () => {
    s.setServerFormData(emptyServerForm())
    s.setEditingServer(null)
  }

  return {
    handleAddPBSServer, handleUpdatePBSServer, handleDeletePBSServer, handleSetDefaultPBS,
    handleTestPBSConnection, handleEditServer, handleCancelEdit,
  }
}
