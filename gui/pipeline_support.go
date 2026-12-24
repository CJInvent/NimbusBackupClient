package main

import (
	"context"
	"fmt"
	"slices"
	"sync"
)

// Cancellation state used to live on App. It moved here with the methods when
// they became service-only: the GUI cannot run a backup, so it has nothing to
// cancel — its StopBackup asks the service over the local API.
//
// One entry per run in progress, oldest first. With a single slot, the first of
// two overlapping runs to finish cleared the other's, and Stop did nothing.
var (
	backupMu      sync.Mutex
	backupCancels []*runCancel
)

// runCancel stops one run. runID is its entry in the local registry.
type runCancel struct {
	runID  string
	cancel context.CancelFunc
}

// Pipeline support: the parts of App that only mean something in a process
// that actually runs backups.
//
// Split out when the GUI stopped containing a backup engine
// (docs/V4-PIPELINE.md §3.1). Cancellation of an in-process backup and the
// post-backup Exchange tasks are both meaningless in a front end that cannot
// start one — StopBackup in the GUI asks the SERVICE to cancel, over the
// local API.

// trackBackupCancel registers a run's cancel func and returns what removes it
// again when the run ends.
func trackBackupCancel(runID string, cancel context.CancelFunc) (forget func()) {
	entry := &runCancel{runID: runID, cancel: cancel}
	backupMu.Lock()
	defer backupMu.Unlock()
	backupCancels = append(backupCancels, entry)
	return func() {
		backupMu.Lock()
		defer backupMu.Unlock()
		backupCancels = slices.DeleteFunc(backupCancels, func(e *runCancel) bool { return e == entry })
	}
}

// CancelActiveBackup signals the backup running in THIS process to stop (the one
// started last, when a second is waiting or running beside it), if any, answers
// which run that is, and reports whether one was running. Cancellation is cooperative: the engine's
// reader loop observes the cancelled context and returns an error BEFORE the PBS
// index is committed (so the incomplete backup is discarded server-side), and the
// deferred VSS Release then deletes the shadow copy and its symlink. A stop
// therefore leaves no scraps, wherever in the stream it lands.
func (a *App) CancelActiveBackup() (runID string, stopping bool) {
	backupMu.Lock()
	var active *runCancel
	if n := len(backupCancels); n > 0 {
		active = backupCancels[n-1]
	}
	backupMu.Unlock()
	if active != nil {
		active.cancel()
		writeInfoLog("Backup: cancel requested for in-progress backup")
		return active.runID, true
	}
	return "", false
}

// maybeRunExchangePostBackup runs the app-aware Exchange tasks after a
// successful backup, but only when Exchange is present AND the operator enabled
// awareness. Best-effort and fully logged: an Exchange task failure is recorded
// but never retroactively fails an already-successful backup. It runs after
// the result has been reported, and run says what the backup held: the logs
// are cleared only when that includes the databases (exchangeRun.holds).
func (a *App) maybeRunExchangePostBackup(run exchangeRun) {
	aware, truncate := a.exchangeSettings()
	if !aware && !truncate {
		return
	}
	installed, version := detectExchange()
	if !installed {
		writeWarnLog("[Exchange] app-aware tasks enabled but no Exchange installation detected - skipping")
		return
	}
	writeInfoLog(fmt.Sprintf("[Exchange] Running post-backup tasks for Exchange %s (health=%v, truncateLogs=%v)",
		version, aware, truncate))
	runExchangePostBackup(version, aware, truncate, run)
}
