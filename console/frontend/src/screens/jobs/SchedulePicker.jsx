import { useTranslation } from '../../i18n/i18nContext'
import { PRESETS, DAYS, HOUR_STEPS } from '../../lib/schedule'

// When a job runs: a preset and its one or two fields (lib/schedule.js).
export default function SchedulePicker({ schedule, setSchedule, runAtStartup, setRunAtStartup }) {
  const { t } = useTranslation()
  const set = (k, v) => setSchedule({ ...schedule, [k]: v })
  const presets = schedule.preset === 'custom' ? [...PRESETS, 'custom'] : PRESETS
  return (
    <div className="form-group schedule-picker">
      <label>{t('jobWhen')}</label>
      <div className="schedule-row">
        <select value={schedule.preset} onChange={(e) => set('preset', e.target.value)} aria-label={t('jobWhen')}>
          {presets.map(p => <option key={p} value={p}>{t('schedPreset_' + p)}</option>)}
        </select>
        {schedule.preset === 'weekly' && (
          <select value={schedule.day} onChange={(e) => set('day', e.target.value)} aria-label={t('jobDay')}>
            {DAYS.map(d => <option key={d} value={d}>{t('day' + d)}</option>)}
          </select>
        )}
        {['daily', 'weekdays', 'weekly'].includes(schedule.preset) && (
          <input type="time" value={schedule.time} onChange={(e) => set('time', e.target.value)} aria-label={t('jobTime')} />
        )}
        {schedule.preset === 'hours' && (
          <select value={schedule.hours} onChange={(e) => set('hours', Number(e.target.value))} aria-label={t('jobEvery')}>
            {HOUR_STEPS.map(h => <option key={h} value={h}>{t('schedHoursOption').replace('{n}', h)}</option>)}
          </select>
        )}
        {schedule.preset === 'custom' && <code className="mono">{schedule.expr}</code>}
      </div>
      {schedule.preset !== 'startup' && (
        <label className="check-line">
          <input type="checkbox" checked={runAtStartup} onChange={(e) => setRunAtStartup(e.target.checked)} />
          {t('schedAlsoStartupBox')}
        </label>
      )}
    </div>
  )
}
