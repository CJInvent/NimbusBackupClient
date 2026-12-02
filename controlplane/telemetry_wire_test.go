package controlplane

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
	"time"

	"controlplane/telemetry"
)

// Wire shapes transcribed BY HAND from NimbusControl docs/AGENT-API.md
// ("POST /api/agent/v1/runs/{uuid}/progress", "telemetry on the terminal
// report", and the check-in policy block), not derived from the structs: a
// renamed field must fail here, where the contract is written down, rather
// than on the server as a 400 nobody reads (docs/V4-RUN-TELEMETRY.md §6.1
// item 7).

// The progress sample's keys, exactly as the document's example lists them.
var docProgressKeys = []string{
	"seq", "sampled_at", "phase", "bytes_done", "bytes_total", "bytes_uploaded",
	"read_bps", "upload_bps", "read_bps_avg", "upload_bps_avg", "elapsed_seconds",
	"eta_seconds", "eta_basis", "device", "position_bytes", "chunks", "bottleneck",
}

func keysOf(t *testing.T, v any) []string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestProgressWireMatchesTheDocument(t *testing.T) {
	r := telemetry.NewRun(func() int64 { return 5 << 20 })
	r.Workers = 8
	r.SetPhase(telemetry.PhaseReading)
	r.SetDevice(&telemetry.Device{ID: "v1:abc", Path: `\\.\PhysicalDrive0`})
	r.SetPosition(4 << 30)
	r.SetProgress(4<<30, 80<<30)
	r.SetChunks(10, 90, 0)
	start := time.Now()
	for s := 0; s <= 40; s++ {
		r.C.ReadNs.Add(int64(900 * time.Millisecond))
		r.C.WorkerIdleNs.Add(int64(7 * time.Second))
		r.SetProgress(int64(s)*(256<<20), 80<<30)
		r.Tick(start.Add(time.Duration(s) * time.Second))
	}
	p := r.Sample(start.Add(40 * time.Second))
	got := keysOf(t, p)
	want := append([]string(nil), docProgressKeys...)
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("progress keys\n got  %v\n want %v (AGENT-API.md)", got, want)
	}
	raw, _ := json.Marshal(p)
	for _, frag := range []string{`"phase":"reading"`, `"device":{"id":"v1:abc","path":`, `"chunks":{"new":10,"reused":90,"failed":0}`,
		`"bottleneck":{"now":"storage_read","confidence":`, `"eta_basis":"window"`} {
		if !strings.Contains(string(raw), frag) {
			t.Errorf("progress lacks %s: %s", frag, raw)
		}
	}
	// The sampled_at the server parses: RFC 3339.
	if _, err := time.Parse(time.RFC3339, p.SampledAt); err != nil {
		t.Errorf("sampled_at %q is not RFC 3339: %v", p.SampledAt, err)
	}
}

// The phases and categories the server accepts, as the document lists them.
func TestTelemetryVocabulariesMatchTheDocument(t *testing.T) {
	phases := map[string]bool{"connecting": true, "vss": true, "reading": true, "finalizing": true}
	for _, ph := range []string{telemetry.PhaseConnecting, telemetry.PhaseVSS, telemetry.PhaseReading, telemetry.PhaseFinalizing} {
		if !phases[ph] {
			t.Errorf("phase %q is not in AGENT-API.md", ph)
		}
	}
	cats := map[string]bool{"storage_read": true, "cpu": true, "memory_dedup": true, "network_uplink": true,
		"server_pbs": true, "policy_throttle": true, "balanced": true, "unknown": true}
	for _, c := range []string{telemetry.CatStorage, telemetry.CatCPU, telemetry.CatDedup, telemetry.CatUplink,
		telemetry.CatServer, telemetry.CatThrottle, telemetry.CatBalanced, telemetry.CatUnknown} {
		if !cats[c] {
			t.Errorf("category %q is not in AGENT-API.md", c)
		}
	}
}

func TestTerminalTelemetryWireMatchesTheDocument(t *testing.T) {
	r := telemetry.NewRun(func() int64 { return 1 << 20 })
	r.Workers = 8
	start := time.Now()
	r.SetDevice(&telemetry.Device{ID: "v1:disk", Path: `\\.\PhysicalDrive0`})
	g := r.AddDisk("v1:disk", 4<<30, true)
	for s := 0; s <= 10; s++ {
		r.C.ReadNs.Add(int64(900 * time.Millisecond))
		r.C.WorkerIdleNs.Add(int64(7 * time.Second))
		g.Record(int64(s)*(64<<20), 64<<20, 30*time.Millisecond, false)
		r.SetProgress(int64(s)*(64<<20), 4<<30)
		r.Tick(start.Add(time.Duration(s) * time.Second))
	}
	rep := r.Report(start.Add(10 * time.Second))
	wantTop := []string{"bottleneck", "disks", "read_bps_avg", "upload_bps_avg", "version"}
	if got := keysOf(t, rep); strings.Join(got, ",") != strings.Join(wantTop, ",") {
		t.Fatalf("telemetry keys %v, want %v", got, wantTop)
	}
	wantDisk := []string{"cpu_hot", "device_id", "polluted", "reader_blocked", "region_bytes", "regions",
		"run_median_read_bps", "size_bytes", "vss"}
	if got := keysOf(t, rep.Disks[0]); strings.Join(got, ",") != strings.Join(wantDisk, ",") {
		t.Fatalf("disk keys %v, want %v", got, wantDisk)
	}
	if got := keysOf(t, rep.Disks[0].Regions[0]); strings.Join(got, ",") != "err,i,max_ms,ms_per_gib,slow" {
		t.Fatalf("region keys %v", got)
	}
	if got := keysOf(t, rep.Bottleneck); strings.Join(got, ",") != "confidence,evidence,shares,verdict" {
		t.Fatalf("bottleneck keys %v", got)
	}
	ev := keysOf(t, rep.Bottleneck.Evidence)
	for _, k := range []string{"reader_busy", "reader_wait", "workers_idle", "hash", "dedup", "upload", "cpu", "read_bps", "wire_bps"} {
		if !contains(ev, k) {
			t.Errorf("evidence lacks %s: %v", k, ev)
		}
	}
	// It rides on the terminal report as `telemetry`, absent when none.
	raw, _ := json.Marshal(RunReport{Telemetry: rep})
	if !strings.Contains(string(raw), `"telemetry":{"version":1`) {
		t.Errorf("run report lacks telemetry: %s", raw)
	}
	none, _ := json.Marshal(RunReport{})
	if strings.Contains(string(none), "telemetry") {
		t.Errorf("an absent telemetry must be omitted: %s", none)
	}
}

func TestRunProgressPolicyIsRead(t *testing.T) {
	var p Policy
	if err := json.Unmarshal([]byte(`{"run_progress_seconds":15}`), &p); err != nil || p.RunProgressSeconds != 15 {
		t.Fatalf("policy.run_progress_seconds not read: %+v %v", p, err)
	}
	if (Policy{}).RunProgressSeconds != 0 {
		t.Fatal("an older server (no field) must mean progress OFF")
	}
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
