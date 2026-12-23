//go:build windows

package main

import (
	"controlplane"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// Fixed read-only query. No job/portal input is interpolated into shell code.
// Storage UniqueId is the device identifier; disk/partition GUIDs independently
// detect cloned/replaced media. WindowsDirectory comes from the Win32 API.
const storageInventoryScript = `$ErrorActionPreference='Stop'
$items=@(Get-Disk | ForEach-Object {
 $d=$_
 $parts=@()
 if ([string]$d.PartitionStyle -ne 'RAW') {
  $parts=@(Get-Partition -DiskNumber $d.Number | ForEach-Object {
   [ordered]@{ID=[string]$_.Guid;Offset=[uint64]$_.Offset;Size=[uint64]$_.Size;Boot=[bool]$_.IsBoot;System=[bool]$_.IsSystem;Letter=[string]$_.DriveLetter}
  })
 }
 [ordered]@{Number=[int]$d.Number;UniqueID=[string]$d.UniqueId;Format=[string]$d.UniqueIdFormat;DiskID=[string]$d.Guid;Signature=[uint32]$d.Signature;Style=[string]$d.PartitionStyle;Size=[int64]$d.Size;Model=[string]$d.FriendlyName;Boot=[bool]$d.IsBoot;System=[bool]$d.IsSystem;Partitions=$parts}
})
ConvertTo-Json -InputObject $items -Depth 5 -Compress`

type nativeStorageDisk struct {
	Number                                 int
	UniqueID, Format, DiskID, Style, Model string
	Signature                              uint32
	Size                                   int64
	Boot, System                           bool
	Partitions                             []nativeStoragePartition
}
type nativeStoragePartition struct {
	ID           string
	Offset, Size uint64
	Boot, System bool
	Letter       string
}

func discoverStorageDevices() ([]controlplane.StorageDevice, error) {
	windowsDir, err := windows.GetSystemWindowsDirectory()
	if err != nil {
		return nil, fmt.Errorf("identify running Windows directory: %w", err)
	}
	// Bounded retry, and the reason in the error (V4-FIRST-ENROLLMENT 3.4):
	// a failure latches until someone approves, so it must say why, and a
	// transient one should not latch at all.
	out, err := retryStorageInventory(func() ([]byte, error) {
		return runInventoryCommand(storageInventoryTimeout, func(cmd *exec.Cmd) {
			cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		}, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", storageInventoryScript)
	}, inventoryClock{now: time.Now, sleep: time.Sleep})
	if err != nil {
		return nil, fmt.Errorf("read Windows storage identity: %w", err)
	}
	// Deterministic failures from here: not retried.
	if len(out) > 1024*1024 {
		return nil, fmt.Errorf("storage inventory exceeds limit")
	}
	var raw []nativeStorageDisk
	if err = json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("decode Windows storage identity: %w", err)
	}
	devices, err := buildStorageDevices(raw, filepath.VolumeName(windowsDir))
	if err != nil {
		return nil, err
	}
	for i := range devices {
		// A device that reports no hardware identifier is identified by its
		// disk GUID, size and layout (withStorageIdentity), like every
		// approval. Only a disk with no GUID either stays unapprovable, and
		// stays visible; a bound device disappearing still latches.
		id, idErr := storagePathID(devices[i].Path)
		devices[i] = withStorageIdentity(devices[i], id, idErr)
	}
	return devices, nil
}

func buildStorageDevices(raw []nativeStorageDisk, windowsVolume string) ([]controlplane.StorageDevice, error) {
	result := make([]controlplane.StorageDevice, 0, len(raw))
	systemDisk := -1
	systemCount := 0
	for _, d := range raw {
		if d.System {
			systemDisk = d.Number
			systemCount++
		}
	}
	for _, d := range raw {
		id := ""
		if strings.TrimSpace(d.UniqueID) != "" {
			sum := sha256.Sum256([]byte("nimbus-storage-v1\x00" + strings.TrimSpace(d.Format) + "\x00" + strings.TrimSpace(d.UniqueID)))
			id = "v1:" + hex.EncodeToString(sum[:])
		}
		diskID := strings.ToLower(strings.Trim(d.DiskID, "{}"))
		if d.Style == "MBR" && d.Signature != 0 {
			diskID = fmt.Sprintf("mbr:%08x", d.Signature)
		}
		entry := controlplane.StorageDevice{ID: id, DiskID: diskID, Path: fmt.Sprintf(`\\.\PhysicalDrive%d`, d.Number), SizeBytes: d.Size, Boot: d.Boot, Model: storageModel(d.Model)}
		for _, p := range d.Partitions {
			partID := strings.ToLower(strings.Trim(p.ID, "{}"))
			if d.Style == "MBR" {
				partID = fmt.Sprintf("mbr:%08x:%d", d.Signature, p.Offset)
			}

			entry.Partitions = append(entry.Partitions, controlplane.StoragePartition{ID: partID, Offset: p.Offset, Size: p.Size, Boot: p.Boot, System: p.System})
			if p.Boot && d.Boot && strings.EqualFold(p.Letter+":", windowsVolume) && systemCount == 1 && systemDisk == d.Number {
				entry.BootVerified = true
			}
		}
		result = append(result, entry)
	}
	return result, nil
}
