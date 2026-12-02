package main

import (
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"controlplane"
	"nimbusbackup/gui/api"
)

// GUI audit S8: a local job is named, unique on this machine, and scheduled
// by a calendar event (the console's presets) or at startup.
func TestValidateLocalJob(t *testing.T) {
	stored := []ScheduledJob{{ID: "1", Name: "Documents"}}
	ok := ScheduledJob{ID: "2", Name: "Photos", Schedule: "Mon..Fri *-*-* 02:00"}
	cases := []struct {
		name string
		job  ScheduledJob
		code string
	}{
		{"valid", ok, ""},
		{"no name", ScheduledJob{ID: "2", Schedule: "*-*-* 02:00"}, "NB-1013"},
		{"blank name", ScheduledJob{ID: "2", Name: "   ", Schedule: "*-*-* 02:00"}, "NB-1013"},
		{"too long", ScheduledJob{ID: "2", Name: strings.Repeat("x", 101), Schedule: "*-*-* 02:00"}, "NB-1013"},
		{"taken, any case", ScheduledJob{ID: "2", Name: "documents", Schedule: "*-*-* 02:00"}, "NB-1014"},
		{"the organization's name", ScheduledJob{ID: "2", Name: "Nightly (org)", Schedule: "*-*-* 02:00"}, "NB-1014"},
		{"bad calendar", ScheduledJob{ID: "2", Name: "Photos", Schedule: "every tuesday"}, "NB-1015"},
		{"bad time", ScheduledJob{ID: "2", Name: "Photos", ScheduleTime: "25:00"}, "NB-1015"},
		{"no schedule", ScheduledJob{ID: "2", Name: "Photos"}, "NB-1016"},
		{"startup only", ScheduledJob{ID: "2", Name: "Photos", RunAtStartup: true}, ""},
		{"older daily time", ScheduledJob{ID: "2", Name: "Photos", ScheduleTime: "03:30"}, ""},
	}
	for _, c := range cases {
		err := validateLocalJob(c.job, stored, []string{"Nightly (org)"})
		if c.code == "" && err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if c.code != "" && (err == nil || !strings.Contains(err.Error(), c.code)) {
			t.Errorf("%s = %v, want %s", c.name, err, c.code)
		}
	}
	// Updating a job keeps its own name.
	if err := validateLocalJob(ScheduledJob{ID: "1", Name: "Documents", Schedule: "*-*-* 02:00"}, stored, nil); err != nil {
		t.Errorf("an update that keeps its own name: %v", err)
	}
}

func TestNextRunAndIntervalFollowTheCalendar(t *testing.T) {
	fri := time.Date(2026, 12, 4, 3, 0, 0, 0, time.Local) // a Friday, after 02:00
	weekdays := ScheduledJob{Schedule: "Mon..Fri *-*-* 02:00"}
	next, err := time.Parse(time.RFC3339, nextRunFor(weekdays, fri))
	if err != nil || next.Weekday() != time.Monday || next.Hour() != 2 {
		t.Errorf("next weekday run after Friday 03:00 = %v (%v), want Monday 02:00", next, err)
	}
	if got := jobIntervalSeconds(weekdays, fri); got != 3*86400 {
		t.Errorf("a weekday job's expected interval = %ds, want the weekend's 72h", got)
	}
	older := ScheduledJob{ScheduleTime: "04:15"}
	n, _ := time.Parse(time.RFC3339, nextRunFor(older, fri))
	if n.Day() != 4 || n.Hour() != 4 || n.Minute() != 15 {
		t.Errorf("an older HH:MM job's next run = %v, want today 04:15", n)
	}
	if nextRunFor(ScheduledJob{RunAtStartup: true}, fri) != "" || jobIntervalSeconds(ScheduledJob{}, fri) != 86400 {
		t.Error("a startup-only job has no next run and the default interval")
	}
	every4 := ScheduledJob{Schedule: "*-*-* 0/4:00"}
	if got := jobIntervalSeconds(every4, fri); got != 4*3600 {
		t.Errorf("every 4 hours = %ds", got)
	}
}

// S9: each answer of the handshake is a coded sentence the console words.
func TestHandshakeRefusalsAreCoded(t *testing.T) {
	cases := []struct {
		err  error
		code string
	}{
		{&controlplane.RefusedError{Status: 409, Code: "org_suspended"}, "NB-2014"},
		{&controlplane.RefusedError{Status: 409, Code: "unmanaged_restricted"}, "NB-2015"},
		{&controlplane.RefusedError{Status: 409, Code: "datapath_unavailable"}, "NB-2016"},
		{&controlplane.RefusedError{Status: 409, Code: "not_provisioned"}, "NB-2017"},
		{&controlplane.RefusedError{Status: 409, Code: "key_required"}, "NB-2017"},
		{&controlplane.RefusedError{Status: http.StatusUnauthorized, Message: "bad token"}, "NB-2018"},
		{&controlplane.RefusedError{Status: http.StatusForbidden}, "NB-2018"},
		{errors.New("dial tcp: i/o timeout"), "NB-2019"},
		{&controlplane.RefusedError{Status: 409, Code: "something_new", Message: "Not now."}, "NB-2020"},
	}
	for _, c := range cases {
		got := handshakeError(c.err).Error()
		if !strings.HasPrefix(got, "["+c.code+"]") {
			t.Errorf("%v -> %q, want %s", c.err, got, c.code)
		}
	}
	if got := handshakeError(&controlplane.RefusedError{Status: 409, Code: "x", Message: "Not now."}).Error(); !strings.HasSuffix(got, ":: Not now.") {
		t.Errorf("an unknown refusal keeps the server's words as detail: %q", got)
	}
}

// GET /jobs/managed: the organization's jobs, read-only, with the next
// occurrence; POST /jobs/run/{id} on an id that is no job is a 404.
func TestManagedJobViewsAndRunningAnUnknownJob(t *testing.T) {
	isolateConfigDir(t)
	applyManagedJobs([]controlplane.ManagedJob{
		{ID: 7, Name: "Nightly (org)", BackupType: "directory", BackupDirs: []string{`C:\Data`}, Schedule: "*-*-* 02:00", Timezone: "UTC"},
		{ID: 8, Name: "On request", BackupType: "machine"},
	})
	t.Cleanup(func() { applyManagedJobs(nil) })
	a := &App{config: &Config{}}
	v := a.ManagedJobViews()
	if len(v) != 2 || v[0].ID != "managed-7" || v[0].NextRun == "" || v[1].NextRun != "" || v[1].BackupDirs == nil {
		t.Fatalf("views = %+v", v)
	}
	if next, err := time.Parse(time.RFC3339, v[0].NextRun); err != nil || next.UTC().Hour() != 2 {
		t.Errorf("next run %q is not 02:00 in the job's zone", v[0].NextRun)
	}
	for _, id := range []string{"managed-99", "no-such-job"} {
		if err := a.RunJobNow(id); err == nil || !strings.Contains(err.Error(), "NB-1017") {
			t.Errorf("RunJobNow(%s) = %v, want NB-1017", id, err)
		}
	}
}

// S10: "Backups of this computer". Direct to PBS, only this computer's
// groups (its name whole or as the first part of a split group, a configured
// id, its local jobs' ids); through the data path every group is its own and
// carries the source the browse grant named.
func TestThisComputersSnapshots(t *testing.T) {
	isolateConfigDir(t)
	host, _ := os.Hostname()
	a := &App{config: &Config{BackupID: "LEGACY-ID"}}
	if err := a.SaveScheduledJob(ScheduledJob{Name: "Docs", Schedule: "*-*-* 02:00", BackupID: "TYPED-ID"}); err != nil {
		t.Fatal(err)
	}
	snaps := []api.SnapshotInfo{
		{BackupID: host}, {BackupID: host + "_D_DATA"}, {BackupID: host + "0"}, {BackupID: "LEGACY-ID"},
		{BackupID: "TYPED-ID"}, {BackupID: "OTHER-PC"},
	}
	got := a.thisComputersSnapshots(append([]api.SnapshotInfo(nil), snaps...), false)
	var ids []string
	for _, s := range got {
		ids = append(ids, s.BackupID)
	}
	want := []string{host, host + "_D_DATA", "LEGACY-ID", "TYPED-ID"}
	if strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Errorf("direct: %v, want %v (not another computer, not a longer name)", ids, want)
	}

	browseMu.Lock()
	browseSources = map[string]string{"gabc": "machine", "gabc-1": `C:\Data`}
	browseMu.Unlock()
	t.Cleanup(func() { browseMu.Lock(); browseSources = nil; browseMu.Unlock() })
	dp := a.thisComputersSnapshots([]api.SnapshotInfo{{BackupID: "gabc"}, {BackupID: "gabc-1"}, {BackupID: "gold"}}, true)
	if len(dp) != 3 || dp[0].Source != "machine" || dp[1].Source != `C:\Data` || dp[2].Source != "" {
		t.Errorf("data path: %+v", dp)
	}
}
