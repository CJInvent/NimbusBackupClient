//go:build windows
// +build windows

package main

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// restrictToServiceOnly gives a file or folder to the two principals that need
// it, and to nobody else:
//
//	S-1-5-18     LocalSystem (the service, the only thing that runs backups)
//	S-1-5-32-544 local Administrators (recovery, and they own the box anyway)
//
// The whole list of permissions is replaced. icacls /inheritance:r /grant:r,
// used until 2026-12-26, removes what is inherited and replaces the entries it
// names; an entry somebody else had added stayed. The owner is replaced too,
// because an owner can always change the permissions back.
func restrictToServiceOnly(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	inherit := ""
	if fi.IsDir() {
		inherit = "OICI" // and everything below it
	}
	return setSecurity(path, fmt.Sprintf("O:BAG:BAD:PAI(A;%[1]s;FA;;;SY)(A;%[1]s;FA;;;BA)", inherit))
}

// setSecurity replaces the owner and the permissions of path, and cuts
// inheritance. An account that may not give files to Administrators (a
// developer's, never the service) gets the permissions without the owner.
func setSecurity(path, sddl string) error {
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	const acl = windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION
	// SetNamedSecurityInfo also carries the change into existing entries that
	// inherit.
	err = windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|acl, owner, nil, dacl, nil)
	if err == nil {
		return nil
	}
	if aclErr := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, acl, nil, nil, dacl, nil); aclErr != nil {
		return fmt.Errorf("set permissions of %s: %w", path, aclErr)
	}
	return fmt.Errorf("give %s to Administrators: %w", path, err)
}
