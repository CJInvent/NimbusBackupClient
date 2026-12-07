package api

import "errors"

// What the caller's own token may do to an object (docs/V4-LOCAL-API.md 5).
//
// The console's pipe is identification level, so the service cannot act as the
// caller; it asks Windows instead. AccessCheck takes the caller's token and an
// object's security descriptor and answers whether THAT account holds a right,
// which is the question browse, restore and the folder picker all reduce to.
//
// FAIL CLOSED. A caller with no Access, a descriptor that does not parse, an
// error from Windows: each is "no". An administrator is the one exemption and
// is decided from Caller.Admin before any of this is asked.

// AccessRight is what is asked of an object.
type AccessRight int

const (
	// RightRead is FILE_READ_DATA on a file and FILE_LIST_DIRECTORY on a
	// directory (the same bit).
	RightRead AccessRight = iota
	// RightAddEntries is FILE_ADD_FILE | FILE_ADD_SUBDIRECTORY on a directory:
	// what creating a file or a folder inside it needs.
	RightAddEntries
)

// Access is a caller's token, ready to be checked against descriptors.
type Access interface {
	// AllowsSD checks a SELF-RELATIVE security descriptor.
	AllowsSD(sd []byte, right AccessRight) (bool, error)
	// AllowsSDDL checks a descriptor in SDDL form (the directory ACL
	// side-car stores these).
	AllowsSDDL(sddl string, right AccessRight) (bool, error)
	// Clone returns an independent handle that outlives the connection, for a
	// job that runs after the request that started it has been answered. The
	// holder must Close it.
	Clone() (Access, error)
	// Close releases the handle.
	Close() error
}

// MayAccessSDDL is the one question the filters ask. An administrator needs
// no descriptor; anyone else needs an Access and a descriptor that allows.
func (c *Caller) MayAccessSDDL(sddl string, right AccessRight) bool {
	if c == nil {
		return false
	}
	if c.Admin {
		return true
	}
	if c.Access == nil || sddl == "" {
		return false
	}
	ok, err := c.Access.AllowsSDDL(sddl, right)
	return err == nil && ok
}

// MayAccessSD is MayAccessSDDL for a binary descriptor (NTFS images).
func (c *Caller) MayAccessSD(sd []byte, right AccessRight) bool {
	if c == nil {
		return false
	}
	if c.Admin {
		return true
	}
	if c.Access == nil || len(sd) == 0 {
		return false
	}
	ok, err := c.Access.AllowsSD(sd, right)
	return err == nil && ok
}

// Detached returns a copy of the caller whose Access is independent of the
// connection, and a release func. Used for jobs.
func (c *Caller) Detached() (*Caller, func(), error) {
	if c == nil {
		return nil, nil, errors.New("no caller")
	}
	cp := *c
	if c.Access == nil {
		return &cp, func() {}, nil
	}
	a, err := c.Access.Clone()
	if err != nil {
		return nil, nil, err
	}
	cp.Access = a
	return &cp, func() { _ = a.Close() }, nil
}
