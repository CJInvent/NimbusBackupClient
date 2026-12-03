// Sizes, rates, durations and dates, one way everywhere (docs/V4-GUI-AUDIT.md
// 4.6): dates in the language chosen in the window, never a fixed 'fr-FR' or
// the system's; byte sizes through one function. Numbers are set in tabular
// figures by the CSS (.num), so a growing figure does not jiggle.

// The window's languages, as the locale Intl formats them in.
export const LOCALES = { en: 'en-US', fr: 'fr-FR', es: 'es-ES' }

export const formatBytes = (bytes) => {
  const n = Number(bytes) || 0
  if (n < 1024) return `${n} B`
  const units = ['KB', 'MB', 'GB', 'TB', 'PB']
  let v = n / 1024
  let i = 0
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++ }
  return `${v.toFixed(v < 10 ? 1 : 0)} ${units[i]}`
}

export const fmtRate = (bps) => {
  if (!bps || bps < 1) return ''
  const mbps = bps / 1e6
  return mbps >= 1 ? `${mbps.toFixed(1)} MB/s` : `${(bps / 1e3).toFixed(0)} KB/s`
}

export const fmtDuration = (sec) => {
  if (sec == null || sec < 0) return '—'
  const s = Math.floor(sec)
  if (s < 60) return `${s}s`
  if (s < 3600) return `${Math.floor(s / 60)}m ${s % 60}s`
  return `${Math.floor(s / 3600)}h ${Math.floor((s % 3600) / 60)}m`
}

// An ETA reads as nothing until there is one (fmtDuration reads "—").
export const fmtEta = (sec) => (sec == null || sec < 0 ? '' : fmtDuration(sec))

// A date and time in the window's language. Takes a Date, milliseconds or an
// ISO string; fromUnix() converts the seconds the service sends.
export const formatDateTime = (value, language) => {
  if (value == null || value === '') return '—'
  const d = value instanceof Date ? value : new Date(value)
  if (Number.isNaN(d.getTime())) return '—'
  return d.toLocaleString(LOCALES[language] || language || undefined)
}

export const fromUnix = (sec) => (sec ? new Date(sec * 1000) : null)

// Convert a yyyy-mm-dd local date string to Unix seconds. endOfDay pushes to
// 23:59:59 so the "To" bound is inclusive of the whole day. "" -> 0 (open).
export const parseDateToUnix = (s, endOfDay = false) => {
  if (!s) return 0
  const [y, m, d] = s.split('-').map(Number)
  if (!y || !m || !d) return 0
  const dt = endOfDay ? new Date(y, m - 1, d, 23, 59, 59) : new Date(y, m - 1, d, 0, 0, 0)
  return Math.floor(dt.getTime() / 1000)
}
