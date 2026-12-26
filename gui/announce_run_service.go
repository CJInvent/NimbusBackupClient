package main

import (
	"strconv"
	"strings"

	"controlplane"
	"nimbusbackup/gui/api"
)

// runHandoff is what the site that DECIDES to run a backup gives the pipeline
// that runs it: the run's own reporter, its entry in the local run registry,
// and the data-path grant it was authorized with.
//
// It travels with the request, as a value. It used to be left in shared maps
// keyed by backup id, with one pending slot for a job that has none. Managed
// jobs never have one, so two of them due in the same minute swapped
// reporters: the job that failed was recorded as a success, and that false
// success cleared its missed-backup alert.
type runHandoff struct {
	reporter *controlplane.RunReporter // nil on a machine with no control server
	localID  string                    // the run in the local registry; "" when there is none
	grant    *controlplane.Grant       // data path mode only
}

// announceRun opens both records of a run about to start in this process: the
// control plane's run reporter, and the registry the status panel reads.
//
// Both are opened at the instant something decides to run, not when the first
// chunk uploads. On a large volume that gap is minutes, and a panel blank
// through it is the bug docs/V4-PIPELINE.md §2 exists to close. They are
// opened together so they cannot disagree about what started the run.
func announceRun(jobID, jobName, backupID, backupType, requestID string, trigger api.RunTrigger) runHandoff {
	h := runHandoff{
		reporter: newRunReporter(jobName, backupType, requestID, trigger, managedJobServerID(jobID)),
		grant:    takeRequestGrant(requestID),
	}
	if reg := currentRunRegistry(); reg != nil {
		h.localID = reg.Begin(trigger, jobID, jobName, backupID, normalizeRunKind(backupType))
	}
	return h
}

// newRunReporter opens the control plane's record of a run, or answers nil
// when this machine has no control server.
func newRunReporter(jobName, backupType, requestID string, trigger api.RunTrigger, serverJobID int64) *controlplane.RunReporter {
	if cpClient == nil {
		return nil
	}
	rep := cpClient.NewRun(jobName, backupType)
	// All before Preparing(), so even the FIRST report carries them: a run
	// that never reaches a terminal state must still be able to say what
	// started it and which job it belongs to. Those are the runs an operator
	// most needs to identify.
	if requestID != "" {
		rep.SetRequestID(requestID)
	}
	rep.SetTrigger(string(trigger))
	if serverJobID > 0 {
		rep.SetJobID(serverJobID)
	}
	rep.Preparing()
	return rep
}

// managedJobServerID returns the SERVER's backup_jobs.id behind a managed
// job's local id, or 0 when the id does not name a managed job.
//
// managedJobIDPrefix stays the single owner of the literal, which is what
// keeps the two halves of the encoding in step. A run reports this number
// so its history attaches to the job rather than to the job's NAME -- see
// docs/V4-RUN-AUDIT.md section 1.2.
func managedJobServerID(id string) int64 {
	if !isManagedJobID(id) {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimPrefix(id, managedJobIDPrefix), 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}
