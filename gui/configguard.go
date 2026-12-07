package main

// configguard.go — CLIENT-CONFIG 5.3 layer 3: tamper detection and revert.
//
// The service remembers the bytes it last wrote to config.json and
// scheduled_jobs.json. A file that no longer matches (edited, replaced or
// deleted by anything but this process) is put back, the event is logged, and
// it rides the next check-in as a coded security warning, [NB-4004]: an audit
// signal the portal shows on the machine page.
//
// WHAT THIS IS AND IS NOT. Layer 1 (the server re-asserts managed config every
// cycle) is the control; layer 2 (the service-only DACL) raises the bar. This
// layer makes tampering visible and shortens how long it lasts. A local
// administrator can still stop the service and edit, and the file's baseline
// is whatever the service held when it started, so an edit made while the
// service was stopped is adopted, not reverted. The server's copy settles it.

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	guardInterval = 15 * time.Second
	guardKeep     = 24 * time.Hour // how long an event stays a warning
	guardMaxWarn  = 3
)

type guardedFile struct {
	good []byte
	sum  [32]byte
}

type tamperEvent struct {
	path string
	at   time.Time
	gone bool
}

var guard = struct {
	mu     sync.Mutex
	files  map[string]*guardedFile
	events []tamperEvent
}{files: map[string]*guardedFile{}}

// guardRecordLocked notes what the service just wrote. guard.mu is held by
// the caller (writeServiceOnlyFile), so a check never sees a write half done.
func guardRecordLocked(path string, data []byte) {
	guard.files[path] = &guardedFile{good: bytes.Clone(data), sum: sha256.Sum256(data)}
}

// guardAdopt takes the file as it is now as the baseline (service start).
func guardAdopt(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	guard.mu.Lock()
	defer guard.mu.Unlock()
	if _, ok := guard.files[path]; !ok {
		guardRecordLocked(path, data)
	}
}

// guardCheck compares every guarded file with what the service wrote and puts
// back any that differ. It returns the events it handled.
func guardCheck(now time.Time) []tamperEvent {
	guard.mu.Lock()
	defer guard.mu.Unlock()
	var found []tamperEvent
	for path, g := range guard.files {
		cur, err := os.ReadFile(path)
		gone := os.IsNotExist(err)
		if err != nil && !gone {
			continue // unreadable right now: not evidence of an edit
		}
		if !gone && sha256.Sum256(cur) == g.sum {
			continue
		}
		ev := tamperEvent{path: path, at: now, gone: gone}
		if werr := atomicWriteFile(path, g.good, 0600); werr != nil {
			writeErrorLog(fmt.Sprintf("[ConfigGuard] %s was changed outside the service and could NOT be restored: %v", path, werr))
		} else {
			if rerr := restrictToServiceOnly(path); rerr != nil {
				writeWarnLog(fmt.Sprintf("[ConfigGuard] restored %s but could not narrow its permissions: %v", path, rerr))
			}
			writeWarnLog(fmt.Sprintf("[ConfigGuard] %s was changed outside the service; restored", path))
		}
		guard.events = append(guard.events, ev)
		found = append(found, ev)
	}
	if n := len(guard.events); n > 20 {
		guard.events = guard.events[n-20:]
	}
	return found
}

// guardWarnings is the coded warnings for recent events, newest first.
func guardWarnings(now time.Time) []string {
	guard.mu.Lock()
	defer guard.mu.Unlock()
	var out []string
	for i := len(guard.events) - 1; i >= 0 && len(out) < guardMaxWarn; i-- {
		ev := guard.events[i]
		if now.Sub(ev.at) > guardKeep {
			continue
		}
		what := "edited"
		if ev.gone {
			what = "deleted"
		}
		out = append(out, fmt.Sprintf("%s :: %s %s at %s", errPostureTamper, filepath.Base(ev.path), what, ev.at.UTC().Format(time.RFC3339)))
	}
	return out
}

// runConfigGuard checks until stop is closed.
func runConfigGuard(stop <-chan struct{}) {
	t := time.NewTicker(guardInterval)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-t.C:
			guardCheck(now)
		}
	}
}
