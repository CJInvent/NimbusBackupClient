import { useState, useEffect } from 'react'
import { useTranslation } from './i18n/i18nContext'
import StorageIdentityPanel from './components/StorageIdentityPanel'
import PathPicker from './components/PathPicker'
import Dialog from './components/Dialog'

import useNotices from './hooks/useNotices'
import useDialog from './hooks/useDialog'
import useControlServerForm from './hooks/useControlServerForm'
import useMachineContext from './hooks/useMachineContext'
import useAppData from './hooks/useAppData'
import useSecurity from './hooks/useSecurity'
import usePbsServers from './hooks/usePbsServers'
import useTargets from './hooks/useTargets'
import useJobEditor from './hooks/useJobEditor'
import useScheduler from './hooks/useScheduler'
import useBackupRun from './hooks/useBackupRun'
import usePicker from './hooks/usePicker'
import useRestore from './hooks/useRestore'
import useElevation from './hooks/useElevation'

import makeServerActions from './screens/setup/serverActions'
import makeSaveControlServer from './screens/setup/controlServerActions'
import makeBackupActions from './screens/backup/backupActions'
import makeJobActions from './screens/jobs/jobActions'
import makeHistoryActions from './screens/history/historyActions'
import makeSaveMachineSettings from './screens/setup/settingsActions'

import Header from './screens/frame/Header'
import useBrand from './hooks/useBrand'
import { brandOf } from './lib/brand'
import OrgSuspendedBanner from './screens/frame/OrgSuspendedBanner'
import ReleaseBanners from './screens/frame/ReleaseBanners'
import SecurityWarnings from './screens/frame/SecurityWarnings'
import Tabs from './screens/frame/Tabs'
import Notice from './screens/frame/Notice'
import LockedView from './screens/status/LockedView'
import StatusPanel from './screens/status/StatusPanel'
import { ServiceDown, Enrolling, SetupPanel } from './screens/status/StateScreens'
import { machineContext, tabsFor } from './lib/context'
import SetupScreen from './screens/setup/SetupScreen'
import BackupScreen from './screens/backup/BackupScreen'
import RestoreScreen from './screens/restore/RestoreScreen'
import AboutScreen from './screens/about/AboutScreen'

// The window: the hooks that hold the state and talk to the service, and the
// screens that render it (docs/V4-GUI-AUDIT.md section 4.11, step S2). A
// locked console gets the status page and nothing else.
function App() {
  const { t } = useTranslation()
  const [activeTab, setActiveTab] = useState('status')
  const { notice, notify } = useNotices(t)
  const dlg = useDialog()
  const cpf = useControlServerForm()
  const { cpStatus, setCpStatus, readOnly, approveStorage, serviceUp } = useMachineContext(cpf.prefill)
  const ctx = machineContext({ cpStatus, readOnly, serviceUp })
  const tabs = tabsFor(ctx)
  const brand = useBrand(cpStatus)
  const elevation = useElevation(serviceUp)
  const now = useTargets()
  const editor = useJobEditor()
  const app = useAppData(now.setBackupDirs)
  const security = useSecurity()
  const servers = usePbsServers()
  const jobs = useScheduler(ctx.managed)
  const run = useBackupRun(notify, jobs.setJobHistory, t)
  const pick = usePicker()
  const r = useRestore({
    t, notify, hostname: app.hostname, systemInfo: app.systemInfo, openPicker: pick.openPicker, ask: dlg.ask,
  })

  // Elevate permissions (V4-LOCAL-API section 6): the first window hides while
  // the elevated one runs and comes back on the tab it ended on; the elevated
  // window shows one tab and ends when another is chosen.
  const onElevate = async (tab) => {
    try { setActiveTab(await elevation.elevate(tab)) } catch (e) { notify.error(e) }
  }
  useEffect(() => { if (elevation.startTab) setActiveTab(elevation.startTab) }, [elevation.startTab])
  const selectTab = (id) => (elevation.startTab && id !== elevation.startTab ? elevation.leave(id) : setActiveTab(id))

  const srv = { ...servers, ...makeServerActions(servers, notify, t, dlg.ask) }
  const cp = {
    cpStatus, cpForm: cpf.cpForm, setCpForm: cpf.setCpForm,
    saveControlServer: makeSaveControlServer({ cpForm: cpf.cpForm, setCpForm: cpf.setCpForm, setCpStatus }, notify, t),
  }
  const act = {
    ...makeBackupActions({ now, run, app }, notify, t),
    ...makeJobActions({ jobs, editor, run }, notify, t, dlg.ask),
    ...makeHistoryActions({ jobs, run }, notify, t),
  }
  const settings = ctx.standalone ? {
    config: app.config, setConfig: app.setConfig,
    exchangeStatus: security.exchangeStatus, exchangeLogMode: security.exchangeLogMode,
    onSave: makeSaveMachineSettings({ app }, notify, t),
  } : null

  // "Backups of this computer" is read the first time the Restore tab opens
  // (3.9: the list is the first thing shown, not a button away).
  const restoreOpen = activeTab === 'restore' && tabs.includes('restore')
  useEffect(() => {
    if (restoreOpen && !r.snapshotsLoaded && !r.snapshotsLoading) r.handleListSnapshots()
  }, [restoreOpen])

  // null means "not asked yet" — render nothing rather than flashing the full
  // UI for a frame on a machine that turns out to be locked.
  if (readOnly === null) return null
  // The states that are not the tabbed window (docs/V4-GUI-AUDIT.md 2).
  // Service down: the neutral name and mark, as standalone (4.12): what the
  // last check-in said is not something this window can stand behind now.
  if (ctx.state === 'service-down') return <ServiceDown brand={brandOf(null)} />
  if (ctx.state === 'locked') {
    return <LockedView cpStatus={cpStatus} version={app.appVersion} hostname={app.hostname} brand={brand} />
  }
  if (ctx.state === 'enrolling') return <Enrolling brand={brand} cpStatus={cpStatus} />
  // A tab the state no longer shows (a policy changed) falls back to Status.
  const tab = tabs.includes(activeTab) ? activeTab : 'status'

  return (
    <>
      <Header brand={brand} elevated={!!elevation.startTab} />

      <OrgSuspendedBanner cpStatus={cpStatus} />
      <ReleaseBanners status={cpStatus} />
      <StorageIdentityPanel status={cpStatus?.storage_identity} onApprove={approveStorage} />

      <Dialog dialog={dlg.dialog} onAnswer={dlg.answer} />

      {pick.picker && (
        <PathPicker
          mode={pick.picker.mode}
          initialPath={pick.picker.initialPath}
          defaultFileName={pick.picker.defaultFileName}
          needBytes={pick.picker.needBytes}
          api={pick.pickerApi}
          onCancel={() => pick.closePicker('')}
          onConfirm={(path) => pick.closePicker(path)}
        />
      )}

      <div className="container">
        <SecurityWarnings warnings={security.securityWarnings} />

        <Tabs tabs={tabs} activeTab={tab} onSelect={selectTab} />
        <Notice notice={notice} onDismiss={notify.dismiss} />

        <div className={`tab-content ${tab === 'status' ? 'active' : ''}`}>
          {ctx.standalone && <SetupPanel onSetup={() => setActiveTab('setup')} />}
          {tab === 'status' && <StatusPanel version={app.appVersion} hostname={app.hostname} managed={ctx.managed} />}
        </div>

        {tabs.includes('setup') && <SetupScreen active={tab === 'setup'} srv={srv} cp={cp} settings={settings} elevation={elevation} onElevate={onElevate} />}

        <BackupScreen active={tab === 'backup'} ctx={ctx} now={now} editor={editor} run={run} jobs={jobs} app={app} act={act} elevation={elevation} onElevate={onElevate} />

        {tabs.includes('restore') && <RestoreScreen
          active={tab === 'restore'}
          r={r}
          managed={ctx.managed}
          hostname={app.hostname}
          systemInfo={app.systemInfo}
          elevation={elevation}
          onElevate={onElevate}
        />}

        <AboutScreen active={tab === 'about'} appVersion={app.appVersion} appBuild={app.appBuild} hostname={app.hostname} brand={brand} />
      </div>
    </>
  )
}

export default App
