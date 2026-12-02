package controlplane

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"controlplane/telemetry"
)

func fastProgress(t *testing.T) {
	t.Helper()
	u, f, o := progressUnit, progressFloor, progressOffWait
	progressUnit, progressFloor, progressOffWait = 20*time.Millisecond, 10*time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() { progressUnit, progressFloor, progressOffWait = u, f, o })
}

// Samples go to /runs/{uuid}/progress at the policy cadence, in seq order,
// with the agent's credentials; the server's progress_seconds slows them.
func TestProgressIsSentAtTheCadence(t *testing.T) {
	fastProgress(t)
	var mu sync.Mutex
	var seqs []int64
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p telemetry.Progress
		_ = json.NewDecoder(r.Body).Decode(&p)
		mu.Lock()
		seqs = append(seqs, p.Seq)
		paths = append(paths, r.URL.Path+" "+r.Header.Get("Authorization"))
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"applied": true})
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, AgentID: 7, Secret: "s"}
	rep := c.NewRun("Nightly", "machine")
	run := telemetry.NewRun(func() int64 { return 42 })
	stop := rep.StartProgress(run, func() int { return 1 })
	time.Sleep(200 * time.Millisecond)
	stop()
	mu.Lock()
	defer mu.Unlock()
	if len(seqs) < 3 {
		t.Fatalf("got %d samples in 200 ms at a 20 ms floor", len(seqs))
	}
	for i := 1; i < len(seqs); i++ {
		if seqs[i] <= seqs[i-1] {
			t.Fatalf("seq not rising: %v", seqs)
		}
	}
	if !strings.HasPrefix(paths[0], "/api/agent/v1/runs/"+rep.RunUUID()+"/progress ") || strings.HasSuffix(paths[0], " ") {
		t.Fatalf("path/auth %q", paths[0])
	}
}

// A cadence of 0 sends nothing; a terminal run stops the sender by itself.
func TestProgressOffAndTerminal(t *testing.T) {
	fastProgress(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/progress") {
			hits.Add(1)
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, AgentID: 7, Secret: "s"}
	rep := c.NewRun("Nightly", "machine")
	run := telemetry.NewRun(nil)
	stop := rep.StartProgress(run, func() int { return 0 })
	time.Sleep(120 * time.Millisecond)
	if hits.Load() != 0 {
		t.Fatalf("progress sent with the cadence off (%d)", hits.Load())
	}
	stop()
	rep2 := c.NewRun("Nightly", "machine")
	stop2 := rep2.StartProgress(run, func() int { return 1 })
	defer stop2()
	rep2.Failed("x", "")
	time.Sleep(60 * time.Millisecond)
	n := hits.Load()
	time.Sleep(120 * time.Millisecond)
	if hits.Load() != n {
		t.Fatal("progress kept going after a terminal report")
	}
}

// A dead server neither blocks the caller nor panics; the backup's side of
// the sender (StartProgress / stop) returns at once.
func TestProgressWithADeadServerNeverBlocks(t *testing.T) {
	fastProgress(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close() // dead
	c := &Client{BaseURL: url, AgentID: 7, Secret: "s"}
	rep := c.NewRun("Nightly", "machine")
	t0 := time.Now()
	stop := rep.StartProgress(telemetry.NewRun(nil), func() int { return 1 })
	rep.SendProgressNow(telemetry.NewRun(nil), func() int { return 1 })
	time.Sleep(100 * time.Millisecond)
	stop()
	stop() // idempotent
	if time.Since(t0) > 2*time.Second {
		t.Fatal("the sender blocked its caller")
	}
	if _, err := c.PostRunProgress(rep.RunUUID(), telemetry.NewRun(nil).Sample(time.Now())); err == nil {
		t.Fatal("a dead server must be an error to the sender")
	}
}

// The terminal report carries the telemetry summary; reports without one
// carry no key at all (an older client's shape).
func TestTerminalTelemetryOnTheWire(t *testing.T) {
	r := RunReport{RunUUID: "u", Trigger: "manual", Status: StatusSuccess}
	b, _ := json.Marshal(r)
	if strings.Contains(string(b), "telemetry") {
		t.Fatalf("telemetry key on a report without it: %s", b)
	}
	run := telemetry.NewRun(nil)
	RunTotals{Telemetry: run.Report(time.Now().Add(2 * time.Second))}.into(&r)
	b, _ = json.Marshal(r)
	if !strings.Contains(string(b), `"telemetry":{"version":1`) {
		t.Fatalf("no telemetry: %s", b)
	}
}

// The server's progress_seconds slows this run's sender (§3.3: a noisy fleet
// can be slowed without waiting for a check-in).
func TestServerCanSlowTheSender(t *testing.T) {
	fastProgress(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"applied": true, "progress_seconds": 15})
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, AgentID: 7, Secret: "s"}
	rep := c.NewRun("Nightly", "machine")
	stop := rep.StartProgress(telemetry.NewRun(nil), func() int { return 1 })
	time.Sleep(250 * time.Millisecond) // cadence 1 = 20 ms; the answer asks for 15 = 300 ms
	stop()
	if n := hits.Load(); n < 1 || n > 2 {
		t.Fatalf("%d samples: the server's progress_seconds was not honored", n)
	}
}
