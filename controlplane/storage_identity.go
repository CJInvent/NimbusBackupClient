package controlplane

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// StorageDevice is evidence, never an authority to change a binding.
// Path and drive letters deliberately do not participate in identity.
type StorageDevice struct {
	ID           string             `json:"id"`
	DiskID       string             `json:"disk_id"`
	Path         string             `json:"path"`
	SizeBytes    int64              `json:"size_bytes"`
	Boot         bool               `json:"boot"`
	BootVerified bool               `json:"boot_verified"`
	Partitions   []StoragePartition `json:"partitions"`
	// IdentityStrength says what ID is worth (docs/V4-BETA-FIXES.md §5):
	// IdentityStrong when the device reports a hardware identifier of its own
	// (an NAA or EUI-64 designator or a serial), IdentityWeak when it reports
	// none, or only the slot it sits in, so its ID is derived and the disk is
	// found by its GUID, size and layout instead. Empty only for a device with
	// no ID at all (no GUID either: it cannot be approved), which is why it is
	// omitempty. Every approval records it, and a binding without it is
	// refused (NimbusControl docs/V4-FIRST-ENROLLMENT.md section 10.3).
	IdentityStrength string `json:"identity_strength,omitempty"`
	// Model is the disk's friendly name, for display only. It never decides a
	// binding.
	Model string `json:"model,omitempty"`
}

// Identity strengths. See StorageDevice.IdentityStrength.
const (
	IdentityStrong = "strong"
	IdentityWeak   = "weak"
)

type StoragePartition struct {
	ID     string `json:"id"`
	Offset uint64 `json:"offset"`
	Size   uint64 `json:"size"`
	Boot   bool   `json:"boot"`
	System bool   `json:"system"`
}
type StorageBinding struct {
	Target string        `json:"target"` // boot | device:<ID>
	Device StorageDevice `json:"device"`
}
type StorageApproval struct {
	Revision    int64            `json:"revision"`
	Observation string           `json:"observation"`
	Bindings    []StorageBinding `json:"bindings"`
}
type StorageStatus struct {
	Authority string `json:"authority,omitempty"`
	// PreviousAuthority is the authority the approvals were made under, set
	// when a change of authority invalidated them (V4-FIRST-ENROLLMENT R2)
	// and cleared by the next approval. It rides the report so the server
	// records the move in its audit log, not only this machine's log
	// (NimbusControl docs/V4-FIRST-ENROLLMENT.md section 10.2).
	PreviousAuthority string           `json:"previous_authority,omitempty"`
	Observation       string           `json:"observation"`
	Revision          int64            `json:"revision"`
	Error             string           `json:"error,omitempty"`
	Devices           []StorageDevice  `json:"devices"`
	Bindings          []StorageBinding `json:"bindings"`
}

// StorageObservation binds an approval to fresh identity evidence. Open paths
// are excluded: enumeration order is not a new device.
func StorageObservation(devices []StorageDevice) string {
	copyDevices := append([]StorageDevice(nil), devices...)
	for i := range copyDevices {
		copyDevices[i].Path = ""
		copyDevices[i].Partitions = append([]StoragePartition(nil), copyDevices[i].Partitions...)
		sort.Slice(copyDevices[i].Partitions, func(a, b int) bool { return copyDevices[i].Partitions[a].Offset < copyDevices[i].Partitions[b].Offset })
	}
	sort.Slice(copyDevices, func(i, j int) bool { return copyDevices[i].ID < copyDevices[j].ID })
	b, _ := json.Marshal(copyDevices)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// ResolveStorageBinding refuses unknown, ambiguous, replaced or repartitioned
// media. It never modifies the operator-approved baseline.
//
// How the approved device is found depends on the strength recorded at
// approval: a strong identity must match by ID; a weak one has no hardware
// identifier of its own, so it is found by its disk GUID instead and must be
// the only device carrying it (a copy attached beside its original is
// ambiguous, never a guess). Size and partition evidence must match either
// way. A hardware serial that appeared or disappeared since approval is an
// ordinary identifier change: it needs a new approval, and the new
// identifiers can be approved like any others. A binding with no recorded
// strength is refused (validateStorageDevice): every approval records one.
func ResolveStorageBinding(binding StorageBinding, devices []StorageDevice) (StorageDevice, error) {
	var zero StorageDevice
	if err := validateStorageDevice(binding.Device); err != nil {
		return zero, err
	}
	approved := binding.Device.IdentityStrength
	var matches []StorageDevice
	for _, d := range devices {
		if approved == IdentityWeak {
			if d.DiskID == binding.Device.DiskID {
				matches = append(matches, d)
			}
		} else if d.ID == binding.Device.ID {
			matches = append(matches, d)
		}
	}
	if len(matches) != 1 {
		if len(matches) == 0 && approved == IdentityStrong {
			// The serial may be gone: the same disk, now identified by its
			// layout. Say that, rather than "missing".
			var same []StorageDevice
			for _, d := range devices {
				if d.DiskID == binding.Device.DiskID && d.SizeBytes == binding.Device.SizeBytes {
					same = append(same, d)
				}
			}
			if len(same) == 1 {
				return zero, serialChangedError(binding.Target, approved, same[0].IdentityStrength)
			}
		}
		return zero, fmt.Errorf("%s :: storage identity missing or ambiguous for target %s", ErrStorageMissing, binding.Target)
	}
	current := matches[0]
	if current.IdentityStrength != approved {
		return zero, serialChangedError(binding.Target, approved, current.IdentityStrength)
	}
	if current.Path == "" || current.DiskID != binding.Device.DiskID || current.SizeBytes != binding.Device.SizeBytes {
		return zero, fmt.Errorf("%s :: storage disk identity changed for target %s", ErrStorageChanged, binding.Target)
	}
	if binding.Target == "boot" {
		bootCount := 0
		for _, d := range devices {
			if d.Boot {
				bootCount++
			}
		}
		if bootCount != 1 || !current.Boot || !current.BootVerified {
			return zero, fmt.Errorf("%s :: Boot Drive does not match verified Windows partition evidence", ErrStorageChanged)
		}
	} else if binding.Target != "device:"+binding.Device.ID {
		// The target names the APPROVED id: a weak device found in another
		// slot has a different current ID and is still that target.
		return zero, fmt.Errorf("%s :: invalid storage target", ErrStorageApproval)
	}
	if partitionEvidence(binding.Device.Partitions) != partitionEvidence(current.Partitions) {
		return zero, fmt.Errorf("%s :: storage partition identity changed for target %s", ErrStorageChanged, binding.Target)
	}
	return current, nil
}

// serialChangedError is the refusal for a disk whose hardware serial appeared
// or disappeared since approval. It names the change in plain words.
func serialChangedError(target, approved, now string) error {
	word := func(strength string) string {
		if strength == IdentityStrong {
			return "reported a hardware serial"
		}
		return "reported no hardware serial"
	}
	return fmt.Errorf("%s :: storage identity changed for target %s (it %s when approved, now %s); approve the storage again", ErrStorageChanged, target, word(approved), word(now))
}
func partitionEvidence(parts []StoragePartition) string {
	cp := append([]StoragePartition(nil), parts...)
	sort.Slice(cp, func(i, j int) bool { return cp[i].Offset < cp[j].Offset })
	b, _ := json.Marshal(cp)
	return string(b)
}

// The storage identity's errors, coded for the console (NimbusControl
// docs/V4-FIRST-ENROLLMENT.md R2: the text says what happened, in the
// window's language). The detail after " :: " stays English: it names the
// target and the evidence, for support.
const (
	ErrStorageDiscovery     = "[NB-2030] this computer's disks could not be read"
	ErrStorageNeedsApproval = "[NB-2031] a backup target has not been approved yet"
	ErrStorageChanged       = "[NB-2032] an approved disk changed"
	ErrStorageMissing       = "[NB-2035] an approved disk was not found"
	ErrStorageApproval      = "[NB-2034] this approval cannot be applied"
)

// ValidateStorageApproval is shared by local and joined resolution paths.
// Authority is checked by the caller before this data-level validation.
func ValidateStorageApproval(approval StorageApproval, status StorageStatus) error {
	if approval.Revision <= status.Revision {
		return fmt.Errorf("%s :: storage approval is stale", ErrStorageApproval)
	}
	if approval.Observation == "" || approval.Observation != StorageObservation(status.Devices) {
		return fmt.Errorf("%s :: storage observation changed; review current devices", ErrStorageApproval)
	}
	if len(approval.Bindings) == 0 {
		return fmt.Errorf("%s :: select at least one storage target", ErrStorageApproval)
	}
	seen := map[string]bool{}
	for _, b := range approval.Bindings {
		if seen[b.Target] {
			return fmt.Errorf("%s :: duplicate storage target", ErrStorageApproval)
		}
		seen[b.Target] = true
		if strings.TrimSpace(b.Target) != b.Target {
			return fmt.Errorf("%s :: invalid storage target", ErrStorageApproval)
		}
		if _, err := ResolveStorageBinding(b, status.Devices); err != nil {
			return err
		}
	}
	return nil
}

// Missing, overlapping or repeated partition evidence is not approvable.
func validateStorageDevice(d StorageDevice) error {
	if !strings.HasPrefix(d.ID, "v1:") || len(d.ID) != 67 || d.DiskID == "" || d.SizeBytes <= 0 || len(d.Partitions) == 0 || len(d.Partitions) > 128 {
		return fmt.Errorf("%s :: storage target requires complete device and partition evidence", ErrStorageApproval)
	}
	if _, err := hex.DecodeString(d.ID[3:]); err != nil {
		return fmt.Errorf("%s :: invalid storage device identity", ErrStorageApproval)
	}
	if d.IdentityStrength != IdentityStrong && d.IdentityStrength != IdentityWeak {
		return fmt.Errorf("%s :: storage target requires complete device and partition evidence", ErrStorageApproval)
	}
	parts := append([]StoragePartition(nil), d.Partitions...)
	sort.Slice(parts, func(i, j int) bool { return parts[i].Offset < parts[j].Offset })
	seen := map[string]bool{}
	var end uint64
	for _, p := range parts {
		if p.ID == "" || seen[p.ID] || p.Size == 0 || p.Offset < end || p.Offset > uint64(d.SizeBytes) || p.Size > uint64(d.SizeBytes)-p.Offset {
			return fmt.Errorf("%s :: storage partition evidence is missing, duplicated or outside the disk", ErrStorageApproval)
		}
		seen[p.ID] = true
		end = p.Offset + p.Size
	}
	return nil
}
