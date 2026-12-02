import { useState } from 'react'
import { useTranslation } from '../../i18n/i18nContext'
import RunTile from './RunTile'

const SHOWN = 10

// The history (3.8): this computer's runs from the service's run registry
// (the same source as the status page), newest first, as tiles that open
// to their detail.
export default function JobHistory({ jobHistory, onRunAgain, onCopy, busy }) {
  const { t } = useTranslation()
  const [openId, setOpenId] = useState(null)
  const toggle = (id) => setOpenId(v => (v === id ? null : id))
  return (
    <section className="card history">
      <h3 className="card-title">{t('historyTitle')}</h3>
      <div className="run-tiles">
        {jobHistory.slice(0, SHOWN).map(run => (
          <RunTile key={run.id} run={run} open={openId === run.id} onToggle={toggle} onRunAgain={onRunAgain} onCopy={onCopy} busy={busy} />
        ))}
      </div>
    </section>
  )
}
