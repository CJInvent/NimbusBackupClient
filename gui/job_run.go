package main

// Back up now, at the machine: a job (local or the organization's) or the
// console's Custom backup, and the 1.3a handshake every one of them goes
// through on an enrolled machine (NimbusControl docs/V4-RUN-AUDIT.md 1.3a,
// docs/V4-GUI-AUDIT.md 3.6, S8-S9).

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"controlplane"
	"nimbusbackup/gui/api"
)

// The handshake's answers, as the console words them. The server's reason
// codes map one to one; anything else it says travels after " :: ".
const (
	errReqSuspended   = "[NB-2014] backups are suspended for your organization"
	errReqRestricted  = "[NB-2015] your organization allows only the backups it manages on this computer"
	errReqBusy        = "[NB-2016] the backup service is busy or in maintenance - try again in a few minutes"
	errReqNotReady    = "[NB-2017] this computer is not ready to back up yet - ask your provider"
	errReqDeactivated = "[NB-2018] this computer was deactivated by your provider"
	errReqUnreachable = "[NB-2019] the management server cannot be reached - try again when this computer is online"
	errReqRefused     = "[NB-2020] the management server did not allow this backup"
	errJobRunning     = "[NB-2021] this job is already running"
)

// handshakeError words a refusal (or a failure to ask) for the console.
func handshakeError(err error) error {
	var refused *controlplane.RefusedError
	if !errors.As(err, &refused) {
		return fmt.Errorf("%s :: %v", errReqUnreachable, err)
	}
	switch {
	case refused.Code == "org_suspended":
		return errors.New(errReqSuspended)
	case refused.Code == "unmanaged_restricted":
		return errors.New(errReqRestricted)
	case refused.Code == "datapath_unavailable":
		return errors.New(errReqBusy)
	case refused.Code == "not_provisioned" || refused.Code == "key_required":
		return errors.New(errReqNotReady)
	case refused.Status == http.StatusUnauthorized || refused.Status == http.StatusForbidden:
		return errors.New(errReqDeactivated)
	}
	return fmt.Errorf("%s :: %s", errReqRefused, refused.Message)
}

// askToRun is the handshake for a run this machine wants to start. It
// answers the request id ("" standalone, or under the outage override in
// direct mode) or why the run may not start.
func askToRun(jobName string, jobID int64, managed bool, sources []string) (string, error) {
	c := currentControlPlaneClient()
	if c == nil {
		return "", nil // standalone: no server to ask
	}
	resp, err := c.RequestBackup(controlplane.BackupRequest{JobName: jobName, JobID: jobID, Managed: managed, Sources: sources})
	var refused *controlplane.RefusedError
	switch {
	case err == nil:
		stashRunGrant(resp.RequestID, resp.Grant)
		return resp.RequestID, nil
	case errors.As(err, &refused) || datapathProxy() || !unmanagedOverrideInEffect():
		writeWarnLog(fmt.Sprintf("[Backup] %q not started: the control server did not allow it: %v", jobName, err))
		return "", handshakeError(err)
	default:
		writeWarnLog(fmt.Sprintf("[Backup] the control server is unreachable (%v); %q runs under the local outage override without a request id", err, jobName))
		return "", nil
	}
}

// RunJobNow is POST /jobs/run/{id}: back a job up now, the person's own
// request. The organization's jobs go through the handshake as managed (the
// server checks that claim); local jobs as unmanaged, after the local gate.
// The run itself is asynchronous; what is returned is whether it may start.
func (a *App) RunJobNow(id string) error {
	if isManagedJobID(id) {
		for _, m := range currentManagedJobs() {
			sj := managedToScheduledJob(m)
			if sj.ID != id {
				continue
			}
			if jobRunning(sj.ID) {
				return errors.New(errJobRunning)
			}
			rid, err := askToRun(m.Name, m.ID, true, directorySources(m.BackupType, m.BackupDirs))
			if err != nil {
				return err
			}
			go a.executeJob(sj, rid, api.TriggerManual)
			return nil
		}
		return api.Refuse(http.StatusNotFound, fmt.Errorf("%s :: %s", errJobNotFound, id))
	}
	jobs, err := a.GetScheduledJobs()
	if err != nil {
		return err
	}
	i := jobIndex(jobs, id)
	if i < 0 {
		return api.Refuse(http.StatusNotFound, fmt.Errorf("%s :: %s", errJobNotFound, id))
	}
	job := jobs[i]
	if !UnmanagedBackupsPermitted() {
		return api.Refuse(http.StatusForbidden, ErrUnmanagedBackupsDisabled)
	}
	if jobRunning(job.ID) {
		return errors.New(errJobRunning)
	}
	rid, err := askToRun(job.Name, 0, false, directorySources(job.BackupType, job.BackupDirs))
	if err != nil {
		return err
	}
	go a.executeJob(job, rid, api.TriggerManual)
	return nil
}

func jobRunning(id string) bool {
	runningJobsMutex.Lock()
	defer runningJobsMutex.Unlock()
	return runningJobs[id]
}

// ManagedJobViews is GET /jobs/managed: the organization's jobs on this
// machine, read-only, each with its next occurrence.
func (a *App) ManagedJobViews() []api.ManagedJobView {
	now := time.Now()
	out := []api.ManagedJobView{}
	for _, m := range currentManagedJobs() {
		v := api.ManagedJobView{
			ID: managedToScheduledJob(m).ID, Name: m.Name, BackupType: m.BackupType,
			BackupDirs: nonNil(m.BackupDirs), DiskTargets: nonNil(m.DiskTargets),
			Schedule: m.Schedule, Timezone: m.Timezone,
		}
		if strings.TrimSpace(m.Schedule) != "" {
			if cal, err := controlplane.ParseCalendar(m.Schedule); err == nil {
				if next := cal.NextOccurrence(managedJobLocation(m), now); !next.IsZero() {
					v.NextRun = next.Format(time.RFC3339)
				}
			}
		}
		out = append(out, v)
	}
	return out
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
