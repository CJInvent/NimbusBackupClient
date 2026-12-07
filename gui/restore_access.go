package main

// restore_access.go — LOCAL-API 5.1: a caller who is not an administrator
// sees, and may restore, only what their own account could read when the
// backup was taken.
//
// The stored descriptors come from the directory ACL side-car
// (nimbus-acls.json.gz.blob, backup_meta.go) or, for a disk image, from the
// NTFS descriptors imagebrowse reads. The question for each is
// AccessCheck(descriptor, caller's token, read/list), answered by api.Access.
//
// FAIL CLOSED, every way it can fail: no side-car in the snapshot, a path with
// no stored descriptor, a descriptor that does not parse, a caller with no
// token handle. Each hides the entry. An entry also needs every directory
// above it to pass, so a readable file under a folder the caller may not list
// is not shown (and cannot be reached by the tree).

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"

	"nimbusbackup/gui/api"
	"pbscommon"
)

// aclView maps archive paths to a descriptor in a de-duplicated dictionary,
// the shape the side-car already has. One AccessCheck per distinct descriptor
// per caller, however many files share it.
type aclView struct {
	idx  map[string]int32 // normalized path -> dictionary index
	sddl []string         // directory backups: SDDL strings
	sd   [][]byte         // disk images: self-relative descriptors
}

func normACLPath(p string) string {
	return strings.Trim(strings.ReplaceAll(p, "\\", "/"), "/")
}

// aclViewFromMeta builds the view of a directory backup's side-car.
func aclViewFromMeta(m *BackupFileMeta) *aclView {
	v := &aclView{idx: make(map[string]int32, len(m.Entries)), sddl: m.SDDLs}
	for _, e := range m.Entries {
		p := normACLPath(e.Path)
		if e.SDDLIdx < 0 || e.SDDLIdx >= len(m.SDDLs) || m.SDDLs[e.SDDLIdx] == "" {
			continue // no usable descriptor: absent, so hidden
		}
		v.idx[p] = int32(e.SDDLIdx)
	}
	return v
}

// parseACLSidecar reads the gzipped JSON the backup wrote.
func parseACLSidecar(raw []byte) (*aclView, error) {
	gz, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("the ACL side-car is not gzip: %w", err)
	}
	defer func() { _ = gz.Close() }()
	body, err := io.ReadAll(gz)
	if err != nil {
		return nil, fmt.Errorf("the ACL side-car could not be read: %w", err)
	}
	var m BackupFileMeta
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, fmt.Errorf("the ACL side-car is not valid: %w", err)
	}
	return aclViewFromMeta(&m), nil
}

// visible returns the predicate "may this caller see this archive path", with
// its answers remembered (a directory is asked once for all its children).
func (v *aclView) visible(c *api.Caller) func(path string) bool {
	if c != nil && c.Admin {
		return func(string) bool { return true }
	}
	var mu sync.Mutex
	byDict := map[int32]bool{}
	byPath := map[string]bool{}
	var self func(p string) bool
	self = func(p string) bool {
		if v == nil || c == nil {
			return false
		}
		if r, ok := byPath[p]; ok {
			return r
		}
		i, has := v.idx[p]
		if !has {
			byPath[p] = false
			return false
		}
		ok, seen := byDict[i]
		if !seen {
			if len(v.sd) > 0 {
				ok = c.MayAccessSD(v.sd[i], api.RightRead)
			} else {
				ok = c.MayAccessSDDL(v.sddl[i], api.RightRead)
			}
			byDict[i] = ok
		}
		byPath[p] = ok
		return ok
	}
	return func(path string) bool {
		mu.Lock()
		defer mu.Unlock()
		p := normACLPath(path)
		if p == "" {
			return false
		}
		// Every directory above must pass too.
		for j := 0; j < len(p); j++ {
			if p[j] == '/' && !self(p[:j]) {
				return false
			}
		}
		return self(p)
	}
}

// filterEntries is what a browse returns: the whole list to an administrator,
// the visible part to anyone else.
func filterEntries(c *api.Caller, entries []api.SnapshotEntry, v *aclView) []api.SnapshotEntry {
	if c != nil && c.Admin {
		return entries
	}
	vis := v.visible(c)
	out := make([]api.SnapshotEntry, 0, len(entries))
	for _, e := range entries {
		if vis(e.Path) {
			out = append(out, e)
		}
	}
	return out
}

// selectedForCaller turns a selection into the explicit files the caller may
// restore: the selection is expanded over the snapshot's own entries, and
// anything the caller cannot see is dropped, so the engine is handed only
// permitted files and cannot be talked into the rest by a directory name.
// An empty selection is the whole snapshot. If nothing remains it is an
// error, never "restore everything".
func selectedForCaller(c *api.Caller, include []string, entries []api.SnapshotEntry, v *aclView) ([]string, error) {
	if c != nil && c.Admin {
		return include, nil
	}
	vis := v.visible(c)
	sel := pbscommon.NormalizeIncludes(include)
	var out []string
	for _, e := range entries {
		if e.IsDir {
			continue
		}
		p := normACLPath(e.Path)
		if len(sel) > 0 && !underAny(p, sel) {
			continue
		}
		if vis(p) {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s", errNothingPermitted)
	}
	return out, nil
}

func underAny(p string, sel []string) bool {
	for _, s := range sel {
		if p == s || strings.HasPrefix(p, s+"/") {
			return true
		}
	}
	return false
}

const errNothingPermitted = "[NB-3025] nothing in this selection is readable by your account"

// ---- the side-car's fetch and a small cache ---------------------------------

var (
	aclCacheMu sync.Mutex
	aclCache   = map[string]*aclView{}
	aclOrder   []string
)

const aclCacheMax = 8

// loadACLView returns the side-car view of one snapshot, from memory when
// recent. A snapshot with no side-car yields an empty view (everything hidden
// from a user caller): that is the safe direction, LOCAL-API 11.
func loadACLView(opts RestoreOptions) (*aclView, error) {
	key := fmt.Sprintf("%s|%s|%s|%s|%d", opts.BaseURL, opts.Datastore, opts.Namespace, opts.BackupID, opts.SnapshotTime.Unix())
	aclCacheMu.Lock()
	if v, ok := aclCache[key]; ok {
		aclCacheMu.Unlock()
		return v, nil
	}
	aclCacheMu.Unlock()

	var view *aclView
	err := withSnapshotClient(opts, "ACL side-car", func(client *pbscommon.PBSClient) error {
		raw, ferr := client.FetchBlob(BackupAclsFilename)
		if ferr != nil {
			// Absent is not an error for the caller: the snapshot predates
			// the side-car, and the answer is an empty view.
			writeBackupLog(fmt.Sprintf("ACL side-car: none read for %s: %v", opts.BackupID, ferr))
			view = &aclView{idx: map[string]int32{}}
			return nil
		}
		// The side-car was written gzipped inside the blob.
		v, perr := parseACLSidecar(raw)
		if perr != nil {
			return perr
		}
		view = v
		return nil
	})
	if err != nil {
		return nil, err
	}
	aclCacheMu.Lock()
	if len(aclOrder) >= aclCacheMax {
		delete(aclCache, aclOrder[0])
		aclOrder = aclOrder[1:]
	}
	aclCache[key] = view
	aclOrder = append(aclOrder, key)
	aclCacheMu.Unlock()
	return view, nil
}
