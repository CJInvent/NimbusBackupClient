package main

import (
	"bytes"
	"context"
	"controlplane/telemetry"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"controlplane"
	"pbscommon"
	"retry"
	"security"
	"snapshot"
)

// BackupOptions contains all parameters for a backup operation
type BackupOptions struct {
	ValidateSource  func(uintptr, string) error
	BaseURL         string
	AuthID          string
	Secret          string
	Datastore       string
	Namespace       string
	CertFingerprint string
	// DataPath: set when the target came from a data-path grant (machine
	// certificate, instances to try). nil for a direct PBS connection.
	DataPath   *pbscommon.DataPath
	BackupDirs []string // Multiple directories or drives to backup
	// RequestedDisks are a disk backup's targets as asked ("boot",
	// "device:..."), before BackupDirs resolved them to paths: the history's
	// "Run again" sends these.
	RequestedDisks []string
	BackupID       string
	// SourceIDs, when set (data path mode), is the backup-id the SERVER
	// assigned each directory, and the only id each may be written under:
	// it replaces both the caller's BackupID and GenerateBackupID.
	SourceIDs       map[string]string
	BackupType      string // "host" for directory, "vm" for machine
	UseVSS          bool
	Compression     string   // Compression level: "fastest", "default", "better", "best"
	ExcludeList     []string // User-configured exclusion patterns applied by the PXAR writer (H-04)
	UploadLimitMbps float64  // Upload bandwidth cap in megabits/s (0 = unlimited)
	// BackupKey is the raw 32-byte org backup key, or nil to back up in the
	// clear. NIL MEANS "THIS ORG DOES NOT ENCRYPT" AND NOTHING ELSE — the
	// engines take it at face value, because every other answer (key
	// unavailable, storage unreadable, org unknown) has already been turned
	// into a refusal by the gate before options are assembled. An engine that
	// second-guessed this would be a second place that decides whether a
	// customer's data is encrypted.
	BackupKey []byte
	// EscrowBlob is the server-produced rsa-encrypted.key.blob for BackupKey.
	// Written beside the snapshot so it can be recovered from the org's master
	// private key alone, with stock proxmox-backup-client and none of our
	// software. Required whenever BackupKey is set.
	EscrowBlob []byte
	// Ctx stops the backup mid-stream. When it is cancelled the engine's reader
	// loop aborts BEFORE the index is committed (PBS then discards the incomplete
	// backup) and the deferred VSS Release removes the shadow copy and its
	// symlink — a stop leaves nothing behind. Nil means no cancellation.
	Ctx        context.Context
	OnProgress func(percent float64, message string)
	OnComplete func(success bool, message string)
	// OnResult delivers the full structured result (Group 0 contract). It is
	// additive: OnComplete keeps firing with the success bool for existing
	// consumers. OnResult is the source the sidecar (Group 1) and rich history read.
	OnResult func(*BackupStatus)
	// Telemetry measures this run for the control plane (live progress, the
	// bottleneck, each disk's read profile; NimbusControl
	// docs/V4-RUN-TELEMETRY.md). Set by attachControlPlaneHooks when a
	// control plane is configured; nil otherwise, and every use is nil-safe.
	Telemetry *telemetry.Run

	// OnStats delivers structured live progress so the GUI can show real
	// statistics instead of parsing them out of the progress message string.
	OnStats func(*BackupProgressStats)
	// OnPhase reports lifecycle phases to the control plane. The only phase
	// today is "running", emitted at the moment the backup is CONFIRMED in
	// progress: for VSS jobs that is when the shadow copy exists (inside the
	// CreateVSSSnapshot callback), for non-VSS jobs when reading begins.
	// The portal's "backing up" state is defined by this signal — do not
	// move it earlier. Nil-safe; fires once per directory.
	OnPhase func(phase string)
	// OnMilestone reports granular checkpoint-timeline detail to the
	// control plane -- a specific partition finishing, a VSS sub-step --
	// that OnPhase's single lifecycle string cannot carry. checkpoint must
	// be one of controlplane.CheckpointBackupStart/SnapshotVSS/
	// DisksPartitions/Finalization; level is "info"/"warning"/"error".
	// Nil-safe. Unlike OnResult/OnComplete this is never gated by whether
	// the run has already reached a terminal outcome -- a milestone is
	// additive timeline detail, not a status transition, so a late one is
	// still meaningful rather than a regression to suppress.
	OnMilestone func(checkpoint, level, message string)
	// OnVSSWriterFailures receives the names of the VSS writers that failed
	// during this run's snapshot, read after the snapshot existed
	// (V4-BETA-FIXES §4, ledger F-36). The volume data is captured; the run
	// reports Warning, not Success. Nil-safe; called at most once per
	// snapshot set, only with a non-empty list.
	OnVSSWriterFailures func(writers []string)
}

// snapshotWriterFailures is the writer-failure list the snapshot package puts
// on every entry of one snapshot set.
func snapshotWriterFailures(snaps map[string]snapshot.SnapShot) []string {
	for _, sn := range snaps {
		return sn.WriterFailures
	}
	return nil
}

// reportWriterFailures hands a snapshot set's failed writers to the run: a
// warning event on the timeline and the hook that turns the outcome into
// Warning.
func reportWriterFailures(snaps map[string]snapshot.SnapShot, onMilestone func(string, string, string), onWriterFailures func([]string)) {
	names := snapshotWriterFailures(snaps)
	if len(names) == 0 {
		return
	}
	if onMilestone != nil {
		onMilestone(controlplane.CheckpointSnapshotVSS, "warning", vssWriterSummary(names))
	}
	if onWriterFailures != nil {
		onWriterFailures(names)
	}
}

// vssWriterSummary is the run's error summary when writers failed (CJ,
// 2026-09-25: Warning, not Success).
func vssWriterSummary(names []string) string {
	return "VSS writer(s) failed: " + strings.Join(names, ", ") + "; application consistency not guaranteed"
}

// vssCreateFailedMarker tags errors that occurred BEFORE the VSS shadow
// copy was confirmed, so the control plane can classify them as vss_failed
// (own alert runbook: chkdsk / vssadmin writers) instead of generic failure.
const vssCreateFailedMarker = "VSS snapshot creation failed"

var didxMagic = []byte{28, 145, 78, 165, 25, 186, 179, 205}

// isFatalSessionError returns true for errors that make the current PBS session
// unusable. These indicate the H2 connection was lost; the session state on the
// server is gone, and all subsequent operations on this session will fail.
// The only recovery is a fresh Connect() with a new backup-time.
func isFatalSessionError(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "PBS session cannot be resumed") ||
		strings.Contains(s, "connection lost") ||
		strings.Contains(s, "unexpected EOF") ||
		strings.Contains(s, "writer '") && strings.Contains(s, "not registered")
}

// Global backup locks per destination (BaseURL + Datastore)
var (
	backupLocks      = make(map[string]*sync.Mutex)
	backupLocksMutex sync.Mutex
)

// getBackupLock returns a mutex for the given backup destination
func getBackupLock(baseURL, datastore string) *sync.Mutex {
	key := baseURL + "|" + datastore
	backupLocksMutex.Lock()
	defer backupLocksMutex.Unlock()

	if _, exists := backupLocks[key]; !exists {
		backupLocks[key] = &sync.Mutex{}
	}
	return backupLocks[key]
}

// sizeScanBudget is a runaway guard on the background size scan that drives
// the progress percentage -- NOT a normal-case timeout. A legitimate large
// volume can take several minutes to size (about 5 min for 1 TB), so the budget
// is deliberately generous; it only fires to stop a pathological scan that
// would otherwise never finish. The backup itself never waits on it: a partial
// size only makes the percentage approximate.
const sizeScanBudget = 30 * time.Minute

// classifyEntry is the writer's R1 rule (pbscommon.ClassifyEntry), applied by
// the size estimate so it counts what the backup will archive. A variable only
// so tests can present Windows entries on Linux.
var classifyEntry = pbscommon.ClassifyEntry

// GenerateBackupID creates a backup-id from hostname and path
// Format: hostname_DRIVE_PATH (e.g., SERVER01_D_DATA_Users)
//
// Direct mode only. In data path mode the server assigns every id
// (opts.SourceIDs) and this is never called; it goes away with direct mode
// (NimbusControl docs/V4-PBS-OPACITY.md section 9.1, DATAPATH D10).
func GenerateBackupID(hostname, path string) string {
	cleanPath := filepath.Clean(path)
	cleanPath = strings.ReplaceAll(cleanPath, "\\", "_")
	cleanPath = strings.ReplaceAll(cleanPath, "/", "_")
	cleanPath = strings.ReplaceAll(cleanPath, ":", "")
	cleanPath = strings.ReplaceAll(cleanPath, " ", "-")

	// Remove any characters not allowed by PBS backup-id format
	// PBS requires: ^[A-Za-z0-9_][A-Za-z0-9._\-]*$
	var sanitized []byte
	dropped := false
	for _, c := range []byte(cleanPath) {
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '.' || c == '-' {
			sanitized = append(sanitized, c)
		} else {
			dropped = true
		}
	}
	cleanPath = string(sanitized)

	cleanPath = strings.Trim(cleanPath, "_")
	if dropped {
		// Two folders whose names differ only in characters PBS does not
		// allow (accents, other scripts) must not become one group.
		sum := sha256.Sum256([]byte(filepath.Clean(path)))
		cleanPath = strings.TrimLeft(cleanPath+"_"+hex.EncodeToString(sum[:4]), "_")
	}

	if cleanPath == "" {
		return hostname
	}
	return fmt.Sprintf("%s_%s", hostname, cleanPath)
}

// calculateDirSizeCtx scans a directory recursively and returns total size in bytes.
//
// It is hardened for whole-drive roots like C:\ in two ways:
//   - It never descends into directory junctions / reparse points. On a system
//     drive these loop (e.g. C:\ProgramData\Application Data -> C:\ProgramData,
//     C:\Documents and Settings -> C:\Users), which can make a naive walk run
//     effectively forever. The pxar writer already skips them (pxar.go WriteDir),
//     so they don't belong in the size estimate either.
//   - It honors ctx, so a pathologically large or slow drive (e.g. one where
//     antivirus scans every file open) can't stall the caller indefinitely; on
//     deadline it returns the partial size gathered so far.
//
// Returns size and error if access was denied at the root (needs VSS) or if ctx
// fired (partial size is still returned alongside the context error).
func calculateDirSizeCtx(ctx context.Context, path string) (uint64, error) {
	var totalSize uint64
	var accessDenied bool

	err := filepath.WalkDir(path, func(filePath string, d os.DirEntry, err error) error {
		if ctx.Err() != nil {
			// Deadline/cancel: stop walking and report what we have so far.
			return ctx.Err()
		}
		if err != nil {
			// Check if it's an access denied error
			if strings.Contains(err.Error(), "Access is denied") ||
				strings.Contains(err.Error(), "permission denied") {
				accessDenied = true
				// Stop walking this path, but continue with others
				if filePath == path {
					// Root path denied - cannot scan at all
					return fmt.Errorf("access denied to root path")
				}
				return filepath.SkipDir
			}
			return nil // Skip other errors
		}
		// Never follow links (see doc comment). Symbolic links are ModeSymlink;
		// since Go 1.23 a junction is ModeIrregular and not a directory, so
		// WalkDir does not descend into it and it reaches the classification
		// below, like every other entry.
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			info, err := d.Info()
			if err != nil {
				return nil // file vanished or became unreadable: ignore for sizing
			}
			// The same rule the writer applies (§13.2 R4): links, app aliases
			// and online-only files add nothing to the backup, so nothing to
			// the estimate. A terabyte online-only is not a terabyte to back up.
			if kind, err := classifyEntry(filePath, info); err == nil && kind != pbscommon.ArchiveEntry {
				return nil
			}
			totalSize += uint64(info.Size())
		}
		return nil
	})

	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		// Partial size is still useful for the split heuristic.
		return totalSize, err
	}
	if accessDenied && totalSize == 0 {
		return 0, fmt.Errorf("access denied: %s", path)
	}

	return totalSize, err
}

type ChunkState struct {
	assignments         []string
	assignmentsOffset   []uint64
	pos                 uint64
	wrid                uint64
	chunkcount          uint64
	chunkdigests        hash.Hash
	currentChunk        []byte
	C                   pbscommon.Chunker
	newchunk            *atomic.Uint64
	reusechunk          *atomic.Uint64
	failedchunk         *atomic.Uint64 // Track failed chunk uploads
	knownChunks         *pbscommon.ChunkSet
	onProgress          func(float64, string)
	onStats             func(*BackupProgressStats) // Structured live stats for the GUI (nil for the catalog stream)
	currentDir          string                     // Directory currently being archived, for the stats payload
	lastProgressReport  uint64
	lastProgressPercent float64        // Track last reported percentage to prevent backwards progress
	totalSize           *atomic.Uint64 // Total size, updated by background scan
	uploadErrors        []string       // Collect upload errors to report at the end
	errorsMutex         sync.Mutex     // Protect uploadErrors slice
	// tel measures the payload stream's stages (docs/V4-RUN-TELEMETRY.md
	// §5.2); nil for the catalog stream and when nothing measures the run.
	// The directory engine is serial: the walker reads a file, then this
	// stream hashes and uploads it, so the time between two HandleData
	// calls is the reader's (and the worker's idle) time.
	tel      *telemetry.Run
	lastExit time.Time
}

// directoryTelemetry is the running directory backup's measurements, set
// for the run like machineTelemetry; nil when no control plane measures it.
var directoryTelemetry *telemetry.Run

type DidxEntry struct {
	offset uint64
	digest []byte
}

func (c *ChunkState) Init(newchunk *atomic.Uint64, reusechunk *atomic.Uint64, failedchunk *atomic.Uint64, knownChunks *pbscommon.ChunkSet, onProgress func(float64, string), totalSize *atomic.Uint64, onStats func(*BackupProgressStats), currentDir string) {
	c.assignments = make([]string, 0)
	c.assignmentsOffset = make([]uint64, 0)
	c.pos = 0
	c.chunkcount = 0
	c.chunkdigests = sha256.New()
	c.currentChunk = make([]byte, 0)
	c.C = pbscommon.Chunker{}
	// Chunk size avg = 4MB → max = 16MB (PBS hard limit on chunk size)
	// Was 8MB (max=32MB) as workaround for "Invalid string length" errors,
	// but the real cause was broken JSON encoding in CreateDynamicIndex (fixed in 16fbba8)
	c.C.New(1024 * 1024 * 4)
	c.reusechunk = reusechunk
	c.newchunk = newchunk
	c.failedchunk = failedchunk
	c.knownChunks = knownChunks
	c.onProgress = onProgress
	c.onStats = onStats
	c.currentDir = currentDir
	c.lastProgressReport = 0
	c.lastProgressPercent = 0.0
	c.totalSize = totalSize
	c.uploadErrors = make([]string, 0)
}

func (c *ChunkState) HandleData(b []byte, client *pbscommon.PBSClient) error {
	if c.tel != nil {
		now := time.Now()
		if !c.lastExit.IsZero() {
			gap := int64(now.Sub(c.lastExit))
			c.tel.C.ReadNs.Add(gap)
			c.tel.C.WorkerIdleNs.Add(gap)
		}
		defer func() { c.lastExit = time.Now() }()
	}
	chunkpos := c.C.Scan(b)

	if chunkpos == 0 {
		c.currentChunk = append(c.currentChunk, b...)
	} else {
		for chunkpos > 0 {
			c.currentChunk = append(c.currentChunk, b[:chunkpos]...)

			tHash := time.Now()
			digest := client.ChunkDigest(c.currentChunk)
			bindigest := digest[:]
			shahash := hex.EncodeToString(bindigest)
			tDedup := time.Now()
			_, known := c.knownChunks.Get(shahash)
			if c.tel != nil {
				c.tel.C.HashNs.Add(int64(tDedup.Sub(tHash)))
				c.tel.C.DedupNs.Add(int64(time.Since(tDedup)))
			}

			if !known {
				writeBackupLog(fmt.Sprintf("New chunk[%s] %d bytes", shahash, len(c.currentChunk)))

				// Retry chunk upload with exponential backoff
				chunkData := c.currentChunk // Capture for closure
				retryConfig := retry.DefaultConfig()
				retryConfig.MaxAttempts = 5 // More retries for chunk uploads
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
				defer cancel()

				tUp := time.Now()
				err := retry.DoWithJitter(ctx, retryConfig, retry.DefaultRetryable, func() error {
					return client.UploadDynamicCompressedChunk(c.wrid, shahash, chunkData)
				})
				if c.tel != nil {
					c.tel.C.UploadNs.Add(int64(time.Since(tUp)))
				}
				if err != nil {
					errMsg := fmt.Sprintf("⚠️  Failed to upload chunk %s after %d retries: %v", shahash, retryConfig.MaxAttempts, err)
					writeBackupLog(errMsg)
					c.failedchunk.Add(1)

					// Collect error for final report
					c.errorsMutex.Lock()
					c.uploadErrors = append(c.uploadErrors, errMsg)
					c.errorsMutex.Unlock()

					// C3 fail-closed: a chunk we could not upload must NOT be indexed.
					// Indexing it would close a dynamic index referencing a digest that
					// is absent from the datastore — an unrestorable snapshot. Abort the
					// writer now (whether the error is fatal or transient); WriteDir's EOF,
					// CloseDynamicIndex, manifest and Finish are never reached for this dir.
					return fmt.Errorf("chunk upload failed, aborting to avoid committing a corrupt snapshot: %w", err)
				}
				// Mark the chunk known ONLY after a confirmed upload, so a failed chunk
				// can never make a later identical chunk be skipped as "reused".
				c.knownChunks.Set(shahash, true)
				c.newchunk.Add(1)
			} else {
				writeBackupLog(fmt.Sprintf("Reuse chunk[%s] %d bytes", shahash, len(c.currentChunk)))
				c.reusechunk.Add(1)
			}

			if err := binary.Write(c.chunkdigests, binary.LittleEndian, (c.pos + uint64(len(c.currentChunk)))); err != nil {
				return fmt.Errorf("failed to write chunk offset: %w", err)
			}
			if _, err := c.chunkdigests.Write(bindigest); err != nil {
				return fmt.Errorf("failed to write chunk digest: %w", err)
			}

			c.assignmentsOffset = append(c.assignmentsOffset, c.pos)
			c.assignments = append(c.assignments, shahash)
			c.pos += uint64(len(c.currentChunk))
			c.chunkcount += 1

			// Report progress every 10 MB
			if c.onProgress != nil && c.pos-c.lastProgressReport > 10*1024*1024 {
				c.lastProgressReport = c.pos
				sizeMB := c.pos / (1024 * 1024)

				// Build progress message with chunk stats
				var msg string
				failed := c.failedchunk.Load()
				if failed > 0 {
					msg = fmt.Sprintf("Processed: %d MB (New: %d, Reused: %d, ⚠️ Failed: %d chunks)",
						sizeMB, c.newchunk.Load(), c.reusechunk.Load(), failed)
				} else {
					msg = fmt.Sprintf("Processed: %d MB (New: %d, Reused: %d chunks)",
						sizeMB, c.newchunk.Load(), c.reusechunk.Load())
				}

				// Calculate progress based on total size if available
				var progress float64
				totalSize := c.totalSize.Load()
				if totalSize > 0 {
					// Progress from 10% to 90% based on bytes processed
					progress = 0.1 + (float64(c.pos)/float64(totalSize))*0.8
					if progress > 0.9 {
						progress = 0.9
					}
					if failed > 0 {
						msg = fmt.Sprintf("Processed: %d / %d MB (New: %d, Reused: %d, ⚠️ Failed: %d chunks)",
							sizeMB, totalSize/(1024*1024), c.newchunk.Load(), c.reusechunk.Load(), failed)
					} else {
						msg = fmt.Sprintf("Processed: %d / %d MB (New: %d, Reused: %d chunks)",
							sizeMB, totalSize/(1024*1024), c.newchunk.Load(), c.reusechunk.Load())
					}
				} else {
					// No total size yet, show indeterminate progress
					progress = 0.1 + float64(sizeMB%100)/1000.0 // Slowly increment from 10%
					if progress > 0.5 {
						progress = 0.5
					}
				}

				// Never report backwards progress - totalSize can increase during backup
				if progress < c.lastProgressPercent {
					progress = c.lastProgressPercent
				}
				c.lastProgressPercent = progress

				c.onProgress(progress, msg)

				// Structured live stats for the GUI (same cadence as the message).
				if c.onStats != nil {
					c.onStats(&BackupProgressStats{
						Percent:       progress,
						BytesDone:     c.pos,
						BytesTotal:    totalSize,
						BytesUploaded: client.UploadedBytes(),
						NewChunks:     c.newchunk.Load(),
						ReusedChunks:  c.reusechunk.Load(),
						FailedChunks:  failed,
						CurrentDir:    c.currentDir,
						Message:       msg,
					})
				}
			}

			c.currentChunk = make([]byte, 0)
			b = b[chunkpos:]
			chunkpos = c.C.Scan(b)
		}
		c.currentChunk = append(c.currentChunk, b...)
	}
	return nil
}

func (c *ChunkState) EOF(client *pbscommon.PBSClient) error {
	if len(c.currentChunk) > 0 {
		digest := client.ChunkDigest(c.currentChunk)
		bindigest := digest[:]

		shahash := hex.EncodeToString(bindigest)
		if err := binary.Write(c.chunkdigests, binary.LittleEndian, (c.pos + uint64(len(c.currentChunk)))); err != nil {
			return fmt.Errorf("failed to write final chunk offset: %w", err)
		}
		if _, err := c.chunkdigests.Write(bindigest); err != nil {
			return fmt.Errorf("failed to write final chunk digest: %w", err)
		}

		if _, known := c.knownChunks.Get(shahash); !known {
			writeBackupLog(fmt.Sprintf("New chunk[%s] %d bytes", shahash, len(c.currentChunk)))

			// Retry final chunk upload with exponential backoff
			chunkData := c.currentChunk
			retryConfig := retry.DefaultConfig()
			retryConfig.MaxAttempts = 5
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()

			err := retry.DoWithJitter(ctx, retryConfig, retry.DefaultRetryable, func() error {
				return client.UploadDynamicCompressedChunk(c.wrid, shahash, chunkData)
			})
			if err != nil {
				errMsg := fmt.Sprintf("⚠️  Failed to upload final chunk %s after %d retries: %v", shahash, retryConfig.MaxAttempts, err)
				writeBackupLog(errMsg)
				c.failedchunk.Add(1)

				c.errorsMutex.Lock()
				c.uploadErrors = append(c.uploadErrors, errMsg)
				c.errorsMutex.Unlock()

				// C3 fail-closed (see HandleData): never index an unconfirmed chunk —
				// abort before the chunk is appended to the index and before EOF closes it.
				return fmt.Errorf("final chunk upload failed, aborting to avoid committing a corrupt snapshot: %w", err)
			}
			// Mark known only after a confirmed upload.
			c.knownChunks.Set(shahash, true)
			c.newchunk.Add(1)
		} else {
			writeBackupLog(fmt.Sprintf("Reuse chunk[%s] %d bytes", shahash, len(c.currentChunk)))
			c.reusechunk.Add(1)
		}
		c.assignmentsOffset = append(c.assignmentsOffset, c.pos)
		c.assignments = append(c.assignments, shahash)
		c.pos += uint64(len(c.currentChunk))
		c.chunkcount += 1
	}

	// Assign chunks in batches with retry
	retryConfig := retry.DefaultConfig()
	retryConfig.MaxAttempts = 5
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	for k := 0; k < len(c.assignments); k += 128 {
		k2 := k + 128
		if k2 > len(c.assignments) {
			k2 = len(c.assignments)
		}

		// Capture loop variables for closure
		batchStart, batchEnd := k, k2
		assignments := c.assignments[batchStart:batchEnd]
		offsets := c.assignmentsOffset[batchStart:batchEnd]

		err := retry.DoWithJitter(ctx, retryConfig, retry.DefaultRetryable, func() error {
			return client.AssignDynamicChunks(c.wrid, assignments, offsets)
		})
		if err != nil {
			return fmt.Errorf("failed to assign chunks (batch %d-%d) after retries: %w", batchStart, batchEnd, err)
		}
	}

	// Close index with retry
	digest := hex.EncodeToString(c.chunkdigests.Sum(nil))
	err := retry.DoWithJitter(ctx, retryConfig, retry.DefaultRetryable, func() error {
		return client.CloseDynamicIndex(c.wrid, digest, c.pos, c.chunkcount)
	})
	if err != nil {
		return fmt.Errorf("failed to close dynamic index after retries: %w", err)
	}
	return nil
}

// formatDuration formats a duration in a human-readable format
func formatDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		mins := int(d.Minutes())
		secs := int(d.Seconds()) % 60
		return fmt.Sprintf("%dm %ds", mins, secs)
	}
	hours := int(d.Hours())
	mins := int(d.Minutes()) % 60
	return fmt.Sprintf("%dh %dm", hours, mins)
}

// backupCancelled returns a non-nil error once the backup's context has been
// cancelled (user pressed Stop). A nil context — engines invoked without one —
// never cancels, so existing non-cancellable callers are unaffected.
// waitBeforeSessionRetry waits d before a session-lost retry, calling onTick
// with the time remaining every tick, and returns the context's error as soon
// as the run is stopped (F-76 R8). It was time.Sleep in 30-second steps: a
// Stop, or a service stop for an MSI upgrade, waited out the whole 25 minutes.
func waitBeforeSessionRetry(ctx context.Context, d, tick time.Duration, onTick func(remaining time.Duration)) error {
	var done <-chan struct{}
	if ctx != nil {
		done = ctx.Done()
	}
	deadline := time.Now().Add(d)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return nil
		}
		if onTick != nil {
			onTick(remaining)
		}
		step := tick
		if remaining < step {
			step = remaining
		}
		t := time.NewTimer(step)
		select {
		case <-done:
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
	}
}

func backupCancelled(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

// RunBackupInline performs a backup without external binaries
func RunBackupInline(opts BackupOptions) (returnErr error) {
	// Per-run log file: each backup run gets its own dedicated log file.
	// Must be set up BEFORE any writeBackupLog call so logs land in the right place.
	runLogID := opts.BackupID
	if runLogID == "" {
		if h, err := os.Hostname(); err == nil {
			runLogID = h
		} else {
			runLogID = "backup"
		}
	}
	runLogger := StartBackupRunLog(runLogID)
	defer EndBackupRunLog(runLogger)

	// CRITICAL: Panic recovery to prevent silent goroutine death (scheduler launches backups in goroutines)
	defer func() {
		if r := recover(); r != nil {
			errMsg := fmt.Sprintf("CRITICAL: Backup panic in RunBackupInline: %v", r)
			writeBackupLog(errMsg)
			// Get stack trace
			buf := make([]byte, 4096)
			n := runtime.Stack(buf, false)
			writeBackupLog(fmt.Sprintf("Stack trace:\n%s", buf[:n]))
			returnErr = fmt.Errorf("backup panic: %v", r)
		}
	}()

	userName := "<unknown>"
	if cu, err := user.Current(); err == nil {
		userName = cu.Username
	}
	writeBackupLog(fmt.Sprintf("==== starting version %s - user %s - %s/%s ====",
		appVersion, userName, runtime.GOOS, runtime.GOARCH))

	// Validate options. Log the resolved target (secret presence only, never the
	// secret) so a misconfiguration is diagnosable from the backup log alone — a
	// prod report showed only "Validating backup options" then nothing because an
	// empty multi-PBS resolution failed here silently.
	writeBackupLog(fmt.Sprintf("[DEBUG] Validating backup options: target=%q datastore=%q ns=%q authid=%q secret=%v dirs=%d backupID=%q",
		opts.BaseURL, opts.Datastore, opts.Namespace, opts.AuthID, opts.Secret != "", len(opts.BackupDirs), opts.BackupID))
	if opts.BaseURL == "" || opts.AuthID == "" || opts.Secret == "" {
		var missing []string
		if opts.BaseURL == "" {
			missing = append(missing, "BaseURL")
		}
		if opts.AuthID == "" {
			missing = append(missing, "AuthID")
		}
		if opts.Secret == "" {
			missing = append(missing, "Secret")
		}
		errMsg := fmt.Sprintf("PBS connection parameters required (missing: %s) — check the selected/default PBS server in the config",
			strings.Join(missing, ", "))
		writeBackupLog("[ERROR] " + errMsg)
		return fmt.Errorf("%s", errMsg)
	}
	writeBackupLog("[DEBUG] Options validated")

	if len(opts.BackupDirs) == 0 {
		return fmt.Errorf("at least one backup directory or drive required")
	}

	// Get hostname for backup-id generation
	hostname, err := os.Hostname()
	if err != nil {
		hostname = "unnamed-backup"
	}

	// No sizing pre-pass and no splitting: a backup starts streaming at once
	// (a pre-pass was what made a whole-drive backup of C:\ hang before it ever
	// began). The progress percentage comes from a background scan instead.

	// Each selected directory is its OWN backup group (its own
	// backup-id), so PBS retention treats successive runs of the same folder as one
	// series. Previously all selected folders shared one backup-id (derived from the
	// first), landing as separate snapshots in a single group — which makes prune
	// keep/drop the wrong folders. A single selected directory follows the same
	// rule: it used to keep the plain backup-id, so every one-folder job on a
	// computer landed in one group and pruning kept one job's snapshots and
	// removed the other's.
	if opts.SourceIDs != nil {
		for _, dir := range opts.BackupDirs {
			if opts.SourceIDs[dir] == "" {
				return fmt.Errorf("no server-assigned backup id for %s; the backup was not started", dir)
			}
		}
	}
	if len(opts.BackupDirs) <= 1 {
		if opts.SourceIDs != nil {
			opts.BackupID = opts.SourceIDs[opts.BackupDirs[0]]
		} else {
			base := opts.BackupID
			if base == "" {
				base = hostname
			}
			opts.BackupID = GenerateBackupID(base, opts.BackupDirs[0])
		}
		return runBackupInlineInternal(opts)
	}

	// Each folder runs as its own internal backup, but the per-folder terminal
	// callbacks are SUPPRESSED and aggregated into a single OnComplete/OnResult for
	// the whole multi-folder run. Otherwise the first folder's OnComplete would
	// finalize (and, in API mode, tear down) the job before the rest ran — losing
	// later folders' status and breaking the honest-result contract. Live progress
	// (OnProgress/OnStats) still flows per folder.
	aggStart := time.Now()
	agg := &BackupStatus{Outcome: OutcomeVerifiedSuccess, BackupID: opts.BackupID, BackupTime: aggStart.Unix()}
	var perDirErrors []string

	// Each folder gets a distinct backup-id DERIVED FROM the base id (the caller's
	// custom backup-id, or the hostname). Deriving it as "<base>_<path>" keeps the
	// base a substring of every child id, so restore's substring search on the
	// configured backup-id still discovers all of a multi-folder backup's groups.
	baseID := opts.BackupID
	if baseID == "" {
		baseID = hostname
	}

	for _, dir := range opts.BackupDirs {
		dirOpts := opts
		dirOpts.BackupDirs = []string{dir}
		if opts.SourceIDs != nil {
			dirOpts.BackupID = opts.SourceIDs[dir]
		} else {
			dirOpts.BackupID = GenerateBackupID(baseID, dir)
		}
		dirOpts.OnComplete = nil // suppress per-folder terminal callback; aggregated below
		var dirStatus *BackupStatus
		dirOpts.OnResult = func(s *BackupStatus) { dirStatus = s }

		writeBackupLog(fmt.Sprintf("[Grouping] Backing up %s as its own group %s", dir, dirOpts.BackupID))
		derr := runBackupInlineInternal(dirOpts)

		if dirStatus != nil {
			agg.merge(dirStatus)
		} else if derr != nil {
			agg.Outcome = OutcomeFailed
		}
		if derr != nil {
			errMsg := fmt.Sprintf("backup of %s failed: %v", dir, derr)
			writeBackupLog(errMsg)
			perDirErrors = append(perDirErrors, errMsg)
			// Continue with the remaining folders — one bad folder must not skip the rest.
		}
	}

	agg.DurationSec = time.Since(aggStart).Seconds()
	if len(perDirErrors) > 0 {
		agg.Message = fmt.Sprintf("%d/%d directories failed:\n%s", len(perDirErrors), len(opts.BackupDirs), strings.Join(perDirErrors, "\n"))
	} else {
		agg.Message = fmt.Sprintf("Backup of %d directories completed (%d new, %d reused chunks)", len(opts.BackupDirs), agg.NewChunks, agg.ReusedChunks)
	}

	if opts.OnComplete != nil {
		opts.OnComplete(agg.Success(), agg.Message)
	}
	if opts.OnResult != nil {
		opts.OnResult(agg)
	}
	if len(perDirErrors) > 0 {
		return fmt.Errorf("%s", agg.Message)
	}
	return nil
}

// runBackupInlineInternal is the actual backup implementation (called by RunBackupInline)
func runBackupInlineInternal(opts BackupOptions) (returnErr error) {
	// CRITICAL: Panic recovery for split jobs
	defer func() {
		if r := recover(); r != nil {
			errMsg := fmt.Sprintf("CRITICAL: Backup panic in runBackupInlineInternal: %v", r)
			writeBackupLog(errMsg)
			// Get stack trace
			buf := make([]byte, 4096)
			n := runtime.Stack(buf, false)
			writeBackupLog(fmt.Sprintf("Stack trace:\n%s", buf[:n]))
			returnErr = fmt.Errorf("backup panic: %v", r)
		}
	}()

	startTime := time.Now()

	// Acquire backup lock for this destination to prevent concurrent backups
	backupLock := getBackupLock(opts.BaseURL, opts.Datastore)
	writeBackupLog(fmt.Sprintf("[Backup Lock] Waiting for lock on %s/%s (prevents concurrent backups)", opts.BaseURL, opts.Datastore))

	// Notify that we're waiting if OnProgress is set
	if opts.OnProgress != nil {
		opts.OnProgress(0, "Waiting for previous backup to complete...")
	}

	backupLock.Lock()
	writeBackupLog(fmt.Sprintf("[Backup Lock] ✓ Lock acquired for %s/%s - starting backup", opts.BaseURL, opts.Datastore))
	defer func() {
		backupLock.Unlock()
		writeBackupLog(fmt.Sprintf("[Backup Lock] ✓ Lock released for %s/%s", opts.BaseURL, opts.Datastore))
	}()

	// Generate backup ID from path if not specified
	writeBackupLog("[DEBUG] Generating backup ID if needed")
	if opts.BackupID == "" {
		hostname, err := os.Hostname()
		if err != nil {
			hostname = "unnamed-backup"
		}

		// Generate backup-id from first directory path: hostname_DRIVE_PATH
		if len(opts.BackupDirs) > 0 {
			opts.BackupID = GenerateBackupID(hostname, opts.BackupDirs[0])
		} else {
			opts.BackupID = hostname
		}
	}
	writeBackupLog(fmt.Sprintf("[DEBUG] BackupID set to: %s", opts.BackupID))

	// Default to "host" type for directory backups
	if opts.BackupType == "" {
		opts.BackupType = "host"
	}

	// Progress callback wrapper
	progress := func(pct float64, msg string) {
		writeBackupLog(fmt.Sprintf("Backup progress: %.1f%% - %s", pct*100, msg))
		if opts.OnProgress != nil {
			opts.OnProgress(pct, msg)
		}
		writeCatLog(catChunks, msg)
	}

	// Check if all backup directories exist
	writeBackupLog(fmt.Sprintf("[DEBUG] Checking %d backup directories exist", len(opts.BackupDirs)))
	for idx, dir := range opts.BackupDirs {
		writeBackupLog(fmt.Sprintf("[DEBUG] Checking directory %d/%d: %s", idx+1, len(opts.BackupDirs), dir))
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			errMsg := fmt.Sprintf("Backup directory does not exist: %s", dir)
			writeBackupLog(errMsg)
			if opts.OnComplete != nil {
				opts.OnComplete(false, errMsg)
			}
			if opts.OnResult != nil {
				opts.OnResult(&BackupStatus{
					Outcome:     OutcomeFailed,
					BackupID:    opts.BackupID,
					DurationSec: time.Since(startTime).Seconds(),
					Message:     errMsg,
				})
			}
			return fmt.Errorf("%s", errMsg)
		}
	}
	writeBackupLog("[DEBUG] All directories checked, calling progress(0.05)")

	progress(0.05, "Connecting to PBS...")
	writeBackupLog("[DEBUG] After progress(0.05), before connection log")

	// Debug: log connection parameters with sanitized credentials
	writeBackupLog(fmt.Sprintf("PBS Connection: URL=%s, AuthID=%s, Secret=%s, Datastore=%s, BackupID=%s",
		security.SanitizeURL(opts.BaseURL),
		opts.AuthID,
		security.SanitizeSecret(opts.Secret),
		opts.Datastore,
		opts.BackupID))

	writeBackupLog("[DEBUG] Creating PBS client struct")

	// Parse compression level (default to fastest if empty or invalid)
	compressionLevel := pbscommon.ParseCompressionLevel(opts.Compression)
	writeBackupLog(fmt.Sprintf("[DEBUG] Compression level: %s", compressionLevel))

	// Create PBS client
	client := &pbscommon.PBSClient{
		BaseURL:                opts.BaseURL,
		CertFingerPrint:        opts.CertFingerprint,
		DataPath:               opts.DataPath,
		AuthID:                 opts.AuthID,
		Secret:                 opts.Secret,
		Datastore:              opts.Datastore,
		Namespace:              opts.Namespace,
		Insecure:               opts.CertFingerprint != "",
		CompressionLevel:       compressionLevel,
		UploadLimitBytesPerSec: int64(opts.UploadLimitMbps * 1e6 / 8),
		Manifest: pbscommon.BackupManifest{
			BackupID: opts.BackupID,
		},
	}

	// Encryption, if the gate resolved a key. Failing here FAILS THE BACKUP:
	// the gate has already established that this org requires encryption, so
	// falling through to an unencrypted run would be the silent downgrade the
	// whole of §11 exists to prevent.
	if len(opts.BackupKey) > 0 {
		fp, err := client.SetCryptKey(opts.BackupKey)
		if err != nil {
			return fmt.Errorf("enabling backup encryption failed: %w", err)
		}
		if err := client.SetEscrowBlob(opts.EscrowBlob); err != nil {
			return fmt.Errorf("recording the backup key escrow blob failed: %w", err)
		}
		writeBackupLog(fmt.Sprintf("[Encryption] enabled, key fingerprint %s", pbscommon.FingerprintString(fp)))
	}

	writeBackupLog("[DEBUG] PBS client created, starting directory backup loop")

	// Backup each directory
	var newchunk atomic.Uint64
	var reusechunk atomic.Uint64
	var failedchunk atomic.Uint64
	var totalSize atomic.Uint64
	var dirErrors []string
	var dirResults []DirResult
	// Run-level accumulators: client.{ReadErrors,SkippedFiles,ExcludedFiles} are
	// reset by each directory's Connect(), so we capture them per directory before
	// the next one wipes them — otherwise a read error in an earlier folder of a
	// multi-folder run / split bin is lost and the run can falsely report
	// verified_success (v2-H-02 / M-01).
	var allReadErrors, allSkipped, allExcluded, allOnlineOnly []string
	successfulDirs := 0

	// Retry policy for session-lost failures: PBS keeps the BackupGroup lock until
	// it detects the dead TCP connection server-side (observed ~16 min in prod).
	// Any retry sooner than that hits 400 "while creating locked backup group".
	// We wait sessionLostRetryWait between attempts so the lock has time to expire.
	const maxDirAttempts = 2
	const sessionLostRetryWait = 25 * time.Minute

	// Measurements (docs/V4-RUN-TELEMETRY.md §6.1 item 6): one serial
	// pipeline, no region profile. Progress is the run's, not the folder's:
	// finished folders' bytes are carried forward, and the run total is
	// known only once the last folder's own size scan has finished.
	if tel := opts.Telemetry; tel != nil {
		tel.Workers = 1
		directoryTelemetry = tel
		defer func() { directoryTelemetry = nil }()
	}
	var doneBase uint64
	runStats := opts.OnStats

	for idx, dir := range opts.BackupDirs {
		var dirDone uint64
		lastDir := idx == len(opts.BackupDirs)-1
		dirStats := runStats
		if runStats != nil {
			dirStats = func(st *BackupProgressStats) {
				if st == nil {
					return
				}
				dirDone = st.BytesDone
				run := *st
				run.BytesDone = doneBase + st.BytesDone
				run.BytesTotal = 0 // unknown
				if lastDir && st.BytesTotal > 0 {
					run.BytesTotal = doneBase + st.BytesTotal
				}
				runStats(&run)
			}
		}
		// A stopped run starts no further directory: each would take a
		// shadow copy only to abort at its first write (F-76 R8).
		if cerr := backupCancelled(opts.Ctx); cerr != nil {
			dirErrors = append(dirErrors, fmt.Sprintf("Backup failed for %s: %v", dir, cerr))
			dirResults = append(dirResults, DirResult{Path: dir, OK: false, Error: cerr.Error()})
			continue
		}
		writeBackupLog(fmt.Sprintf("Starting backup of directory %d/%d: %s", idx+1, len(opts.BackupDirs), dir))

		// Each directory becomes its own PBS session (Connect → upload → Finish).
		// On session-lost we wait for PBS to release the group lock, then retry once.
		// PBS dedupes chunks, so retrying is cheap for the already-uploaded data.
		var err error
		for attempt := 1; attempt <= maxDirAttempts; attempt++ {
			err = backupDirectory(opts.Ctx, client, &newchunk, &reusechunk, &failedchunk, dir, opts.UseVSS, progress, dirStats, opts.ExcludeList, opts.OnPhase, opts.OnMilestone, opts.OnVSSWriterFailures)
			if err == nil {
				break
			}
			if !isFatalSessionError(err) {
				// Non-recoverable error (e.g. access denied) — don't retry
				break
			}
			if attempt < maxDirAttempts {
				writeBackupLog(fmt.Sprintf("Directory %s: session lost on attempt %d/%d: %v",
					dir, attempt, maxDirAttempts, err))
				writeBackupLog(fmt.Sprintf("Waiting %s for PBS to release backup group lock before retry...",
					sessionLostRetryWait))

				if werr := waitBeforeSessionRetry(opts.Ctx, sessionLostRetryWait, 30*time.Second, func(remaining time.Duration) {
					progress(0, fmt.Sprintf("PBS session lost, waiting %s before retry (PBS lock releasing)...",
						remaining.Round(time.Second)))
				}); werr != nil {
					// Stop or service shutdown during the wait (F-76 R8):
					// the directory ends now, as a stopped run.
					writeBackupLog(fmt.Sprintf("Stopped while waiting to retry directory %s", dir))
					break
				}
				writeBackupLog(fmt.Sprintf("Wait complete, retrying directory %s with fresh connection", dir))
			}
		}

		// Capture this directory's lists before the next directory's Connect() resets
		// them on the shared client (v2-H-02 / M-01).
		allReadErrors = append(allReadErrors, client.ReadErrors...)
		allSkipped = append(allSkipped, client.SkippedFiles...)
		allExcluded = append(allExcluded, client.ExcludedFiles...)
		allOnlineOnly = append(allOnlineOnly, client.OnlineOnlyFiles...)
		doneBase += dirDone

		if err != nil {
			errMsg := fmt.Sprintf("Backup failed for %s: %v", dir, err)
			writeBackupLog(errMsg)
			dirErrors = append(dirErrors, errMsg)
			dirResults = append(dirResults, DirResult{Path: dir, OK: false, Error: err.Error()})
			continue // Don't abort — try remaining directories
		}

		// Finalize this directory's PBS session immediately so it's committed on the server
		finishCfg := retry.DefaultConfig()
		finishCfg.MaxAttempts = 5
		finishCtx, finishCancel := context.WithTimeout(context.Background(), 5*time.Minute)
		finishErr := retry.DoWithJitter(finishCtx, finishCfg, retry.DefaultRetryable, func() error {
			return client.Finish()
		})
		finishCancel()
		if finishErr != nil {
			errMsg := fmt.Sprintf("Failed to finalize backup for %s: %v", dir, finishErr)
			writeBackupLog(errMsg)
			dirErrors = append(dirErrors, errMsg)
			dirResults = append(dirResults, DirResult{Path: dir, OK: false, Error: finishErr.Error()})
			continue
		}
		// Count committed archive bytes, not the unrelated asynchronous sizing
		// estimate. Small jobs may never emit a progress callback at all.
		totalSize.Add(directoryManifestBytes(client.Manifest.Files))
		writeBackupLog(fmt.Sprintf("Directory %d/%d finalized: %s", idx+1, len(opts.BackupDirs), dir))
		dirResults = append(dirResults, DirResult{Path: dir, OK: true})
		successfulDirs++
	}

	// If NO directory was backed up successfully, fail the whole backup
	if successfulDirs == 0 {
		errMsg := fmt.Sprintf("All %d directories failed:\n%s", len(opts.BackupDirs), strings.Join(dirErrors, "\n"))
		writeBackupLog(errMsg)
		// A cancelled context means the user pressed Stop: the aborted writes
		// above are the mechanism, not a fault. Report it as a stop rather than
		// sending the operator to the log to hunt a failure that never happened.
		// The per-directory detail stays in the log (written just above).
		if backupCancelled(opts.Ctx) != nil {
			errMsg = errBackupStopped
			writeBackupLog("Backup stopped by user — partial backup discarded and any VSS snapshot released")
		}
		status := &BackupStatus{
			Outcome:           OutcomeFailed,
			BackupID:          opts.BackupID,
			BackupTime:        client.Manifest.BackupTime,
			DurationSec:       time.Since(startTime).Seconds(),
			TotalBytes:        totalSize.Load(),
			BytesUploaded:     client.UploadedBytes(),
			NewChunks:         newchunk.Load(),
			ReusedChunks:      reusechunk.Load(),
			FailedChunks:      failedchunk.Load(),
			Directories:       dirResults,
			ExcludedByPolicy:  excludedToIssues(allExcluded),
			SkippedReadError:  skippedToIssues(allReadErrors),
			SkippedOnlineOnly: onlineOnlyToIssues(allOnlineOnly),
			Message:           errMsg,
		}
		if opts.OnComplete != nil {
			opts.OnComplete(false, errMsg)
		}
		if opts.OnResult != nil {
			opts.OnResult(status)
		}
		return fmt.Errorf("%s", errMsg)
	}

	// Calculate backup duration and size
	duration := time.Since(startTime)
	totalSizeMB := float64(totalSize.Load()) / (1024 * 1024)

	// Build completion message with duration, size, and chunk stats
	failed := failedchunk.Load()
	partial := len(dirErrors) > 0
	var completionMsg, progressMsg string
	switch {
	case partial:
		completionMsg = fmt.Sprintf("⚠️  Partial backup in %s: %d/%d directories OK, %.1f MB (%d new, %d reused chunks)\nErrors:\n%s",
			formatDuration(duration), successfulDirs, len(opts.BackupDirs), totalSizeMB, newchunk.Load(), reusechunk.Load(), strings.Join(dirErrors, "\n"))
		progressMsg = fmt.Sprintf("Partial backup: %d/%d directories OK", successfulDirs, len(opts.BackupDirs))
	case failed > 0:
		completionMsg = fmt.Sprintf("⚠️  Backup completed with errors in %s: %.1f MB backed up (%d new, %d reused, %d FAILED chunks)",
			formatDuration(duration), totalSizeMB, newchunk.Load(), reusechunk.Load(), failed)
		progressMsg = fmt.Sprintf("Backup completed with %d failed chunks", failed)
	default:
		completionMsg = fmt.Sprintf("Backup completed in %s: %.1f MB backed up (%d new, %d reused chunks)",
			formatDuration(duration), totalSizeMB, newchunk.Load(), reusechunk.Load())
		progressMsg = "Backup completed"
	}

	progress(1.0, progressMsg)

	if len(allOnlineOnly) > 0 {
		// Known absences (§13.2 R1): the data is in the cloud or on tiered
		// storage, not on this device, and reading it would download it.
		completionMsg += fmt.Sprintf("\n%d online-only files (cloud or tiered storage, not on this device) were not backed up", len(allOnlineOnly))
	}
	if len(allSkipped) > 0 {
		completionMsg += fmt.Sprintf("\n⚠️  %d files/directories skipped (links not followed, system files, online-only files, unreadable files; listed in the backup log)", len(allSkipped))
		writeBackupLog(fmt.Sprintf("=== SKIPPED FILES/DIRECTORIES (%d) ===", len(allSkipped)))

		// Log first 50 skipped files in detail
		maxLog := 50
		if len(allSkipped) < maxLog {
			maxLog = len(allSkipped)
		}
		for i := 0; i < maxLog; i++ {
			writeBackupLog(fmt.Sprintf("  [%d] %s", i+1, allSkipped[i]))
		}
		if len(allSkipped) > 50 {
			writeBackupLog(fmt.Sprintf("  ... and %d more (see full list in GUI)", len(allSkipped)-50))
		}
		writeBackupLog("=== END SKIPPED FILES ===")
	}

	writeBackupLog(completionMsg)

	// Determine the authoritative 4-level outcome (v2-H-02 / F-01):
	//   failed  — a chunk upload failed (would corrupt the index) or no dir committed
	//   partial — some directories failed, OR files were unreadable / changed during
	//             read (genuine read errors, not expected system auto-excludes)
	//   success_with_policy_exclusions — complete except files the user excluded
	//   verified_success — fully complete
	outcome := decideOutcome(failed, partial, len(allReadErrors), len(allExcluded), len(allOnlineOnly))

	status := &BackupStatus{
		Outcome:           outcome,
		BackupID:          opts.BackupID,
		BackupTime:        client.Manifest.BackupTime,
		DurationSec:       duration.Seconds(),
		TotalBytes:        totalSize.Load(),
		BytesUploaded:     client.UploadedBytes(),
		NewChunks:         newchunk.Load(),
		ReusedChunks:      reusechunk.Load(),
		FailedChunks:      failed,
		Directories:       dirResults,
		ExcludedByPolicy:  excludedToIssues(allExcluded),
		SkippedReadError:  skippedToIssues(allReadErrors),
		SkippedOnlineOnly: onlineOnlyToIssues(allOnlineOnly),
		Message:           completionMsg,
	}

	// One machine-greppable result line for support (pairs with the start-of-run
	// target log): outcome label + the structured counters behind completionMsg.
	writeBackupLog(fmt.Sprintf("[RESULT] outcome=%s dirs_ok=%d/%d new=%d reused=%d failed=%d read_errors=%d excluded=%d online_only=%d bytes=%d duration=%s",
		status.Outcome, successfulDirs, len(opts.BackupDirs), status.NewChunks, status.ReusedChunks,
		status.FailedChunks, len(status.SkippedReadError), len(status.ExcludedByPolicy), len(status.SkippedOnlineOnly), status.TotalBytes, duration))

	// Additive (choice A): OnComplete keeps its (success, message) contract for
	// existing consumers; OnResult carries the full structured status for the
	// sidecar (Group 1) and rich history.
	if opts.OnComplete != nil {
		opts.OnComplete(status.Success(), completionMsg)
	}
	if opts.OnResult != nil {
		opts.OnResult(status)
	}

	// Contract (Group 0 / audit H-03): a partial or failed backup must NOT return a
	// nil error, otherwise the API fallback and the scheduler record it as success.
	if !status.Success() {
		return fmt.Errorf("%s", completionMsg)
	}
	return nil
}

// archivedNothing refuses a backup that holds none of the source's files: a
// folder emptied, a volume no longer mounted there, or exclusions that match
// everything. Finalizing it would report a success every night while retention
// removed the last snapshots that do hold the data. Nothing is finalized, so
// those stay.
//
// It counts files, not bytes: the archive always holds a header and the
// injected metadata, so its size is never zero. A folder whose files are all
// online-only is not refused; V4-BETA-FIXES §13.2 accepts and reports that.
func archivedNothing(archive *pbscommon.PXARArchive, dir string) error {
	if archive.FilesArchived > 0 || len(archive.OnlineOnlyFiles) > 0 {
		return nil
	}
	return fmt.Errorf("no file was backed up from %s: it is empty or could not be read, or every file is excluded", dir)
}

func backupDirectory(ctx context.Context, client *pbscommon.PBSClient, newchunk, reusechunk, failedchunk *atomic.Uint64, backupdir string, usevss bool, progress func(float64, string), onStats func(*BackupProgressStats), excludeList []string, onPhase func(string), onMilestone func(checkpoint, level, message string), onWriterFailures func([]string)) error {
	writeBackupLog(fmt.Sprintf("Starting backup of %s", backupdir))
	originalPath := backupdir

	if usevss {
		// vssConfirmed distinguishes error origins: an error while the flag
		// is still false happened during shadow-copy creation and is wrapped
		// with the VSS marker so the control plane reports vss_failed; an
		// error after the callback entered is an upload-side failure.
		vssConfirmed := false
		if onMilestone != nil {
			onMilestone(controlplane.CheckpointSnapshotVSS, "info",
				fmt.Sprintf("Requesting VSS snapshot for %s", backupdir))
		}
		err := snapshot.CreateVSSSnapshot([]string{backupdir}, func(snaps map[string]snapshot.SnapShot) error {
			vssConfirmed = true
			// The shadow copy EXISTS here — this is the one true "backing
			// up" signal the control plane's run state machine keys on.
			if onPhase != nil {
				onPhase("running")
			}
			if onMilestone != nil {
				onMilestone(controlplane.CheckpointSnapshotVSS, "info",
					fmt.Sprintf("VSS snapshot confirmed for %s", backupdir))
			}
			reportWriterFailures(snaps, onMilestone, onWriterFailures)
			for _, snap := range snaps {
				backupdir = snap.FullPath
				break
			}
			return backupReal(ctx, client, newchunk, reusechunk, failedchunk, backupdir, originalPath, usevss, progress, onStats, excludeList)
		})
		if err != nil && !vssConfirmed {
			return fmt.Errorf("%s: %w", vssCreateFailedMarker, err)
		}
		return err
	}

	// Non-VSS: "running" means reading has begun.
	if onPhase != nil {
		onPhase("running")
	}
	return backupReal(ctx, client, newchunk, reusechunk, failedchunk, backupdir, originalPath, usevss, progress, onStats, excludeList)
}

func backupReal(ctx context.Context, client *pbscommon.PBSClient, newchunk, reusechunk, failedchunk *atomic.Uint64, backupdir string, originalPath string, vssUsed bool, progress func(float64, string), onStats func(*BackupProgressStats), excludeList []string) (returnErr error) {
	// Panic recovery - critical to prevent silent crashes during backup
	defer func() {
		if r := recover(); r != nil {
			errMsg := fmt.Sprintf("CRITICAL: Backup panic occurred: %v", r)
			writeBackupLog(errMsg)
			// Get stack trace
			buf := make([]byte, 4096)
			n := runtime.Stack(buf, false)
			writeBackupLog(fmt.Sprintf("Stack trace:\n%s", buf[:n]))
			returnErr = fmt.Errorf("backup panic: %v", r)
		}
	}()

	client.Connect(false, "host")
	knownChunks := pbscommon.NewChunkSet()

	// Start background scan to calculate total size (drives the progress %). This
	// is non-blocking — the backup streams in parallel — but bound it with the same
	// runaway guard so a whole-drive root can't leave a goroutine walking forever
	// (junctions are already skipped); a partial size just makes the % approximate.
	totalSize := &atomic.Uint64{}
	go func() {
		writeBackupLog(fmt.Sprintf("Starting background size calculation for: %s", backupdir))
		ctx, cancel := context.WithTimeout(context.Background(), sizeScanBudget)
		defer cancel()
		size, err := calculateDirSizeCtx(ctx, backupdir)
		if err != nil {
			writeBackupLog(fmt.Sprintf("WARNING: Size calculation had errors: %v", err))
		}
		totalSize.Store(size)
		writeBackupLog(fmt.Sprintf("Total size calculated: %d MB", size/(1024*1024)))
	}()

	archive := &pbscommon.PXARArchive{}
	archive.ArchiveName = "backup.pxar.didx"
	archive.ExcludeList = excludeList
	archive.ExcludeRoot = originalPath // logical root for VSS-safe absolute-pattern matching

	// Inject backup metadata into the PXAR archive root
	hostname, _ := os.Hostname()
	metaJSON, err := GenerateBackupMeta(client.Manifest.BackupID, originalPath, hostname, vssUsed)
	if err != nil {
		writeBackupLog(fmt.Sprintf("WARNING: Failed to generate backup metadata: %v", err))
	} else {
		archive.VirtualFiles = map[string][]byte{
			BackupMetaFilename: metaJSON,
		}
	}

	// NTFS metadata collector: captures ACLs/owner/attrs for every entry during
	// the walk. Implementation is Windows-only; no-op on other platforms.
	// The collected data is serialized after the walk and uploaded as a blob
	// in the same backup session (see below, after Eof).
	ntfsCollector := NewNTFSMetaCollector(backupdir, hostname)
	archive.MetaCollector = ntfsCollector

	previousDidx, err := client.DownloadPreviousToBytes(archive.ArchiveName)
	if err != nil {
		// THE SESSION'S FIRST REQUEST, so a rejected session upgrade surfaces
		// here -- as it already did on the image path. It must abort. Passing
		// it off as "no previous backup" continued to /dynamic_index, whose
		// blocked re-dial reported "session cannot be resumed", and that is
		// the "session lost" class: a 25-minute wait for a credential PBS had
		// already refused (T5.4, captured 2026-09-24; ledger F-38).
		var rejected *pbscommon.PBSResponseError
		if errors.As(err, &rejected) {
			writeErrorLog(fmt.Sprintf("PBS rejected the backup session: %v", err))
			return fmt.Errorf("PBS rejected the backup session: %w", err)
		}
		// Anything else: no previous index to deduplicate against (a network
		// error here fails the upload that follows on its own).
		writeBackupLog(fmt.Sprintf("No previous backup found (first backup?): %v", err))
		previousDidx = []byte{}
	} else {
		writeBackupLog(fmt.Sprintf("Downloaded previous DIDX: %d bytes", len(previousDidx)))
	}

	if bytes.HasPrefix(previousDidx, didxMagic) {
		previousDidx = previousDidx[4096:]
		for i := 0; i*40 < len(previousDidx); i += 1 {
			e := DidxEntry{}
			e.offset = binary.LittleEndian.Uint64(previousDidx[i*40 : i*40+8])
			e.digest = previousDidx[i*40+8 : i*40+40]
			shahash := hex.EncodeToString(e.digest)
			knownChunks.Set(shahash, true)
		}
	}

	writeBackupLog(fmt.Sprintf("Known chunks: %d", knownChunks.Len()))

	pxarChunk := ChunkState{}
	pxarChunk.Init(newchunk, reusechunk, failedchunk, knownChunks, progress, totalSize, onStats, backupdir)
	pxarChunk.tel = directoryTelemetry

	pcat1Chunk := ChunkState{}
	pcat1Chunk.Init(newchunk, reusechunk, failedchunk, knownChunks, nil, totalSize, nil, "")

	pxarChunk.wrid, err = client.CreateDynamicIndex(archive.ArchiveName)
	if err != nil {
		return err
	}
	pcat1Chunk.wrid, err = client.CreateDynamicIndex("catalog.pcat1.didx")
	if err != nil {
		return err
	}

	archive.WriteCB = func(b []byte) error {
		// Checked on every data block written: a Stop aborts WriteDir here,
		// which unwinds to the CreateVSSSnapshot callback so the shadow copy is
		// released, and skips index finalization so PBS discards the partial.
		if err := backupCancelled(ctx); err != nil {
			return err
		}
		return pxarChunk.HandleData(b, client)
	}

	archive.CatalogWriteCB = func(b []byte) error {
		if err := backupCancelled(ctx); err != nil {
			return err
		}
		return pcat1Chunk.HandleData(b, client)
	}

	if _, err = archive.WriteDir(backupdir, "", true); err != nil {
		return fmt.Errorf("failed to write directory archive: %w", err)
	}

	// Map VSS shadow-copy paths back to the original logical root so the status
	// lists are meaningful to the user (no-op for non-VSS backups, where
	// backupdir == originalPath). Reused for both the aggregate status and sidecar.
	logicalSkipped := toLogicalPaths(archive.SkippedFiles, backupdir, originalPath)
	logicalExcluded := toLogicalPaths(archive.ExcludedFiles, backupdir, originalPath)
	logicalReadErrors := toLogicalPaths(archive.ReadErrors, backupdir, originalPath)
	logicalOnlineOnly := toLogicalPaths(archive.OnlineOnlyFiles, backupdir, originalPath)

	// Collect skipped files from archive
	if len(logicalSkipped) > 0 {
		writeBackupLog(fmt.Sprintf("Backup completed with %d skipped files/directories", len(logicalSkipped)))
		client.SkippedFiles = append(client.SkippedFiles, logicalSkipped...)
	}

	// Genuine read errors / content instability drive the outcome (v2-H-02).
	if len(logicalReadErrors) > 0 {
		client.ReadErrors = append(client.ReadErrors, logicalReadErrors...)
	}

	// Online-only placeholders (§13.2 R1): known absences, not read errors.
	if len(logicalOnlineOnly) > 0 {
		client.OnlineOnlyFiles = append(client.OnlineOnlyFiles, logicalOnlineOnly...)
	}

	// Collect files excluded by user policy (H-04), kept distinct from errors.
	if len(logicalExcluded) > 0 {
		writeBackupLog(fmt.Sprintf("%d files/directories excluded by user policy", len(logicalExcluded)))
		client.ExcludedFiles = append(client.ExcludedFiles, logicalExcluded...)
	}

	if err := archivedNothing(archive, originalPath); err != nil {
		return err
	}

	if err = pxarChunk.EOF(client); err != nil {
		return err
	}
	if err = pcat1Chunk.EOF(client); err != nil {
		return err
	}

	// Serialize NTFS metadata collected during the walk and upload it as a
	// blob in the same backup session. The blob is listed in the PBS manifest
	// alongside backup.pxar.didx and catalog.pcat1.didx so restore tools can
	// fetch it without extracting the whole archive. Best-effort: a failure
	// here does NOT fail the backup — the file data is already safe.
	if aclBytes, aclErr := ntfsCollector.Finalize(); aclErr != nil {
		writeBackupLog(fmt.Sprintf("WARNING: failed to serialize NTFS metadata: %v", aclErr))
	} else if len(aclBytes) > 0 {
		entries, uniqueSDDLs, metaErrs := ntfsCollector.Stats()
		writeBackupLog(fmt.Sprintf("NTFS metadata: %d entries, %d unique SDDLs, %d errors, %d bytes gzipped",
			entries, uniqueSDDLs, metaErrs, len(aclBytes)))
		if upErr := client.UploadBlob(BackupAclsFilename, aclBytes); upErr != nil {
			writeBackupLog(fmt.Sprintf("WARNING: failed to upload NTFS metadata blob: %v", upErr))
		}
	}

	// Persist a per-snapshot status sidecar (files excluded by policy + files
	// skipped on read errors) as a manifest blob, so the GUI can list them without
	// restoring the archive. Best-effort: a failure here does NOT fail the backup.
	sidecar := &BackupSidecar{
		FormatVersion:     1,
		BackupID:          client.Manifest.BackupID,
		Directory:         originalPath,
		GeneratedAt:       time.Now().Unix(),
		ExcludedByPolicy:  excludedToIssues(logicalExcluded),
		SkippedReadError:  skippedToIssues(logicalReadErrors),
		SkippedOnlineOnly: onlineOnlyToIssues(logicalOnlineOnly),
	}
	if sidecarBytes, sErr := json.Marshal(sidecar); sErr != nil {
		writeBackupLog(fmt.Sprintf("WARNING: failed to serialize status sidecar: %v", sErr))
	} else if upErr := client.UploadBlob(BackupStatusFilename, sidecarBytes); upErr != nil {
		writeBackupLog(fmt.Sprintf("WARNING: failed to upload status sidecar: %v", upErr))
	}

	// The recovery path, written BEFORE the manifest. The manifest records the
	// files it has seen, so a blob uploaded after it is absent from what
	// /finish validates — the blob would sit in the snapshot and no restore
	// tool would look for it.
	//
	// NOT best-effort, unlike the two sidecars above: an encrypted snapshot
	// without its escrow blob is recoverable only through our control plane,
	// which is the single dependency this file exists to remove.
	if err := client.UploadEscrowBlobIfEncrypted(); err != nil {
		return fmt.Errorf("failed to write the backup key escrow blob: %w", err)
	}

	// Upload manifest with retry
	retryConfig := retry.DefaultConfig()
	retryConfig.MaxAttempts = 5
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	err = retry.DoWithJitter(ctx, retryConfig, retry.DefaultRetryable, func() error {
		return client.UploadManifest()
	})
	if err != nil {
		return fmt.Errorf("failed to upload manifest after retries: %w", err)
	}

	return nil
}

// directoryManifestBytes is the logical PXAR payload recorded by PBS at close.
// Catalogs and sidecars are metadata, not additional backed-up file content.
func directoryManifestBytes(files []pbscommon.File) uint64 {
	var total uint64
	for _, f := range files {
		if strings.HasSuffix(f.Filename, ".pxar.didx") && f.Size > 0 {
			total += uint64(f.Size)
		}
	}
	return total
}
