package main

import (
	"fmt"
	"nimbusbackup/gui/api"
	"time"
)

// Job EXECUTION. The service runs jobs; the GUI only edits them.
//
// Split out of scheduler.go when the GUI stopped containing a backup engine
// (docs/V4-PIPELINE.md §3.1). Everything here is called from service.go and
// nowhere else, and leaving it in the shared file left the GUI build carrying
// a scheduler it could never usefully start — which the `unused` linter
// correctly reported once the engine went away.
//
// scheduler.go keeps the job CRUD, the history file and the paths, because
// those back GUI bindings: editing a schedule is a front-end job, running one
// is not.

// schedulerStop ends the scheduler's loop. The scheduler is the service's
// alone, so its stop channel lives with it rather than on App.
var schedulerStop = make(chan struct{})

// StartScheduler starts the background job scheduler
func (a *App) StartScheduler() {
	writeInfoLog("Starting background job scheduler")

	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				a.checkAndRunScheduledJobs()
			case <-schedulerStop:
				writeInfoLog("Scheduler stopped")
				return
			}
		}
	}()
}

// StopScheduler stops the background job scheduler
func (a *App) StopScheduler() {
	writeInfoLog("Stopping background job scheduler")
	close(schedulerStop)
}

// HandleStartupRun executes scheduled jobs that have runAtStartup enabled
func (a *App) HandleStartupRun() {
	writeInfoLog("HandleStartupRun called - checking for startup jobs")

	// Wait a bit to avoid conflict with scheduler if app starts at scheduled time
	time.Sleep(5 * time.Second)

	jobs, err := a.GetScheduledJobs()
	if err != nil {
		writeErrorLog(fmt.Sprintf("Error loading scheduled jobs: %v", err))
		return
	}

	for _, job := range jobs {
		if !job.Enabled || !job.RunAtStartup {
			continue
		}

		// Check if this job is already running (mutex protection)
		// If scheduler already started it, the mutex will prevent duplicate execution
		writeInfoLog(fmt.Sprintf("Executing startup job: %s", job.Name))
		go a.executeJob(job, "", api.TriggerSchedule) // cron/startup-triggered: no server request
	}
}

// schedulerTickCount tracks ticks for periodic verbose logging
var schedulerTickCount int

// checkAndRunScheduledJobs checks if any jobs need to run
func (a *App) checkAndRunScheduledJobs() {
	// Managed jobs first: they are the org's own work, and evaluating them
	// is independent of whether this machine has any local jobs at all.
	// Doing it before the early return below matters — a fully managed
	// machine has an EMPTY scheduled_jobs.json, and the local path returns
	// straight away on that.
	a.checkManagedJobs()

	jobs, err := a.GetScheduledJobs()
	if err != nil {
		writeErrorLog(fmt.Sprintf("[Scheduler] Error loading scheduled jobs: %v", err))
		return
	}

	schedulerTickCount++
	// Log status every 15 minutes (15 ticks at 1 tick/min) instead of every minute
	verbose := schedulerTickCount%15 == 1

	if len(jobs) == 0 {
		if verbose {
			writeInfoLog("[Scheduler] No scheduled jobs found")
		}
		return
	}

	now := time.Now()
	if verbose {
		writeInfoLog(fmt.Sprintf("[Scheduler] Checking %d jobs at %s", len(jobs), now.Format("15:04:05")))
	}

	for _, job := range jobs {
		next, due := localJobDue(job, now)
		if next == job.NextRun {
			continue
		}
		// The next occurrence is stored BEFORE the job is started, as the
		// managed scheduler does: a backup longer than a tick is not started
		// again, and a start that is refused does not leave the job behind.
		a.setJobTimes(job.ID, "", func(ScheduledJob) string { return next })
		if !due {
			writeWarnLog(fmt.Sprintf("[Scheduler] Job %s: next run was %q, corrected to %s", job.Name, job.NextRun, next))
			continue
		}
		writeInfoLog(fmt.Sprintf("[Scheduler] Executing scheduled job: %s (due %s)", job.Name, job.NextRun))
		job.NextRun = next
		go a.executeJob(job, "", api.TriggerSchedule) // cron-triggered: no server request
	}
}

// localJobDue answers whether a local job is due, and the next run to store.
//
// The rule is the managed scheduler's (docs/V4-PIPELINE.md §6): however late,
// a missed time is caught up ONCE. It used to run only within two minutes of
// its time, so a PC asleep at 02:00 never backed up again until the service
// restarted, and a restart moved the job on without running it.
//
// A stored time later than the schedule's next occurrence came from a clock
// that was ahead for a while. It is corrected, or the job would stay silent
// until that date.
func localJobDue(job ScheduledJob, now time.Time) (next string, due bool) {
	if !job.Enabled {
		return job.NextRun, false
	}
	expected := nextRunFor(job, now)
	stored, err := time.Parse(time.RFC3339, job.NextRun)
	switch {
	case expected == "": // startup-only
		return job.NextRun, false
	case err != nil:
		return expected, false
	case !stored.After(now):
		return expected, true
	}
	if at, err := time.Parse(time.RFC3339, expected); err == nil && stored.After(at) {
		return expected, false
	}
	return job.NextRun, false
}
