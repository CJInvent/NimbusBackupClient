// The Backup tab's history rows from the service's runs (src/lib/history.js,
// docs/V4-CONSOLE.md phase C2). The table component is unchanged and has its
// own render snapshot; this pins the mapping that feeds it, so a run reads the
// way a job_history.json entry did.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { runToHistoryRow, runsToHistory, runSeconds, HISTORY_DAYS } from '../src/lib/history.js'

const failed = {
  run_id: 'run-1792300000-4', job_id: 'job-7', job_name: 'Nightly', trigger: 'schedule',
  backup_id: 'WS-01', backup_type: 'directory', state: 'done',
  started_at: '2026-10-17T07:00:00Z', ended_at: '2026-10-17T07:04:00Z',
  percent: 40, message: 'uploading', success: false, error: 'PBS HTTP 403 for datastore status',
  backup_dirs: ['C:\\Users', 'D:\\Data'], use_vss: true,
}

test('a failed run reads as the failed row the table drew', () => {
  assert.deepEqual(runToHistoryRow(failed), {
    id: 'run-1792300000-4',
    runId: 'run-1792300000-4',
    jobId: 'job-7',
    name: 'Nightly',
    manual: false,
    trigger: 'schedule',
    timestamp: '2026-10-17T07:04:00Z',
    startedAt: '2026-10-17T07:00:00Z',
    endedAt: '2026-10-17T07:04:00Z',
    status: 'failed',
    message: 'PBS HTTP 403 for datastore status',
    bytes: 0,
    backupType: 'directory',
    backupDirs: ['C:\\Users', 'D:\\Data'],
    diskTargets: [],
    excludeList: [],
    useVSS: true,
  })
  assert.equal(runToHistoryRow({ ...failed, run_uuid: '7f0c6f9e-1111-4222-8333-444455556666' }).runId,
    '7f0c6f9e-1111-4222-8333-444455556666', 'the Run ID is the one the management server knows')
})

test('a successful run carries its message; a run with no job is a manual backup', () => {
  const row = runToHistoryRow({ ...failed, job_name: '', success: true, error: '', message: 'Backup completed successfully' })
  assert.equal(row.status, 'success')
  assert.equal(row.message, 'Backup completed successfully')
  assert.equal(row.name, 'Manual backup')
})

test('a run still going is in progress, timed from its start', () => {
  const row = runToHistoryRow({ ...failed, state: 'running', ended_at: undefined, success: false, error: '' })
  assert.equal(row.status, 'running')
  assert.equal(row.timestamp, '2026-10-17T07:00:00Z')
})

test('Run again has what it loads, even for a run that recorded none', () => {
  // historyActions.runAgain sends these; they must be lists, and no backup
  // id travels (R1).
  const row = runToHistoryRow({ run_id: 'run-1-1', state: 'done', success: false, started_at: '2026-10-17T07:00:00Z' })
  assert.deepEqual(row.backupDirs, [])
  assert.deepEqual(row.diskTargets, [])
  assert.deepEqual(row.excludeList, [])
  assert.equal(row.useVSS, false)
  assert.equal('backupId' in row, false)
})

test('the answer is mapped in the order the service gave it (newest first)', () => {
  const rows = runsToHistory({ runs: [{ ...failed, run_id: 'b' }, { ...failed, run_id: 'a' }] })
  assert.deepEqual(rows.map(r => r.id), ['b', 'a'])
  assert.deepEqual(runsToHistory(null), [])
  assert.deepEqual(runsToHistory({ runs: null }), [])
})

test('the history looks back as far as the service keeps runs', () => {
  // gui/api runs.go: defaultRetain is 30 days, and /runs/recent refuses more.
  assert.equal(HISTORY_DAYS, 30)
})

test('how long a run took', () => {
  const row = runToHistoryRow(failed)
  assert.equal(runSeconds(row), 240)
  const live = runToHistoryRow({ ...failed, state: 'running' })
  assert.equal(runSeconds(live, Date.parse('2026-10-17T07:01:30Z')), 90)
  assert.equal(runSeconds({ startedAt: '' }), null)
})

test('a backup that was stored but is not whole is a warning, never a plain success', () => {
  const row = runToHistoryRow({ ...failed, success: true, warning: true, error: '', message: '5000 files or folders could not be read' })
  assert.equal(row.status, 'warning')
  assert.equal(row.message, '5000 files or folders could not be read')
})
