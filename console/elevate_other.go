//go:build !windows

package main

import "errors"

// errElevationDeclined is the person declining the system's prompt.
var errElevationDeclined = errors.New("elevation declined")

// runElevated has no meaning off Windows: there is no UAC.
func runElevated(string, []string, func()) (int, error) {
	return 0, errors.New("elevation is available on Windows only")
}
