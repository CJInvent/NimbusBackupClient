package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// The service's data folder belongs to SYSTEM and Administrators.
//
// C:\ProgramData lets every user create files and folders below it, and a new
// folder inherits that. So a standard user could drop a provisioning.json that
// enrolled an unconfigured machine at a server of his own, whose first "update"
// the service then installed as SYSTEM; or a marker, a run record or a cached
// listing the service believed. Hardening files one by one (serviceonly_file.go)
// cannot stop somebody from creating the next one. The folder can.

// disposable are the entries a user must never have put here and the service
// can do without: each is delivered again or rebuilt. An entry that belongs to
// somebody else is removed, not adopted.
//
// config.json, scheduled_jobs.json and the keys are not in the list: losing
// one that an old version wrote under a user's account would stop backups.
// They are reported instead.
var disposable = []string{
	provisioningFileName, "update", "webview2", "restore_cache",
	"managed_jobs.json", managedStateFile, "runs-inflight.json", logQueueFileName,
}

// secureDataDir makes the folder private before anything in it is read. Called
// first thing when the service starts.
func secureDataDir() {
	dir, err := getConfigDir()
	if err != nil {
		return // LoadConfig says so
	}
	// Judged before the folder's owner and permissions are replaced.
	foreign := foreignEntries(dir, ownedByService)
	if err := protectDataDir(dir); err != nil {
		reportStatePosture("folder-open")
		writeErrorLog(fmt.Sprintf("[Security] the data folder %s could not be restricted to SYSTEM and Administrators, so other users may change what the service reads: %v", dir, err))
	}
	for _, name := range foreign {
		path := filepath.Join(dir, name)
		if !slices.Contains(disposable, name) {
			reportStatePosture("foreign:" + name)
			writeWarnLog(fmt.Sprintf("[Security] WARNING: %s belongs to an ordinary user account, not to SYSTEM or Administrators; check that its content is yours", path))
			continue
		}
		if err := os.RemoveAll(path); err != nil {
			writeErrorLog(fmt.Sprintf("[Security] %s was created by an ordinary user account and could not be removed: %v", path, err))
			continue
		}
		writeWarnLog(fmt.Sprintf("[Security] WARNING: %s was created by an ordinary user account and was removed without being read", path))
	}
}

// foreignEntries lists the entries of dir that a trusted account does not own.
// An owner that cannot be read counts as foreign.
func foreignEntries(dir string, trusted func(path string) bool) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".log" && !trusted(filepath.Join(dir, e.Name())) {
			out = append(out, e.Name())
		}
	}
	return out
}

// statePosture holds what secureDataDir and LoadConfig found wrong with the
// service's own files, for the console and the control server
// (GetSecurityWarnings). It stays until the service restarts.
var statePosture struct {
	sync.Mutex
	found []string
	at    time.Time
}

func reportStatePosture(what string) {
	statePosture.Lock()
	defer statePosture.Unlock()
	if statePosture.at.IsZero() {
		statePosture.at = time.Now()
	}
	if !slices.Contains(statePosture.found, what) {
		statePosture.found = append(statePosture.found, what)
	}
}

func statePostureWarnings() []string {
	statePosture.Lock()
	defer statePosture.Unlock()
	var out []string
	for _, w := range statePosture.found {
		out = append(out, fmt.Sprintf("%s :: %s, %s", errPostureState, w, statePosture.at.UTC().Format(time.RFC3339)))
	}
	return out
}
