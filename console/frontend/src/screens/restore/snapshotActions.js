import { ListSnapshots, ListSnapshotContents, GetSnapshotMeta } from '../../lib/bindings'
import { isVolumeSnapshot } from '../../lib/snapshots'

// "Backups of this computer", open one, reload one (GUI audit 3.9, S10). r
// is the restore model (useRestore), made per render over the current state.
// No backup ID is asked or sent: the service resolves this computer's.
export default function makeSnapshotActions(r, { notify, t }) {
  const handleListSnapshots = async () => {
    if (!ListSnapshots) {
      notify.error(t('errNoRuntime'))
      return
    }
    r.setSnapshotsLoading(true)
    r.setSelectedSnapshot(null)
    r.setSnapshotEntries([])
    r.setSelectedPaths(new Set())
    r.setExpandedDirs(new Set())

    try {
      const snaps = await ListSnapshots('', '')
      // Newest first: the list is "what can I get back", and the latest is
      // what is wanted most.
      r.setSnapshots((snaps || []).slice().sort((a, b) => (b.unix || 0) - (a.unix || 0)))
    } catch (err) {
      notify.error(err)
    } finally {
      r.setSnapshotsLoading(false)
      r.setSnapshotsLoaded(true)
    }
  }

  const handleSelectSnapshot = async (snap, forceRefresh = false) => {
    if (!ListSnapshotContents) {
      notify.error(t('errNoRuntime'))
      return
    }
    r.setSelectedSnapshot(snap)
    r.setSnapshotMeta(null)
    r.setSnapshotEntries([])
    r.setSelectedPaths(new Set())
    r.setExpandedDirs(new Set())
    r.setImageDisk(null)
    r.setImageTruncated(false)
    // Volume (disk image) snapshots have no pxar catalog to list — the panel
    // shows the disks with a Browse-files button per disk instead.
    if (isVolumeSnapshot(snap)) {
      notify.progress(t('volumeSnapSelected'))
      return
    }
    notify.progress(t('loadingSnapshotContents'))
    const effectiveBackupId = snap.backup_id
    try {
      // Backend uses the snapshot's actual backup_id (snap.backup_id) so multi-folder
      // backups list their real contents, not the partial search term.
      const entries = await ListSnapshotContents('', effectiveBackupId, snap.unix, forceRefresh)
      r.setSnapshotEntries(entries || [])
      notify.ok(`${(entries || []).length} ${t('entriesLoaded')}`)
    } catch (err) {
      notify.error(err)
    }
    // Meta is informational — fire-and-forget. The listing call above has
    // already populated the cache, so this is a cheap cache hit. Failure is
    // silent: legacy snapshots simply have no sidecar.
    if (GetSnapshotMeta) {
      try {
        const meta = await GetSnapshotMeta('', effectiveBackupId, snap.unix)
        if (meta) r.setSnapshotMeta(meta)
      } catch (_err) {
        // ignored — banner stays hidden
      }
    }
  }

  const handleReloadSnapshot = async () => {
    if (!r.selectedSnapshot) return
    await handleSelectSnapshot(r.selectedSnapshot, true)
  }

  return { handleListSnapshots, handleSelectSnapshot, handleReloadSnapshot }
}
