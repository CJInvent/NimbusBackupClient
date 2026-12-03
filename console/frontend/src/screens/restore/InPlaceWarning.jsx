import { useTranslation } from '../../i18n/i18nContext'

// In place: what it overwrites, and a backup made on another computer. A
// standalone computer may restore it here deliberately (the box); a managed
// one may not: restoring another computer's backup belongs in the portal
// (Q1), so the reason is shown and the restore is blocked.
export default function InPlaceWarning({ r, crossHost, managed, hostname }) {
  const { t } = useTranslation()
  const src = r.snapshotMeta?.hostname || '?'
  return (
    <div className="err-box in-place-warning">
      <div>{t('inPlaceWarning').replace('{path}', r.snapshotMeta?.original_path || '?')}</div>
      {crossHost && managed && <div className="in-place-blocked">{t('crossHostManaged').replace('{src}', src)}</div>}
      {crossHost && !managed && (
        <label className="check-line">
          <input
            type="checkbox"
            checked={r.restoreAllowCrossHost}
            onChange={(e) => r.setRestoreAllowCrossHost(e.target.checked)}
          />
          {t('crossHostOverride').replace('{src}', src).replace('{dst}', hostname || '?')}
        </label>
      )}
    </div>
  )
}
