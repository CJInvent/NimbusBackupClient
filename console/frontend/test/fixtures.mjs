// Fixture state for the render tests: plain data, and no-op handlers. A
// model built with withHandlers() answers any setX, handleX or toggleX with
// a no-op, so a fixture names only the state it is about.

export const noop = () => {}
export const withHandlers = (data) => new Proxy(data, {
  get: (o, k) => (k in o ? o[k] : (typeof k === 'string' && /^(set|handle|toggle|on)[A-Z]/.test(k) ? noop : undefined)),
})

export const NOW = '2026-10-16T17:00:00Z'

export const cpStatus = { configured: true, connected: true, enrolled: true, agent_id: 12, server_host: 'nimbus.example.com', last_checkin: NOW }
export const servers = [
  { id: 'pbs1', name: 'Main', baseurl: 'https://pbs.example:8007', datastore: 'ds1', namespace: 'acme', description: 'Primary' },
  { id: 'pbs2', name: 'Offsite', baseurl: 'https://pbs2.example:8007', datastore: 'ds2', namespace: '', secret_set: true },
]
export const emptyServer = { id: '', name: '', baseurl: '', certfingerprint: '', authid: '', secret: '', datastore: '', namespace: '', description: '' }
export const config = { baseurl: 'https://pbs.example:8007', 'backup-id': 'DESKTOP-01', usevss: true, upload_limit_mbps: 0 }

export const run = { run_id: 'r-9', job_name: 'Nightly', trigger: 'schedule', started_at: '2026-10-16T16:50:00Z', percent: 42.4, message: 'Reading C:', bytes_done: 50e9, bytes_total: 120e9, new_chunks: 1200, reused_chunks: 8800, current_dir: 'C:\\Users\\alice' }
export const recent = [
  { run_id: 'r-1', job_name: 'Nightly', trigger: 'schedule', started_at: '2026-10-15T07:00:00Z', ended_at: '2026-10-15T07:40:00Z', state: 'done', success: true },
  { run_id: 'r-2', job_name: 'Nightly', trigger: 'schedule', started_at: '2026-10-14T07:00:00Z', ended_at: '2026-10-14T07:05:00Z', state: 'done', success: false, error: 'PBS unreachable' },
  { run_id: 'r-3', backup_id: 'DESKTOP-01', trigger: 'gui', started_at: '2026-10-16T16:50:00Z', state: 'running' },
]
export const conns = { server_time: NOW, control_plane: { configured: true, connected: true, server_host: 'nimbus.example.com', last_success: NOW }, pbs: [{ id: 'p1', name: 'Main', host: 'pbs.example', datastore: 'ds1', reachable: true, checked_at: NOW }, { id: 'p2', name: 'Offsite', host: 'pbs2.example', datastore: 'ds2', reachable: null }] }

export const job = { id: 'j1', name: 'Backup DESKTOP-01', scheduleTime: '02:00', runAtStartup: true, backupDirs: ['C:\\Data'], diskTargets: [], backupId: 'DESKTOP-01', useVSS: true, backupType: 'directory', excludeList: ['*.tmp'] }
const row = (over) => ({ runId: '7f0c6f9e-1111-4222-8333-444455556666', jobId: 'j1', manual: false, trigger: 'schedule', startedAt: '2026-10-15T07:00:00Z',
  endedAt: '2026-10-15T07:40:00Z', bytes: 47e9, backupType: 'directory', backupDirs: ['C:\\Data'], diskTargets: [], excludeList: [], useVSS: true, ...over })
export const history = [
  row({ id: 'h1', name: 'Backup DESKTOP-01', status: 'success', timestamp: '2026-10-15T07:40:00Z', message: 'Backup complete' }),
  row({ id: 'h2', name: 'Manual backup', manual: true, jobId: '', trigger: 'manual', status: 'failed', timestamp: '2026-10-14T07:05:00Z', startedAt: '2026-10-14T07:00:00Z', endedAt: '2026-10-14T07:05:00Z', message: '[NB-1001] base :: detail here', bytes: 0 }),
  row({ id: 'h3', name: 'Backup DESKTOP-01', status: 'running', timestamp: '2026-10-16T16:50:00Z', startedAt: '2026-10-16T16:50:00Z', endedAt: '', message: '' }),
]
export const disks = [{ path: '\\\\.\\PhysicalDrive0', target: 'boot', sizeText: '1.0 TB' }, { path: '\\\\.\\PhysicalDrive1', target: 'device:abc', sizeText: '2.0 TB' }]
export const backupStats = { startTime: Date.parse('2026-10-16T16:50:00Z'), eta: 1400, byteRate: 83e6, bytesDone: 50e9, bytesTotal: 120e9, newChunks: 1200, reusedChunks: 8800, failedChunks: 3, currentDir: 'C:\\Users\\alice' }

export const targets = (over = {}) => withHandlers({
  backupType: 'directory', backupDirs: 'C:\\Data', selectedDrives: ['boot'], physicalDisks: disks,
  disksLoading: false, disksError: '', excludeList: '*.tmp', ...over,
})
// A local job saved by the S8 console (a calendar schedule) and one from
// before it (a daily HH:MM).
export const localJob = { id: 'j2', name: 'Nightly documents', schedule: 'Mon..Fri *-*-* 02:00', scheduleTime: '', runAtStartup: true,
  backupDirs: ['C:\\Users\\alice\\Documents'], diskTargets: [], useVSS: true, backupType: 'directory', excludeList: [], nextRun: '2026-10-19T07:00:00Z' }
export const managedJob = { id: 'managed-7', name: 'Office image', backupType: 'machine', backupDirs: [], diskTargets: ['boot'],
  schedule: 'Sun *-*-* 01:00', timezone: 'America/Chicago', nextRun: '2026-10-18T06:00:00Z' }
export const managedOnRequest = { id: 'managed-8', name: 'Before updates', backupType: 'directory', backupDirs: ['D:\\Shares'], diskTargets: [], schedule: '', timezone: '' }
export const editor = (over = {}) => withHandlers({
  editing: null, name: '', schedule: { preset: 'daily', time: '02:00', day: 'Sun', hours: 4, expr: '' },
  runAtStartup: false, useVSS: true, targets: targets(), ...over,
})

export const fileSnap = { id: '2026-10-15T07:00:00Z', backup_id: 'DESKTOP-01', unix: 1792047600, time: '10/15/2026, 2:00:00 AM', backup_type: 'host', files: ['root.pxar.didx'] }
export const volumeSnap = { id: '2026-10-14T07:00:00Z', backup_id: 'DESKTOP-01', unix: 1791961200, time: '10/14/2026, 2:00:00 AM', backup_type: 'vm', files: ['drive-sata0.img.fidx', 'drive-sata1.img.fidx'] }
export const entries = [
  { path: 'Users', is_dir: true, size: 0 },
  { path: 'Users/alice', is_dir: true, size: 0 },
  { path: 'Users/alice/report.docx', is_dir: false, size: 1288410 },
  { path: 'boot.ini', is_dir: false, size: 211 },
]
export const imgRows = [
  { path: '/Windows', is_dir: true, size: 9000000, mtime: 1789000000 },
  { path: '/pagefile.sys', is_dir: false, size: 4000000000, mtime: 1789200000 },
  { path: '/readme.txt', is_dir: false, size: 120, mtime: 1788000000 },
]
export const partitions = { disk: 'drive-sata0.img.fidx', rows: [
  { index: 1, name: 'EFI', type: 'EFI System', filesystem: 'fat32', used_known: true, used_bytes: 33554432, allocated_bytes: 104857600, browsable: true },
  { index: 2, volume_label: 'Windows', type: 'Basic data', filesystem: 'ntfs', used_known: true, used_bytes: 120e9, allocated_bytes: 500e9, browsable: true, file_table_bytes: 1048576, file_table_frags: 3 },
  { index: 3, name: 'Recovery', type: 'Recovery', filesystem: 'ntfs', used_known: false, allocated_bytes: 600e6, browsable: false, reason: 'BitLocker-encrypted' },
] }
export const meta = { original_path: 'C:\\', hostname: 'LAPTOP-9', os: 'windows', vss_used: true, backup_time: '2026-10-15T07:00:00Z', client_version: '1.01.02' }
export const matrix = () => ({ mtime: { on: true, why: '' }, acl: { on: false, why: 'sidecar' }, ads: { on: false, why: 'sidecar' } })
export const searchResult = { hits: [
  { backup_id: 'DESKTOP-01', snapshot_time: 1792047600, path: 'Users/alice/report.docx', origin_path: 'C:\\Users\\alice\\report.docx', is_dir: false, size: 1288410 },
  { backup_id: 'DESKTOP-01', snapshot_time: 1791961200, path: 'Users/alice', is_dir: true },
], snapshots_searched: 2, snapshots_assembled: 0, snapshots_in_range: 2, snapshots_skipped: 1, truncated: true, cancelled: false }

export const restore = (over = {}) => withHandlers({
  snapshots: [fileSnap, volumeSnap, { ...fileSnap, id: '2026-10-13T07:00:00Z', unix: 1791874800, backup_id: 'gk2m9q4x7v1p3s8n-1', source: 'C:\\Users\\alice\\Documents' }],
  snapshotsLoading: false, snapshotsLoaded: true,
  selectedSnapshot: fileSnap, snapshotMeta: meta, snapshotEntries: entries, imageDisk: null, imageTruncated: false,
  browsingImage: false, imagePartitions: null, imagePartIndex: 0, loadingParts: false, imageCwd: '/',
  imageSort: { key: 'name', dir: 1 }, selectedInfo: new Map(),
  expandedDirs: new Set(['Users']), selectedPaths: new Set(['Users/alice/report.docx']), lastClickedPath: null,
  restoreDestPath: 'C:\\Restore', restoreMode: 'alternate_abs', restoreAllowCrossHost: false, restoreKeepTree: false,
  restoreOptions: { overwrite: false, timestamps: true, acls: false, ads: false }, restoreLoading: false,
  downloading: false, taskProg: null, showSearch: false, searchQuery: 'report', searchMode: 'name', searchFrom: '',
  searchTo: '', searchAssembleMissing: false, searchRunning: false, searchProgress: { percent: 0, message: '' },
  searchResult: null, selectionBytes: 1288410, restoreMatrix: matrix(), entrySize: (e) => e.size || 0, ...over,
})

// The MSP's branding as brandOf() returns it (lib/brand.js), for a managed machine.
export const brand = { name: 'Acme Backup', org: 'Acme Dental', logo: 'data:image/png;base64,iVBORw0KGgo=', accent: '#336699',
  email: 'help@msp.example', phone: '+1 936 555 0100', url: 'https://msp.example/help' }
export const brandBare = { ...brand, email: '', phone: '', url: '', logo: '' }

// R1 (docs/V4-GUI-AUDIT.md S5): a managed machine's screens never name its
// backup server, datastore, namespace or backup id. These fixtures carry all
// four, recognizably, so the gate in render.test.mjs can look for them.
export const R1_SECRETS = ['pbs-r1.internal.example', 'ds-r1-acme', 'ns-r1/acme/desk', 'bid-r1-desk01']
export const r1Conns = { server_time: NOW,
  control_plane: { configured: true, connected: true, server_host: 'nimbus.example.com', last_success: NOW },
  pbs: [{ id: 'p1', name: 'pbs-r1.internal.example', host: 'pbs-r1.internal.example', datastore: 'ds-r1-acme', namespace: 'ns-r1/acme/desk', reachable: true, checked_at: NOW }] }
// "Backups of this computer" on a managed machine: opaque backup ids and
// archive names, none of which may be drawn (S10).
export const r1Snaps = [
  { id: '2026-10-15T07:00:00Z', backup_id: 'bid-r1-desk01-1', unix: 1792047600, time: '2026-10-15 02:00:00', backup_type: 'host', files: ['root.pxar.didx'], source: 'C:\\Users\\alice\\Documents' },
  { id: '2026-10-14T07:00:00Z', backup_id: 'bid-r1-desk01', unix: 1791961200, time: '2026-10-14 02:00:00', backup_type: 'vm', files: ['drive-sata0.img.fidx', 'drive-sata1.img.fidx'], source: 'machine' },
]
export const r1Run = { ...run, job_name: '', backup_id: 'bid-r1-desk01' }
export const r1Recent = recent.map((r) => ({ ...r, job_name: '', backup_id: 'bid-r1-desk01' }))
