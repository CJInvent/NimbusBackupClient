package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"controlplane"
	"nimbusbackup/gui/api"
)

// runningJobs tracks currently executing jobs to prevent duplicates
var runningJobs = make(map[string]bool)
var runningJobsMutex sync.Mutex

// notStartedJobs are the jobs whose failure to start is already in the
// history. Guarded by runningJobsMutex; cleared when the job starts.
var notStartedJobs = make(map[string]bool)

// ScheduledJob is a local scheduled job. The type is the local API's
// (gui/api ScheduledJob): what scheduled_jobs.json stores is what GET /jobs
// returns.
type ScheduledJob = api.ScheduledJob

func getScheduledJobsPath() (string, error) {
	// Use ProgramData on Windows (shared between GUI and Service)
	var configDir string

	if programData := os.Getenv("ProgramData"); programData != "" {
		// Windows: C:\ProgramData\NimbusBackup
		configDir = filepath.Join(programData, "NimbusBackup")
	} else if systemDrive := os.Getenv("SystemDrive"); systemDrive != "" {
		// Windows fallback: if ProgramData not set, use C:\ProgramData hardcoded
		configDir = filepath.Join(systemDrive, "ProgramData", "NimbusBackup")
	} else {
		// Unix-like: use ~/.proxmox-backup-guardian
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		configDir = filepath.Join(homeDir, ".proxmox-backup-guardian")
	}

	// #nosec G703 -- ProgramData is a trusted Windows system environment variable, not user input
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return "", err
	}

	return filepath.Join(configDir, "scheduled_jobs.json"), nil
}

// jobsFileMu serializes every read-modify-write of scheduled_jobs.json: a job
// that finishes while another is edited must not write back the older list.
var jobsFileMu sync.Mutex

// modifyScheduledJobs is the only writer of scheduled_jobs.json. change gets
// the stored jobs and answers the list to store, or nil to store nothing.
//
// A list that cannot be read is never written back. The callers used to ignore
// the read error and save what they had, so one failed read (a scanner holding
// the file, a damaged file) erased every local job, and a machine with no jobs
// looks exactly like one nobody configured.
func (a *App) modifyScheduledJobs(change func(jobs []ScheduledJob) ([]ScheduledJob, error)) error {
	jobsFileMu.Lock()
	defer jobsFileMu.Unlock()
	jobs, err := a.GetScheduledJobs()
	if err != nil {
		return fmt.Errorf("the stored jobs cannot be read, so nothing was changed: %w", err)
	}
	next, err := change(jobs)
	if err != nil || next == nil {
		return err
	}
	jobsPath, err := getScheduledJobsPath()
	if err != nil {
		return fmt.Errorf("failed to get jobs path: %w", err)
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal jobs: %w", err)
	}
	if err := writeServiceOnlyFile(jobsPath, data); err != nil {
		return fmt.Errorf("failed to write jobs file: %w", err)
	}
	return nil
}

// SaveScheduledJob saves a new scheduled job
func (a *App) SaveScheduledJob(job ScheduledJob) error {
	writeInfoLog(fmt.Sprintf("SaveScheduledJob called for: %s", job.Name))
	job.Name = strings.TrimSpace(job.Name)
	err := a.modifyScheduledJobs(func(jobs []ScheduledJob) ([]ScheduledJob, error) {
		if err := validateLocalJob(job, jobs, managedJobNames()); err != nil {
			return nil, err
		}
		// The service names a new job; an id the caller sent is kept only
		// when no stored job has it.
		if job.ID == "" || jobIndex(jobs, job.ID) >= 0 {
			job.ID = fmt.Sprintf("%d", time.Now().UnixNano())
		}
		job.Enabled = true
		job.NextRun = nextRunFor(job, time.Now())
		return append(jobs, job), nil
	})
	if err == nil {
		writeInfoLog(fmt.Sprintf("Scheduled job saved: %s (next run: %s)", job.Name, job.NextRun))
	}
	return err
}

// GetScheduledJobs returns all scheduled jobs
func (a *App) GetScheduledJobs() ([]ScheduledJob, error) {
	jobsPath, err := getScheduledJobsPath()
	if err != nil {
		return []ScheduledJob{}, err
	}

	data, err := os.ReadFile(jobsPath)
	if err != nil {
		if os.IsNotExist(err) {
			return []ScheduledJob{}, nil // No jobs yet
		}
		return nil, err
	}
	hardenExistingFile(jobsPath)

	var jobs []ScheduledJob
	if err := json.Unmarshal(data, &jobs); err != nil {
		return nil, err
	}

	return jobs, nil
}

// ListScheduledJobs is GET /jobs: the local jobs, whole.
func (a *App) ListScheduledJobs() ([]ScheduledJob, error) {
	return a.GetScheduledJobs()
}

// UpdateScheduledJob updates an existing scheduled job
func (a *App) UpdateScheduledJob(job ScheduledJob) error {
	writeInfoLog(fmt.Sprintf("UpdateScheduledJob called for: %s", job.Name))
	job.Name = strings.TrimSpace(job.Name)
	err := a.modifyScheduledJobs(func(jobs []ScheduledJob) ([]ScheduledJob, error) {
		i := jobIndex(jobs, job.ID)
		if i < 0 {
			return nil, fmt.Errorf("%s :: %s", errJobNotFound, job.ID)
		}
		if err := validateLocalJob(job, jobs, managedJobNames()); err != nil {
			return nil, err
		}
		// Preserve what the service owns: enabled, and when it last ran.
		job.Enabled = jobs[i].Enabled
		job.LastRun = jobs[i].LastRun
		job.NextRun = nextRunFor(job, time.Now())
		jobs[i] = job
		return jobs, nil
	})
	if err == nil {
		writeInfoLog(fmt.Sprintf("Scheduled job updated: %s (next run: %s)", job.Name, job.NextRun))
	}
	return err
}

// DeleteScheduledJob removes a scheduled job by ID
func (a *App) DeleteScheduledJob(jobID string) error {
	writeInfoLog(fmt.Sprintf("DeleteScheduledJob called for ID: %s", jobID))
	return a.modifyScheduledJobs(func(jobs []ScheduledJob) ([]ScheduledJob, error) {
		kept := []ScheduledJob{}
		for _, job := range jobs {
			if job.ID != jobID {
				kept = append(kept, job)
			}
		}
		return kept, nil
	})
}

// setJobTimes records when a job ran and when it runs next. An empty lastRun
// leaves the recorded one alone. Unknown ids (managed jobs) change nothing.
func (a *App) setJobTimes(jobID, lastRun string, nextRun func(ScheduledJob) string) {
	err := a.modifyScheduledJobs(func(jobs []ScheduledJob) ([]ScheduledJob, error) {
		i := jobIndex(jobs, jobID)
		if i < 0 {
			return nil, nil
		}
		if lastRun != "" {
			jobs[i].LastRun = lastRun
		}
		jobs[i].NextRun = nextRun(jobs[i])
		return jobs, nil
	})
	if err != nil {
		writeWarnLog(fmt.Sprintf("Could not record the job's run times: %v", err))
	}
}

// jobIndex is the position of the job with this id, or -1.
func jobIndex(jobs []ScheduledJob, id string) int {
	for i, j := range jobs {
		if j.ID == id {
			return i
		}
	}
	return -1
}

// executeJob runs one job's backup. requestID is empty when the LOCAL
// scheduler decided (trigger schedule), and set for a control-plane
// run_backup: the portal's button (trigger portal), or a run the SERVER
// dispatched from a schedule (trigger schedule, docs/V4-DATAPATH-PROXY.md
// §11.3).
func (a *App) executeJob(job ScheduledJob, requestID string, trigger api.RunTrigger) {
	// An empty requestID means the LOCAL scheduler decided to run this —
	// nobody asked for it. A non-empty one came with a control-plane
	// run_backup command, which is managed work by definition and is never
	// gated: the org restricting a machine to managed jobs must not stop the
	// org from running one.
	// A MANAGED job is the org's own work, whoever started it locally, so
	// the unmanaged gate must not touch it. Without this check the gate
	// would key purely on "the local scheduler started it" and an org that
	// set restrict_unmanaged_backups would silently stop its OWN jobs on
	// every machine it restricted — turning a lockdown into an outage.
	if requestID == "" && !isManagedJobID(job.ID) && !UnmanagedBackupsPermitted() {
		writeInfoLog(fmt.Sprintf("Job %s not started: %v", job.Name, ErrUnmanagedBackupsDisabled))
		return
	}
	// The organization is suspended (F-22): the scheduler starts nothing,
	// managed or local. A run somebody asked for carries a request id and is
	// still attempted; PBS refuses it with the org's tokens disabled.
	if scheduledRunSuspended(requestID) {
		writeInfoLog(skippedForSuspension(job.Name))
		return
	}
	// The server refuses an agent on another release line (V4-CLIENT-RELEASES
	// §1.4); a scheduled run would be refused at the data path.
	if off, why := scheduledRunOffLine(requestID); off {
		writeInfoLog(fmt.Sprintf("Job %s not started: %s", job.Name, why))
		return
	}

	// Check if job is already running
	runningJobsMutex.Lock()
	if runningJobs[job.ID] {
		writeWarnLog(fmt.Sprintf("Job %s is already running, skipping", job.Name))
		runningJobsMutex.Unlock()
		return
	}
	runningJobs[job.ID] = true
	runningJobsMutex.Unlock()

	// Ensure we mark as not running when done
	defer func() {
		runningJobsMutex.Lock()
		delete(runningJobs, job.ID)
		runningJobsMutex.Unlock()
	}()

	// PROXY MODE (docs/V4-DATAPATH-PROXY.md §13.4-13.5). Managed jobs are
	// the server's to dispatch, so the local schedule never fires one; a
	// local job asks the server first, because its grant is the only way
	// this machine reaches PBS. Refused means not run (the server audits
	// the refusal).
	if requestID == "" && datapathProxy() {
		if isManagedJobID(job.ID) {
			writeInfoLog(fmt.Sprintf("Job %s not started here: the control server dispatches managed jobs in data path mode", job.Name))
			return
		}
		rid, err := requestLocalRun(job.Name, directorySources(job.BackupType, job.BackupDirs))
		if err != nil {
			a.jobDidNotStart(job, err)
			return
		}
		requestID = rid
	}

	runningJobsMutex.Lock()
	delete(notStartedJobs, job.ID)
	runningJobsMutex.Unlock()
	writeInfoLog(fmt.Sprintf("Executing scheduled job: %s", job.Name))

	// Default to "fastest" if compression not set in job
	compression := job.Compression
	if compression == "" {
		compression = "fastest"
	}

	// Control plane: open a run under the job's DISPLAY name (must match the
	// inventory name so a success clears the server's missed-backup latch).
	handoff := announceRun(job.ID, job.Name, job.BackupID, job.BackupType, requestID, trigger)

	err := a.runBackupPipeline(backupRequest{
		BackupType:  job.BackupType,
		BackupDirs:  job.BackupDirs,
		DiskTargets: job.DiskTargets, // persistent targets for machine backups; empty for directory backups
		ExcludeList: job.ExcludeList,
		BackupID:    job.BackupID,
		UseVSS:      job.UseVSS,
		Compression: compression,
		Handoff:     handoff,
	})

	// The service pipeline records the single authoritative history entry.
	// A scheduler must never add a second "success" to an asynchronous call.
	if err != nil {
		writeErrorLog(fmt.Sprintf("Scheduled job error: %v", err))
	}

	a.setJobTimes(job.ID, time.Now().Format(time.RFC3339), func(j ScheduledJob) string {
		return nextRunFor(j, time.Now())
	})
}

// startRetryAfter is how long a scheduled job waits after the control server
// could not be asked.
const startRetryAfter = 5 * time.Minute

// jobDidNotStart records a scheduled run that was due and did not start. It
// shows in the machine's history as the failure it is. A server that answered
// "no" is asked again at the next occurrence; one that could not be reached is
// asked again shortly, so a short outage at 02:00 does not cost the night.
func (a *App) jobDidNotStart(job ScheduledJob, cause error) {
	writeWarnLog(fmt.Sprintf("Job %s not started: %v", job.Name, cause))
	var refused *controlplane.RefusedError
	answered := errors.As(cause, &refused)
	next := func(j ScheduledJob) string {
		at := nextRunFor(j, time.Now())
		retry := time.Now().Add(startRetryAfter)
		if t, err := time.Parse(time.RFC3339, at); !answered && (err != nil || t.After(retry)) {
			return retry.Format(time.RFC3339)
		}
		return at
	}
	a.setJobTimes(job.ID, "", next)
	runningJobsMutex.Lock()
	recorded := notStartedJobs[job.ID]
	notStartedJobs[job.ID] = true
	runningJobsMutex.Unlock()
	if recorded {
		return // one entry until it does start, not one for every retry
	}
	if reg := currentRunRegistry(); reg != nil {
		reg.CompleteNotStarted(api.TriggerSchedule, job.ID, job.Name, normalizeRunKind(job.BackupType), handshakeError(cause).Error())
	}
}
