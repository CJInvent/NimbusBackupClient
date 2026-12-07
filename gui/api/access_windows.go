//go:build windows

package api

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	advapi32          = windows.NewLazySystemDLL("advapi32.dll")
	procAccessCheck   = advapi32.NewProc("AccessCheck")
	fileGenericMapped = genericMapping{GenericRead: 0x120089, GenericWrite: 0x120116, GenericExecute: 0x1200A0, GenericAll: 0x1F01FF}
)

// FILE_READ_DATA / FILE_LIST_DIRECTORY, FILE_ADD_FILE, FILE_ADD_SUBDIRECTORY.
const (
	fileReadData     = 0x1
	fileAddFile      = 0x2
	fileAddSubdir    = 0x4
	securityIdentify = 1 // SecurityIdentification
	tokenImpersonate = 2 // TokenImpersonation
)

type genericMapping struct{ GenericRead, GenericWrite, GenericExecute, GenericAll uint32 }

// tokenAccess is a caller's impersonation token. AccessCheck needs one, and
// an identification-level token is enough: it is read, never used to act.
// The duplicate keeps TOKEN_DUPLICATE so Clone can copy it for a job that
// outlives the connection.
type tokenAccess struct {
	mu  sync.Mutex
	tok windows.Token
}

// NewTokenAccess duplicates tok into a handle the Access owns.
func newTokenAccess(tok windows.Token) (*tokenAccess, error) {
	var dup windows.Token
	if err := windows.DuplicateTokenEx(tok, windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE, nil, securityIdentify, tokenImpersonate, &dup); err != nil {
		return nil, fmt.Errorf("could not duplicate the caller's token for access checks: %w", err)
	}
	return &tokenAccess{tok: dup}, nil
}

func rightMask(r AccessRight) (uint32, error) {
	switch r {
	case RightRead:
		return fileReadData, nil
	case RightAddEntries:
		return fileAddFile | fileAddSubdir, nil
	}
	return 0, errors.New("unknown access right")
}

func (a *tokenAccess) AllowsSDDL(sddl string, right AccessRight) (bool, error) {
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return false, fmt.Errorf("security descriptor does not parse: %w", err)
	}
	return a.check(sd, right)
}

func (a *tokenAccess) AllowsSD(sd []byte, right AccessRight) (bool, error) {
	if len(sd) < 20 {
		return false, errors.New("security descriptor too short")
	}
	// A copy: AccessCheck must not see bytes the caller keeps editing, and
	// the pointer must stay valid for the call.
	cp := append([]byte(nil), sd...)
	return a.check((*windows.SECURITY_DESCRIPTOR)(unsafe.Pointer(&cp[0])), right)
}

func (a *tokenAccess) check(sd *windows.SECURITY_DESCRIPTOR, right AccessRight) (bool, error) {
	want, err := rightMask(right)
	if err != nil {
		return false, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tok == 0 {
		return false, errors.New("the caller's token is closed")
	}
	var (
		priv    [256]byte
		privLen = uint32(len(priv))
		granted uint32
		status  int32
	)
	gm := fileGenericMapped
	r1, _, e1 := procAccessCheck.Call(
		uintptr(unsafe.Pointer(sd)), uintptr(a.tok), uintptr(want),
		uintptr(unsafe.Pointer(&gm)), uintptr(unsafe.Pointer(&priv[0])),
		uintptr(unsafe.Pointer(&privLen)), uintptr(unsafe.Pointer(&granted)),
		uintptr(unsafe.Pointer(&status)))
	runtime.KeepAlive(sd)
	if r1 == 0 {
		return false, fmt.Errorf("AccessCheck: %w", e1)
	}
	return status != 0 && granted&want == want, nil
}

func (a *tokenAccess) Clone() (Access, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tok == 0 {
		return nil, errors.New("the caller's token is closed")
	}
	return newTokenAccess(a.tok)
}

func (a *tokenAccess) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tok == 0 {
		return nil
	}
	err := a.tok.Close()
	a.tok = 0
	return err
}
