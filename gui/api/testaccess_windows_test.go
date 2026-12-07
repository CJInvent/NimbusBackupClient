//go:build windows

package api

import "testing"

// testUserAccess is a real token for a caller who is not an administrator
// in the test's eyes: the test process's own.
func testUserAccess(t *testing.T) Access {
	t.Helper()
	return ownAccess(t)
}
