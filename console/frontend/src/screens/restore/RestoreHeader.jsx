import { useTranslation } from '../../i18n/i18nContext'

// The top of the Restore tab (3.9): it starts at "Backups of this computer",
// with Refresh, and on a standalone computer the file search. A managed
// computer has no search here: finding files across backups is the server's
// browse (Q1).
export default function RestoreHeader({ r, managed }) {
  const { t } = useTranslation()
  return (
    <div className="restore-head">
      <button type="button" className="btn" onClick={r.handleListSnapshots} disabled={r.snapshotsLoading}>{t('refresh')}</button>
      {!managed && (
        <button type="button" className="btn" onClick={() => r.setShowSearch(v => !v)} aria-expanded={!!r.showSearch}>
          {t(r.showSearch ? 'searchHide' : 'searchTitle')}
        </button>
      )}
    </div>
  )
}
