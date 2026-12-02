import { useState, useEffect } from 'react'
import { ListPhysicalDisks } from '../lib/bindings'

// What a backup takes: folders and what to leave out, or whole disks. One
// instance for Back up now, one for the job being edited.
export default function useTargets() {
  const [backupType, setBackupType] = useState('directory')
  const [backupDirs, setBackupDirs] = useState('')
  const [selectedDrives, setSelectedDrives] = useState([])
  const [physicalDisks, setPhysicalDisks] = useState([])
  const [disksLoading, setDisksLoading] = useState(false)
  const [disksError, setDisksError] = useState('')
  const [excludeList, setExcludeList] = useState('')

  // HIDING THE EXCLUSIONS FIELD IS NOT ENOUGH: a list typed for a folder
  // backup and then switched to an image backup would still be sent, and
  // stored on a job as though it were in force. An image backup is a block
  // copy; nothing for a file pattern to act on (NimbusControl
  // docs/V4-JOB-TARGETS.md section 4).
  const dirList = () => backupDirs.split('\n').map(d => d.trim()).filter(Boolean)
  const excludesForType = () => (backupType === 'directory' ? excludeList.split('\n').map(l => l.trim()).filter(Boolean) : [])

  // Disks are read when a disk backup is chosen, again on each return to it
  // until a list arrives.
  useEffect(() => {
    if (backupType !== 'machine' || !ListPhysicalDisks) return
    if (physicalDisks.length > 0 || disksLoading) return
    setDisksError('')
    setDisksLoading(true)
    ListPhysicalDisks().then(disks => {
      setPhysicalDisks(disks || [])
      // The boot drive is semantic; never assume the first disk listed.
      if (disks && disks.length > 0 && selectedDrives.length === 0 && disks.find(d => d.target === 'boot')) {
        setSelectedDrives(['boot'])
      }
    }).catch(err => setDisksError(String(err))).finally(() => setDisksLoading(false))
  }, [backupType])

  // Fill from a job (editing) or clear (a new one).
  const load = (job) => {
    setBackupType((job && job.backupType) || 'directory')
    setBackupDirs(((job && job.backupDirs) || []).join('\n'))
    setSelectedDrives((job && job.diskTargets) || [])
    setExcludeList(((job && job.excludeList) || []).join('\n'))
  }

  return {
    backupType, setBackupType, backupDirs, setBackupDirs, selectedDrives, setSelectedDrives,
    physicalDisks, disksLoading, disksError, excludeList, setExcludeList,
    dirList, excludesForType, load,
  }
}
