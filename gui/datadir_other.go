//go:build !windows

package main

import "os"

func protectDataDir(dir string) error { return os.Chmod(dir, 0o700) } // #nosec G302 -- a folder needs its x bit

func ownedByService(string) bool { return true }
