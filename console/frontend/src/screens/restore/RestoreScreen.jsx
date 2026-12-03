import { useTranslation } from '../../i18n/i18nContext'
import RestoreHeader from './RestoreHeader'
import SearchPanel from './SearchPanel'
import SnapshotGrid from './SnapshotGrid'
import SnapshotMetaBanner from './SnapshotMetaBanner'
import SnapshotContents from './SnapshotContents'
import RestoreForm from './RestoreForm'
import ElevateButton from '../../components/ElevateButton'

// The Restore tab (3.9). r is the restore model (hooks/useRestore); it reads
// "Backups of this computer" when the tab is first opened. On a managed
// machine the tab exists only when the organization permits file restore
// (tabsFor), and has no search and no restore of another computer's backup.
export default function RestoreScreen({ active, r, managed, hostname, systemInfo, elevation, onElevate }) {
  const { t } = useTranslation()
  return (
    <div className={`tab-content ${active ? 'active' : ''}`}>
      <h2>{t('restoreTitle')}</h2>
      <ElevateButton elevation={elevation} tab="restore" onElevate={onElevate} />

      <RestoreHeader r={r} managed={managed} />

      {!managed && r.showSearch && <SearchPanel r={r} />}

      <SnapshotGrid r={r} />

      {r.selectedSnapshot && r.snapshotMeta && <SnapshotMetaBanner snapshotMeta={r.snapshotMeta} />}

      {r.selectedSnapshot && <SnapshotContents r={r} />}

      {r.selectedSnapshot && <RestoreForm r={r} managed={managed} hostname={hostname} systemInfo={systemInfo} />}
    </div>
  )
}
