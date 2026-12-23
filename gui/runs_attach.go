package main

import (
	"controlplane/telemetry"
	"slices"
	"sync"
	"time"

	"nimbusbackup/gui/api"
)

// Wiring the engine's hooks into the run registry. Service-only: only the
// service links a backup engine (docs/V4-PIPELINE.md §3.1), so only the
// service has hooks to attach.
//
// Registering a run lives in runs_glue.go, beside the scheduler and the
// control-plane run_backup command that open runs.

// attachRunRegistry wires the engine's hooks into the registry and returns a
// finalizer to call once the engine returns.
//
// runID is the run that was opened when somebody decided to back up
// (announceRun, or the API server when the console posted /backup). A run
// nobody announced gets a fresh entry, labeled TriggerService rather than
// silently called manual.
func attachRunRegistry(opts *BackupOptions, runUUID, runID string) func(error) {
	reg := currentRunRegistry()
	if reg == nil {
		return func(error) {} // service not yet wired
	}

	if runID != "" {
		// The pipeline substitutes the hostname for an empty backup id, so
		// the announced run learns the resolved one here.
		reg.SetBackupID(runID, opts.BackupID)
	} else {
		runID = reg.Begin(api.TriggerService, "", "", opts.BackupID, normalizeRunKind(opts.BackupType))
	}

	// What the run was asked to back up: the console's history loads a
	// finished run back into the backup form from it.
	reg.SetRequest(runID, opts.BackupDirs, opts.RequestedDisks, opts.ExcludeList, opts.UseVSS)
	if runUUID != "" {
		reg.SetRunUUID(runID, runUUID)
	}

	prevPhase := opts.OnPhase
	opts.OnPhase = func(phase string) {
		switch phase {
		case "running":
			reg.SetState(runID, api.RunRunning)
		case "finalizing":
			reg.SetState(runID, api.RunFinalizing)
		}
		if prevPhase != nil {
			prevPhase(phase)
		}
	}

	prevProgress := opts.OnProgress
	opts.OnProgress = func(percent float64, message string) {
		// The engine reports 0-1 here; the registry and every wire format
		// downstream use 0-100. Getting this backwards would peg every
		// backup at 1% until the very end.
		reg.Progress(runID, percent*100, message)
		if prevProgress != nil {
			prevProgress(percent, message)
		}
	}

	// One sampler per run whether or not a control plane is configured: the
	// control-plane hooks create it when they run (they attach first), and a
	// standalone run gets its own here. The GUI's speed and ETA are the
	// sampler's, never a second computation.
	tel := opts.Telemetry
	ownTel := tel == nil
	if ownTel {
		tel = telemetry.NewRun(nil)
		opts.Telemetry = tel
		tel.Start()
	}

	prevStats := opts.OnStats
	opts.OnStats = func(stats *BackupProgressStats) {
		if stats != nil {
			if ownTel {
				total := int64(stats.BytesTotal)
				if total <= 0 {
					total = -1
				}
				tel.SetProgress(int64(stats.BytesDone), total)
				tel.SetUploaded(int64(stats.BytesUploaded))
			}
			p := tel.Peek(time.Now())
			reg.Live(runID, p.ReadBps, p.UploadBps, p.EtaSeconds)
			reg.Stats(runID, stats.BytesDone, stats.BytesTotal, stats.NewChunks, stats.ReusedChunks)
			if stats.CurrentDir != "" {
				reg.SetCurrentDir(runID, stats.CurrentDir)
			}
		}
		if prevStats != nil {
			prevStats(stats)
		}
	}

	// VSS writers that failed: the same fact, and the same verdict, as the
	// control server gets (attachControlPlaneHooks).
	var writersMu sync.Mutex
	var writers []string
	prevWriters := opts.OnVSSWriterFailures
	opts.OnVSSWriterFailures = func(names []string) {
		writersMu.Lock()
		for _, n := range names {
			if !slices.Contains(writers, n) {
				writers = append(writers, n)
			}
		}
		writersMu.Unlock()
		if prevWriters != nil {
			prevWriters(names)
		}
	}
	writerSummary := func() string {
		writersMu.Lock()
		defer writersMu.Unlock()
		if len(writers) == 0 {
			return ""
		}
		return vssWriterSummary(writers)
	}

	prevResult := opts.OnResult
	opts.OnResult = func(s *BackupStatus) {
		if s != nil {
			switch kind, summary := decideRunReport(s, writerSummary()); kind {
			case reportSuccess:
				reg.Complete(runID, true, s.Message)
			case reportWarning:
				reg.CompleteWarning(runID, summary)
			default:
				reg.Complete(runID, false, s.Message)
			}
		}
		if prevResult != nil {
			prevResult(s)
		}
	}

	// Complete is idempotent and first-writer-wins, so this finalizer is a
	// safety net rather than a second writer. It has to exist:
	// RunMachineBackup never emits OnResult, so for whole-machine backups
	// this is the ONLY thing that ever moves the run out of "running" — and
	// a status panel showing a backup still going hours after it finished is
	// the same class of wrong as not showing it at all.
	return func(err error) {
		if ownTel {
			tel.Stop()
		}
		if err != nil {
			reg.Complete(runID, false, err.Error())
			return
		}
		if w := writerSummary(); w != "" {
			reg.CompleteWarning(runID, w)
			return
		}
		reg.Complete(runID, true, "Backup completed successfully")
	}
}
