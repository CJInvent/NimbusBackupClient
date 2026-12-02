import { useState } from 'react'
import useTargets from './useTargets'
import { emptySchedule, parseSchedule } from '../lib/schedule'

// The job being edited in place: null when none, 'new' for a new one, or the
// id of the local job whose tile it replaces.
export default function useJobEditor() {
  const [editing, setEditing] = useState(null)
  const [name, setName] = useState('')
  const [schedule, setSchedule] = useState(emptySchedule())
  const [runAtStartup, setRunAtStartup] = useState(false)
  const [useVSS, setUseVSS] = useState(true)
  const targets = useTargets()

  const open = (job) => {
    setEditing(job ? job.id : 'new')
    setName(job ? job.name : '')
    const s = job ? parseSchedule(job) : emptySchedule()
    setSchedule(s)
    // A startup-only job is the "startup" preset; the box is for "and also".
    setRunAtStartup(!!(job && job.runAtStartup) && s.preset !== 'startup')
    setUseVSS(job ? !!job.useVSS : true)
    targets.load(job)
  }
  const close = () => setEditing(null)

  return { editing, open, close, name, setName, schedule, setSchedule, runAtStartup, setRunAtStartup, useVSS, setUseVSS, targets }
}
