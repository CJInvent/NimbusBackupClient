import { useEffect, useRef } from 'react'
import { useTranslation } from '../i18n/i18nContext'

// The in-app confirmation (useDialog): replaces window.confirm, which drew a
// native box with the browser's title, could not be styled or translated,
// and on WebView2 blocked the window. Escape cancels. On a dangerous
// question the focus starts on Cancel, so Enter does not destroy anything.
export default function Dialog({ dialog, onAnswer }) {
  const { t } = useTranslation()
  const cancelRef = useRef(null)
  const okRef = useRef(null)
  useEffect(() => {
    if (!dialog) return undefined
    const el = dialog.danger ? cancelRef.current : okRef.current
    if (el && el.focus) el.focus()
    const onKey = (e) => { if (e.key === 'Escape') onAnswer(false) }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [dialog, onAnswer])
  if (!dialog) return null
  return (
    <div className="nc-modal-backdrop">
      <div className="nc-modal nc-dialog" role="alertdialog" aria-modal="true" aria-labelledby="nc-dialog-title" aria-describedby="nc-dialog-body">
        <div className="nc-modal-head" id="nc-dialog-title">{dialog.title || t('dialogConfirmTitle')}</div>
        <div className="nc-dialog-body" id="nc-dialog-body">{dialog.message}</div>
        <div className="nc-modal-foot">
          <button type="button" className="btn btn-secondary" ref={cancelRef} onClick={() => onAnswer(false)}>{t('cancel')}</button>
          <button type="button" className={`btn ${dialog.danger ? 'btn-danger' : 'btn-primary'}`} ref={okRef} onClick={() => onAnswer(true)}>
            {dialog.confirmLabel || t('dialogConfirm')}
          </button>
        </div>
      </div>
    </div>
  )
}
