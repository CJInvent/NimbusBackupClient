//go:build windows

package main

import (
	"encoding/json"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Exercise the actual PowerShell query against simulated disks, without
// touching a real device. A RAW disk has no partitions; errors for a
// partitioned disk must still fail the inventory rather than being hidden.
func TestInventoryScriptRawDiskAndPartitionErrors(t *testing.T) {
	prefix := `function Get-Disk {
 [pscustomobject]@{Number=0;UniqueId='boot';UniqueIdFormat='test';Guid='boot-guid';Signature=0;PartitionStyle='GPT';Size=100;FriendlyName='boot';IsBoot=$true;IsSystem=$true}
 [pscustomobject]@{Number=1;UniqueId='raw';UniqueIdFormat='test';Guid='';Signature=0;PartitionStyle='RAW';Size=100;FriendlyName='raw';IsBoot=$false;IsSystem=$false}
}
function Get-Partition {
 param([int]$DiskNumber)
 if ($DiskNumber -eq 1) { throw 'RAW disk must not be queried' }
 [pscustomobject]@{Guid='part-guid';Offset=1;Size=99;IsBoot=$true;IsSystem=$true;DriveLetter='C'}
}
`
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", prefix+storageInventoryScript)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("inventory query: %v: %s", err, out)
	}
	var disks []nativeStorageDisk
	if err := json.Unmarshal(out, &disks); err != nil {
		t.Fatalf("decode query: %v: %s", err, out)
	}
	if len(disks) != 2 || disks[0].Style != "GPT" || len(disks[0].Partitions) != 1 || disks[1].Style != "RAW" || len(disks[1].Partitions) != 0 {
		t.Fatalf("unexpected inventory: %+v", disks)
	}
	broken := strings.Replace(prefix, "[pscustomobject]@{Guid='part-guid'", "throw 'partition access denied'; [pscustomobject]@{Guid='part-guid'", 1)
	cmd = exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", broken+storageInventoryScript)
	out, err = cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "partition access denied") {
		t.Fatalf("partition error suppressed: %v: %s", err, out)
	}
}

func TestStorageInventoryNonCBoot(t *testing.T) {
	raw := []nativeStorageDisk{{Number: 7, UniqueID: "disk-serial", Format: "vendor", DiskID: "disk-guid", Style: "GPT", Boot: true, System: true, Partitions: []nativeStoragePartition{{ID: "partition-guid", Boot: true, Letter: "W"}}}}
	got, err := buildStorageDevices(raw, "W:")
	if err != nil || len(got) != 1 || !got[0].BootVerified {
		t.Fatalf("non-C boot unresolved: %+v %v", got, err)
	}
	raw[0].Partitions[0].Letter = "C"
	got, err = buildStorageDevices(raw, "W:")
	if err != nil || got[0].BootVerified {
		t.Fatalf("wrong Windows partition trusted: %+v %v", got, err)
	}
}
func TestStorageInventoryLive(t *testing.T) {
	if os.Getenv("NIMBUS_STORAGE_ACCEPTANCE") != "1" {
		t.Skip("explicit live storage acceptance")
	}
	disks, err := discoverStorageDevices()
	if err != nil {
		t.Fatal(err)
	}
	boot := 0
	verified := 0
	for _, d := range disks {
		if d.Boot {
			boot++
			if !d.BootVerified || d.ID == "" || d.DiskID == "" {
				t.Fatalf("boot evidence incomplete: %+v", d)
			}
		}
	}
	if boot != 1 {
		t.Fatalf("boot count %d", boot)
	}
	for _, d := range disks {
		// F-39: what each disk's identity is worth, for the ledger's record.
		t.Logf("%s: strength=%q model=%q id=%s", d.Path, d.IdentityStrength, d.Model, d.ID)
		if d.ID != "" && d.IdentityStrength == "" {
			t.Fatalf("%s has an identity but no strength", d.Path)
		}
		ptr, err := windows.UTF16PtrFromString(d.Path)
		if err != nil {
			t.Fatal(err)
		}
		h, err := windows.CreateFile(ptr, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		err = verifyOpenedStorageDevice(uintptr(h), d)
		if d.DiskID == "" {
			// A RAW disk can be inventoried but has no persistent layout ID.
			// It must remain fail-closed for backup until it has a baseline.
			windows.CloseHandle(h)
			if err == nil || !strings.Contains(err.Error(), "opened disk layout identity differs") {
				t.Fatalf("%s has no layout ID but did not fail closed: %v", d.Path, err)
			}
			t.Logf("%s: inventoried without a layout ID; backup verification refused", d.Path)
			continue
		}
		if err != nil {
			windows.CloseHandle(h)
			t.Fatal(err)
		}
		d.ID = "replacement"
		if err := verifyOpenedStorageDevice(uintptr(h), d); err == nil {
			windows.CloseHandle(h)
			t.Fatal("wrong device baseline accepted")
		}
		windows.CloseHandle(h)
		verified++
	}
	t.Logf("inventoried %d disk(s), verified %d opened-handle identities and Windows/partition agreement", len(disks), verified)
}
