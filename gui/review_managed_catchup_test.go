package main

import (
	"controlplane"
	"testing"
	"time"
)

func TestManagedLongCatchupRunsOnce(t *testing.T) {
	now := time.Date(2026, 8, 5, 12, 0, 30, 0, time.UTC)
	jobs := []controlplane.ManagedJob{{ID: 8001, Name: "test", Schedule: "hourly", Timezone: "UTC"}}
	state := map[string]time.Time{"managed-8001": now.Add(-30 * 24 * time.Hour)}
	due, fired, _ := dueManagedJobs(jobs, state, now)
	if len(due) != 1 {
		t.Fatalf("first evaluation has %d due jobs", len(due))
	}
	state["managed-8001"] = fired["managed-8001"]
	next, _, _ := dueManagedJobs(jobs, state, now.Add(time.Minute))
	if len(next) != 0 {
		t.Fatalf("second evaluation fired again; first advanced to %v", fired["managed-8001"])
	}
	if future, _, _ := dueManagedJobs(jobs, state, now.Add(time.Hour)); len(future) != 1 {
		t.Fatalf("next genuine occurrence returned %d due jobs, want one", len(future))
	}
}
