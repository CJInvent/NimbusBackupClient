// Package telemetry measures a running backup for the control plane
// (NimbusControl docs/V4-RUN-TELEMETRY.md): live progress with speeds and an
// ETA (Part A), the read time of every region of a disk (Part B), and which
// stage of the pipeline is the limit (Part C).
//
// The principles that shape every line here (§2 of the spec):
//
//   - Telemetry never costs a backup. Every method is nil-safe, nothing here
//     returns an error into the engine, and a measurement that cannot be taken
//     is simply absent.
//   - Measured zero is not unknown: wire fields that can be "not known yet"
//     are pointers without omitempty.
//   - Cheap in the hot path: the engine's per-chunk cost is a handful of
//     atomic adds and two monotonic clock reads. No mutex, no allocation, no
//     I/O per chunk. Everything else happens on a 1 Hz ticker.
//   - One owner per fact: speed, ETA and the verdict are computed here, once;
//     the server stores and shows them.
//
// Pure Go and platform-neutral except process CPU time (cpu_*.go), so the
// arithmetic is table-tested on any machine.
package telemetry

import (
	"math"
	"sync"
	"sync/atomic"
	"time"
)

// Version of the terminal report's shape (§4.3).
const Version = 1

// Phases a progress sample may carry.
const (
	PhaseConnecting = "connecting"
	PhaseVSS        = "vss"
	PhaseReading    = "reading"
	PhaseFinalizing = "finalizing"
)

const (
	// rateWindow is the trailing window speeds are measured over (§3.1).
	rateWindow = 30 * time.Second
	// verdictWindow is how far back one classification looks (§5.2).
	verdictWindow = 10 * time.Second
	// etaMinElapsed and etaMinBytes gate the ETA (§3.2): never a number the
	// agent cannot support.
	etaMinElapsed = 30 * time.Second
	etaMinBytes   = 64 << 20
	// etaAlpha smooths the ETA so one slow chunk does not make it jump.
	etaAlpha = 0.2
	ringSize = 64 // > rateWindow at 1 Hz, with room
)

// Counters are the pipeline's stage timers, in nanoseconds, added to from
// the hot path (§5.2). Fields are exported so the engine can Add to them
// directly; read them only through a Run.
type Counters struct {
	ReadNs          atomic.Int64 // inside the disk read call
	ReaderBlockedNs atomic.Int64 // reader waiting to hand a chunk downstream
	WorkerIdleNs    atomic.Int64 // workers waiting for a chunk (summed)
	HashNs          atomic.Int64 // hashing (summed over workers)
	DedupNs         atomic.Int64 // known-chunk lookup, lock included
	UploadNs        atomic.Int64 // compress + encrypt + send (summed)
}

type counterSnap struct {
	read, blocked, idle, hash, dedup, upload int64
}

func (c *Counters) snap() counterSnap {
	return counterSnap{c.ReadNs.Load(), c.ReaderBlockedNs.Load(), c.WorkerIdleNs.Load(),
		c.HashNs.Load(), c.DedupNs.Load(), c.UploadNs.Load()}
}

type tick struct {
	at       time.Time // monotonic
	done     int64
	uploaded int64
	c        counterSnap
	cpu      time.Duration // process CPU time so far, or -1
}

// Run is one backup's measurements. The zero value is not usable; NewRun.
// A nil *Run accepts every call and records nothing.
type Run struct {
	C Counters

	// Workers is the number of parallel pipeline workers (stage utilization
	// divides by it). Set once before Start.
	Workers int
	// UploadLimitBps is a configured upload cap (0 = none): a throttle is a
	// bottleneck in its own right, and is reported first (§5.3).
	UploadLimitBps int64

	start       time.Time
	done        atomic.Int64
	total       atomic.Int64 // -1 = unknown
	uploadedFn  atomic.Pointer[func() int64]
	uploadedVal atomic.Int64 // used when no function is set; -1 = unknown
	chunksNew   atomic.Int64
	chunksOld   atomic.Int64
	chunksBad   atomic.Int64
	position    atomic.Int64
	seq         atomic.Int64

	mu       sync.Mutex // guards everything below; never taken on the hot path
	phase    string
	device   *Device
	ring     [ringSize]tick
	n        int // ticks recorded
	eta      float64
	etaSet   bool
	shares   map[string]time.Duration
	first    tick // the run's first tick: Report's whole-run evidence window
	lastNow  Bottleneck
	disks    []*Regions
	stop     chan struct{}
	stopOnce sync.Once
}

// Device names the disk being read (image backups).
type Device struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

// NewRun starts measuring. uploaded reports wire bytes sent so far (the PBS
// client's counter); nil means "not reported".
func NewRun(uploaded func() int64) *Run {
	r := &Run{start: time.Now(), Workers: 1, shares: map[string]time.Duration{}}
	r.total.Store(-1)
	r.uploadedVal.Store(-1)
	if uploaded != nil {
		r.uploadedFn.Store(&uploaded)
	}
	return r
}

// SetUploadedFunc names the wire-byte counter once it exists (the PBS
// client is created inside the engine).
func (r *Run) SetUploadedFunc(f func() int64) {
	if r == nil || f == nil {
		return
	}
	r.uploadedFn.Store(&f)
}

// SetUploaded records wire bytes from an engine that reports them as a
// value (the directory engine's stats). Ignored once a function is set.
func (r *Run) SetUploaded(n int64) {
	if r == nil {
		return
	}
	r.uploadedVal.Store(n)
}

// uploaded is the wire bytes so far, or -1.
func (r *Run) uploaded() int64 {
	if f := r.uploadedFn.Load(); f != nil {
		return (*f)()
	}
	return r.uploadedVal.Load()
}

// Start runs the 1 Hz sampler until Stop. Safe to call once.
func (r *Run) Start() {
	if r == nil {
		return
	}
	r.mu.Lock()
	if r.stop != nil {
		r.mu.Unlock()
		return
	}
	r.stop = make(chan struct{})
	stop := r.stop
	r.mu.Unlock()
	r.Tick(time.Now())
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case now := <-t.C:
				r.Tick(now)
			}
		}
	}()
}

// Stop ends the sampler. Idempotent.
func (r *Run) Stop() {
	if r == nil {
		return
	}
	r.mu.Lock()
	stop := r.stop
	r.mu.Unlock()
	if stop != nil {
		r.stopOnce.Do(func() { close(stop) })
	}
}

// SetPhase records the pipeline phase (PhaseReading, ...).
func (r *Run) SetPhase(p string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.phase = p
	r.mu.Unlock()
}

// SetDevice names the disk now being read, or nil.
func (r *Run) SetDevice(d *Device) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.device = d
	r.mu.Unlock()
}

// SetPosition is the offset within the current device.
func (r *Run) SetPosition(off int64) {
	if r == nil {
		return
	}
	r.position.Store(off)
}

// SetProgress records bytes processed and the total (total < 0 = unknown).
func (r *Run) SetProgress(done, total int64) {
	if r == nil {
		return
	}
	r.done.Store(done)
	r.total.Store(total)
}

// SetChunks records the chunk counts.
func (r *Run) SetChunks(newC, reused, failed int64) {
	if r == nil {
		return
	}
	r.chunksNew.Store(newC)
	r.chunksOld.Store(reused)
	r.chunksBad.Store(failed)
}

// AddDisk starts a region profile for one disk (image backups only).
func (r *Run) AddDisk(deviceID string, sizeBytes int64, vss bool) *Regions {
	if r == nil || deviceID == "" || sizeBytes <= 0 {
		return nil
	}
	g := NewRegions(deviceID, sizeBytes, vss)
	r.mu.Lock()
	if len(r.disks) < MaxDisks {
		r.disks = append(r.disks, g)
	} else {
		g = nil
	}
	r.mu.Unlock()
	return g
}

// Tick records one sample (the 1 Hz sampler calls it; tests call it with
// synthetic times).
func (r *Run) Tick(now time.Time) {
	if r == nil {
		return
	}
	up := r.uploaded()
	t := tick{at: now, done: r.done.Load(), uploaded: up, c: r.C.snap(), cpu: processCPU()}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.n == 0 {
		r.first = t
	}
	// This second's confounders, charged to the disk being read (§4.4): a
	// read timed while the reader mostly waited on the workers, or while the
	// process had the CPU pinned, does not describe the disk.
	if r.n > 0 && r.device != nil && len(r.disks) > 0 {
		prev := r.ring[(r.n-1)%ringSize]
		if dt := t.at.Sub(prev.at); dt > 0 {
			g := r.disks[len(r.disks)-1]
			g.wallNs += int64(dt)
			g.blockedNs += t.c.blocked - prev.c.blocked
			if w := windowOf(prev, t, r.Workers, r.UploadLimitBps); w.CPUFraction > 0.95 {
				g.hotNs += int64(dt)
			}
		}
	}
	r.ring[r.n%ringSize] = t
	r.n++
	// ETA, smoothed (§3.2).
	if eta, ok := r.rawETA(now, t); ok {
		if !r.etaSet {
			r.eta, r.etaSet = eta, true
		} else {
			r.eta = etaAlpha*eta + (1-etaAlpha)*r.eta
		}
	} else {
		r.etaSet = false
	}
	// The verdict over the last few seconds, and the run's tally of it.
	if prev, ok := r.back(now, verdictWindow); ok {
		v := Classify(windowOf(prev, t, r.Workers, r.UploadLimitBps))
		r.lastNow = v
		r.shares[v.Category] += t.at.Sub(r.ring[(r.n-2+ringSize)%ringSize].at)
	}
}

// back returns the newest tick at least d older than now (caller holds mu).
func (r *Run) back(now time.Time, d time.Duration) (tick, bool) {
	for i := 1; i < r.n && i < ringSize; i++ {
		t := r.ring[(r.n-1-i)%ringSize]
		if now.Sub(t.at) >= d {
			return t, true
		}
	}
	if r.n > 1 {
		oldest := r.ring[(max(0, r.n-ringSize))%ringSize]
		if now.Sub(oldest.at) > 0 {
			return oldest, true
		}
	}
	return tick{}, false
}

func (r *Run) readRate(now time.Time, t tick) (float64, bool) {
	prev, ok := r.back(now, rateWindow)
	if !ok {
		return 0, false
	}
	dt := t.at.Sub(prev.at).Seconds()
	if dt <= 0 {
		return 0, false
	}
	return float64(t.done-prev.done) / dt, true
}

func (r *Run) rawETA(now time.Time, t tick) (float64, bool) {
	total := r.total.Load()
	if total < 0 || now.Sub(r.start) < etaMinElapsed || t.done < etaMinBytes {
		return 0, false
	}
	rate, ok := r.readRate(now, t)
	if !ok || rate <= 0 {
		return 0, false
	}
	return float64(max(0, total-t.done)) / rate, true
}

// Bottleneck is the live verdict (§5.4).
type Bottleneck struct {
	Category   string  `json:"now"`
	Confidence float64 `json:"confidence"`
}

// Chunks are the chunk counts on the wire.
type Chunks struct {
	New    int64 `json:"new"`
	Reused int64 `json:"reused"`
	Failed int64 `json:"failed"`
}

// Progress is one live sample, POST /api/agent/v1/runs/{uuid}/progress
// (§3.3). Pointers without omitempty are "not known yet" (null).
type Progress struct {
	Seq            int64       `json:"seq"`
	SampledAt      string      `json:"sampled_at"`
	Phase          string      `json:"phase"`
	BytesDone      int64       `json:"bytes_done"`
	BytesTotal     *int64      `json:"bytes_total"`
	BytesUploaded  *int64      `json:"bytes_uploaded"`
	ReadBps        *int64      `json:"read_bps"`
	UploadBps      *int64      `json:"upload_bps"`
	ReadBpsAvg     *int64      `json:"read_bps_avg"`
	UploadBpsAvg   *int64      `json:"upload_bps_avg"`
	ElapsedSeconds int64       `json:"elapsed_seconds"`
	EtaSeconds     *int64      `json:"eta_seconds"`
	EtaBasis       string      `json:"eta_basis,omitempty"`
	Device         *Device     `json:"device,omitempty"`
	PositionBytes  *int64      `json:"position_bytes"`
	Chunks         Chunks      `json:"chunks"`
	Bottleneck     *Bottleneck `json:"bottleneck,omitempty"`
}

func i64p(v int64) *int64 { return &v }

// Sample builds the current progress sample. Each call takes the next seq.
func (r *Run) Sample(now time.Time) *Progress {
	return r.sample(now, true)
}

// Peek is the same sample without taking a seq: the machine's own GUI reads
// it (§6.1 item 8), so the machine and the portal show the same numbers and
// the GUI's polling cannot make the server see gaps in seq.
func (r *Run) Peek(now time.Time) *Progress {
	return r.sample(now, false)
}

func (r *Run) sample(now time.Time, advance bool) *Progress {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	seq := r.seq.Load()
	if advance {
		seq = r.seq.Add(1)
	}
	p := &Progress{
		Seq:            seq,
		SampledAt:      now.UTC().Format(time.RFC3339),
		Phase:          r.phase,
		BytesDone:      r.done.Load(),
		ElapsedSeconds: int64(now.Sub(r.start).Seconds()),
		Chunks:         Chunks{r.chunksNew.Load(), r.chunksOld.Load(), r.chunksBad.Load()},
	}
	if p.Phase == "" {
		p.Phase = PhaseReading
	}
	if t := r.total.Load(); t >= 0 {
		p.BytesTotal = i64p(t)
	}
	up := r.uploaded()
	if up >= 0 {
		p.BytesUploaded = i64p(up)
	}
	if r.n > 0 {
		last := r.ring[(r.n-1)%ringSize]
		if prev, ok := r.back(last.at, rateWindow); ok {
			if dt := last.at.Sub(prev.at).Seconds(); dt > 0 {
				p.ReadBps = i64p(int64(float64(last.done-prev.done) / dt))
				if last.uploaded >= 0 && prev.uploaded >= 0 {
					p.UploadBps = i64p(int64(float64(last.uploaded-prev.uploaded) / dt))
				}
			}
		}
	}
	if el := now.Sub(r.start).Seconds(); el >= 1 {
		p.ReadBpsAvg = i64p(int64(float64(p.BytesDone) / el))
		if up >= 0 {
			p.UploadBpsAvg = i64p(int64(float64(up) / el))
		}
	}
	if r.etaSet {
		p.EtaSeconds = i64p(int64(math.Round(r.eta)))
		p.EtaBasis = "window"
	}
	if r.device != nil {
		d := *r.device
		p.Device = &d
		p.PositionBytes = i64p(r.position.Load())
	}
	if r.lastNow.Category != "" {
		b := r.lastNow
		p.Bottleneck = &b
	}
	return p
}

// Report is the terminal telemetry carried on the final run report (§4.3,
// §5.4): durable where the progress stream is lossy.
type Report struct {
	Version    int            `json:"version"`
	Disks      []*DiskProfile `json:"disks,omitempty"`
	Bottleneck *Verdict       `json:"bottleneck,omitempty"`
	// ReadBpsAvg / UploadBpsAvg summarize the run (§3.5 final summary).
	ReadBpsAvg   *int64 `json:"read_bps_avg"`
	UploadBpsAvg *int64 `json:"upload_bps_avg"`
}

// Report builds the terminal summary. Call after the engine finished.
func (r *Run) Report(now time.Time) *Report {
	if r == nil {
		return nil
	}
	out := &Report{Version: Version}
	if el := now.Sub(r.start).Seconds(); el >= 1 {
		out.ReadBpsAvg = i64p(int64(float64(r.done.Load()) / el))
		if up := r.uploaded(); up >= 0 {
			out.UploadBpsAvg = i64p(int64(float64(up) / el))
		}
	}
	r.mu.Lock()
	disks := append([]*Regions(nil), r.disks...)
	shares := make(map[string]time.Duration, len(r.shares))
	for k, v := range r.shares {
		shares[k] = v
	}
	last := r.lastNow
	type conf struct{ blocked, hot float64 }
	confs := make([]conf, len(disks))
	for i, d := range disks {
		if d.wallNs > 0 {
			confs[i] = conf{float64(d.blockedNs) / float64(d.wallNs), float64(d.hotNs) / float64(d.wallNs)}
		}
	}
	var ev *Evidence
	if r.n > 1 {
		lastTick := r.ring[(r.n-1)%ringSize]
		_, e := classify(windowOf(r.first, lastTick, r.Workers, r.UploadLimitBps))
		ev = &e
	}
	r.mu.Unlock()
	for i, d := range disks {
		d.coarsen(MaxReportRegions / len(disks))
		if p := d.Profile(); p != nil {
			p.ReaderBlocked, p.CPUHot = round2(confs[i].blocked), round2(confs[i].hot)
			p.Polluted = confs[i].blocked > 0.5 || confs[i].hot > 0.5
			out.Disks = append(out.Disks, p)
		}
	}
	out.Bottleneck = summarize(shares, last)
	if out.Bottleneck != nil {
		out.Bottleneck.Evidence = ev
	}
	return out
}
