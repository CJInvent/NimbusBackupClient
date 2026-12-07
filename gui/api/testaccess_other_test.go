//go:build !windows

package api

import "testing"

// testUserAccess is nil off Windows, where no destination check is made.
func testUserAccess(t *testing.T) Access {
	t.Helper()
	return nil
}
