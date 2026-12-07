package main

import (
	"controlplane/telemetry"
	"sync"
	"time"

	"controlplane"
)

// Run reporting: telling the control plane about a backup as it happens.
//
// Service-only, split out of controlplane_glue.go once the GUI stopped
// containing a backup engine (docs/V4-PIPELINE.md §3.1). A front end that
// cannot run a backup has nothing to report, and leaving this shared left the
// GUI build carrying a reporter, a pending-handoff slot and five helpers that
// nothing in that build could ever call.
//
// controlplane_glue.go keeps enrollment, the check-in loop, command handling
// and the policy gates, because the GUI still READS those.

// ---------------------------------------------------------------------------

// takeRunReporter is called from attachControlPlaneHooks at BackupOptions
// construction. A manual backup with no registered reporter gets an ad-hoc
// one so manual runs still show up in the portal.
func takeRunReporter(backupID, backupType string) *controlplane.RunReporter {
	if cpClient == nil {
		return nil
	}
	cpReportersMu.Lock()
	defer cpReportersMu.Unlock()
	if rep, ok := cpReporters[backupID]; ok && backupID != "" {
		delete(cpReporters, backupID)
		return rep
	}
	if cpPendingRep != nil {
		rep := cpPendingRep
		cpPendingRep = nil
		return rep
	}
	rep := cpClient.NewRun("Manual backup", backupType)
	rep.SetTrigger("manual")
	rep.Preparing()
	return rep
}

// attachControlPlaneHooks decorates a fully-built BackupOptions with phase
// and result reporting, and returns a FINALIZER the caller must invoke with
// the engine's error return:
//
//	finish, runUUID := attachControlPlaneHooks(&opts)
//	err := RunMachineBackup(opts)
//	finish(err)
//
// The run uuid is returned because the backup-key gate needs it: a key release
// is audited against the run that followed it, and a fetch that names no run is
// what a stolen agent token looks like. Empty when no control plane is
// configured, which is also when there is no key to fetch.
//
// It wraps (not replaces) OnResult and installs OnPhase, so every existing
// consumer keeps firing untouched.
//
// # WHY THE FINALIZER EXISTS
//
// The hooks below hang off opts.OnResult, which the DIRECTORY engine
// (backup_inline.go) emits at every exit. The MACHINE engine
// (machine_backup_windows.go, RunMachineBackup) never calls OnResult at all
// -- it reports through OnComplete and its error return instead. So a
// machine backup used to post "preparing" at registration and then NOTHING,
// ever: no success, no failure, no VSS abort. The portal showed every
// image backup stuck in "preparing" forever, "Last successful run: Never
// run", and a real VSS_E_UNEXPECTED failure was completely invisible
// server-side even though the client logged it plainly. On a fleet whose
// default_backup_mode is an image mode -- i.e. every job is type=machine --
// that meant the control plane never learned the outcome of ANY backup.
//
// Rather than thread OnResult through every exit path of a large
// Windows-only engine, the finalizer is a backstop: if the engine returned
// without OnResult having fired, report the outcome from the error return.
// That makes it impossible for ANY engine, present or future, to leave a
// run dangling in a non-terminal state -- the failure mode here was silence,
// and silence is exactly what a monitoring product must never produce.
func attachControlPlaneHooks(opts *BackupOptions) (func(error), string) {
	kind := "directory"
	if opts.BackupType == "vm" {
		kind = "machine"
	}
	rep := takeRunReporter(opts.BackupID, kind)
	if rep == nil {
		return func(error) {}, "" // control plane not configured
	}
	rep.SetPBSTarget(opts.BaseURL, opts.Datastore, opts.Namespace)

	// Live progress and the terminal measurement summary
	// (docs/V4-RUN-TELEMETRY.md). Fed from the engine's own stats, so both
	// engines report; the image engine adds stage timings and disk regions
	// through opts.Telemetry. The sender runs on its own goroutine at the
	// org's cadence (policy run_progress_seconds, 0 = off) and never makes
	// the backup wait.
	tel := telemetry.NewRun(nil)
	if opts.UploadLimitMbps > 0 {
		tel.UploadLimitBps = int64(opts.UploadLimitMbps * 1e6 / 8)
	}
	opts.Telemetry = tel
	tel.SetPhase(telemetry.PhaseConnecting)
	tel.Start()
	cadence := func() int {
		cpMu.Lock()
		ag := cpAgent
		cpMu.Unlock()
		if ag == nil {
			return 0
		}
		return ag.CurrentPolicy().RunProgressSeconds
	}
	stopProgress := rep.StartProgress(tel, cadence)
	prevStats := opts.OnStats
	opts.OnStats = func(st *BackupProgressStats) {
		if st != nil {
			total := int64(st.BytesTotal)
			if total <= 0 {
				total = -1
			}
			tel.SetProgress(int64(st.BytesDone), total)
			tel.SetUploaded(int64(st.BytesUploaded))
			tel.SetChunks(int64(st.NewChunks), int64(st.ReusedChunks), int64(st.FailedChunks))
		}
		if prevStats != nil {
			prevStats(st)
		}
	}
	endTelemetry := func() {
		stopProgress()
		tel.Stop()
	}
	// WARN/ERROR lines written while this run is the only one active carry its
	// run_uuid to the server (logqueue.go). Ended by the finalizer on every
	// path, including when the engine reported its own outcome.
	endLogCtx := beginRunLogContext(rep.RunUUID())

	var runningOnce sync.Once
	prevPhase := opts.OnPhase
	opts.OnPhase = func(phase string) {
		if phase == "running" {
			// First confirmation only: for VSS jobs this fires when the
			// shadow copy EXISTS (the product definition of "backing up");
			// multi-directory jobs confirm once per dir — report once.
			runningOnce.Do(func() {
				rep.Running()
				tel.SetPhase(telemetry.PhaseReading)
				rep.SendProgressNow(tel, cadence) // a phase change goes at once (§3.3)
			})
		}
		if prevPhase != nil {
			prevPhase(phase)
		}
	}

	prevMilestone := opts.OnMilestone
	opts.OnMilestone = func(checkpoint, level, message string) {
		rep.Event(checkpoint, level, message)
		if prevMilestone != nil {
			prevMilestone(checkpoint, level, message)
		}
	}

	// Guards the finalizer: set by the OnResult path below, read after the
	// engine returns. Both happen on the engine's goroutine (OnResult is
	// called synchronously by the engine, the finalizer immediately after
	// it returns), but the mutex keeps that safe if an engine ever reports
	// its result from a worker goroutine.
	var (
		reportedMu sync.Mutex
		reported   bool
	)
	markReported := func() {
		reportedMu.Lock()
		reported = true
		reportedMu.Unlock()
	}

	// VSS writers that failed during this run's snapshot (V4-BETA-FIXES §4,
	// CJ 2026-09-25): the volume data is there, application consistency is
	// not, and the run is Warning rather than Success.
	var (
		writerMu       sync.Mutex
		writerFailures []string
	)
	prevWriters := opts.OnVSSWriterFailures
	opts.OnVSSWriterFailures = func(names []string) {
		writerMu.Lock()
		for _, n := range names {
			if !containsString(writerFailures, n) {
				writerFailures = append(writerFailures, n)
			}
		}
		writerMu.Unlock()
		if prevWriters != nil {
			prevWriters(names)
		}
	}
	writerSummary := func() string {
		writerMu.Lock()
		defer writerMu.Unlock()
		if len(writerFailures) == 0 {
			return ""
		}
		return vssWriterSummary(writerFailures)
	}

	prevResult := opts.OnResult
	opts.OnResult = func(s *BackupStatus) {
		if s != nil {
			markReported()
			tail := s.Message
			kind, summary := decideRunReport(s, writerSummary())
			switch kind {
			case reportVSSFailed:
				rep.VSSFailed(summary)
			case reportFailed:
				rep.Failed(summary, tail)
			case reportWarning:
				endTelemetry()
				rep.Warning(opts.BackupType, s.BackupID, s.BackupTime, withTelemetry(totalsOf(s), tel), summary, tail)
			default:
				endTelemetry()
				rep.Success(opts.BackupType, s.BackupID, s.BackupTime,
					withTelemetry(totalsOf(s), tel), tail)
			}
		}
		if prevResult != nil {
			prevResult(s)
		}
	}

	return func(err error) {
		defer endLogCtx()
		defer endTelemetry()
		reportedMu.Lock()
		already := reported
		reportedMu.Unlock()
		if already {
			return // the engine reported its own outcome; nothing to add
		}
		switch kind, summary := decideFinalReport(err, writerSummary()); kind {
		case reportVSSFailed:
			rep.VSSFailed(summary)
			return
		case reportFailed:
			rep.Failed(summary, err.Error())
			return
		case reportWarning:
			endTelemetry()
			rep.Warning(opts.BackupType, opts.BackupID, time.Now().Unix(), withTelemetry(controlplane.RunTotals{}, tel), summary, "")
			return
		}
		// Succeeded, but this engine gave us no BackupStatus, so the PBS
		// snapshot coordinates and byte counts are not available here --
		// they are reported as zero/empty rather than guessed. Recording
		// the SUCCESS is still strictly better than leaving the run in
		// "preparing" forever, and closing that metadata gap is exactly
		// what end-to-end backup-job correlation is for.
		endTelemetry()
		rep.Success(opts.BackupType, opts.BackupID, time.Now().Unix(), withTelemetry(controlplane.RunTotals{}, tel), "")
	}, rep.RunUUID()
}

// totalsOf carries the engine's own measurements onto the wire. It exists so
// there is ONE place that maps BackupStatus to RunTotals: the previous code
// passed a literal 0 for bytes uploaded at both call sites, which is how
// backup_runs.bytes_uploaded read 0 on every successful run ever recorded
// (docs/V4-UX.md §0) -- a value nobody had measured, presented as one that
// had been.
func totalsOf(s *BackupStatus) controlplane.RunTotals {
	return controlplane.RunTotals{
		BytesTotal:    int64(s.TotalBytes),
		BytesUploaded: int64(s.BytesUploaded),
		ChunksNew:     int64(s.NewChunks),
		ChunksReused:  int64(s.ReusedChunks),
	}
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// withTelemetry attaches the run's terminal measurement summary: only to a
// run that produced a backup (success, warning). A failed run's speeds and
// regions describe a backup that does not exist.
func withTelemetry(t controlplane.RunTotals, tel *telemetry.Run) controlplane.RunTotals {
	t.Telemetry = tel.Report(time.Now())
	return t
}
