import { useTranslation } from '../../i18n/i18nContext'
import { backupKindLabel } from '../../lib/snapshots'
import { formatDateTime, fromUnix } from '../../lib/format'

// "Backups of this computer", newest first, one card each: when, and what
// it is of (a folder, or the whole disk). No backup ID (R1).
export default function SnapshotGrid({ r }) {
  const { t, language } = useTranslation()
  return (
    <div className="snapshot-list">
      <h3>{t('backupsOfThisComputer')}</h3>
      {r.snapshotsLoading && <p className="hint">{t('lookingForBackups')}</p>}
      {!r.snapshotsLoading && r.snapshotsLoaded && r.snapshots.length === 0 && <p className="hint">{t('noBackupsYet')}</p>}
      <div className="grid">
        {r.snapshots.map((snap) => {
          const isActive = r.selectedSnapshot && r.selectedSnapshot.id === snap.id && r.selectedSnapshot.backup_id === snap.backup_id
          return (
            <div
              key={`${snap.backup_id}@${snap.unix}`}
              className={'card selectable' + (isActive ? ' nc-selected' : '')}
              onClick={() => r.handleSelectSnapshot(snap)}
            >
              <h3>{formatDateTime(fromUnix(snap.unix), language)}</h3>
              <p className="snapshot-kind" title={backupKindLabel(t, snap)}>{backupKindLabel(t, snap)}</p>
              <button type="button" className="btn snapshot-pick">
                {isActive ? t('snapshotSelected') : t('selectSnapshot')}
              </button>
            </div>
          )
        })}
      </div>
    </div>
  )
}
