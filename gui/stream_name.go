package main

import (
	"fmt"
	"strings"
)

// checkStreamName refuses an alternate stream name that is more than a name.
// It comes from the backed-up machine, and Windows resolves ".." in
// "file.txt:\\..\\..\\x" as text before it opens anything, so the stream
// would be written as a file outside the restore's destination, by SYSTEM.
func checkStreamName(name string) error {
	if name == "" {
		return fmt.Errorf("empty stream name")
	}
	bad := func(r rune) bool { return r < 0x20 || strings.ContainsRune(`\/:*?"<>|`, r) }
	if strings.ContainsFunc(name, bad) {
		return fmt.Errorf("unsafe stream name refused: %q", name)
	}
	return nil
}
