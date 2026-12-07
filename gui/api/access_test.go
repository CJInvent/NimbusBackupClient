package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// countingAccess counts Clone and Close, so a test can see that a job's
// handle is its own and is released.
type countingAccess struct {
	clones, closes *atomic.Int32
}

func (a countingAccess) AllowsSD([]byte, AccessRight) (bool, error)   { return true, nil }
func (a countingAccess) AllowsSDDL(string, AccessRight) (bool, error) { return true, nil }
func (a countingAccess) Clone() (Access, error)                       { a.clones.Add(1); return a, nil }
func (a countingAccess) Close() error                                 { a.closes.Add(1); return nil }

// callerStub records the callers its handlers were given.
type callerStub struct {
	restoreStub
	queryCaller, jobCaller chan *Caller
}

func (h *callerStub) RestoreQuery(c *Caller, op string, p json.RawMessage) (any, error) {
	h.queryCaller <- c
	return h.restoreStub.RestoreQuery(c, op, p)
}

func (h *callerStub) RestoreJob(ctx context.Context, c *Caller, op string, p json.RawMessage, pr RestoreProgress) (any, error) {
	h.jobCaller <- c
	return h.restoreStub.RestoreJob(ctx, c, op, p, pr)
}

func TestHandlersGetTheCallerAndAJobGetsItsOwnReleasedHandle(t *testing.T) {
	var clones, closes atomic.Int32
	h := &callerStub{restoreStub: *newRestoreStub(), queryCaller: make(chan *Caller, 1), jobCaller: make(chan *Caller, 1)}
	s := NewServer(h)
	s.SetRestoreAllowedFunc(func(string) bool { return true })
	user := Caller{UserSID: "S-1-5-21-9", Account: "PC\\me", Access: countingAccess{&clones, &closes}}
	ts := httptest.NewUnstartedServer(s.Handler())
	ts.Config.ConnContext = FixedCallerContext(user)
	ts.Start()
	defer ts.Close()

	if code, body := do(t, ts, http.MethodPost, "/restore/query", map[string]any{"op": "snapshots"}); code != http.StatusOK {
		t.Fatalf("query %d: %s", code, body)
	}
	if c := <-h.queryCaller; c == nil || c.UserSID != user.UserSID || c.Access == nil {
		t.Fatalf("the query handler got %+v", c)
	}
	if clones.Load() != 0 {
		t.Fatalf("a query cloned the token %d times; only a job outlives its request", clones.Load())
	}

	code, body := do(t, ts, http.MethodPost, "/restore/job", map[string]any{"op": "search"})
	if code != http.StatusOK {
		t.Fatalf("job %d: %s", code, body)
	}
	var start restoreJobStartResponse
	_ = json.Unmarshal([]byte(body), &start)
	if c := <-h.jobCaller; c == nil || c.Access == nil {
		t.Fatalf("the job got %+v", c)
	}
	pollRestoreJob(t, ts, start.JobID)
	if clones.Load() != 1 {
		t.Fatalf("the job cloned %d times, want 1", clones.Load())
	}
	// Released once the job has finished (the goroutine closes it just after
	// the result is recorded, so look for it, not for the instant).
	waitFor(t, func() bool { return closes.Load() == 1 })
}

// A caller with no Access, or a nil caller, is refused by every check.
func TestACallerWithoutAccessIsRefusedEveryRight(t *testing.T) {
	var nilCaller *Caller
	for name, c := range map[string]*Caller{"nil": nilCaller, "no access": {UserSID: "S-1-5-21-9"}} {
		for _, r := range []AccessRight{RightRead, RightAddEntries} {
			if c.MayAccessSDDL("D:(A;;GA;;;WD)", r) || c.MayAccessSD([]byte{1, 2, 3}, r) {
				t.Fatalf("%s caller was allowed right %d", name, r)
			}
		}
	}
	if !(&Caller{Admin: true}).MayAccessSDDL("", RightRead) {
		t.Fatal("an administrator is not decided by a descriptor")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met in 2s")
}
