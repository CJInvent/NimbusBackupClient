//go:build !windows

package api

// PathAllows: there are no Windows descriptors off Windows; the operating
// system's own permissions decide when the service touches the path.
func (c *Caller) PathAllows(string, AccessRight) error { return nil }
