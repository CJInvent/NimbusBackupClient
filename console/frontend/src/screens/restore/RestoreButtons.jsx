import { useTranslation } from '../../i18n/i18nContext'

// Two buttons (3.9): restore into a folder (or in place), and download the
// selection as one zip file; Cancel while either runs. One button whose
// meaning a checkbox changed, without its label changing, is gone.
export default function RestoreButtons({ r, isInPlace, blocked }) {
  const { t } = useTranslation()
  const busy = r.restoreLoading || r.downloading
  return (
    <div className="restore-buttons">
      <button type="button" className="btn btn-primary" onClick={r.handleRestoreSnapshot} disabled={busy || blocked}>
        {r.restoreLoading ? t('restoring') : t(isInPlace ? 'restoreInPlace' : 'restoreToFolder')}
      </button>
      <button type="button" className="btn" onClick={r.handleDownloadSelection} disabled={busy || r.selectedPaths.size === 0}>
        {r.downloading ? t('downloading') : t('downloadZip')}
      </button>
      {busy && <button type="button" className="btn btn-danger" onClick={r.handleCancelRestore}>{t('cancel')}</button>}
      {r.selectedPaths.size === 0 && <span className="hint">{t('downloadZipNeedsSelection')}</span>}
    </div>
  )
}
