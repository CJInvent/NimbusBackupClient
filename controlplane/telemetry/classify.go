package telemetry

import (
	"math"
	"runtime"
	"sort"
	"time"
)

// Categories, a closed set (§5.3). Stored server-side as text.
const (
	CatThrottle = "policy_throttle"
	CatStorage  = "storage_read"
	CatCPU      = "cpu"
	CatDedup    = "memory_dedup"
	CatUplink   = "network_uplink"
	CatServer   = "server_pbs"
	CatBalanced = "balanced"
	CatUnknown  = "unknown"
)

// Window is what one classification sees: the stage time spent over a span
// of wall time, the throughput over it, and the box's CPU.
type Window struct {
	Wall      time.Duration
	Workers   int
	Read      time.Duration // reader inside the read call
	Blocked   time.Duration // reader waiting for workers to take a chunk
	Idle      time.Duration // workers waiting for a chunk (summed)
	Hash      time.Duration // summed over workers
	Dedup     time.Duration
	Upload    time.Duration // compress + encrypt + send, summed
	ReadBytes int64
	WireBytes int64 // -1 = not measured
	// CPUFraction is the process's CPU time over wall time divided by the
	// number of CPUs (0..1), or -1 when not measured.
	CPUFraction    float64
	UploadLimitBps int64
}

func windowOf(prev, cur tick, workers int, limit int64) Window {
	w := Window{
		Wall:           cur.at.Sub(prev.at),
		Workers:        max(1, workers),
		Read:           time.Duration(cur.c.read - prev.c.read),
		Blocked:        time.Duration(cur.c.blocked - prev.c.blocked),
		Idle:           time.Duration(cur.c.idle - prev.c.idle),
		Hash:           time.Duration(cur.c.hash - prev.c.hash),
		Dedup:          time.Duration(cur.c.dedup - prev.c.dedup),
		Upload:         time.Duration(cur.c.upload - prev.c.upload),
		ReadBytes:      cur.done - prev.done,
		WireBytes:      -1,
		CPUFraction:    -1,
		UploadLimitBps: limit,
	}
	if cur.uploaded >= 0 && prev.uploaded >= 0 {
		w.WireBytes = cur.uploaded - prev.uploaded
	}
	if cur.cpu >= 0 && prev.cpu >= 0 && w.Wall > 0 {
		w.CPUFraction = float64(cur.cpu-prev.cpu) / float64(w.Wall) / float64(runtime.NumCPU())
	}
	return w
}

// Evidence is what a verdict rests on, shown beside it (§5.3: a label an
// operator cannot check is a guess with a confident face).
type Evidence struct {
	ReaderBusy  float64 `json:"reader_busy"`  // share of wall time reading
	ReaderWait  float64 `json:"reader_wait"`  // share waiting on workers
	WorkersIdle float64 `json:"workers_idle"` // share of worker time idle
	HashShare   float64 `json:"hash"`         // of worker time
	DedupShare  float64 `json:"dedup"`
	UploadShare float64 `json:"upload"`
	CPU         float64 `json:"cpu"` // -1 = not measured
	ReadBps     int64   `json:"read_bps"`
	WireBps     int64   `json:"wire_bps"` // -1 = not measured
	LimitBps    int64   `json:"limit_bps,omitempty"`
}

// Classify gives one window its verdict, in the spec's decision order.
func Classify(w Window) Bottleneck {
	b, _ := classify(w)
	return b
}

func classify(w Window) (Bottleneck, Evidence) {
	ev := Evidence{CPU: w.CPUFraction, WireBps: -1, LimitBps: w.UploadLimitBps}
	wall := w.Wall.Seconds()
	if wall <= 0 {
		return Bottleneck{CatUnknown, 0}, ev
	}
	workerTime := wall * float64(max(1, w.Workers))
	ev.ReaderBusy = clamp01(w.Read.Seconds() / wall)
	ev.ReaderWait = clamp01(w.Blocked.Seconds() / wall)
	ev.WorkersIdle = clamp01(w.Idle.Seconds() / workerTime)
	ev.HashShare = clamp01(w.Hash.Seconds() / workerTime)
	ev.DedupShare = clamp01(w.Dedup.Seconds() / workerTime)
	ev.UploadShare = clamp01(w.Upload.Seconds() / workerTime)
	ev.ReadBps = int64(float64(w.ReadBytes) / wall)
	if w.WireBytes >= 0 {
		ev.WireBps = int64(float64(w.WireBytes) / wall)
	}
	if w.ReadBytes <= 0 && w.Read == 0 && w.Upload == 0 {
		return Bottleneck{CatUnknown, 0}, ev // nothing moved: no evidence
	}
	busiestWorker := max(ev.HashShare, ev.DedupShare, ev.UploadShare)

	// 1. A configured throttle, first: it is not a fault and must not read
	// as a slow network.
	if w.UploadLimitBps > 0 && ev.WireBps >= 0 && ev.UploadShare >= busiestWorker &&
		math.Abs(float64(ev.WireBps-w.UploadLimitBps)) <= 0.1*float64(w.UploadLimitBps) {
		return Bottleneck{CatThrottle, 0.9}, ev
	}
	// 2. Storage: the workers starve while the reader reads.
	if ev.WorkersIdle > 0.4 && ev.ReaderBusy >= ev.ReaderWait {
		return Bottleneck{CatStorage, round2(0.5 + 0.5*min(ev.WorkersIdle, ev.ReaderBusy))}, ev
	}
	// 3. CPU: the box is saturated and hashing plus compressing dominate.
	if w.CPUFraction > 0.9 && ev.HashShare+ev.DedupShare > ev.UploadShare/2 {
		return Bottleneck{CatCPU, round2(min(1, w.CPUFraction))}, ev
	}
	// The reader waits on the workers from here on: something downstream.
	if ev.UploadShare >= busiestWorker && ev.UploadShare > 0.5 {
		// 4. Uplink versus the server: without a link-rate estimate the two
		// cannot be told apart reliably, so the uplink is named with reduced
		// confidence ("network or server" in the portal).
		return Bottleneck{CatUplink, round2(0.4 + 0.4*ev.UploadShare)}, ev
	}
	if ev.DedupShare >= busiestWorker && ev.DedupShare > 0.5 {
		return Bottleneck{CatDedup, round2(0.5 + 0.4*ev.DedupShare)}, ev
	}
	if ev.HashShare >= busiestWorker && ev.HashShare > 0.7 {
		return Bottleneck{CatCPU, round2(0.4 + 0.4*ev.HashShare)}, ev
	}
	if max(ev.ReaderBusy, busiestWorker) < 0.7 {
		return Bottleneck{CatBalanced, 0.6}, ev
	}
	return Bottleneck{CatUnknown, 0.2}, ev
}

// Verdict is the run's summary (§5.4): the category holding the most wall
// time, its share of the run, and every category's share.
type Verdict struct {
	Category   string             `json:"verdict"`
	Confidence float64            `json:"confidence"`
	Shares     map[string]float64 `json:"shares"`
	// Evidence is the whole run's: the same measurements over the run's
	// first to last tick, so the label can be checked (§5.4).
	Evidence *Evidence `json:"evidence,omitempty"`
}

func summarize(shares map[string]time.Duration, _ Bottleneck) *Verdict {
	var total time.Duration
	for _, d := range shares {
		total += d
	}
	if total <= 0 {
		return nil
	}
	keys := make([]string, 0, len(shares))
	for k := range shares {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	v := &Verdict{Shares: map[string]float64{}}
	var best time.Duration
	for _, k := range keys {
		s := round2(float64(shares[k]) / float64(total))
		v.Shares[k] = s
		if shares[k] > best && k != CatUnknown {
			best, v.Category = shares[k], k
		}
	}
	if v.Category == "" {
		v.Category = CatUnknown
	}
	v.Confidence = v.Shares[v.Category]
	return v
}

func clamp01(f float64) float64 { return max(0, min(1, f)) }
func round2(f float64) float64  { return math.Round(f*100) / 100 }
