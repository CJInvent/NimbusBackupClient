package main

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

func protectDataDir(dir string) error {
	// A link in the folder's place would send the permissions, and then the
	// service's files, wherever its maker chose.
	if fi, err := os.Lstat(dir); err != nil {
		return err
	} else if !fi.IsDir() {
		return fmt.Errorf("%s is a link or a file, not a folder", dir)
	}
	// Owned by Administrators, inheritance from ProgramData cut.
	return restrictToServiceOnly(dir)
}

// ownedByService reports whether an entry belongs to SYSTEM, Administrators or
// the Windows installer. An elevated administrator's files belong to
// Administrators.
func ownedByService(path string) bool {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil {
		return false
	}
	return owner.IsWellKnown(windows.WinLocalSystemSid) || owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) ||
		owner.String() == "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464" // TrustedInstaller
}
