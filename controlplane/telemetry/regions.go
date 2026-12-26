package telemetry

import (
	"math"
	"math/bits"
	"time"
)

// Region profile limits (§4.3): the server rejects past these, so the agent
// never builds past them.
const (
	RegionBytesDefault = 1 << 30 // 1 GiB
	MaxRegions         = 4096
	MaxDisks           = 8
	// MaxReportRegions is what one terminal report may carry over all its
	// disks. At about 60 bytes each it keeps the telemetry under the 64 KiB
	// the server stores, and the report far under the size it accepts at all:
	// with a region per GiB, a success over about 4.4 TiB was refused and the
	// run stayed "running" for good.
	MaxReportRegions = 960
	histBuckets      = 32 // log2 of microseconds: 1 us .. ~1.2 h
)

// Regions accumulates one disk's read times by region (§4.2). It is written
// by ONE goroutine, the disk reader, so it needs no lock; Profile is read
// after the reader finished.
type Regions struct {
	deviceID    string
	sizeBytes   int64
	regionBytes int64
	vss         bool
	bytes       []int64
	readNs      []int64
	maxNs       []int64
	errs        []int32
	hist        [][histBuckets]uint32 // per region: chunk read time histogram
	all         [histBuckets]uint64   // the whole disk's
	// Confounders while this disk was read (§4.4), written by the sampler
	// under Run.mu, not by the reader.
	wallNs, blockedNs, hotNs int64
}

// NewRegions sizes the profile so a disk of any size stays within
// MaxRegions: 1 GiB regions up to 4 TiB, coarser (a whole number of GiB)
// above that, recorded as region_bytes so history stays comparable.
func NewRegions(deviceID string, sizeBytes int64, vss bool) *Regions {
	rb := int64(RegionBytesDefault)
	if n := (sizeBytes + rb - 1) / rb; n > MaxRegions {
		gib := (sizeBytes + int64(MaxRegions)*RegionBytesDefault - 1) / (int64(MaxRegions) * RegionBytesDefault)
		rb = gib * RegionBytesDefault
	}
	n := int((sizeBytes + rb - 1) / rb)
	return &Regions{
		deviceID: deviceID, sizeBytes: sizeBytes, regionBytes: rb, vss: vss,
		bytes: make([]int64, n), readNs: make([]int64, n), maxNs: make([]int64, n),
		errs: make([]int32, n), hist: make([][histBuckets]uint32, n),
	}
}

// coarsen merges neighboring regions until at most limit are left. Called when
// the reader has finished.
func (g *Regions) coarsen(limit int) {
	n := len(g.bytes)
	if limit < 1 || n <= limit {
		return
	}
	f := (n + limit - 1) / limit
	for i := range n {
		j := i / f
		if i%f == 0 {
			g.bytes[j], g.readNs[j], g.maxNs[j], g.errs[j], g.hist[j] = g.bytes[i], g.readNs[i], g.maxNs[i], g.errs[i], g.hist[i]
			continue
		}
		g.bytes[j] += g.bytes[i]
		g.readNs[j] += g.readNs[i]
		g.maxNs[j] = max(g.maxNs[j], g.maxNs[i])
		g.errs[j] += g.errs[i]
		for b := range g.hist[i] {
			g.hist[j][b] += g.hist[i][b]
		}
	}
	m := (n + f - 1) / f
	g.regionBytes *= int64(f)
	g.bytes, g.readNs, g.maxNs, g.errs, g.hist = g.bytes[:m], g.readNs[:m], g.maxNs[:m], g.errs[:m], g.hist[:m]
}

func bucketOf(d time.Duration) int {
	us := uint64(d / time.Microsecond)
	if us == 0 {
		return 0
	}
	return min(histBuckets-1, bits.Len64(us))
}

// Record one read: n bytes at disk offset off, taking d. A read that
// failed or came back short is an error in its region.
func (g *Regions) Record(off int64, n int, d time.Duration, failed bool) {
	if g == nil || off < 0 {
		return
	}
	i := int(off / g.regionBytes)
	if i >= len(g.bytes) {
		return
	}
	g.bytes[i] += int64(n)
	g.readNs[i] += int64(d)
	if int64(d) > g.maxNs[i] {
		g.maxNs[i] = int64(d)
	}
	if failed {
		g.errs[i]++
	}
	b := bucketOf(d)
	g.hist[i][b]++
	g.all[b]++
}

// RegionStat is one region on the wire (§4.3).
type RegionStat struct {
	I        int   `json:"i"`
	MsPerGiB int64 `json:"ms_per_gib"`
	MaxMs    int64 `json:"max_ms"`
	Slow     int   `json:"slow"`
	Err      int   `json:"err"`
}

// DiskProfile is one disk's profile in the terminal report.
type DiskProfile struct {
	DeviceID         string       `json:"device_id"`
	SizeBytes        int64        `json:"size_bytes"`
	RegionBytes      int64        `json:"region_bytes"`
	RunMedianReadBps int64        `json:"run_median_read_bps"`
	VSS              bool         `json:"vss"`
	Regions          []RegionStat `json:"regions"`
	// ReaderBlocked and CPUHot are the shares of this disk's read time the
	// reader spent waiting on the workers and the process spent above 95%
	// CPU; Polluted (either above half) tells the server the read times
	// describe the machine, not the disk, and are left out of drive health.
	ReaderBlocked float64 `json:"reader_blocked"`
	CPUHot        float64 `json:"cpu_hot"`
	Polluted      bool    `json:"polluted"`
}

// Profile summarizes the disk. Regions never read (outside every partition,
// or a run that stopped early) are left out; nil when nothing was read.
func (g *Regions) Profile() *DiskProfile {
	if g == nil {
		return nil
	}
	// The disk's median chunk read time, from the histogram, then "slow"
	// per region = chunks in buckets at least 10x it (§4.2): a bucket is a
	// power of two, so 10x is the median bucket + 4 (16x) conservatively.
	var total uint64
	for _, c := range g.all {
		total += c
	}
	if total == 0 {
		return nil
	}
	var acc uint64
	median := 0
	for b, c := range g.all {
		acc += c
		if acc*2 >= total {
			median = b
			break
		}
	}
	slowFrom := median + 4
	p := &DiskProfile{DeviceID: g.deviceID, SizeBytes: g.sizeBytes, RegionBytes: g.regionBytes, VSS: g.vss}
	var rates []float64
	for i := range g.bytes {
		if g.bytes[i] <= 0 {
			continue
		}
		slow := 0
		for b := slowFrom; b < histBuckets; b++ {
			slow += int(g.hist[i][b])
		}
		// Milliseconds it would take to read a whole GiB at this region's
		// pace. Float: the integer form overflows for slow regions.
		ms := int64(math.Round(float64(g.readNs[i]) / 1e6 * float64(1<<30) / float64(g.bytes[i])))
		p.Regions = append(p.Regions, RegionStat{I: i, MsPerGiB: ms, MaxMs: g.maxNs[i] / 1_000_000, Slow: slow, Err: int(g.errs[i])})
		if g.readNs[i] > 0 {
			rates = append(rates, float64(g.bytes[i])/(float64(g.readNs[i])/1e9))
		}
	}
	if len(p.Regions) == 0 {
		return nil
	}
	if len(rates) > 0 {
		p.RunMedianReadBps = int64(medianOf(rates))
	}
	return p
}

func medianOf(v []float64) float64 {
	s := append([]float64(nil), v...)
	for i := 1; i < len(s); i++ { // insertion sort: a few thousand values, once
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}
