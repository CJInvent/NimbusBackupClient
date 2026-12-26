package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"security"
)

// THE backup pipeline. One copy, and it is not in the console.
//
// CJ's decision (2026-08-05) is that the console links no backup engine at
// all — absent rather than gated — so that a modified front end has nothing
// to call, and the escape hatch for a machine with no control plane is a
// SERVICE-side toggle instead. That was a build tag until V4-CONSOLE C3; it is
// a module boundary now (console/ cannot import this package, and its
// dependency allowlist fails the build if it ever could).
//
// Step 3 of docs/V4-PIPELINE.md. Until this file there were two: the GUI
// build's startBackupDirect (main.go) and the service build's StartBackup
// (app_service_stubs.go), each about 150 lines of option assembly, written
// from the same starting point and drifted since. The service build is the one
// that runs on every managed machine; these are the checks it was MISSING, all
// present in the GUI copy:
//
//   - security.ValidateBackupID on the id that becomes a PBS snapshot path
//   - security.ValidatePath on every directory handed to the engine
//   - pbsCfg.Validate(), so a half-configured PBS target fails here with a
//     reason rather than somewhere inside the upload
//   - the empty-target checks (errDirRequired / errDiskRequired)
//   - the isAdmin() check before raw \\.\PhysicalDriveN access
//
// And one the GUI copy was missing: split settings were read from a.config
// rather than from the resolved pbsCfg, so a multi-PBS-only configuration —
// exactly the one audit M-01/M-04 was raised about — silently ignored the
// per-server split settings (since removed with the split feature itself,
// docs/V4-GUI-AUDIT.md S1).
//
// Neither list was a decision. They are what two copies of one function look
// like after a year of fixes landing in whichever copy the bug was reported
// against. That is the argument for this file existing, and the reason "no
// dead-end code" was worth stating as a requirement.
//
// THERE ARE NO WAILS EVENTS HERE. An earlier version of this file emitted
// backup:progress / backup:stats / backup:complete / backup:result through a
// build-tagged seam that was real in the GUI build and a no-op in the service
// build. Once this file itself became service-only, that seam was a no-op on
// every path it could take, and the events were emitted nowhere at all — dead
// code with a convincing shape. Progress reaches the front end the way it
// reaches every other observer: it polls /runs/active (docs/V4-PIPELINE.md
// §3.5). One observation path, which is the property the whole rewire is for.
//
// OWNS: turning a backup request into a completed run.
// DOES NOT OWN: deciding a backup should happen (scheduler, API, portal),
// whether it is allowed (policy), or how it is reported (controlplane_glue.go,
// runs_glue.go).

// backupRequest is one request to back something up, however it arrived.
type backupRequest struct {
	BackupType  string // "directory" | "machine"
	BackupDirs  []string
	DiskTargets []string
	ExcludeList []string
	BackupID    string
	UseVSS      bool
	Compression string
	// Handoff is this run's reporter, registry entry and grant, opened when
	// somebody decided to run it (announceRun).
	Handoff runHandoff
}

// resolvedBackup is a request after normalization and validation: everything
// the option assembly needs, with nothing left to decide.
type resolvedBackup struct {
	// backupID is the job's own id; in data path mode it is NOT what PBS
	// sees.
	backupID string
	// Data path mode only: the ids the server assigned in the grant, which
	// replace backupID on the wire (docs/V4-PBS-OPACITY.md §9.1 on the
	// server). pbsMachineID for an image backup, pbsSourceIDs (directory ->
	// id) for a directory backup.
	pbsMachineID    string
	pbsSourceIDs    map[string]string
	compression     string
	pbsBackupType   string // "host" | "vm"
	sourceValidator func(uintptr, string) error
	targetDirs      []string
	pbs             *Config
}

// resolveBackupRequest normalizes and validates one request.
//
// Separate from execution so the request is fully resolved before any hook is
// attached or any engine is entered. Rejected requests still finalize any
// announced run so validation cannot leave the portal stuck in preparing.
func (a *App) resolveBackupRequest(req backupRequest) (*resolvedBackup, error) {
	if a.config == nil {
		return nil, errors.New("configuration not loaded")
	}

	out := &resolvedBackup{
		backupID:      req.BackupID,
		compression:   req.Compression,
		pbsBackupType: "host",
	}
	if out.backupID == "" {
		// os.Hostname: the backup id is this machine's name.
		out.backupID, _ = os.Hostname()
		writeInfoLog(fmt.Sprintf("[Backup ID] Empty backup-id, using hostname: %s", out.backupID))
	}
	if out.compression == "" {
		out.compression = "fastest"
		writeInfoLog("[Compression] Using default: fastest")
	}

	// Before this file, none of the validation below ran in the service
	// process. The backup id becomes part of a PBS snapshot path, so
	// validating it only in the build that does NOT run on managed machines
	// is the wrong way round.
	if err := security.ValidateBackupID(out.backupID); err != nil {
		return nil, fmt.Errorf("invalid backup ID: %w", err)
	}
	for _, dir := range req.BackupDirs {
		if err := security.ValidatePath(dir); err != nil {
			return nil, fmt.Errorf("invalid path '%s': %w", dir, err)
		}
	}

	// Resolve the EFFECTIVE PBS config: a multi-PBS-only config leaves the
	// legacy BaseURL/AuthID/Secret/Datastore fields empty, and building
	// options from those directly yielded "PBS connection parameters
	// required" in service mode (audit M-01/M-04, reported in production).
	//
	// PROXY MODE: the target is the grant this run was authorized with
	// (docs/V4-DATAPATH-PROXY.md §13.3). No grant, no run: this machine
	// holds no PBS credential to fall back on, by design.
	if datapathProxy() {
		g := req.Handoff.grant
		if g == nil {
			return nil, errNoGrant
		}
		t, err := grantTarget(g)
		if err != nil {
			return nil, err
		}
		out.pbs = t
		// The ids come from the grant and only from it. A directory the
		// server named no id for is not backed up -- the whole run is
		// refused before anything is read, and the reason names it.
		switch req.BackupType {
		case "machine":
			if out.pbsMachineID, err = g.MachineBackupID(); err != nil {
				return nil, err
			}
		case "directory":
			if out.pbsSourceIDs, err = g.SourceBackupIDs(req.BackupDirs); err != nil {
				return nil, err
			}
		}
	} else {
		a.config.openSecrets()
		out.pbs = a.config.EffectivePBS()
	}
	if err := out.pbs.Validate(); err != nil {
		return nil, err
	}

	switch req.BackupType {
	case "directory":
		if len(req.BackupDirs) == 0 {
			return nil, errors.New(errDirRequired)
		}
		out.targetDirs = req.BackupDirs
	case "machine":
		// Raw access to \\.\PhysicalDriveN, and the VSS snapshot of its
		// mounted partitions, always requires elevation. Failing here with a
		// clear message beats an opaque CreateFile "access denied" partway
		// through. In the service this is always true (LocalSystem), so the
		// check costs nothing there and is the only protection in the GUI.
		if !isAdmin() {
			return nil, errors.New(errAdminRequired)
		}
		// Resolve only operator-approved persistent identities. Letters and
		// PhysicalDrive numbers cannot authorize an image target.
		resolved, err := a.storageBackupTargets(req.DiskTargets)
		if err != nil {
			return nil, err
		}
		out.targetDirs = resolved
		out.sourceValidator, err = a.storageSourceValidator()
		if err != nil {
			return nil, err
		}
		// Directory backups are stored as host snapshots; full-volume
		// backups as vm snapshots holding drive-*.img.fidx, matching the
		// upstream machinebackup layout the nbd restore tool expects.
		out.pbsBackupType = "vm"
	default:
		return nil, fmt.Errorf("unknown backup type %q", req.BackupType)
	}

	return out, nil
}

// runBackupPipeline validates, assembles, executes and finalizes one backup.
// It blocks until the engine returns; callers that need it asynchronous wrap
// it themselves, as the API server already does.
func (a *App) runBackupPipeline(req backupRequest) (resultErr error) {
	r, err := a.resolveBackupRequest(req)
	if err != nil {
		// Scheduler/portal callers may already have announced this run.
		// Consume that handoff even when validation never reaches the engine.
		kind := "host"
		if req.BackupType == "machine" {
			kind = "vm"
		}
		rejected := BackupOptions{BackupID: req.BackupID, BackupType: kind, BackupDirs: req.BackupDirs,
			RequestedDisks: req.DiskTargets, ExcludeList: req.ExcludeList, UseVSS: req.UseVSS}
		cpFinish, rejectedUUID := attachControlPlaneHooks(&rejected, req.Handoff.reporter)
		runFinish := attachRunRegistry(&rejected, rejectedUUID, req.Handoff.localID)
		cpFinish(err)
		runFinish(err)
		return err
	}
	backupID, compression, targetDirs, pbsCfg := r.backupID, r.compression, r.targetDirs, r.pbs

	writeInfoLog(fmt.Sprintf("[Pipeline] StartBackup: type=%s, id=%s, vss=%v, compression=%s, dir_count=%d",
		req.BackupType, security.SanitizeForLog(backupID), req.UseVSS, compression, len(req.BackupDirs)))

	// --- Assemble --------------------------------------------------------

	var lastRelayedMsg string
	// The organization's upload cap once a policy has arrived, else this
	// computer's own (effectiveBackupSettings).
	uploadMbps, _, _ := a.effectiveBackupSettings()
	opts := BackupOptions{
		ValidateSource:  r.sourceValidator,
		BaseURL:         pbsCfg.BaseURL,
		AuthID:          pbsCfg.AuthID,
		Secret:          pbsCfg.Secret,
		Datastore:       pbsCfg.Datastore,
		Namespace:       pbsCfg.Namespace,
		CertFingerprint: pbsCfg.CertFingerprint,
		DataPath:        pbsCfg.DataPath,
		BackupDirs:      targetDirs,
		BackupID:        backupID,
		BackupType:      r.pbsBackupType,
		UseVSS:          req.UseVSS,
		Compression:     compression,
		ExcludeList:     req.ExcludeList,
		UploadLimitMbps: uploadMbps,

		OnProgress: func(percent float64, message string) {
			// Engines report a 0..1 fraction; callbacks and the GUI use
			// 0-100. The engine already logs its own progress, so this
			// relay logs only phase transitions — a line per chunk rewrote
			// megabytes of log on a 931 GB disk (~240k chunks).
			pct := percent * 100
			if message != "" && message != lastRelayedMsg {
				lastRelayedMsg = message
				writeInfoLog(fmt.Sprintf("Pipeline relay: %q delivered at %.1f%%", message, pct))
			}
		},

		OnComplete: func(success bool, message string) {
			writeInfoLog(fmt.Sprintf("[Backup Complete] success=%v - %s", success, message))
			if success && req.BackupType == "directory" {
				a.config.LastBackupDirs = req.BackupDirs
				if err := a.config.Save(); err != nil {
					writeErrorLog(fmt.Sprintf("Failed to save last backup dirs: %v", err))
				}
			}
		},
	}

	// --- Report ----------------------------------------------------------
	//
	// Both finalizers MUST be called with the engine's error.
	// RunMachineBackup never emits OnResult, so without them an image backup
	// is never reported as finished at all — to the portal or to the local
	// status panel.
	opts.RequestedDisks = req.DiskTargets
	// What the Exchange step needs to know about this run, collected from the
	// engine's own callbacks before the reporters wrap them.
	held := exchangeRun{Machine: req.BackupType == "machine", VSS: req.UseVSS, Dirs: req.BackupDirs, Excludes: req.ExcludeList}
	if held.Machine {
		held.Disks = targetDirs
	}
	opts.OnResult = func(s *BackupStatus) { held.Outcome = s.Outcome }
	opts.OnVSSWriterFailures = func(writers []string) { held.WriterFailures = append(held.WriterFailures, writers...) }
	cpFinish, runUUID := attachControlPlaneHooks(&opts, req.Handoff.reporter)
	runFinish := attachRunRegistry(&opts, runUUID, req.Handoff.localID)
	// AFTER the hooks: both records carry the job's own id. What PBS sees is
	// the server's (data path mode).
	if r.pbsMachineID != "" {
		opts.BackupID = r.pbsMachineID
	}
	if r.pbsSourceIDs != nil {
		opts.SourceIDs = r.pbsSourceIDs
	}

	// --- Gate ------------------------------------------------------------
	//
	// THE VERIFICATION GATE (V4-SPEC §11). Between reporting and execution,
	// and this is the only place it runs.
	//
	// AFTER the reporters are attached, so a refusal is a reported FAILED run
	// rather than a backup that quietly never happened — a machine that stops
	// backing up must be visible in the portal, and the whole reason the gate
	// exists is that silence and success look identical from a dashboard.
	// BEFORE the engine, because refusing after data has been uploaded refuses
	// nothing.
	//
	// The run uuid is passed to the server on a key fetch so the release audit
	// has a run to match this release against.
	key, escrow, keyErr := a.resolveBackupKeyForRun(runUUID)
	if keyErr != nil {
		writeBackupLog(fmt.Sprintf("[Pipeline] REFUSING to start: %v", keyErr))
		cpFinish(keyErr)
		runFinish(keyErr)
		return keyErr
	}
	opts.BackupKey, opts.EscrowBlob = key, escrow

	// --- Execute ---------------------------------------------------------

	ctx, cancel := context.WithCancel(context.Background())
	opts.Ctx = ctx
	forget := trackBackupCancel(req.Handoff.localID, cancel)
	defer func() {
		forget()
		cancel()
	}()

	if req.BackupType == "machine" {
		writeInfoLog("[Pipeline] Executing full-volume backup via RunMachineBackup")
		err = RunMachineBackup(opts)
	} else {
		writeInfoLog("[Pipeline] Executing backup via RunBackupInline")
		err = RunBackupInline(opts)
	}

	// PBS REFUSED THE CREDENTIAL (V4-BETA-FIXES §1.1). Its own failure class:
	// record it (the next check-in reports it), say so once, and ask the
	// control server for the credential it currently names. The run still
	// fails -- it is not retried in place, because its completion has
	// already been reported and the first report wins -- but it fails with a
	// sentence an operator can act on, and the next run uses whatever the
	// fetch brought.
	if isPBSCredentialRefused(err) && !datapathProxy() {
		cpMu.Lock()
		client := cpClient
		cpMu.Unlock()
		var fetch pbsCredentialFetcher
		if client != nil {
			fetch = withAgentKeyFetcher(client)
		}
		err = pbsRefusalRunError(err, a.notePBSCredentialRefused(fetch))
	}

	cpFinish(err)
	runFinish(err)
	// After the result is out: these commands can take minutes, and a finished
	// backup must not look like one still running.
	if err == nil {
		a.maybeRunExchangePostBackup(held)
	}
	return err
}
