import { useTranslation } from '../../i18n/i18nContext'
import { inPlaceBlocker, crossHostMismatch } from '../../lib/snapshots'
import RestoreModePicker from './RestoreModePicker'
import InPlaceWarning from './InPlaceWarning'
import RestoreDestination from './RestoreDestination'
import RestoreOptions from './RestoreOptions'
import RestoreButtons from './RestoreButtons'
import TaskProgress from './TaskProgress'

// How and where: the mode, the destination, the options, the two buttons.
export default function RestoreForm({ r, managed, hostname, systemInfo }) {
  const { t } = useTranslation()
  const blocker = inPlaceBlocker(r.snapshotMeta, systemInfo)
  const isInPlace = r.restoreMode === 'original'
  const crossHost = isInPlace && crossHostMismatch(r.snapshotMeta, hostname)
  const blockerTooltip = blocker ? (t(blocker) || '') : ''
  return (
    <div style={{marginTop: '20px'}}>
      {/* Mode picker */}
      <RestoreModePicker r={r} blocker={blocker} blockerTooltip={blockerTooltip} />

      {isInPlace && <InPlaceWarning r={r} crossHost={crossHost} managed={managed} hostname={hostname} />}

      {!isInPlace && <RestoreDestination r={r} />}

      <RestoreOptions r={r} isInPlace={isInPlace} />

      <RestoreButtons r={r} isInPlace={isInPlace} blocked={isInPlace && crossHost && (managed || !r.restoreAllowCrossHost)} />

      {r.taskProg && <TaskProgress taskProg={r.taskProg} />}
    </div>
  )
}
