package main

import (
	"sync"

	"nimbusbackup/gui/api"
)

// Run-registry glue: the seam that makes a scheduled backup visible.
//
// The reported bug (docs/V4-PIPELINE.md §2) had four layers. Three were in the
// API package — no endpoint, no tracking, no live poll. This file is the
// fourth: a backup begun by the SCHEDULER never touched the API server's
// progress store at all, because the scheduler calls App.StartBackup directly
// and the engine runs in-process, never passing through the HTTP handler that
// was the store's only writer. Fixing the other three without this one would
// have produced a correct endpoint reporting nothing.
//
// The site that DECIDES to run is not the site that constructs BackupOptions.
// What the first knows travels to the second as a runHandoff
// (announce_run_service.go), one for both records of the run.
//
// The registry is installed by service.go (SetRunRegistry). Until it is (a
// test, or the moments before the service starts) runRegistry is nil and
// every function here is a no-op.

var (
	runRegistryMu sync.RWMutex
	runRegistry   *api.RunRegistry
)

// SetRunRegistry installs the registry owned by the local API server. Called
// once, from service startup, so the scheduler and the API report into one
// store rather than two.
func SetRunRegistry(r *api.RunRegistry) {
	runRegistryMu.Lock()
	runRegistry = r
	runRegistryMu.Unlock()
}

func currentRunRegistry() *api.RunRegistry {
	runRegistryMu.RLock()
	defer runRegistryMu.RUnlock()
	return runRegistry
}

// normalizeRunKind maps a backup type to the two words the status panel shows.
// "vm" is the engine's name for a whole-machine image and "machine" is the
// job's; showing "vm" to a technician looking at a workstation would be wrong.
func normalizeRunKind(backupType string) string {
	if backupType == "vm" || backupType == "machine" {
		return "machine"
	}
	return "directory"
}
