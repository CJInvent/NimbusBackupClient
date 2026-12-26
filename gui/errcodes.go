package main

// Canonical error codes for user-facing errors.
//
// Contract: a user-facing error string is "[NB-xxxx] <english base>" and may
// carry dynamic detail after a " :: " separator. Logs always record the code
// plus the English base (grep-able, language-stable for support); the GUI
// recognizes the [NB-xxxx] token and swaps the base for the active language's
// translation (translations.js err_NBxxxx keys, FR/EN/ES), keeping any detail.
//
// Codes: 1xxx = configuration/validation, 2xxx = backup execution.
const (
	errServerURLRequired = "[NB-1001] PBS server URL required"
	errAuthIDRequired    = "[NB-1002] authentication ID required"
	errSecretRequired    = "[NB-1003] secret required"
	errDatastoreRequired = "[NB-1004] datastore required"
	errInvalidURL        = "[NB-1005] invalid URL"
	errNoPBSServer       = "[NB-1006] no PBS server specified and no default server"
	errFingerprintSave   = "[NB-1010] cannot save fingerprint (config.json not writable?)"
	// NB-1011 (certificate not trusted, no fingerprint pinned) is the
	// console's: it reads the service's cert_untrusted flag (console/errcodes.go).

	errBackupFailedSeeLog = "[NB-2001] Backup failed - see backup log in C:\\ProgramData\\NimbusBackup"
	errDiskRequired       = "[NB-2002] at least one physical disk required"
	errAdminRequired      = "[NB-2003] full-disk backup requires administrator privileges - relaunch as administrator or install the Nimbus service"
	errAlreadyRunning     = "[NB-2004] a backup to this destination is already running - not starting another"
	errPBSParamsRequired  = "[NB-2005] PBS connection parameters required"
	errVSSAdminRequired   = "[NB-2006] VSS (Shadow Copy) requires administrator privileges - relaunch as administrator or disable VSS"
	errDirRequired        = "[NB-2008] at least one backup directory required"
	errBackupStopped      = "[NB-2009] Backup stopped - the partial backup was discarded and the snapshot released"
	errNoBackupRunning    = "[NB-2010] no backup is running"
	// NB-2011 (the service is not reachable) is the console's own
	// (console/errcodes.go): only a client can fail to reach the service.
	// A job named a drive this machine cannot resolve to a disk. Distinct
	// from NB-2002, which means the job named no disk at all: this one means
	// the operator asked for something specific and it is not here.
	errStorageIdentity = "[NB-2013] storage identity requires manual intervention"
	errDiskUnresolved  = "[NB-2012] backup target is not a disk on this machine"
	errServerIDExists  = "[NB-1007] a PBS server with this ID already exists"

	errSnapshotList       = "[NB-3001] listing snapshots failed"
	errFolderPickerSvc    = "[NB-3002] folder picker unavailable in service mode - enter the destination path manually"
	errInPlaceNoMeta      = "[NB-3003] in-place restore impossible: this snapshot has no metadata (.nimbus_backup_meta.json missing) - choose an alternate location"
	errInPlaceNoOrigPath  = "[NB-3004] in-place restore impossible: the original path is not recorded in the metadata"
	errInPlaceCrossHost   = "[NB-3005] in-place restore blocked: backup is from another machine - tick 'force cross-host' if this is deliberate"
	errInvalidRegex       = "[NB-3006] invalid regular expression"
	errBackupIDRequired   = "[NB-3007] backup ID required"
	errSnapshotIDRequired = "[NB-3008] snapshot ID required"
	errDestPathRequired   = "[NB-3009] destination folder required"
	errInPlaceOSMismatch  = "[NB-3010] in-place restore impossible: backup was made on a different OS"
	errReadHostname       = "[NB-3011] cannot read local hostname"
	errSearchTermRequired = "[NB-3012] search term required"
	// A restore destination security.ValidatePath refuses (a ".." or a NUL).
	// Checked by the service, the process that writes there as SYSTEM; the
	// console checked it alone until V4-CONSOLE C3, where any other caller of
	// the local API skipped it.
	errDestPathInvalid    = "[NB-3013] destination path refused"
	errServerNameRequired = "[NB-1008] PBS server name required"
	// Shown in the console with the id after " :: " (localizeMessage).
	errServerNotFound = "[NB-1012] PBS server not found"
	// This computer's backup settings (POST /config/save, GUI audit S8).
	errSettingsManaged = "[NB-1018] this computer's backup settings are set by its organization"
	errSettingInvalid  = "[NB-1019] not a valid backup setting"
	// The file search's progress line: a code and its figures, worded by the
	// console in the window's language (docs/V4-GUI-AUDIT.md Appendix B).
	msgSearching    = "[NB-3014] searching"
	msgSearchFinish = "[NB-3015] search finished"

	// Field checks the service makes before it stores a setting; the
	// validator's own reason travels after " :: ".
	errInvalidAuthID      = "[NB-1020] the API token ID is not valid"
	errInvalidDatastore   = "[NB-1021] the datastore name is not valid"
	errInvalidBackupID    = "[NB-1022] the backup ID is not valid"
	errInvalidFingerprint = "[NB-1023] the certificate fingerprint is not valid"
	errInvalidBackupDir   = "[NB-1024] the backup folder path is not valid"
	errSearchModeUnknown  = "[NB-3016] unknown search mode"
	errRestoreModeUnknown = "[NB-3017] unknown restore mode"
	errInPlaceMetaRead    = "[NB-3018] the backup's metadata could not be read for an in-place restore"

	// Downloads and disk-image browsing (3401-3431). The base says what
	// happened; the path, the sizes or the system's reason follow " :: ".
	errTempSpace       = "[NB-3401] not enough space on the temporary drive"
	errDestPrepare     = "[NB-3402] the destination folder could not be prepared"
	errDestSpace       = "[NB-3403] not enough space on the destination drive"
	errImgSnapshotID   = "[NB-3410] invalid snapshot ID"
	errImgNotDisk      = "[NB-3412] not a disk image"
	errImgOpen         = "[NB-3413] the disk image could not be opened"
	errImgPartTable    = "[NB-3414] the partition table could not be read"
	errImgNoPartition  = "[NB-3415] no such partition - choose a partition to browse"
	errImgRead         = "[NB-3416] the disk image could not be read"
	errImgFilesystem   = "[NB-3419] the partition's file system could not be read"
	errNothingSelected = "[NB-3420] nothing is selected - select the files or folders first"
	errFileWrite       = "[NB-3421] a file could not be written"
	errSelRead         = "[NB-3424] a selected item could not be read"
	errSelFolderRead   = "[NB-3425] a selected folder could not be read"
	errSelTooMany      = "[NB-3426] a selected folder holds too many files for one operation - select subfolders instead"
	errFileExists      = "[NB-3427] a file with this name already exists - tick Overwrite to replace it"
	errImgNotScanned   = "[NB-3428] this partition has not been scanned yet - open it with Browse files first"
	errImgCancelled    = "[NB-3429] restore cancelled"
	errZipWrite        = "[NB-3430] the zip file could not be written"
	errImgBusy         = "[NB-3431] another disk-image operation is already running on this computer"

	// Security posture (secposture_windows.go): what the machine found about
	// itself, shown in the console and reported with the inventory
	// (GUI audit 3.10). The what-to-do is in each translation.
	errPostureOldWindows = "[NB-4001] this Windows build predates the speculative-execution mitigations" //nolint:unused // used by secposture_windows.go, which the Linux lint does not compile
	errPostureNoBTI      = "[NB-4002] this processor cannot mitigate branch-target speculation"          //nolint:unused // used by secposture_windows.go, which the Linux lint does not compile
	errPostureUpdates    = "[NB-4003] Windows Update has not succeeded recently"                         //nolint:unused // used by secposture_windows.go, which the Linux lint does not compile
	errPostureTamper     = "[NB-4004] a protected configuration file was changed outside the service and restored"
	errPostureState      = "[NB-4005] the backup service's own files are damaged or were not created by an administrator"
)
