// The Backup tab's history rows, from the service's run registry.
//
// The table read job_history.json until V4-CONSOLE C2 (a second history the
// service wrote beside the registry, with different content). It now reads
// GetRecentRuns, the same source as the status panel, and this turns a run
// into the row the table has always drawn, so the table itself is unchanged;
// its redesign is GUI audit S11.
//
// A run still going is a row too ('running', drawn as in progress): the
// registry includes live runs, and the old file never showed one at all.

// HISTORY_DAYS is how far back the table looks: the registry's retention.
// The list shows the newest ten.
export const HISTORY_DAYS = 30

// MANUAL_NAME is the name the service gave a run with no job, as before.
const MANUAL_NAME = 'Manual backup'

export function runToHistoryRow(run) {
  const done = run.state === 'done'
  return {
    id: run.run_id,
    // The Run ID a person reads and says to their provider: the one the
    // management server knows (run_uuid), else this computer's own.
    runId: run.run_uuid || run.run_id,
    jobId: run.job_id || '',
    name: run.job_name || MANUAL_NAME,
    manual: !run.job_name || run.job_name === MANUAL_NAME,
    trigger: run.trigger || '',
    // When it ended, as the old file recorded; when it began, while it runs.
    timestamp: (done && run.ended_at) || run.started_at,
    startedAt: run.started_at || '',
    endedAt: done ? (run.ended_at || '') : '',
    status: !done ? 'running' : !run.success ? 'failed' : run.warning ? 'warning' : 'success',
    message: run.success ? (run.message || '') : (run.error || run.message || ''),
    bytes: run.bytes_done || 0,
    backupType: run.backup_type || 'directory',
    backupDirs: run.backup_dirs || [],
    diskTargets: run.disk_targets || [],
    excludeList: run.exclude_list || [],
    useVSS: !!run.use_vss,
  }
}

// How long a run took, or has taken, in seconds; null without a start.
export function runSeconds(row, now = Date.now()) {
  const a = Date.parse(row.startedAt)
  if (Number.isNaN(a)) return null
  const b = row.endedAt ? Date.parse(row.endedAt) : now
  return Number.isNaN(b) ? null : Math.max(0, Math.round((b - a) / 1000))
}

// runsToHistory maps a GetRecentRuns answer (newest first) to table rows.
export function runsToHistory(resp) {
  return ((resp && resp.runs) || []).map(runToHistoryRow)
}
