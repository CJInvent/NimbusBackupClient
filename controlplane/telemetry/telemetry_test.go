package telemetry

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const gib = 1 << 30

// Every category, and the throttle-first rule (§5.3), on synthetic windows.
func TestClassifyTable(t *testing.T) {
	sec := time.Second
	cases := []struct {
		name string
		w    Window
		want string
	}{
		{"nothing moved", Window{Wall: 10 * sec, Workers: 8, WireBytes: -1, CPUFraction: -1}, CatUnknown},
		{"storage: workers starve while the reader reads", Window{Wall: 10 * sec, Workers: 8, Read: 9 * sec, Idle: 70 * sec,
			Hash: 5 * sec, Upload: 4 * sec, ReadBytes: 900 << 20, WireBytes: 10 << 20, CPUFraction: 0.2}, CatStorage},
		{"throttle first, even though upload dominates", Window{Wall: 10 * sec, Workers: 8, Read: 1 * sec, Blocked: 8 * sec,
			Idle: 1 * sec, Hash: 4 * sec, Upload: 74 * sec, ReadBytes: 100 << 20, WireBytes: 50_000_000, CPUFraction: 0.1,
			UploadLimitBps: 5_000_000}, CatThrottle},
		{"uplink: workers wait on the network", Window{Wall: 10 * sec, Workers: 8, Read: 1 * sec, Blocked: 8 * sec,
			Idle: 1 * sec, Hash: 4 * sec, Upload: 74 * sec, ReadBytes: 100 << 20, WireBytes: 30_000_000, CPUFraction: 0.1}, CatUplink},
		{"cpu: saturated box, hashing dominates", Window{Wall: 10 * sec, Workers: 8, Read: 2 * sec, Blocked: 7 * sec,
			Idle: 2 * sec, Hash: 60 * sec, Upload: 18 * sec, ReadBytes: 400 << 20, WireBytes: 1 << 20, CPUFraction: 0.97}, CatCPU},
		{"dedup lookups dominate", Window{Wall: 10 * sec, Workers: 8, Read: 2 * sec, Blocked: 7 * sec, Idle: 2 * sec,
			Hash: 10 * sec, Dedup: 60 * sec, Upload: 8 * sec, ReadBytes: 400 << 20, WireBytes: 0, CPUFraction: 0.5}, CatDedup},
		{"balanced: nothing near its limit", Window{Wall: 10 * sec, Workers: 8, Read: 5 * sec, Blocked: 3 * sec, Idle: 30 * sec,
			Hash: 20 * sec, Upload: 25 * sec, ReadBytes: 400 << 20, WireBytes: 1 << 20, CPUFraction: 0.3}, CatBalanced},
	}
	for _, c := range cases {
		got := Classify(c.w)
		if got.Category != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got.Category, c.want)
		}
		if got.Confidence < 0 || got.Confidence > 1 {
			t.Errorf("%s: confidence %v outside 0..1", c.name, got.Confidence)
		}
	}
}

// A throttle the link is NOT at is not the verdict: a slow uplink under a
// generous cap is still the uplink.
func TestThrottleOnlyWhenAtTheCap(t *testing.T) {
	w := Window{Wall: 10 * time.Second, Workers: 8, Read: time.Second, Blocked: 8 * time.Second, Idle: time.Second,
		Hash: 4 * time.Second, Upload: 74 * time.Second, ReadBytes: 100 << 20, WireBytes: 30_000_000, CPUFraction: 0.1,
		UploadLimitBps: 100_000_000}
	if got := Classify(w).Category; got != CatUplink {
		t.Fatalf("got %s, want %s", got, CatUplink)
	}
}

// ETA: null before 30 s and 64 MiB, a number after, smoothed; null again when
// the total is unknown (§3.2).
func TestETAGatingAndSmoothing(t *testing.T) {
	r := NewRun(nil)
	r.start = time.Unix(1000, 0)
	at := func(s int) time.Time { return r.start.Add(time.Duration(s) * time.Second) }
	r.SetProgress(0, 10*gib)
	for s := 0; s <= 20; s++ {
		r.SetProgress(int64(s)*100<<20, 10*gib) // 100 MiB/s
		r.Tick(at(s))
	}
	if p := r.Sample(at(20)); p.EtaSeconds != nil {
		t.Fatalf("ETA before 30 s: %d", *p.EtaSeconds)
	}
	for s := 21; s <= 60; s++ {
		r.SetProgress(int64(s)*100<<20, 10*gib)
		r.Tick(at(s))
	}
	p := r.Sample(at(60))
	if p.EtaSeconds == nil {
		t.Fatal("no ETA after 60 s at a steady rate")
	}
	// 10 GiB at 100 MiB/s, 60 s in: about 42 s left.
	if *p.EtaSeconds < 38 || *p.EtaSeconds > 46 {
		t.Fatalf("ETA %d s, want about 42", *p.EtaSeconds)
	}
	if p.EtaBasis != "window" || p.ReadBps == nil || *p.ReadBps < 100<<20-1<<20 || *p.ReadBps > 100<<20+1<<20 {
		t.Fatalf("basis %q read %v", p.EtaBasis, p.ReadBps)
	}
	// One very slow second barely moves the smoothed ETA.
	r.SetProgress(61*100<<20+1, 10*gib)
	r.Tick(at(61))
	if q := r.Sample(at(61)); q.EtaSeconds == nil || *q.EtaSeconds > *p.EtaSeconds+10 {
		t.Fatalf("one slow second moved the ETA from %d to %v", *p.EtaSeconds, q.EtaSeconds)
	}
	r.SetProgress(62*100<<20, -1)
	r.Tick(at(62))
	if q := r.Sample(at(62)); q.EtaSeconds != nil || q.BytesTotal != nil {
		t.Fatal("an unknown total must give no ETA and a null total")
	}
}

// Measured zero is not unknown: the wire carries null, never an absent key.
func TestProgressWireShape(t *testing.T) {
	r := NewRun(func() int64 { return 0 })
	r.start = time.Unix(0, 0)
	b, _ := json.Marshal(r.Sample(time.Unix(0, 0)))
	s := string(b)
	for _, k := range []string{`"bytes_total":null`, `"eta_seconds":null`, `"bytes_uploaded":0`, `"read_bps":null`, `"seq":1`, `"chunks":{"new":0,"reused":0,"failed":0}`} {
		if !strings.Contains(s, k) {
			t.Errorf("%s missing from %s", k, s)
		}
	}
	if strings.Contains(s, "bottleneck") || strings.Contains(s, `"device"`) {
		t.Errorf("optional members present: %s", s)
	}
	if r.Sample(time.Unix(1, 0)).Seq != 2 {
		t.Error("seq must rise per sample")
	}
}

// A nil run accepts everything: telemetry never costs a backup.
func TestNilRunIsInert(t *testing.T) {
	var r *Run
	r.Start()
	r.SetPhase(PhaseReading)
	r.SetProgress(1, 2)
	r.SetChunks(1, 2, 3)
	r.SetDevice(&Device{ID: "v1:x"})
	r.SetPosition(5)
	r.Tick(time.Now())
	r.Stop()
	if r.Sample(time.Now()) != nil || r.Report(time.Now()) != nil || r.AddDisk("v1:x", 10, false) != nil {
		t.Fatal("a nil run produced something")
	}
	var g *Regions
	g.Record(0, 1, time.Millisecond, false)
	if g.Profile() != nil {
		t.Fatal("a nil profile produced something")
	}
}

// Regions: 1 GiB each, read time per GiB, the slow-chunk count against the
// disk's own median, errors, and unread regions left out (§4.2).
func TestRegionProfile(t *testing.T) {
	g := NewRegions("v1:disk", 4*gib, true)
	chunk := 4 << 20
	for off := int64(0); off < 3*gib; off += int64(chunk) {
		d := 10 * time.Millisecond
		if off >= gib && off < gib+16*int64(chunk) {
			d = 400 * time.Millisecond // 16 chunks, 40x the norm, in region 1
		}
		g.Record(off, chunk, d, false)
	}
	g.Record(2*gib, 512, time.Second, true) // a failed read in region 2
	p := g.Profile()
	if p == nil || p.RegionBytes != gib || len(p.Regions) != 3 || !p.VSS {
		t.Fatalf("profile %+v", p)
	}
	if p.Regions[0].Slow != 0 || p.Regions[1].Slow != 16 || p.Regions[2].Err != 1 {
		t.Fatalf("slow/err: %+v", p.Regions)
	}
	// Region 0: 256 chunks x 10 ms = 2.56 s per GiB.
	if p.Regions[0].MsPerGiB != 2560 || p.Regions[1].MsPerGiB <= p.Regions[0].MsPerGiB {
		t.Fatalf("ms/GiB: %+v", p.Regions)
	}
	if p.Regions[1].MaxMs != 400 {
		t.Fatalf("max ms %d", p.Regions[1].MaxMs)
	}
	if p.RunMedianReadBps <= 0 {
		t.Fatal("no run median")
	}
}

// A disk beyond 4 TiB gets coarser regions so the cap holds.
func TestRegionsStayWithinTheCap(t *testing.T) {
	g := NewRegions("v1:big", 10<<40, false) // 10 TiB
	if len(g.bytes) > MaxRegions || g.regionBytes%gib != 0 || g.regionBytes < 2*gib {
		t.Fatalf("%d regions of %d bytes", len(g.bytes), g.regionBytes)
	}
	if NewRegions("v1:small", 1, false).regionBytes != gib {
		t.Fatal("a small disk keeps 1 GiB regions")
	}
}

// The run's verdict is the category holding the most wall time.
func TestRunVerdictSummary(t *testing.T) {
	r := NewRun(func() int64 { return 0 })
	r.Workers = 8
	r.start = time.Unix(0, 0)
	for s := 0; s <= 40; s++ {
		// Storage-bound throughout: the reader reads, the workers wait.
		r.C.ReadNs.Add(int64(900 * time.Millisecond))
		r.C.WorkerIdleNs.Add(int64(7 * time.Second))
		r.SetProgress(int64(s)*50<<20, 10*gib)
		r.Tick(time.Unix(int64(s), 0))
	}
	rep := r.Report(time.Unix(40, 0))
	if rep.Bottleneck == nil || rep.Bottleneck.Category != CatStorage || rep.Bottleneck.Shares[CatStorage] < 0.9 {
		t.Fatalf("verdict %+v", rep.Bottleneck)
	}
	if rep.Version != Version || rep.ReadBpsAvg == nil {
		t.Fatalf("report %+v", rep)
	}
	if p := r.Sample(time.Unix(40, 0)); p.Bottleneck == nil || p.Bottleneck.Category != CatStorage {
		t.Fatalf("live verdict %+v", p.Bottleneck)
	}
}

// The terminal verdict carries the whole run's evidence (§5.4), and a disk
// read while the reader mostly waited on the workers is marked polluted so
// the server leaves it out of drive health (§4.4).
func TestEvidenceAndPollution(t *testing.T) {
	r := NewRun(func() int64 { return 0 })
	r.Workers = 8
	r.start = time.Unix(0, 0)
	r.SetDevice(&Device{ID: "v1:clean", Path: `\\.\PhysicalDrive0`})
	clean := r.AddDisk("v1:clean", 4*gib, false)
	for s := 0; s <= 20; s++ {
		r.C.ReadNs.Add(int64(900 * time.Millisecond))
		r.C.WorkerIdleNs.Add(int64(7 * time.Second))
		clean.Record(int64(s)*(64<<20), 64<<20, 50*time.Millisecond, false)
		r.SetProgress(int64(s)*64<<20, 8*gib)
		r.Tick(time.Unix(int64(s), 0))
	}
	r.SetDevice(&Device{ID: "v1:busy", Path: `\\.\PhysicalDrive1`})
	busy := r.AddDisk("v1:busy", 4*gib, false)
	for s := 21; s <= 40; s++ {
		// The reader spends most of each second blocked sending to workers.
		r.C.ReadNs.Add(int64(200 * time.Millisecond))
		r.C.ReaderBlockedNs.Add(int64(750 * time.Millisecond))
		r.C.HashNs.Add(int64(7 * time.Second))
		busy.Record(int64(s-21)*(64<<20), 64<<20, 20*time.Millisecond, false)
		r.SetProgress(4*gib+int64(s-21)*64<<20, 8*gib)
		r.Tick(time.Unix(int64(s), 0))
	}
	rep := r.Report(time.Unix(40, 0))
	if len(rep.Disks) != 2 {
		t.Fatalf("disks %+v", rep.Disks)
	}
	if rep.Disks[0].Polluted || !rep.Disks[1].Polluted || rep.Disks[1].ReaderBlocked < 0.5 {
		t.Fatalf("pollution: clean %+v busy %+v", rep.Disks[0], rep.Disks[1])
	}
	ev := rep.Bottleneck.Evidence
	if ev == nil || ev.ReadBps <= 0 || ev.ReaderBusy <= 0 || ev.HashShare <= 0 {
		t.Fatalf("evidence %+v", ev)
	}
	b, _ := json.Marshal(rep)
	for _, k := range []string{`"evidence":`, `"polluted":true`, `"reader_blocked":`, `"cpu_hot":`} {
		if !strings.Contains(string(b), k) {
			t.Fatalf("wire lacks %s: %s", k, b)
		}
	}
}

// The hot path's cost (§2.5): what the engine adds per chunk.
func BenchmarkHotPathPerChunk(b *testing.B) {
	r := NewRun(nil)
	g := r.AddDisk("v1:bench", 1<<40, false)
	off := int64(0)
	for i := 0; i < b.N; i++ {
		t0 := time.Now()
		d := time.Since(t0)
		r.C.ReadNs.Add(int64(d))
		r.C.HashNs.Add(int64(d))
		r.C.UploadNs.Add(int64(d))
		g.Record(off, 4<<20, d, false)
		off = (off + 4<<20) % (1 << 40)
	}
}
