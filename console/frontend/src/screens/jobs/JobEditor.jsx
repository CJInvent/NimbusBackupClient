import { useTranslation } from '../../i18n/i18nContext'
import TargetFields from '../backup/TargetFields'
import SchedulePicker from './SchedulePicker'

// A local job, edited in place of its tile (3.7): its name, when it runs,
// what it takes, open files. e is useJobEditor.
export default function JobEditor({ e, onSave, onCancel }) {
  const { t } = useTranslation()
  const isNew = e.editing === 'new'
  return (
    <div className="job-tile job-editor">
      <h4 className="job-name">{t(isNew ? 'jobNewTitle' : 'jobEditTitle')}</h4>
      <div className="form-group">
        <label>{t('jobName')}</label>
        <input type="text" value={e.name} maxLength={100} onChange={(ev) => e.setName(ev.target.value)} placeholder={t('jobNamePlaceholder')} />
      </div>
      <SchedulePicker schedule={e.schedule} setSchedule={e.setSchedule} runAtStartup={e.runAtStartup} setRunAtStartup={e.setRunAtStartup} />
      <TargetFields g={e.targets} />
      <div className="form-group">
        <label>
          <input type="checkbox" checked={e.useVSS} onChange={(ev) => e.setUseVSS(ev.target.checked)} />
          {t('useVSSOpenFiles')}
        </label>
      </div>
      <div className="job-actions">
        <button type="button" className="btn btn-primary" onClick={onSave}>{t(isNew ? 'jobCreate' : 'jobSave')}</button>
        <button type="button" className="btn btn-secondary" onClick={onCancel}>{t('cancel')}</button>
      </div>
    </div>
  )
}
