//go:build windows

package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var enableOwnerPrivs sync.Once

// enablePrivilege turns on one privilege the process token holds. SYSTEM holds
// SeRestorePrivilege and SeTakeOwnershipPrivilege but does not run with them
// enabled.
func enablePrivilege(name string) error {
	var luid windows.LUID
	if err := windows.LookupPrivilegeValue(nil, windows.StringToUTF16Ptr(name), &luid); err != nil {
		return err
	}
	var tok windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &tok); err != nil {
		return err
	}
	defer func() { _ = tok.Close() }()
	tp := windows.Tokenprivileges{PrivilegeCount: 1}
	tp.Privileges[0] = windows.LUIDAndAttributes{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED}
	return windows.AdjustTokenPrivileges(tok, false, &tp, uint32(unsafe.Sizeof(tp)), nil, nil)
}

// setOwnerSince sets the owner of path (and, for a folder, of everything
// beneath it created at or after since) to the account with this SID.
func setOwnerSince(sid, path string, since time.Time) (int, error) {
	owner, err := windows.StringToSid(sid)
	if err != nil {
		return 0, fmt.Errorf("the caller's SID %q: %w", sid, err)
	}
	enableOwnerPrivs.Do(func() {
		_ = enablePrivilege("SeRestorePrivilege")
		_ = enablePrivilege("SeTakeOwnershipPrivilege")
	})
	n := 0
	var first error
	set := func(p string) {
		if e := windows.SetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION, owner, nil, nil, nil); e != nil {
			if first == nil {
				first = fmt.Errorf("%s: %w", p, e)
			}
			return
		}
		n++
	}
	st, err := os.Lstat(path)
	if err != nil {
		return 0, err
	}
	if !st.IsDir() {
		set(path)
		return n, first
	}
	slack := since.Add(-2 * time.Second) // clock granularity on the file system
	_ = filepath.WalkDir(path, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return nil
		}
		if a, ok := info.Sys().(*syscall.Win32FileAttributeData); ok &&
			time.Unix(0, a.CreationTime.Nanoseconds()).Before(slack) {
			return nil // already there before the job: not ours to re-own
		}
		set(p)
		return nil
	})
	return n, first
}
