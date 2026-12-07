package main

// restore_caller.go — the handlers' side of LOCAL-API 5.1 and 5.2: what a
// caller who is not an administrator may see and restore, and whose the
// restored files become.

import (
	"errors"
	"strconv"
	"time"

	"nimbusbackup/gui/api"
)

// errNoCaller is a handler reached without the identity the API layer always
// supplies: a wiring fault, answered with no.
var errNoCaller = errors.New("[NB-3020] this call has no caller identity")

// narrowedSelection is the explicit file list a caller may restore from a
// snapshot: the whole selection for an administrator, the permitted files for
// anyone else, re-checked here against the stored descriptors rather than
// trusting what the browse showed (5.2).
func (a *App) narrowedSelection(c *api.Caller, ref api.SnapshotRef, include []string) ([]string, error) {
	if c == nil {
		return nil, errNoCaller
	}
	if c.Admin {
		return include, nil
	}
	opts, err := a.restoreOptionsFor(ref)
	if err != nil {
		return nil, err
	}
	entries, err := ListSnapshotContentsInline(opts, "", false)
	if err != nil {
		return nil, err
	}
	view, err := loadACLView(opts)
	if err != nil {
		return nil, err
	}
	return selectedForCaller(c, include, entries, view)
}

// filterSearchResult drops hits the caller could not have read. One side-car
// per distinct snapshot, fetched once.
func (a *App) filterSearchResult(c *api.Caller, pbsID string, res *api.SearchResult) (*api.SearchResult, error) {
	if res == nil || (c != nil && c.Admin) {
		return res, nil
	}
	if c == nil {
		return nil, errNoCaller
	}
	type snap struct {
		id string
		at int64
	}
	vis := map[snap]func(string) bool{}
	kept := res.Hits[:0:0]
	for _, h := range res.Hits {
		k := snap{h.BackupID, h.SnapshotTime}
		f, ok := vis[k]
		if !ok {
			f = func(string) bool { return false }
			opts, err := a.restoreOptionsFor(api.SnapshotRef{PBSID: pbsID, BackupID: h.BackupID, SnapshotUnix: h.SnapshotTime})
			if err == nil {
				if v, verr := loadACLView(opts); verr == nil {
					f = v.visible(c)
				}
			}
			vis[k] = f
		}
		if f(h.Path) {
			kept = append(kept, h)
		}
	}
	out := *res
	out.Hits = kept
	return &out, nil
}

// ownRestored makes the caller the owner of what a job just wrote at or under
// path (5.2): the service writes as SYSTEM, and the files are the caller's.
// Best effort and logged; the files already carry the destination's inherited
// rights, which the destination check confined to the caller's own profile.
func ownRestored(c *api.Caller, path string, since time.Time) {
	if c == nil || c.Admin || c.UserSID == "" || path == "" {
		return
	}
	n, err := setOwnerSince(c.UserSID, path, since)
	if err != nil {
		writeBackupLog("restore: could not make " + c.Account + " the owner of " + path + ": " + err.Error())
		return
	}
	writeBackupLog("restore: " + c.Account + " now owns " + strconv.Itoa(n) + " restored item(s) under " + path)
}
