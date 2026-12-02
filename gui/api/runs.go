package api

import (
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// RunRegistry — the service's single record of what has run, what is running,
// and how far along it is.
//
// WHY THIS EXISTS: the GUI could not see a scheduled backup (docs/V4-PIPELINE.md
// §2). Four independent reasons, and the one this type addresses is the root:
// there was no store of runs at all. There was a map keyed by job ID whose only
// writer was handleBackup, so the only run observable through the local API was
// one the GUI itself had just started over HTTP. A backup begun by the
// scheduler, or by a portal command, existed nowhere the API could see it.
//
// The rule this type exists to enforce: **every backup the service executes is
// registered here, whatever started it, and every observer reads from here.**
// The Start button stops being special. That is not a tidiness preference — it
// is the only way to guarantee a scheduled run displays identically to a manual
// one, because there is one code path rather than two that must be kept in step.
//
// OWNS: run identity, live progress, terminal outcome, retention.
// DOES NOT OWN: executing a backup (the engine), deciding whether a backup may
// run (policy), or the per-snapshot status sidecar (BackupStatus, written by the
// engine's OnResult hook).
//
// CONCURRENCY: the engine's progress callbacks fire from upload worker
// goroutines while HTTP handlers read. Every accessor returns a COPY of the Run
// struct — handing out the pointer would let a handler serialize a struct whose
// fields are being written under no lock the caller holds. That is a data race
// that -race would catch in CI and a user would experience as a garbled number.
type RunRegistry struct {
	mu    sync.RWMutex
	runs  map[string]*Run
	order []string // insertion order; newest last

	// now is injectable so retention and duration are testable without
	// sleeping. Production always uses time.Now.
	now func() time.Time

	retain  time.Duration
	maxRuns int
	idSeq   atomic.Uint64

	// store, when installed by Persist, makes history survive a service
	// restart (runs_store.go). Nil means memory only, which is what a test
	// registry is.
	store *runStore
}

// RunState is where a run is in its life. A run is observable from the moment
// it is created, which matters: the gap between "the scheduler decided to run"
// and "the first chunk uploads" can be minutes on a large volume, and a status
// panel showing nothing during it is the bug all over again.
type RunState string

const (
	RunPreparing  RunState = "preparing"
	RunRunning    RunState = "running"
	RunFinalizing RunState = "finalizing"
	RunDone       RunState = "done"
)

// RunTrigger records what started a run. Reported, never acted on — it exists
// so an administrator looking at a status panel can tell a scheduled run from
// somebody pressing the button, which is the first question asked when a
// backup appears at an unexpected hour.
type RunTrigger string

const (
	TriggerManual   RunTrigger = "manual"
	TriggerSchedule RunTrigger = "schedule"
	TriggerPortal   RunTrigger = "portal"
	// TriggerService is what a run gets when it was executed by the service
	// but the caller did not say what started it. Honest placeholder: better
	// than labelling a scheduled run "manual" because manual is the default.
	TriggerService RunTrigger = "service"
)

// Run is one backup execution, live or finished.
type Run struct {
	RunID      string     `json:"run_id"`
	JobID      string     `json:"job_id,omitempty"` // scheduled job, empty for ad-hoc
	JobName    string     `json:"job_name,omitempty"`
	Trigger    RunTrigger `json:"trigger"`
	BackupID   string     `json:"backup_id,omitempty"`
	BackupType string     `json:"backup_type,omitempty"` // "directory" | "machine"

	State     RunState  `json:"state"`
	StartedAt time.Time `json:"started_at"`
	EndedAt   time.Time `json:"ended_at,omitempty"`

	Percent    float64 `json:"percent"` // 0-100
	Message    string  `json:"message,omitempty"`
	CurrentDir string  `json:"current_dir,omitempty"`

	BytesDone    uint64 `json:"bytes_done"`
	BytesTotal   uint64 `json:"bytes_total"` // 0 until the size scan finishes
	NewChunks    uint64 `json:"new_chunks"`
	ReusedChunks uint64 `json:"reused_chunks"`
	FailedChunks uint64 `json:"failed_chunks"`

	// The run's measured rates and estimate, from the same sampler the
	// control plane receives (docs/V4-RUN-TELEMETRY.md §6.1 item 8), so the
	// machine and the portal cannot disagree. Nil until measured; a nil ETA
	// means not yet estimable (the console shows none rather than a guess).
	ReadBps    *int64 `json:"read_bps,omitempty"`
	UploadBps  *int64 `json:"upload_bps,omitempty"`
	EtaSeconds *int64 `json:"eta_seconds,omitempty"`

	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`

	// BackupDirs and UseVSS are what the run was asked to back up, recorded
	// when the engine's options are built (SetRequest), so the console's
	// history can load a finished run back into the backup form. For a
	// machine backup BackupDirs holds the resolved disk targets.
	BackupDirs []string `json:"backup_dirs,omitempty"`
	UseVSS     bool     `json:"use_vss,omitempty"`
	// DiskTargets and ExcludeList complete the request: a disk backup's
	// targets as the job named them ("boot", "device:..."; BackupDirs holds
	// the resolved paths), and a folder backup's exclusions. With them the
	// console's "Run again" sends the same request (GUI audit 3.8, S11).
	DiskTargets []string `json:"disk_targets,omitempty"`
	ExcludeList []string `json:"exclude_list,omitempty"`

	// RunUUID is the id the management server knows this run by, the "Run
	// ID" the portal shows, so a person and their provider name the same
	// run (V4-RUN-AUDIT; GUI audit 3.8). Empty on a standalone machine,
	// whose Run ID is RunID.
	RunUUID string `json:"run_uuid,omitempty"`
}

// Running reports whether this run is still in flight.
func (r Run) Running() bool { return r.State != RunDone }

// DurationSec is elapsed time for a live run, total time for a finished one.
func (r Run) DurationSec(now time.Time) float64 {
	end := r.EndedAt
	if end.IsZero() {
		end = now
	}
	return end.Sub(r.StartedAt).Seconds()
}

const (
	// defaultRetain is how long a finished run is kept, in memory and in the
	// history file. Thirty days: the history the console's table shows once
	// job_history.json is gone (docs/V4-CONSOLE.md §4.2), and more than the
	// seven-day panel needs.
	defaultRetain = 30 * 24 * time.Hour
	// defaultMaxRuns bounds memory and the file for a machine backing up every
	// 15 minutes: 96/day * 30 days = 2,880.
	defaultMaxRuns = 3000
)

// NewRunRegistry returns an empty registry with production retention.
func NewRunRegistry() *RunRegistry {
	return &RunRegistry{
		runs:    make(map[string]*Run),
		now:     time.Now,
		retain:  defaultRetain,
		maxRuns: defaultMaxRuns,
	}
}

// Begin registers a new run and returns its id. Called at the single point in
// the service where a backup starts, whatever started it.
//
// The history file is written once the run exists, so a run that dies with the
// service is still in it at the next start, where it is closed as interrupted
// (runs_store.go).
func (r *RunRegistry) Begin(trigger RunTrigger, jobID, jobName, backupID, backupType string) string {
	id := r.begin(trigger, jobID, jobName, backupID, backupType)
	r.persist()
	return id
}

func (r *RunRegistry) begin(trigger RunTrigger, jobID, jobName, backupID, backupType string) string {
	if trigger == "" {
		trigger = TriggerService
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	start := r.now()
	id := r.mintID(start)
	r.runs[id] = &Run{
		RunID:      id,
		JobID:      jobID,
		JobName:    jobName,
		Trigger:    trigger,
		BackupID:   backupID,
		BackupType: backupType,
		State:      RunPreparing,
		StartedAt:  start,
		Message:    "Starting backup...",
	}
	r.order = append(r.order, id)
	r.pruneLocked()
	return id
}

// mintID builds a collision-free id. Caller holds the lock.
//
// The seconds stamp alone is not enough: Windows' coarse clock makes two runs
// beginning in the same second entirely ordinary, and the old job-ID scheme hit
// exactly that, which is why it carried a counter too.
//
// The counter restarts with the process, and runs from before the restart are
// loaded from the history file, so a run begun in the same second as one
// loaded would mint a taken id. Skipping taken ids keeps the guarantee.
func (r *RunRegistry) mintID(t time.Time) string {
	for {
		n := r.idSeq.Add(1)
		id := "run-" + strconv.FormatInt(t.Unix(), 10) + "-" + strconv.FormatUint(n, 10)
		if _, taken := r.runs[id]; !taken {
			return id
		}
	}
}

// Progress records a percent/message update. Ignored for an unknown id, and
// ignored once a run is done: engines can emit a late callback after the
// completion callback has fired, and resurrecting a finished run would leave a
// permanently "running" entry that the status panel never clears.
func (r *RunRegistry) Progress(runID string, percent float64, message string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	run, ok := r.runs[runID]
	if !ok || run.State == RunDone {
		return
	}
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	run.Percent = percent
	if message != "" {
		run.Message = message
	}
	if run.State == RunPreparing && percent > 0 {
		run.State = RunRunning
	}
}

// Stats records structured live counters from the engine.
func (r *RunRegistry) Stats(runID string, bytesDone, bytesTotal, newChunks, reusedChunks uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	run, ok := r.runs[runID]
	if !ok || run.State == RunDone {
		return
	}
	run.BytesDone = bytesDone
	run.BytesTotal = bytesTotal
	run.NewChunks = newChunks
	run.ReusedChunks = reusedChunks
}

// Live records the sampler's current rates and ETA for a running run.
func (r *RunRegistry) Live(runID string, readBps, uploadBps, etaSeconds *int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	run, ok := r.runs[runID]
	if !ok || run.State == RunDone {
		return
	}
	run.ReadBps, run.UploadBps, run.EtaSeconds = readBps, uploadBps, etaSeconds
}

// SetBackupID fills in the backup id once the engine has resolved it — the
// API server can open a run before that is known, because StartBackup
// substitutes the hostname for an empty id. A run whose id stayed empty would
// be unidentifiable in the seven-day panel.
func (r *RunRegistry) SetBackupID(runID, backupID string) {
	if backupID == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if run, ok := r.runs[runID]; ok && run.State != RunDone {
		run.BackupID = backupID
	}
}

// SetRequest records what the run was asked to back up. Not persisted on its
// own: the run is written to the history file when it ends.
func (r *RunRegistry) SetRequest(runID string, backupDirs, diskTargets, excludeList []string, useVSS bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if run, ok := r.runs[runID]; ok && run.State != RunDone {
		run.BackupDirs = append([]string(nil), backupDirs...)
		run.DiskTargets = append([]string(nil), diskTargets...)
		run.ExcludeList = append([]string(nil), excludeList...)
		run.UseVSS = useVSS
	}
}

// SetRunUUID records the id the management server knows this run by.
func (r *RunRegistry) SetRunUUID(runID, runUUID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if run, ok := r.runs[runID]; ok && run.State != RunDone {
		run.RunUUID = runUUID
	}
}

// SetCurrentDir records which directory or volume is being read.
func (r *RunRegistry) SetCurrentDir(runID, dir string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if run, ok := r.runs[runID]; ok && run.State != RunDone {
		run.CurrentDir = dir
	}
}

// SetState moves a run between non-terminal states. Terminal state is reached
// only through Complete, so a caller cannot mark a run done without recording
// an outcome.
func (r *RunRegistry) SetState(runID string, state RunState) {
	if state == RunDone {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if run, ok := r.runs[runID]; ok && run.State != RunDone {
		run.State = state
	}
}

// Complete records the terminal outcome. Idempotent: a second call is ignored,
// so a completion delivered by both the engine's OnComplete and the caller's
// error return does not overwrite success with a stale value.
//
// A terminal transition is the other moment the history file is written.
func (r *RunRegistry) Complete(runID string, success bool, message string) {
	if r.complete(runID, success, message) {
		r.persist()
	}
}

// complete records the outcome and reports whether it changed anything.
func (r *RunRegistry) complete(runID string, success bool, message string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	run, ok := r.runs[runID]
	if !ok || run.State == RunDone {
		return false
	}
	run.State = RunDone
	run.EndedAt = r.now()
	run.Success = success
	if message != "" {
		run.Message = message
	}
	if !success {
		run.Error = message
	}
	if success {
		run.Percent = 100
	}
	return true
}

// Get returns a copy of one run.
func (r *RunRegistry) Get(runID string) (Run, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	run, ok := r.runs[runID]
	if !ok {
		return Run{}, false
	}
	return *run, true
}

// Active returns every run still in flight, newest first.
func (r *RunRegistry) Active() []Run {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Run, 0, 2)
	for _, id := range r.order {
		if run, ok := r.runs[id]; ok && run.State != RunDone {
			out = append(out, *run)
		}
	}
	sortNewestFirst(out)
	return out
}

// ActiveCount is what /status reports, without copying every run.
func (r *RunRegistry) ActiveCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	n := 0
	for _, run := range r.runs {
		if run.State != RunDone {
			n++
		}
	}
	return n
}

// Recent returns runs started within the window, newest first, live ones
// included — the seven-day panel should show today's in-flight backup at the
// top rather than only after it finishes.
func (r *RunRegistry) Recent(window time.Duration) []Run {
	cutoff := r.now().Add(-window)
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Run, 0, len(r.order))
	for _, id := range r.order {
		run, ok := r.runs[id]
		if !ok || run.StartedAt.Before(cutoff) {
			continue
		}
		out = append(out, *run)
	}
	sortNewestFirst(out)
	return out
}

// pruneLocked drops runs that are past retention or beyond the count cap.
// Caller holds the write lock.
//
// A RUNNING run is never pruned, whatever its age or position. A full-machine
// image backup of a multi-terabyte volume over a slow link can outlive any
// sensible retention window, and dropping it mid-flight would make the status
// panel report that nothing is running while the disk is visibly busy — the
// exact failure this whole type exists to end.
func (r *RunRegistry) pruneLocked() {
	cutoff := r.now().Add(-r.retain)

	kept := r.order[:0]
	for _, id := range r.order {
		run, ok := r.runs[id]
		if !ok {
			continue
		}
		if run.State != RunDone {
			kept = append(kept, id)
			continue
		}
		if run.StartedAt.Before(cutoff) {
			delete(r.runs, id)
			continue
		}
		kept = append(kept, id)
	}
	r.order = kept

	// Count cap: drop oldest FINISHED runs until under the cap.
	for len(r.order) > r.maxRuns {
		removed := false
		for i, id := range r.order {
			if run, ok := r.runs[id]; ok && run.State == RunDone {
				delete(r.runs, id)
				r.order = append(r.order[:i], r.order[i+1:]...)
				removed = true
				break
			}
		}
		if !removed {
			// Everything left is running. Refusing to prune is correct;
			// looping forever is not.
			break
		}
	}
}

func sortNewestFirst(runs []Run) {
	sort.SliceStable(runs, func(i, j int) bool {
		return runs[i].StartedAt.After(runs[j].StartedAt)
	})
}

// AdoptPreparing hands back the id of the newest run for backupID that is
// still in RunPreparing, marking nothing — the caller becomes its reporter.
//
// WHY ADOPTION RATHER THAN A SECOND Begin: a run is created the moment
// something DECIDES to back up (the scheduler waking, the API accepting a
// POST), because the gap before the first chunk uploads is minutes on a large
// volume and a status panel blank through it is the bug this all started
// from. But the engine's hooks are only attached later, at BackupOptions
// construction. If that second site called Begin, every backup would appear
// twice: once preparing forever, once with the real progress.
//
// Matching on the newest preparing run for a backup id mirrors the accepted
// trade-off already documented in registerRunReporter's cpReporters map, and
// rests on the same fact: this agent serializes backups, so two runs sharing a
// backup id AND both sitting in preparing is not a state the product reaches.
func (r *RunRegistry) AdoptPreparing(backupID string) (string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for i := len(r.order) - 1; i >= 0; i-- {
		run, ok := r.runs[r.order[i]]
		if ok && run.State == RunPreparing && run.BackupID == backupID {
			return run.RunID, true
		}
	}
	return "", false
}
