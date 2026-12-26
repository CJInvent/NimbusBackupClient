package main

// A backup that failed, held nothing or never ran must not look like one that
// worked (security audit 2026-12-22, C4).

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"controlplane"
	"nimbusbackup/gui/api"
	"pbscommon"
)

func withRunRegistry(t *testing.T) *api.RunRegistry {
	t.Helper()
	old := currentRunRegistry()
	reg := api.NewRunRegistry()
	SetRunRegistry(reg)
	t.Cleanup(func() { SetRunRegistry(old) })
	return reg
}

// Two managed jobs due in the same minute, neither with a backup id: each
// outcome belongs to its own job, at the server and in the local history.
func TestTwoJobsAtOnceKeepTheirOwnOutcome(t *testing.T) {
	isolateConfigDir(t)
	got := make(chan controlplane.RunReport, 16)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var rep controlplane.RunReport
		if json.NewDecoder(r.Body).Decode(&rep) == nil && rep.JobName != "" {
			got <- rep
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	oldClient := cpClient
	defer func() { cpClient = oldClient }()
	cpClient = &controlplane.Client{BaseURL: srv.URL, AgentID: 1, Secret: "test-only"}
	reg := withRunRegistry(t)

	files := announceRun("managed-1", "Nightly files", "", "machine", "", api.TriggerSchedule)
	database := announceRun("managed-2", "Nightly database", "", "directory", "", api.TriggerSchedule)
	finish := func(h runHandoff, err error) {
		o := BackupOptions{BackupID: "HOST", BackupType: "host"}
		cp, uuid := attachControlPlaneHooks(&o, h.reporter)
		local := attachRunRegistry(&o, uuid, h.localID)
		cp(err)
		local(err)
	}
	finish(files, nil)
	finish(database, errors.New("disk error"))

	last := map[string]string{}
	deadline := time.After(10 * time.Second)
	for last["Nightly files"] != "success" || last["Nightly database"] != "failed" {
		select {
		case rep := <-got:
			if rep.Status != "preparing" {
				last[rep.JobName] = string(rep.Status)
			}
		case <-deadline:
			t.Fatalf("the server was told %v", last)
		}
	}
	runs := reg.Recent(time.Hour)
	if len(runs) != 2 {
		t.Fatalf("%d runs in the history, want 2", len(runs))
	}
	for _, r := range runs {
		if want := r.JobName == "Nightly files"; r.Success != want {
			t.Errorf("%s: success=%v", r.JobName, r.Success)
		}
		if r.JobName == "Nightly files" && r.BackupType != "machine" {
			t.Errorf("an image job is in the history as %q", r.BackupType)
		}
	}
}

func TestStopReachesTheRunStillGoing(t *testing.T) {
	a := &App{}
	first, cancelFirst := context.WithCancel(context.Background())
	second, cancelSecond := context.WithCancel(context.Background())
	defer cancelFirst()
	defer cancelSecond()
	forgetFirst := trackBackupCancel("run-1", cancelFirst)
	forgetSecond := trackBackupCancel("run-2", cancelSecond)
	forgetFirst() // the first run ends; the second is still going
	if id, ok := a.CancelActiveBackup(); !ok || id != "run-2" || second.Err() == nil || first.Err() != nil {
		t.Fatalf("Stop did not reach the running backup: first=%v second=%v", first.Err(), second.Err())
	}
	forgetSecond()
	if _, ok := a.CancelActiveBackup(); ok {
		t.Fatal("a finished run was canceled")
	}
}

func TestALocalJobIsCaughtUpOnceHoweverLate(t *testing.T) {
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.Local)
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	job := ScheduledJob{ID: "1", Name: "Nightly", Schedule: "*-*-* 02:00", Enabled: true}
	tomorrow := nextRunFor(job, now)

	for name, c := range map[string]struct {
		stored string
		due    bool
	}{
		"seven hours late":            {at(-7 * time.Hour), true},
		"a week late":                 {at(-7 * 24 * time.Hour), true},
		"seconds late":                {at(-10 * time.Second), true},
		"not yet":                     {tomorrow, false},
		"a clock that was six months": {at(180 * 24 * time.Hour), false},
		"unreadable":                  {"soon", false},
	} {
		j := job
		j.NextRun = c.stored
		next, due := localJobDue(j, now)
		if due != c.due || next != tomorrow {
			t.Errorf("%s: due=%v next=%s, want due=%v next=%s", name, due, next, c.due, tomorrow)
		}
		j.NextRun = next
		if _, again := localJobDue(j, now); again {
			t.Errorf("%s: due twice", name)
		}
	}
	// A retry stored before the next occurrence is kept.
	j := job
	j.NextRun = at(5 * time.Minute)
	if next, due := localJobDue(j, now); due || next != j.NextRun {
		t.Errorf("a pending retry was dropped: due=%v next=%s", due, next)
	}
	j.Enabled, j.NextRun = false, at(-time.Hour)
	if _, due := localJobDue(j, now); due {
		t.Error("a disabled job is due")
	}
}

// The control server is briefly unreachable at 02:00 in data path mode.
func TestAStartTheServerCouldNotAnswerIsRetriedAndRecordedOnce(t *testing.T) {
	isolateConfigDir(t)
	resetDatapathState(t)
	reg := withRunRegistry(t)
	a := &App{config: &Config{}}
	if err := a.SaveScheduledJob(ScheduledJob{Name: "Nightly", Schedule: "*-*-* 02:00", BackupType: "directory", BackupDirs: []string{t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	jobs, _ := a.GetScheduledJobs()
	dpProxy.Store(true)
	for range 3 {
		a.executeJob(jobs[0], "", api.TriggerSchedule)
	}
	jobs, _ = a.GetScheduledJobs()
	next, err := time.Parse(time.RFC3339, jobs[0].NextRun)
	if err != nil || !next.After(time.Now()) || next.After(time.Now().Add(startRetryAfter+time.Minute)) {
		t.Errorf("next try at %s, want within %s", jobs[0].NextRun, startRetryAfter)
	}
	runs := reg.Recent(time.Hour)
	if len(runs) != 1 || runs[0].Success || !strings.Contains(runs[0].Error, "NB-2019") {
		t.Errorf("history after three refused starts: %+v", runs)
	}
}

func TestAJobListThatCannotBeReadIsNeverOverwritten(t *testing.T) {
	isolateConfigDir(t)
	a := &App{config: &Config{}}
	for _, n := range []string{"A", "B", "C"} {
		if err := a.SaveScheduledJob(ScheduledJob{Name: n, Schedule: "*-*-* 02:00", BackupType: "directory"}); err != nil {
			t.Fatal(err)
		}
	}
	p, _ := getScheduledJobsPath()
	good, _ := os.ReadFile(p)
	damaged := append(good, '}')
	if err := os.WriteFile(p, damaged, 0o600); err != nil {
		t.Fatal(err)
	}
	a.setJobTimes("1", "now", func(ScheduledJob) string { return "" })
	if err := a.SaveScheduledJob(ScheduledJob{Name: "D", Schedule: "*-*-* 02:00", BackupType: "directory"}); err == nil {
		t.Error("a job was saved over a list that could not be read")
	}
	if after, _ := os.ReadFile(p); string(after) != string(damaged) {
		t.Errorf("three jobs became %q", after)
	}
}

func TestConcurrentJobEditsAreAllKept(t *testing.T) {
	isolateConfigDir(t)
	a := &App{config: &Config{}}
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() {
			if err := a.SaveScheduledJob(ScheduledJob{Name: "job " + string(rune('a'+i)), Schedule: "*-*-* 02:00"}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if jobs, err := a.GetScheduledJobs(); err != nil || len(jobs) != 12 {
		t.Fatalf("%d jobs kept of 12 (%v)", len(jobs), err)
	}
}

func TestABackupThatHoldsNoFileIsNotASuccess(t *testing.T) {
	walk := func(root string, exclude []string) error {
		ar := &pbscommon.PXARArchive{ArchiveName: "backup.pxar.didx", ExcludeList: exclude, ExcludeRoot: root,
			VirtualFiles: map[string][]byte{BackupMetaFilename: []byte("{}")}}
		ar.WriteCB = func([]byte) error { return nil }
		ar.CatalogWriteCB = func([]byte) error { return nil }
		if _, err := ar.WriteDir(root, "", true); err != nil {
			t.Fatal(err)
		}
		return archivedNothing(ar, root)
	}
	full, empty := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(full, "zero-length.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := walk(full, nil); err != nil {
		t.Errorf("a folder with one empty file: %v", err)
	}
	if walk(empty, nil) == nil {
		t.Error("an emptied folder is a success")
	}
	if walk(full, []string{"*"}) == nil {
		t.Error("a backup that excludes every file is a success")
	}
}

// The clock runs six months ahead for one tick and comes back.
func TestAClockJumpDoesNotSilenceManagedJobs(t *testing.T) {
	jobs := []controlplane.ManagedJob{{ID: 1, Name: "N", Schedule: "*-*-* 02:00"}}
	now := time.Now()
	state := map[string]time.Time{"managed-1": now.Add(-time.Hour)}
	apply := func(at time.Time) int {
		due, fired, seeded := dueManagedJobs(jobs, state, at)
		for k, v := range fired {
			state[k] = v
		}
		for k, v := range seeded {
			state[k] = v
		}
		return len(due)
	}
	apply(now.AddDate(0, 6, 0))
	apply(now)
	for d := 1; d <= 30; d++ {
		if apply(now.AddDate(0, 0, d)) != 1 {
			t.Fatalf("no run on day %d after the clock came back", d)
		}
	}
}

func TestAWarningSaysHowMuchIsMissing(t *testing.T) {
	kind, summary := decideRunReport(&BackupStatus{Outcome: OutcomePartial,
		Message:          "Backup completed in 3s: 0.0 MB backed up\n5000 files/directories skipped",
		SkippedReadError: make([]FileIssue, 5000)}, "")
	if kind != reportWarning || !strings.HasPrefix(summary, "5000 files or folders could not be read") {
		t.Errorf("the server is told %q", summary)
	}
}

// The server shown and edited in Setup is the one backups go to, on an install
// whose config still carries the single-server fields.
func TestTheServerInSetupIsTheOneBackupsUse(t *testing.T) {
	isolateConfigDir(t)
	withProtector(t, "dpapi")
	old := &PBSServer{ID: "default", Name: "Main", BaseURL: "https://old.example:8007", AuthID: "a@pbs!t", Secret: "old", Datastore: "d"}
	a := &App{config: &Config{BaseURL: old.BaseURL, AuthID: old.AuthID, Secret: old.Secret, Datastore: old.Datastore,
		PBSServers: map[string]*PBSServer{"default": old}, DefaultPBSID: "default"}}
	edited := *old
	edited.BaseURL = "https://new.example:8007"
	if err := a.config.UpdatePBSServer(&edited); err != nil {
		t.Fatal(err)
	}
	if got := a.config.EffectivePBS().BaseURL; got != edited.BaseURL {
		t.Errorf("Setup shows %s, backups go to %s", edited.BaseURL, got)
	}
	// What the control server assigned still wins over the list.
	managed := *a.config
	managed.ControlAgentID, managed.PBSCredentialFor = 7, &PBSCredentialTuple{AuthID: old.AuthID}
	if got := managed.EffectivePBS().BaseURL; got != old.BaseURL {
		t.Errorf("a server-assigned target gave way to the list: %s", got)
	}
	if err := a.config.DeletePBSServer("default"); err != nil {
		t.Fatal(err)
	}
	if got := LoadConfig().EffectivePBS().BaseURL; got != "" {
		t.Errorf("a deleted server is still backed up to after a restart: %s", got)
	}
}

// A backup with unreadable files is not a plain success on the machine's own
// screen either.
func TestAnIncompleteBackupIsAWarningInTheConsole(t *testing.T) {
	reg := withRunRegistry(t)
	run := func(status *BackupStatus, writers []string, err error) api.Run {
		id := reg.Begin(api.TriggerSchedule, "j", "Nightly", "H", "directory")
		o := BackupOptions{BackupID: "H", BackupType: "host"}
		finish := attachRunRegistry(&o, "", id)
		if writers != nil {
			o.OnVSSWriterFailures(writers)
		}
		if status != nil {
			o.OnResult(status)
		}
		finish(err)
		r, _ := reg.Get(id)
		return r
	}
	partial := &BackupStatus{Outcome: OutcomePartial, Message: "Backup completed in 3s", SkippedReadError: make([]FileIssue, 5000)}
	if r := run(partial, nil, errors.New("partial")); !r.Warning || !strings.Contains(r.Message, "5000") {
		t.Errorf("5000 unreadable files: %+v", r)
	}
	if r := run(nil, []string{"SqlServerWriter"}, nil); !r.Warning || !strings.Contains(r.Message, "SqlServerWriter") {
		t.Errorf("a failed writer in an image backup: %+v", r)
	}
	if r := run(&BackupStatus{Outcome: OutcomeVerifiedSuccess, Message: "ok"}, nil, nil); r.Warning || !r.Success {
		t.Errorf("a good backup: %+v", r)
	}
	if r := run(&BackupStatus{Outcome: OutcomeFailed, Message: "disk"}, nil, errors.New("disk")); r.Warning || r.Success {
		t.Errorf("a failed backup: %+v", r)
	}
}
