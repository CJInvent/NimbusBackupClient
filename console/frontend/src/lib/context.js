// What this machine is, computed once and passed down (docs/V4-GUI-AUDIT.md
// section 2). No new endpoint: the control server's status, the lock, and
// whether the service answers.
//
//   state 'service-down'  the service is not answering: one sentence, nothing else
//   state 'locked'        managed and gui_read_only: the status page only
//   state 'enrolling'     a control server is set, the machine has no identity yet
//   state 'managed'       a control server owns this machine (suspended is a flag)
//   state 'standalone'    no control server: the full product, the edge case
export function machineContext({ cpStatus, readOnly, serviceUp }) {
  const cp = cpStatus || {}
  const managed = !!cp.enrolled
  const enrolling = !!cp.configured && !managed
  const standalone = !cp.configured
  const locked = !!readOnly && managed
  const policyKnown = !!cp.policy_known
  let state = 'standalone'
  if (serviceUp === false) state = 'service-down'
  else if (locked) state = 'locked'
  else if (enrolling) state = 'enrolling'
  else if (managed) state = 'managed'
  return {
    state, serviceUp: serviceUp !== false, managed, enrolling, standalone, locked,
    suspended: !!cp.org_suspended,
    restrictUnmanaged: !!cp.restrict_unmanaged_backups,
    // Absent means unknown, and unknown is never "permitted" (section 2).
    fileRestore: policyKnown && !!cp.policy_file_restore,
    policyKnown,
  }
}

// The tabs each state shows (3.3). A managed machine has no Setup tab (its
// configuration is the control server's) and no Restore tab unless its
// organization permits file restore on it.
export function tabsFor(ctx) {
  if (ctx.managed) {
    return ['status', 'backup', ...(ctx.fileRestore ? ['restore'] : []), 'about']
  }
  return ['status', 'backup', 'restore', 'setup', 'about']
}

// A run's trigger in words (3.2): never the raw word.
export const TRIGGER_KEYS = {
  manual: 'triggerManual', schedule: 'triggerSchedule', portal: 'triggerPortal', service: 'triggerService',
}
export const triggerLabel = (t, trigger) => (TRIGGER_KEYS[trigger] ? t(TRIGGER_KEYS[trigger]) : '—')

// The day a run belongs to, in this computer's own time zone: an evening run
// in Texas is that evening's, not tomorrow's (3.2; the rollup used UTC).
export const localDayKey = (d) => {
  const p = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}
