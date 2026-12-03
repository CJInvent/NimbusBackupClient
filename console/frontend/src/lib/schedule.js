// A local job's schedule (docs/V4-GUI-AUDIT.md 3.7, CJ's Q8): presets that
// compile to the calendar event the service evaluates (the grammar managed
// jobs use, controlplane/calendar.go), and back again for editing.
//
//   daily    every day at a time        *-*-* HH:MM
//   weekdays Monday to Friday at a time Mon..Fri *-*-* HH:MM
//   weekly   one day a week at a time   Sun *-*-* HH:MM
//   hours    every N hours              *-*-* 0/N:00
//   startup  only when the computer starts (no calendar)
//   custom   an expression no preset makes (an older import, or by hand):
//            kept as it is, shown as it is

export const PRESETS = ['daily', 'weekdays', 'weekly', 'hours', 'startup']
export const DAYS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']
export const HOUR_STEPS = [1, 2, 3, 4, 6, 8, 12]

const TIME = /^([01]\d|2[0-3]):([0-5]\d)$/

export const emptySchedule = () => ({ preset: 'daily', time: '02:00', day: 'Sun', hours: 4, expr: '' })

// The calendar expression for a schedule, or '' for startup only. Throws on
// a time that is not HH:MM, so a bad field never reaches the service.
export function compileSchedule(s) {
  const time = s.time || ''
  const needsTime = ['daily', 'weekdays', 'weekly'].includes(s.preset)
  if (needsTime && !TIME.test(time)) throw new Error('time')
  switch (s.preset) {
    case 'daily': return `*-*-* ${time}`
    case 'weekdays': return `Mon..Fri *-*-* ${time}`
    case 'weekly': return `${DAYS.includes(s.day) ? s.day : 'Sun'} *-*-* ${time}`
    case 'hours': return `*-*-* 0/${HOUR_STEPS.includes(Number(s.hours)) ? Number(s.hours) : 4}:00`
    case 'startup': return ''
    default: return s.expr || ''
  }
}

// The schedule a stored job holds, for the editor. An older job's daily
// HH:MM (scheduleTime) reads as the daily preset.
export function parseSchedule(job) {
  const out = emptySchedule()
  const expr = (job && job.schedule || '').trim()
  if (!expr) {
    if (job && TIME.test(job.scheduleTime || '')) return { ...out, preset: 'daily', time: job.scheduleTime }
    if (job && job.runAtStartup) return { ...out, preset: 'startup' }
    return out
  }
  let m = expr.match(/^\*-\*-\* (\d\d:\d\d)$/)
  if (m && TIME.test(m[1])) return { ...out, preset: 'daily', time: m[1] }
  m = expr.match(/^Mon\.\.Fri \*-\*-\* (\d\d:\d\d)$/)
  if (m && TIME.test(m[1])) return { ...out, preset: 'weekdays', time: m[1] }
  m = expr.match(/^(Mon|Tue|Wed|Thu|Fri|Sat|Sun) \*-\*-\* (\d\d:\d\d)$/)
  if (m && TIME.test(m[2])) return { ...out, preset: 'weekly', day: m[1], time: m[2] }
  m = expr.match(/^\*-\*-\* 0\/(\d+):00$/)
  if (m && HOUR_STEPS.includes(Number(m[1]))) return { ...out, preset: 'hours', hours: Number(m[1]) }
  return { ...out, preset: 'custom', expr }
}

// A job's schedule in words, in the window's language.
export function describeSchedule(t, job) {
  const s = parseSchedule(job)
  let words
  switch (s.preset) {
    case 'daily': words = t('schedDailyAt').replace('{time}', s.time); break
    case 'weekdays': words = t('schedWeekdaysAt').replace('{time}', s.time); break
    case 'weekly': words = t('schedWeeklyAt').replace('{day}', t('day' + s.day)).replace('{time}', s.time); break
    case 'hours': words = t('schedEveryHours').replace('{n}', s.hours); break
    case 'startup': return t('schedStartupOnly')
    default: words = t('schedCustom').replace('{expr}', s.expr)
  }
  return job && job.runAtStartup ? `${words} · ${t('schedAlsoStartup')}` : words
}

// What a managed job's schedule reads as: the same words when a preset
// matches, the expression otherwise, and "when your organization starts it"
// for a job with none.
export function describeManagedSchedule(t, job) {
  if (!job || !(job.schedule || '').trim()) return t('schedOnRequest')
  return describeSchedule(t, { schedule: job.schedule })
}
