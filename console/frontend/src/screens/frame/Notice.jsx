import { useTranslation } from '../../i18n/i18nContext'
import Sym from '../../components/Sym'
import { noticeSymbol } from '../../lib/notices'

// The notice at the top of the active tab (4.3): a sticky line that is
// always in view, its kind's symbol and words, and a Dismiss button on a
// result or an error. An error is announced as an alert.
export default function Notice({ notice, onDismiss }) {
  const { t } = useTranslation()
  if (!notice) return null
  const sym = noticeSymbol(notice)
  return (
    <div className={`notice notice-${notice.kind} notice-${notice.tone}`} role={notice.kind === 'error' ? 'alert' : 'status'} data-notice={notice.kind}>
      {sym && <Sym name={sym} />}
      <span className="notice-text">{notice.message}</span>
      {notice.kind !== 'progress' && onDismiss && (
        <button type="button" className="btn notice-dismiss" onClick={onDismiss}>{t('dismiss')}</button>
      )}
    </div>
  )
}
