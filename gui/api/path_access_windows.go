//go:build windows

package api

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// PathAllows asks Windows whether the caller's own token holds right on the
// file or folder at path: AccessCheck of that object's descriptor. An
// administrator is not asked. Any failure is "no".
func (c *Caller) PathAllows(path string, right AccessRight) error {
	if c == nil {
		return fmt.Errorf("no caller")
	}
	if c.Admin {
		return nil
	}
	if c.Access == nil {
		return fmt.Errorf("the caller's rights could not be read")
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.GROUP_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("the permissions of %s could not be read: %w", path, err)
	}
	ok, err := c.Access.AllowsSDDL(sd.String(), right)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("the caller's account is not permitted that on %s", path)
	}
	return nil
}
