package main

// When a local job runs, and what a valid local job is.
//
// A local job's schedule is a calendar event in the grammar managed jobs use
// (controlplane/calendar.go), so the console's presets and the server's job
// editor speak the same language (docs/V4-GUI-AUDIT.md 3.7, Q8). A job saved
// before that holds only ScheduleTime (daily HH:MM) and keeps running on it.

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"controlplane"
)

const (
	errJobNameRequired  = "[NB-1013] job name required"
	errJobNameTaken     = "[NB-1014] a job with this name already exists on this computer"
	errJobScheduleBad   = "[NB-1015] the schedule is not valid"
	errJobNoSchedule    = "[NB-1016] a job needs a schedule or to run at startup"
	errJobNotFound      = "[NB-1017] job not found"
	maxJobNameRunes     = 100
	defaultIntervalSecs = 86400
)

// jobCalendar is the job's schedule as a calendar event, or nil when it has
// none (a startup-only job).
func jobCalendar(job ScheduledJob) (*controlplane.CalendarSchedule, error) {
	expr := strings.TrimSpace(job.Schedule)
	if expr == "" && strings.TrimSpace(job.ScheduleTime) != "" {
		var h, m int
		if _, err := fmt.Sscanf(job.ScheduleTime, "%d:%d", &h, &m); err != nil || h < 0 || h > 23 || m < 0 || m > 59 {
			return nil, errors.New(errJobScheduleBad)
		}
		expr = fmt.Sprintf("*-*-* %02d:%02d", h, m)
	}
	if expr == "" {
		return nil, nil
	}
	cal, err := controlplane.ParseCalendar(expr)
	if err != nil {
		return nil, fmt.Errorf("%s :: %v", errJobScheduleBad, err)
	}
	return cal, nil
}

// jobScheduleExpr is the job's calendar event as the inventory sends it:
// Schedule, an older job's daily time as one, or "" for a startup-only job.
func jobScheduleExpr(job ScheduledJob) string {
	cal, err := jobCalendar(job)
	if err != nil || cal == nil {
		return ""
	}
	return cal.Expression()
}

// nextRunFor is the job's next occurrence after now in this machine's zone
// (RFC 3339), or "" when it has none.
func nextRunFor(job ScheduledJob, now time.Time) string {
	cal, err := jobCalendar(job)
	if err != nil || cal == nil {
		return ""
	}
	next := cal.NextOccurrence(time.Local, now)
	if next.IsZero() {
		return ""
	}
	return next.Format(time.RFC3339)
}

// jobIntervalSeconds is what the inventory tells the server to expect: the
// largest gap between two occurrences, so a weekday job is not judged late
// over a weekend. A day when it cannot be worked out.
func jobIntervalSeconds(job ScheduledJob, now time.Time) int {
	cal, err := jobCalendar(job)
	if err != nil || cal == nil {
		return defaultIntervalSecs
	}
	if gap, ok := cal.LargestGapSeconds(time.Local, now); ok && gap > 0 {
		return int(gap)
	}
	return defaultIntervalSecs
}

// validateLocalJob checks a job before it is stored. others are the stored
// local jobs (the job itself among them when it is an update); managed are
// the organization's job names on this machine.
func validateLocalJob(job ScheduledJob, others []ScheduledJob, managed []string) error {
	name := strings.TrimSpace(job.Name)
	if name == "" {
		return errors.New(errJobNameRequired)
	}
	if len([]rune(name)) > maxJobNameRunes {
		return fmt.Errorf("%s :: %d characters at most", errJobNameRequired, maxJobNameRunes)
	}
	for _, o := range others {
		if o.ID != job.ID && strings.EqualFold(strings.TrimSpace(o.Name), name) {
			return errors.New(errJobNameTaken)
		}
	}
	for _, m := range managed {
		if strings.EqualFold(strings.TrimSpace(m), name) {
			return errors.New(errJobNameTaken)
		}
	}
	cal, err := jobCalendar(job)
	if err != nil {
		return err
	}
	if cal == nil && !job.RunAtStartup {
		return errors.New(errJobNoSchedule)
	}
	return nil
}

// managedJobNames is the organization's job names on this machine.
func managedJobNames() []string {
	var out []string
	for _, m := range currentManagedJobs() {
		out = append(out, m.Name)
	}
	return out
}
