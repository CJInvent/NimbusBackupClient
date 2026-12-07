package main

// CLIENT-CONFIG 5.3 layer 2: config.json and scheduled_jobs.json are written
// with a DACL that grants only SYSTEM and Administrators (no INTERACTIVE, no
// inherited ProgramData ACEs). It raises the bar; it does not stop an admin.

import (
	"log"
	"sync"
)

var hardenedOnce sync.Map // path -> struct{}: hardened this process

// writeServiceOnlyFile writes atomically, then narrows the DACL. A failed
// narrowing is logged, not fatal: the write itself succeeded and the server
// remains authoritative (layer 1).
func writeServiceOnlyFile(path string, data []byte) error {
	// Held across the write and the note of it, so the tamper check
	// (configguard.go) never meets the file between the two.
	guard.mu.Lock()
	defer guard.mu.Unlock()
	if err := atomicWriteFile(path, data, 0600); err != nil {
		return err
	}
	guardRecordLocked(path, data)
	if err := restrictToServiceOnly(path); err != nil {
		log.Printf("warning: could not restrict %s to SYSTEM and Administrators: %v", path, err)
	}
	return nil
}

// hardenExistingFile narrows a file written by an older version, once per
// process, so an upgrade does not leave the old inherited ACL in place.
func hardenExistingFile(path string) {
	if _, done := hardenedOnce.LoadOrStore(path, struct{}{}); done {
		return
	}
	if err := restrictToServiceOnly(path); err != nil {
		log.Printf("warning: could not restrict %s to SYSTEM and Administrators: %v", path, err)
	}
}
