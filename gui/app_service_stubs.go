// The service's api.BackupHandler methods that start or describe work at the
// machine: /status's configuration and the local Start button.

package main

import (
	"net/http"
	"os"

	"nimbusbackup/gui/api"
)

// GetConfigWithHostname is /status's "configuration": the whole console view
// (config_view.go), so the console can read its settings from the service
// rather than from its own copy of config.json (docs/V4-CONSOLE.md §3).
func (a *App) GetConfigWithHostname() map[string]interface{} {
	hostname, _ := os.Hostname()
	return configView(a.config, hostname)
}

// StartBackup starts a backup somebody asked for AT THE MACHINE: the GUI's
// button, or the local API.
//
// ON AN ENROLLED MACHINE IT ASKS THE SERVER FIRST (V4-RUN-AUDIT 1.3a): the
// server answers a request id -- and in data path mode the grant that is
// this run's only way to PBS -- or refuses, and the refusal is this call's
// error, which the status panel shows. Then the run takes the same reporter,
// gate and engine as a run_backup the portal sent. Standalone: no handshake.
//
// Server unreachable: no request id, no run -- except through the existing
// outage override for unmanaged work (direct mode only; in data path mode
// there is nothing to back up to without the server).
func (a *App) StartBackup(backupType string, backupDirs, diskTargets, excludeList []string, backupID string, useVSS bool, compression string) error {
	rid, err := a.PrepareManualBackup(backupType, backupDirs)
	if err != nil {
		return err
	}
	return a.RunManualBackup(rid, backupType, backupDirs, diskTargets, excludeList, backupID, useVSS, compression)
}

// PrepareManualBackup is StartBackup's first half, run before the local API
// answers: the local gate, then the handshake. The request id is "" when
// there is no server to ask (standalone, or the outage override).
func (a *App) PrepareManualBackup(backupType string, backupDirs []string) (string, error) {
	if !UnmanagedBackupsPermitted() {
		return "", api.Refuse(http.StatusForbidden, ErrUnmanagedBackupsDisabled)
	}
	return askToRun(manualJobName, 0, false, directorySources(backupType, backupDirs))
}

// RunManualBackup is StartBackup's second half: the run, under the request
// id the handshake answered.
func (a *App) RunManualBackup(requestID, backupType string, backupDirs, diskTargets, excludeList []string, backupID string, useVSS bool, compression string) error {
	if requestID != "" {
		registerRunReporter(backupID, manualJobName, backupType, requestID, api.TriggerManual, 0)
	}
	return a.runJob(backupType, backupDirs, diskTargets, excludeList, backupID, useVSS, compression)
}

// manualJobName is what the server and the history call a backup started at
// the machine without a job.
const manualJobName = "Manual backup"

// runJob runs a job's backup in this process: the pipeline itself. Reached
// from executeJob (whose own gates already ran) and from StartBackup.
func (a *App) runJob(backupType string, backupDirs, diskTargets, excludeList []string, backupID string, useVSS bool, compression string) error {
	return a.runBackupPipeline(backupRequest{
		BackupType:  backupType,
		BackupDirs:  backupDirs,
		DiskTargets: diskTargets,
		ExcludeList: excludeList,
		BackupID:    backupID,
		UseVSS:      useVSS,
		Compression: compression,
	})
}

// unmanagedOverrideInEffect reports whether the local outage override is
// what would permit unmanaged work right now (the control server unreachable
// long enough, and the override requested on this machine).
func unmanagedOverrideInEffect() bool {
	if cpAgent == nil {
		return false
	}
	allowed, viaOverride := cpAgent.UnmanagedBackupsEligible(unmanagedBackupsOverrideRequested(), 0)
	return allowed && viaOverride
}
