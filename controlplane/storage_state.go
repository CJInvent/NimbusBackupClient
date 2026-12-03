package controlplane

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// StorageState owns the durable latch and baseline. Callers must authorize
// approvals before invoking Approve. Observations can set, never clear, errors.
type StorageState struct {
	mu      sync.Mutex
	path    string
	status  StorageStatus
	protect func(string) error
}

func OpenStorageState(path string, protect func(string) error) (*StorageState, error) {
	s := &StorageState{path: path, protect: protect}
	if _, err := os.Stat(path); err == nil && protect != nil {
		if err := protect(path); err != nil {
			return nil, fmt.Errorf("storage state ACL: %w", err)
		}
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(b, &s.status); err != nil {
		return nil, fmt.Errorf("storage state unreadable: %w", err)
	}
	return s, nil
}
func (s *StorageState) persist(next StorageStatus) error {
	b, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), ".storage-")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	err = f.Chmod(0600)
	if err == nil && s.protect != nil {
		err = s.protect(name)
	}
	if err == nil {
		_, err = f.Write(b)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(name, s.path); err != nil {
		return err
	}
	// Decode the persisted representation so callers retain no mutable aliases.
	var saved StorageStatus
	if err := json.Unmarshal(b, &saved); err != nil {
		return err
	}
	s.status = saved
	return nil
}
func (s *StorageState) Snapshot() StorageStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	// No shared backing slices may escape this lock.
	b, _ := json.Marshal(s.status)
	var cp StorageStatus
	_ = json.Unmarshal(b, &cp)
	return cp
}
func (s *StorageState) Observe(devices []StorageDevice, discoveryErr error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.status
	next.Devices = devices
	next.Observation = StorageObservation(devices)
	if discoveryErr != nil {
		next.Error = ErrStorageDiscovery + " :: " + discoveryErr.Error()
	} else if next.Error == "" {
		for _, binding := range next.Bindings {
			if _, err := ResolveStorageBinding(binding, devices); err != nil {
				next.Error = err.Error()
				break
			}
		}
	}
	return s.persist(next)
}
func (s *StorageState) Resolve(targets []string) ([]StorageDevice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.status.Error != "" {
		return nil, errors.New(s.status.Error)
	}
	byTarget := map[string]StorageBinding{}
	for _, b := range s.status.Bindings {
		byTarget[b.Target] = b
	}
	var out []StorageDevice
	seen := map[string]bool{}
	var failure error
	if len(targets) == 0 {
		failure = fmt.Errorf("%s :: storage targets require explicit selection", ErrStorageNeedsApproval)
	}
	for _, target := range targets {
		b, ok := byTarget[target]
		if !ok {
			failure = fmt.Errorf("%s :: storage target %q requires manual binding approval", ErrStorageNeedsApproval, target)
			break
		}
		d, err := ResolveStorageBinding(b, s.status.Devices)
		if err != nil {
			failure = err
			break
		}
		if !seen[d.ID] {
			out = append(out, d)
			seen[d.ID] = true
		}
	}
	if failure != nil {
		next := s.status
		next.Error = failure.Error()
		if err := s.persist(next); err != nil {
			return nil, fmt.Errorf("cannot persist storage refusal: %w", err)
		}
		return nil, failure
	}
	return out, nil
}
func (s *StorageState) Approve(approval StorageApproval) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ValidateStorageApproval(approval, s.status); err != nil {
		return err
	}
	next := s.status
	next.Bindings = approval.Bindings
	next.Revision = approval.Revision
	next.Error = ""
	next.PreviousAuthority = ""
	return s.persist(next)
}

// Refuse records an error detected on an opened source (including hot-plug).
func (s *StorageState) Refuse(reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.status
	next.Error = reason
	return s.persist(next)
}

// ErrStorageAuthorityMoved is the error a REAL invalidation records
// (NimbusControl docs/V4-FIRST-ENROLLMENT.md R2): approvals existed, and the
// machine now answers to a different authority.
const ErrStorageAuthorityMoved = "[NB-2033] this computer was moved to a different management server; " +
	"the devices approved before no longer apply"

// SetAuthority prevents a standalone or differently enrolled baseline from
// becoming dashboard-authorized merely because its local revision is higher.
//
// It reports whether approvals were invalidated. A change with nothing
// approved yet -- no authority recorded, or no bindings at revision 0 -- is
// bookkeeping, not an event (V4-FIRST-ENROLLMENT R1): the new authority is
// adopted silently and no error is set. That is every fresh machine's first
// minutes (standalone at install, joined at enrollment), which used to be
// reported as "requires intervention" before anyone had done anything.
func (s *StorageState) SetAuthority(authority string) (invalidated bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if authority == "" {
		return false, errors.New("storage authority is required")
	}
	if s.status.Authority == authority {
		return false, nil
	}
	next := s.status
	next.Authority = authority
	if s.status.Authority == "" || (len(s.status.Bindings) == 0 && s.status.Revision == 0) {
		return false, s.persist(next)
	}
	next.PreviousAuthority = s.status.Authority
	next.Bindings = nil
	next.Revision = 0
	next.Error = ErrStorageAuthorityMoved
	if next.Observation == "" {
		next.Observation = StorageObservation(next.Devices)
	}
	return true, s.persist(next)
}
