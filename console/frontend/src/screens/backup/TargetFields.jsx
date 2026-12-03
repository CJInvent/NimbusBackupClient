import BackupTypeField from './BackupTypeField'
import DirectoryFields from './DirectoryFields'
import MachineDisks from './MachineDisks'

// What a backup takes (g: useTargets): folders and exclusions, or disks.
export default function TargetFields({ g }) {
  return (
    <>
      <BackupTypeField backupType={g.backupType} setBackupType={g.setBackupType} />
      {g.backupType === 'directory' ? (
        <DirectoryFields backupDirs={g.backupDirs} setBackupDirs={g.setBackupDirs} excludeList={g.excludeList} setExcludeList={g.setExcludeList} />
      ) : (
        <MachineDisks
          physicalDisks={g.physicalDisks}
          disksLoading={g.disksLoading}
          disksError={g.disksError}
          selectedDrives={g.selectedDrives}
          setSelectedDrives={g.setSelectedDrives}
        />
      )}
    </>
  )
}
