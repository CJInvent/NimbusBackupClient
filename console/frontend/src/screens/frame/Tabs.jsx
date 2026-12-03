import { useTranslation } from '../../i18n/i18nContext'

const LABELS = { status: 'tabStatus', backup: 'tabBackup', restore: 'tabRestore', setup: 'tabSetup', about: 'tabAbout' }

// The tabs this machine's state shows (lib/context.js tabsFor), as buttons
// with tab roles: focusable, and announced as tabs (3.3).
export default function Tabs({ tabs, activeTab, onSelect }) {
  const { t } = useTranslation()
  return (
    <div className="tabs" role="tablist">
      {tabs.map((id) => (
        <button key={id} type="button" role="tab" aria-selected={activeTab === id} data-tab={id}
          className={`tab ${activeTab === id ? 'active' : ''}`} onClick={() => onSelect(id)}>
          {t(LABELS[id])}
        </button>
      ))}
    </div>
  )
}
