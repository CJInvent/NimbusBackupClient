//go:build windows

package api

import (
	"context"
	"os/exec"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// diagnoseNetworkDenial logs everything needed to see why a descriptor with a
// NETWORK denial did or did not refuse a loopback SMB client, so the CI job
// can be fixed from its log alone (the denial is not asserted: on a GitHub
// runner the loopback connection was admitted, 2026-12-03; see
// docs/V4-LOCAL-API.md "Remote clients: what is proven").
//
// It reads, in this order:
//  1. the DACL the pipe actually carries, read back from the server handle
//     (is the deny ACE there, and first?);
//  2. the runner's own token groups (is the NETWORK SID, S-1-5-2, among them?);
//  3. while a loopback client holds the pipe open: the SMB sessions the OS
//     reports, with the client's address, dialect and signing, and the
//     session's own logon information (a loopback session that carries no
//     NETWORK SID is the likely cause);
//  4. the SMB client's loopback and security configuration.
//
// Each step logs its own failure and never fails the test.
func diagnoseNetworkDenial(t *testing.T, server windows.Handle, sddl, remote string) {
	t.Helper()
	t.Logf("DIAG descriptor requested: %s", sddl)
	if sd, err := windows.GetSecurityInfo(server, windows.SE_KERNEL_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.OWNER_SECURITY_INFORMATION); err != nil {
		t.Logf("DIAG read-back of the pipe's descriptor failed: %v", err)
	} else {
		t.Logf("DIAG descriptor the pipe carries: %s", sd.String())
	}

	if tok, err := windows.OpenCurrentProcessToken(); err != nil {
		t.Logf("DIAG open process token failed: %v", err)
	} else {
		defer tok.Close()
		if groups, err := tok.GetTokenGroups(); err != nil {
			t.Logf("DIAG token groups failed: %v", err)
		} else {
			hasNetwork := false
			for _, g := range groups.AllGroups() {
				if g.Sid.String() == "S-1-5-2" {
					hasNetwork = true
				}
			}
			t.Logf("DIAG the runner's own token holds the NETWORK SID (S-1-5-2): %t (%d groups)", hasNetwork, len(groups.AllGroups()))
		}
	}

	// Hold a loopback client open while the OS is asked who is connected.
	p, err := windows.UTF16PtrFromString(remote)
	if err != nil {
		t.Logf("DIAG remote name: %v", err)
		return
	}
	h, err := windows.CreateFile(p, clientAccess, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Logf("DIAG loopback open (second try) failed, which is the refusal: %v", err)
		return
	}
	defer windows.CloseHandle(h)
	t.Logf("DIAG loopback open (second try) succeeded: the descriptor did not refuse it")

	for _, c := range []struct{ label, script string }{
		{"SMB sessions", `Get-SmbSession | Format-List ClientComputerName,ClientUserName,Dialect,Encrypted,Signed,SessionId,NumOpens | Out-String`},
		{"SMB client configuration", `Get-SmbClientConfiguration | Format-List EnableSecuritySignature,RequireSecuritySignature,EnableLoopbackSupport,RequireSecureNegotiate | Out-String`},
		{"who the pipe's holder is", `whoami /all | Out-String`},
		{"windows build", `[System.Environment]::OSVersion.VersionString | Out-String`},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		out, err := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", c.script).CombinedOutput()
		cancel()
		if err != nil {
			t.Logf("DIAG %s: %v\n%s", c.label, err, out)
			continue
		}
		t.Logf("DIAG %s:\n%s", c.label, out)
	}
}
