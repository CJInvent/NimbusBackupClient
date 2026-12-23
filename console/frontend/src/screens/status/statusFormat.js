import { localDayKey } from '../../lib/context'
// The status page's per-day rollup and reachability state.

// Sizes, durations and dates come from lib/format (one module, V4-GUI-AUDIT
// 4.6); re-exported here for the status screens' imports.
export { formatBytes as fmtBytes, fmtDuration } from '../../lib/format'

/*
 * Tri-state, not boolean. `reachable` is true, false, or null — and null means
 * "nobody has checked", which is a different fact from "it answered no". A
 * tile that says OFFLINE for an unprobed destination sends a technician to
 * inspect a firewall for what is actually a config problem. The service
 * preserves this distinction all the way here (gui/api/connections.go); the
 * panel must not flatten it at the last step.
 */
export function reachabilityState(reachable) {
  if (reachable === true) return 'ok'
  if (reachable === false) return 'down'
  return 'unknown'
}

/*
 * Per-day rollup showing the WORST outcome of each day.
 *
 * Worst rather than latest: a day with eleven successes and one failure is a
 * day something went wrong, and a panel that shows it green because the last
 * run happened to pass is worse than no panel at all.
 */
export function rollupByDay(runs) {
  const days = new Map()
  for (const r of runs) {
    const d = new Date(r.started_at)
    if (Number.isNaN(d.getTime())) continue
    const key = localDayKey(d)
    const cur = days.get(key) || { key, total: 0, failed: 0, warnings: 0, running: 0, last: null }
    cur.total++
    if (r.state !== 'done') cur.running++
    else if (!r.success) cur.failed++
    else if (r.warning) cur.warnings++
    if (!cur.last || r.started_at.localeCompare(cur.last) === 1) cur.last = r.started_at
    days.set(key, cur)
  }
  // localeCompare rather than a < comparison: this used to sit in a .jsx
  // file, which the i18n auditor parses for JSX, and a bare < inside an
  // arrow body reads to it as a tag opening.
  return Array.from(days.values()).sort((a, b) => b.key.localeCompare(a.key))
}
