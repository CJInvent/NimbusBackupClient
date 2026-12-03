// One row per screen component and state: [name, module, props, language].
import * as F from './fixtures.mjs'

const S = '/src/screens'
const srv = (over = {}) => F.withHandlers({ pbsServers: F.servers, defaultPBSID: 'pbs1', editingServer: null, serverFormData: F.emptyServer, serverStatus: { pbs1: 'online', pbs2: 'offline' }, ...over })
const cp = { cpStatus: F.cpStatus, cpForm: { url: 'https://nimbus.example.com', token: '', fp: '' }, setCpForm: F.noop, saveControlServer: F.noop }
const app = { config: F.config, setConfig: F.noop, hostname: 'DESKTOP-01' }
const security = { exchangeStatus: { installed: true, version: '15.2', highlight_setting: true }, exchangeLogMode: { queried: true, logs_accumulate: true, detail: 'circular logging is off' } }
const act = F.withHandlers({ backUpNow: F.noop, stopBackup: F.noop, runJob: F.noop, saveJob: F.noop, deleteJob: F.noop, newJob: F.noop, editJob: F.noop, cancelEdit: F.noop })
const runIdle = { progress: 0, backupStats: F.backupStats, backupPhase: '' }
const runBusy = { progress: 42, backupStats: F.backupStats, backupPhase: 'Reading C:' }
const jobsLocal = { scheduledJobs: [F.localJob, F.job], managedJobs: [], jobHistory: F.history }
const jobsManaged = { scheduledJobs: [F.localJob], managedJobs: [F.managedJob, F.managedOnRequest], jobHistory: F.history }
const ctxStandalone = { state: 'standalone', managed: false, standalone: true, restrictUnmanaged: false }
const ctxManaged = { state: 'managed', managed: true, standalone: false, restrictUnmanaged: false }
const volume = { selectedSnapshot: F.volumeSnap, snapshotEntries: [], snapshotMeta: null }
const image = { selectedSnapshot: F.volumeSnap, snapshotMeta: null, imageDisk: 'drive-sata0.img.fidx', imagePartitions: F.partitions, imagePartIndex: 2, imageCwd: '/Windows/System32', snapshotEntries: F.imgRows, selectedPaths: new Set(['/readme.txt']), imageSort: { key: 'size', dir: -1 } }

export const cases = [
  // frame
  ['Header', `${S}/frame/Header.jsx`, {}],
  ['FontChoice (default)', '/src/components/FontChoice.jsx', { value: 'default', onChange: F.noop }],
  ['FontChoice (easy-read, fr)', '/src/components/FontChoice.jsx', { value: 'easyread', onChange: F.noop }, 'fr'],
  ['Header (managed, branded)', `${S}/frame/Header.jsx`, { brand: F.brand }],
  ['Header (managed, fr)', `${S}/frame/Header.jsx`, { brand: F.brand }, 'fr'],
  ['OrgSuspendedBanner', `${S}/frame/OrgSuspendedBanner.jsx`, { cpStatus: { org_suspended: true } }],
  ['SecurityWarnings', `${S}/frame/SecurityWarnings.jsx`, { warnings: ['[NB-4003] Windows Update has not succeeded recently :: 61 days ago'] }],
  ['SecurityWarnings (fr)', `${S}/frame/SecurityWarnings.jsx`, { warnings: ['[NB-4001] this Windows build predates the speculative-execution mitigations'] }, 'fr'],
  ['Tabs (managed, restore permitted)', `${S}/frame/Tabs.jsx`, { tabs: ['status', 'backup', 'restore', 'about'], activeTab: 'backup', onSelect: F.noop }],
  ['Tabs (standalone, fr)', `${S}/frame/Tabs.jsx`, { tabs: ['status', 'backup', 'restore', 'setup', 'about'], activeTab: 'setup', onSelect: F.noop }, 'fr'],
  ['ServiceDown', `${S}/status/StateScreens.jsx#ServiceDown`, {}],
  ['Enrolling', `${S}/status/StateScreens.jsx#Enrolling`, { brand: F.brand, cpStatus: { configured: true } }],
  ['Enrolling (failed attempt, es)', `${S}/status/StateScreens.jsx#Enrolling`, { brand: F.brand, cpStatus: { configured: true, checkin_seconds: 120, last_error: '[NB-1006] no PBS server specified and no default server' } }, 'es'],
  ['SetupPanel', `${S}/status/StateScreens.jsx#SetupPanel`, { onSetup: F.noop }],
  ['ReleaseBanners update', `${S}/frame/ReleaseBanners.jsx`, { status: { update_pending: '1.01.04' } }],
  ['ReleaseBanners older line', `${S}/frame/ReleaseBanners.jsx`, { status: { agent_line: 'older', agent_line_needs: '1.02.00' } }],
  ['ReleaseBanners newer line (fr)', `${S}/frame/ReleaseBanners.jsx`, { status: { agent_line: 'newer', agent_line_needs: '1.00.07' } }, 'fr'],
  ['Notice (result)', `${S}/frame/Notice.jsx`, { notice: { kind: 'result', tone: 'ok', message: 'Server added' }, onDismiss: F.noop }],
  ['Notice (progress)', `${S}/frame/Notice.jsx`, { notice: { kind: 'progress', tone: 'info', message: 'Reading partitions' }, onDismiss: F.noop }],
  ['Notice (error, fr)', `${S}/frame/Notice.jsx`, { notice: { kind: 'error', tone: 'error', message: '[NB-1012] server not found' }, onDismiss: F.noop }, 'fr'],
  ['Notice (refused: restricted, fr)', `${S}/frame/Notice.jsx`, { notice: { kind: 'error', tone: 'error', message: '[NB-2015] Votre organisation n\'autorise que les sauvegardes qu\'elle gère sur cet ordinateur. Choisissez l\'une de ses tâches.' }, onDismiss: F.noop }, 'fr'],
  ['Dialog (danger)', '/src/components/Dialog.jsx', { dialog: { title: 'Delete this backup server?', message: 'Do you really want to delete the PBS server "pbs1"?', confirmLabel: 'Delete server', danger: true }, onAnswer: F.noop }],
  ['Dialog (default words, es)', '/src/components/Dialog.jsx', { dialog: { message: 'Continue?' }, onAnswer: F.noop }, 'es'],

  // status page
  ['ConnectionTile ok', `${S}/status/ConnectionTile.jsx`, { title: 'Main', state: 'ok', lines: ['pbs.example', null, 'ds1'] }],
  ['ConnectionTile unknown', `${S}/status/ConnectionTile.jsx`, { title: 'Offsite', state: 'unknown', lines: ['never checked'] }],
  ['LiveRun', `${S}/status/LiveRun.jsx`, { run: F.run, serverTime: F.NOW }],
  ['LiveRun idle', `${S}/status/LiveRun.jsx`, { run: null }],
  ['RecentRuns', `${S}/status/RecentRuns.jsx`, { recent: F.recent }],
  ['StatusPanelView (standalone)', `${S}/status/StatusPanelView.jsx`, { version: '1.01.03', hostname: 'DESKTOP-01', conns: F.conns, active: F.run, recent: F.recent, serviceUp: true }],
  ['StatusPanelView (managed)', `${S}/status/StatusPanelView.jsx`, { version: '1.01.03', hostname: 'DESKTOP-01', conns: F.r1Conns, active: F.r1Run, recent: F.r1Recent, serviceUp: true, managed: true }],
  ['StatusPanelView (managed, storage not assigned yet)', `${S}/status/StatusPanelView.jsx`, { version: '1.01.03', hostname: 'DESKTOP-01', conns: { ...F.r1Conns, pbs: [] }, active: null, recent: [], serviceUp: true, managed: true }],
  ['StatusPanelView service down', `${S}/status/StatusPanelView.jsx`, { version: '1.01.03', hostname: 'DESKTOP-01', conns: null, active: null, recent: [], serviceUp: false }],
  ['LockedView', `${S}/status/LockedView.jsx`, { cpStatus: { org_suspended: true }, version: '1.01.03', hostname: 'DESKTOP-01' }],

  // servers
  ['ControlServerCard', `${S}/setup/ControlServerCard.jsx`, { cpStatus: { ...F.cpStatus, connected: false, last_error: 'dial tcp: timeout' }, cpForm: cp.cpForm, setCpForm: F.noop, onSave: F.noop }],
  ['ServerWelcome', `${S}/setup/ServerWelcome.jsx`, {}],
  ['ServerForm first', `${S}/setup/ServerForm.jsx`, { first: true, editingServer: null, serverFormData: F.emptyServer, setServerFormData: F.noop }],
  ['ServerForm editing', `${S}/setup/ServerForm.jsx`, { first: false, editingServer: 'pbs2', serverFormData: F.servers[1], setServerFormData: F.noop }],
  ['ServerTiles (one server)', `${S}/setup/ServerTiles.jsx`, { pbsServers: [F.servers[0]], defaultPBSID: 'pbs1', serverStatus: { pbs1: 'online' } }],
  ['ServerTiles (an older configuration with two)', `${S}/setup/ServerTiles.jsx`, { pbsServers: F.servers, defaultPBSID: 'pbs1', serverStatus: { pbs1: 'testing' } }],
  ['SetupScreen none', `${S}/setup/SetupScreen.jsx`, { active: true, srv: srv({ pbsServers: [], defaultPBSID: '' }), cp: { ...cp, cpStatus: { configured: false } } }],
  ['SetupScreen one server', `${S}/setup/SetupScreen.jsx`, { active: true, srv: srv({ pbsServers: [F.servers[0]] }), cp: { ...cp, cpStatus: { configured: false } } }],
  ['SetupScreen editing', `${S}/setup/SetupScreen.jsx`, { active: true, srv: srv({ pbsServers: [F.servers[0]], editingServer: 'pbs1', serverFormData: F.servers[0] }), cp: { ...cp, cpStatus: { configured: false } } }],
  ['SetupScreen (with this computer\'s settings)', `${S}/setup/SetupScreen.jsx`, { active: true, srv: srv({ pbsServers: [F.servers[0]] }), cp: { ...cp, cpStatus: { configured: false } }, settings: { config: { upload_limit_mbps: 10 }, setConfig: F.noop, exchangeStatus: { installed: false }, exchangeLogMode: {}, onSave: F.noop } }],

  // backup
  ['BackupTypeField', `${S}/backup/BackupTypeField.jsx`, { backupType: 'machine', setBackupType: F.noop }],
  ['DirectoryFields', `${S}/backup/DirectoryFields.jsx`, { backupDirs: 'C:\\Data\nD:\\Docs', excludeList: '*.tmp' }],
  ['MachineDisks', `${S}/backup/MachineDisks.jsx`, { physicalDisks: F.disks, disksLoading: false, disksError: '', selectedDrives: ['boot'] }],
  ['MachineDisks loading', `${S}/backup/MachineDisks.jsx`, { physicalDisks: [], disksLoading: true, disksError: '', selectedDrives: [] }],
  ['MachineDisks error', `${S}/backup/MachineDisks.jsx`, { physicalDisks: [], disksLoading: false, disksError: 'access denied', selectedDrives: [] }],
  ['MachineDisks none', `${S}/backup/MachineDisks.jsx`, { physicalDisks: [], disksLoading: false, disksError: '', selectedDrives: [] }],
  ['BackupProgressCard', `${S}/backup/BackupProgressCard.jsx`, { ...runBusy, onStop: F.noop }],
  ['TargetFields (disks)', `${S}/backup/TargetFields.jsx`, { g: F.targets({ backupType: 'machine' }) }],
  ['BackupNow (standalone)', `${S}/backup/BackupNow.jsx`, { g: F.targets(), useVSS: true, managed: false, busy: false }],
  ['BackupNow (busy, fr)', `${S}/backup/BackupNow.jsx`, { g: F.targets(), useVSS: false, managed: true, busy: true }, 'fr'],
  ['BackupScreen (standalone)', `${S}/backup/BackupScreen.jsx`, { active: true, ctx: ctxStandalone, now: F.targets(), editor: F.editor(), run: runIdle, jobs: jobsLocal, app, act }],
  ['BackupScreen (managed, running)', `${S}/backup/BackupScreen.jsx`, { active: true, ctx: ctxManaged, now: F.targets(), editor: F.editor(), run: runBusy, jobs: jobsManaged, app, act }],
  ['BackupScreen (managed, restricted, es)', `${S}/backup/BackupScreen.jsx`, { active: true, ctx: { ...ctxManaged, restrictUnmanaged: true }, now: F.targets(), editor: F.editor(), run: runIdle, jobs: jobsManaged, app, act }, 'es'],
  ['JobTile (local)', `${S}/jobs/JobTile.jsx`, { job: F.localJob, lastRun: '2026-10-15T07:40:00Z', busy: false }],
  ['JobTile (older daily job)', `${S}/jobs/JobTile.jsx`, { job: F.job, lastRun: null, busy: false }],
  ['JobTile (organization, fr)', `${S}/jobs/JobTile.jsx`, { job: F.managedJob, managed: true, lastRun: null, busy: true }, 'fr'],
  ['JobTile (organization, on request)', `${S}/jobs/JobTile.jsx`, { job: F.managedOnRequest, managed: true, lastRun: null, busy: false }],
  ['JobEditor (new)', `${S}/jobs/JobEditor.jsx`, { e: F.editor({ editing: 'new' }) }],
  ['JobEditor (weekly, disks)', `${S}/jobs/JobEditor.jsx`, { e: F.editor({ editing: 'j2', name: 'Sunday image', schedule: { preset: 'weekly', time: '01:00', day: 'Sun', hours: 4, expr: '' }, targets: F.targets({ backupType: 'machine' }) }) }],
  ['SchedulePicker (every few hours, es)', `${S}/jobs/SchedulePicker.jsx`, { schedule: { preset: 'hours', time: '02:00', day: 'Sun', hours: 6, expr: '' }, runAtStartup: true }, 'es'],
  ['SchedulePicker (custom)', `${S}/jobs/SchedulePicker.jsx`, { schedule: { preset: 'custom', time: '02:00', day: 'Sun', hours: 4, expr: '*-*-01 03:00' }, runAtStartup: false }],
  ['JobsSection (empty, standalone)', `${S}/jobs/JobsSection.jsx`, { managedJobs: [], localJobs: [], allowLocal: true, editor: F.editor(), busy: false, lastRunOf: () => null, act }],
  ['JobsSection (organization only)', `${S}/jobs/JobsSection.jsx`, { managedJobs: [], localJobs: [F.localJob], allowLocal: false, editor: F.editor(), busy: false, lastRunOf: () => null, act }],
  ['JobsSection (editing in place)', `${S}/jobs/JobsSection.jsx`, { managedJobs: [F.managedJob], localJobs: [F.localJob, F.job], allowLocal: true, editor: F.editor({ editing: 'j2', name: 'Nightly documents' }), busy: false, lastRunOf: () => null, act }],
  ['ExchangeOptions (logs accumulate)', `${S}/setup/ExchangeOptions.jsx`, { config: { exchange_aware: true }, setConfig: F.noop, ...security }],
  ['MachineSettings (Exchange)', `${S}/setup/MachineSettings.jsx`, { config: { upload_limit_mbps: 20, exchange_aware: true }, setConfig: F.noop, ...security }],
  ['MachineSettings (no Exchange, fr)', `${S}/setup/MachineSettings.jsx`, { config: { upload_limit_mbps: 0 }, setConfig: F.noop, exchangeStatus: { installed: false }, exchangeLogMode: {} }, 'fr'],
  ['JobHistory', `${S}/history/JobHistory.jsx`, { jobHistory: F.history, busy: false }],
  ['RunTile (open, fr)', `${S}/history/RunTile.jsx`, { run: F.history[0], open: true, busy: false }, 'fr'],
  ['RunTile (failed manual, open)', `${S}/history/RunTile.jsx`, { run: F.history[1], open: true, busy: false }],
  ['RunTile (running)', `${S}/history/RunTile.jsx`, { run: F.history[2], open: false, busy: true }],

  // restore
  ['SearchPanel running', `${S}/restore/SearchPanel.jsx`, { r: F.restore({ searchRunning: true, searchProgress: { percent: 40, message: 'snapshot 2 of 5' } }) }],
  ['SearchResults', `${S}/restore/SearchResults.jsx`, { r: F.restore({ searchResult: F.searchResult }) }],
  ['SearchResults none', `${S}/restore/SearchResults.jsx`, { r: F.restore({ searchResult: { hits: [], snapshots_searched: 3, snapshots_in_range: 0 } }) }],
  ['SnapshotGrid', `${S}/restore/SnapshotGrid.jsx`, { r: F.restore() }],
  ['SnapshotGrid empty', `${S}/restore/SnapshotGrid.jsx`, { r: F.restore({ snapshots: [] }) }],
  ['SnapshotGrid loading (es)', `${S}/restore/SnapshotGrid.jsx`, { r: F.restore({ snapshots: [], snapshotsLoading: true, snapshotsLoaded: false }) }, 'es'],
  ['RestoreHeader (standalone)', `${S}/restore/RestoreHeader.jsx`, { r: F.restore(), managed: false }],
  ['RestoreHeader (managed: no search)', `${S}/restore/RestoreHeader.jsx`, { r: F.restore(), managed: true }],
  ['SnapshotMetaBanner', `${S}/restore/SnapshotMetaBanner.jsx`, { snapshotMeta: F.meta }],
  ['SnapshotContents file tree', `${S}/restore/SnapshotContents.jsx`, { r: F.restore() }],
  ['SnapshotContents volume', `${S}/restore/SnapshotContents.jsx`, { r: F.restore({ ...volume, imagePartitions: F.partitions, loadingParts: true }) }],
  ['SnapshotContents image folder', `${S}/restore/SnapshotContents.jsx`, { r: F.restore(image) }],
  ['SnapshotContents empty', `${S}/restore/SnapshotContents.jsx`, { r: F.restore({ snapshotEntries: [], selectedPaths: new Set(), selectionBytes: 0 }) }],
  ['VolumeDisks', `${S}/restore/VolumeDisks.jsx`, { r: F.restore(volume) }],
  ['PartitionTable', `${S}/restore/PartitionTable.jsx`, { r: F.restore({ ...volume, imagePartitions: F.partitions, imagePartIndex: 2, browsingImage: true }) }],
  ['ImageDirectory', `${S}/restore/ImageDirectory.jsx`, { r: F.restore(image) }],
  ['FileTree', `${S}/restore/FileTree.jsx`, { r: F.restore({ expandedDirs: new Set(['Users', 'Users/alice']) }) }],
  ['RestoreModePicker blocked', `${S}/restore/RestoreModePicker.jsx`, { r: F.restore(), blocker: 'inPlaceNoMeta', blockerTooltip: 'No metadata' }],
  ['InPlaceWarning cross-host', `${S}/restore/InPlaceWarning.jsx`, { r: F.restore({ restoreMode: 'original' }), crossHost: true, hostname: 'DESKTOP-01' }],
  ['InPlaceWarning cross-host, managed (fr)', `${S}/restore/InPlaceWarning.jsx`, { r: F.restore({ restoreMode: 'original' }), crossHost: true, managed: true, hostname: 'DESKTOP-01' }, 'fr'],
  ['RestoreDestination', `${S}/restore/RestoreDestination.jsx`, { r: F.restore({ restoreKeepTree: true }) }],
  ['RestoreOptions', `${S}/restore/RestoreOptions.jsx`, { r: F.restore(), isInPlace: false }],
  ['RestoreButtons busy', `${S}/restore/RestoreButtons.jsx`, { r: F.restore({ restoreLoading: true }), isInPlace: false, blocked: false }],
  ['RestoreButtons (in place, nothing selected)', `${S}/restore/RestoreButtons.jsx`, { r: F.restore({ selectedPaths: new Set() }), isInPlace: true, blocked: false }],
  ['TaskProgress', `${S}/restore/TaskProgress.jsx`, { taskProg: { pct: 37, msg: 'Restoring report.docx', done: 4e8, total: 1.1e9, bps: 2.5e7, eta: 95, indet: false } }],
  ['TaskProgress indeterminate', `${S}/restore/TaskProgress.jsx`, { taskProg: { pct: 0, msg: 'Planning', done: 0, total: 0, bps: 0, eta: null, indet: true } }],
  ['RestoreForm in place', `${S}/restore/RestoreForm.jsx`, { r: F.restore({ restoreMode: 'original', taskProg: { pct: 100, msg: 'Done', done: 1, total: 1, bps: 0, eta: 0, indet: false } }), hostname: 'DESKTOP-01', systemInfo: { os: 'windows' } }],
  ['RestoreForm alternate', `${S}/restore/RestoreForm.jsx`, { r: F.restore({ snapshotMeta: null }), hostname: 'DESKTOP-01', systemInfo: { os: 'windows' } }],
  ['RestoreScreen', `${S}/restore/RestoreScreen.jsx`, { active: true, r: F.restore({ showSearch: true, searchResult: F.searchResult }), managed: false, hostname: 'DESKTOP-01', systemInfo: { os: 'windows' } }],
  ['RestoreScreen (managed, a whole-disk backup open)', `${S}/restore/RestoreScreen.jsx`, { active: true, r: F.restore({ snapshots: F.r1Snaps, selectedSnapshot: F.r1Snaps[1], snapshotEntries: [], snapshotMeta: null, imagePartitions: { disk: 'drive-sata0.img.fidx', rows: F.partitions.rows } }), managed: true, hostname: 'DESKTOP-01', systemInfo: { os: 'windows' } }],
  ['RestoreScreen (managed)', `${S}/restore/RestoreScreen.jsx`, { active: true, r: F.restore({ showSearch: true, restoreMode: 'original', snapshotMeta: { ...F.meta, hostname: 'LAPTOP-9' } }), managed: true, hostname: 'DESKTOP-01', systemInfo: { os: 'windows' } }],
  ['RestoreScreen (fr)', `${S}/restore/RestoreScreen.jsx`, { active: true, r: F.restore({ selectedSnapshot: null }), managed: false, hostname: 'DESKTOP-01', systemInfo: { os: 'windows' } }, 'fr'],

  // about
  // storage identity panel (3.10): awaiting, awaiting managed, approved, error
  ['StorageIdentityPanel (awaiting, standalone)', '/src/components/StorageIdentityPanel.jsx', { status: { revision: 0, joined: false, devices: [{ id: 'dev-1', path: '\\\\.\\PhysicalDrive0', boot: true, model: 'Samsung SSD 980', size_bytes: 1e12, identity_strength: 'strong', disk_id: 'disk-guid-1', partitions: [{ id: 'part-1' }] }] }, onApprove: F.noop }],
  ['StorageIdentityPanel (awaiting, managed)', '/src/components/StorageIdentityPanel.jsx', { status: { revision: 0, joined: true, dashboard_url: 'https://nimbus.example.com/machines/12', devices: [{ id: 'dev-1', path: '\\\\.\\PhysicalDrive0', boot: true, model: 'Samsung SSD 980', size_bytes: 1e12, identity_strength: 'strong', disk_id: 'disk-guid-1', partitions: [{ id: 'part-1' }] }] } }],
  ['StorageIdentityPanel (approved)', '/src/components/StorageIdentityPanel.jsx', { status: { revision: 3, joined: false, devices: [{ id: 'dev-1', path: '\\\\.\\PhysicalDrive0', boot: true, model: 'Samsung SSD 980', size_bytes: 1e12, identity_strength: 'strong', disk_id: 'disk-guid-1', partitions: [{ id: 'part-1' }] }] }, onApprove: F.noop }],
  ['StorageIdentityPanel (error, fr)', '/src/components/StorageIdentityPanel.jsx', { status: { revision: 2, joined: true, error: '[NB-2031] storage identity changed', dashboard_url: 'https://nimbus.example.com/machines/12', devices: [{ id: 'dev-1', path: '\\\\.\\PhysicalDrive0', boot: true, model: 'Samsung SSD 980', size_bytes: 1e12, identity_strength: 'strong', disk_id: 'disk-guid-1', partitions: [{ id: 'part-1' }] }] } }, 'fr'],

  // Elevate permissions (V4-LOCAL-API 6.1): shown while the window is not elevated
  ['ElevateButton (not elevated)', '/src/components/ElevateButton.jsx', { elevation: { known: true, elevated: false }, tab: 'restore', onElevate: F.noop }],
  ['ElevateButton (settings line, fr)', '/src/components/ElevateButton.jsx', { elevation: { known: true, elevated: false }, tab: 'setup', settings: true, onElevate: F.noop }, 'fr'],
  ['Header (elevated window, es)', `${S}/frame/Header.jsx`, { elevated: true }, 'es'],
  ['AboutScreen', `${S}/about/AboutScreen.jsx`, { active: true, appVersion: '1.01.03', hostname: 'DESKTOP-01' }],
  ['AboutScreen (with build)', `${S}/about/AboutScreen.jsx`, { active: true, appVersion: '1.01.03', appBuild: 'a1b2c3d', hostname: 'DESKTOP-01' }],
  ['AboutScreen (es)', `${S}/about/AboutScreen.jsx`, { active: true, appVersion: '1.01.03' }, 'es'],
  ['AboutScreen (managed, branded)', `${S}/about/AboutScreen.jsx`, { active: true, appVersion: '1.01.03', brand: F.brand }],
  ['AboutSupport (full contact)', `${S}/about/AboutSupport.jsx`, { brand: F.brand }],
]
