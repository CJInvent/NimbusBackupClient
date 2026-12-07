//go:build !windows

package main

import "time"

// Ownership is a Windows security concept; nothing to do elsewhere.
func setOwnerSince(sid, path string, since time.Time) (int, error) { return 0, nil }
