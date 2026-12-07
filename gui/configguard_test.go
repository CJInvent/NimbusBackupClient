package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func resetGuard() {
	guard.mu.Lock()
	guard.files = map[string]*guardedFile{}
	guard.events = nil
	guard.mu.Unlock()
}

func TestAnEditedProtectedFileIsPutBackAndReported(t *testing.T) {
	resetGuard()
	p := filepath.Join(t.TempDir(), "config.json")
	if err := writeServiceOnlyFile(p, []byte(`{"ok":true}`)); err != nil {
		t.Fatal(err)
	}
	if ev := guardCheck(time.Now()); len(ev) != 0 {
		t.Fatalf("an untouched file reported %v", ev)
	}
	if err := os.WriteFile(p, []byte(`{"ok":false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if ev := guardCheck(now); len(ev) != 1 || ev[0].gone {
		t.Fatalf("edit not detected: %v", ev)
	}
	if got, _ := os.ReadFile(p); string(got) != `{"ok":true}` {
		t.Fatalf("not restored, file holds %s", got)
	}
	w := guardWarnings(now)
	if len(w) != 1 || !strings.HasPrefix(w[0], "[NB-4004]") || !strings.Contains(w[0], "config.json edited") {
		t.Fatalf("warnings = %v", w)
	}
	// Settled: the next pass is quiet.
	if ev := guardCheck(now.Add(time.Second)); len(ev) != 0 {
		t.Fatalf("a restored file reported again: %v", ev)
	}
}

func TestADeletedProtectedFileIsRecreated(t *testing.T) {
	resetGuard()
	p := filepath.Join(t.TempDir(), "scheduled_jobs.json")
	if err := writeServiceOnlyFile(p, []byte(`[]`)); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(p)
	ev := guardCheck(time.Now())
	if len(ev) != 1 || !ev[0].gone {
		t.Fatalf("deletion not detected: %v", ev)
	}
	if got, err := os.ReadFile(p); err != nil || string(got) != `[]` {
		t.Fatalf("not recreated: %q %v", got, err)
	}
	if w := guardWarnings(time.Now()); len(w) != 1 || !strings.Contains(w[0], "deleted") {
		t.Fatalf("warnings = %v", w)
	}
}

func TestTheServicesOwnWriteIsNotTamper(t *testing.T) {
	resetGuard()
	p := filepath.Join(t.TempDir(), "config.json")
	_ = writeServiceOnlyFile(p, []byte("one"))
	_ = writeServiceOnlyFile(p, []byte("two"))
	if ev := guardCheck(time.Now()); len(ev) != 0 {
		t.Fatalf("the service's own second write was reported: %v", ev)
	}
	if got, _ := os.ReadFile(p); string(got) != "two" {
		t.Fatalf("the newer write was reverted to %q", got)
	}
}

func TestAnEditWhileStoppedIsAdoptedNotReverted(t *testing.T) {
	resetGuard()
	p := filepath.Join(t.TempDir(), "config.json")
	_ = os.WriteFile(p, []byte("edited while stopped"), 0o600)
	guardAdopt(p)
	if ev := guardCheck(time.Now()); len(ev) != 0 {
		t.Fatalf("the baseline was reported: %v", ev)
	}
}

func TestOldEventsStopBeingWarnings(t *testing.T) {
	resetGuard()
	p := filepath.Join(t.TempDir(), "config.json")
	_ = writeServiceOnlyFile(p, []byte("x"))
	_ = os.WriteFile(p, []byte("y"), 0o600)
	at := time.Now()
	guardCheck(at)
	if w := guardWarnings(at.Add(guardKeep + time.Minute)); len(w) != 0 {
		t.Fatalf("a day-old event is still a warning: %v", w)
	}
}
