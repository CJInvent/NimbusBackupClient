package main

// fs_service.go — LOCAL-API 5.3: the folder picker, answered for the caller.
//
// The service lists and creates as SYSTEM, so every answer is bounded by the
// caller's own token: a folder is listed only if AccessCheck says the caller
// may list it, a created folder is made only where the caller may create, and
// it becomes theirs. The confinement of controlplane_fsbrowse.go applies to
// both uses of the lister: an absolute local path, never a network or device
// path.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"nimbusbackup/gui/api"
)

const (
	errFSNotListable = "[NB-3027] your account cannot open that folder"
	errFSNotCreate   = "[NB-3026] your account cannot create files in that folder"
	fsListCap        = 5000
)

// callerDefaultDir is the caller's Downloads folder, from THEIR token's
// profile (never the service's own), else the profile, else the first drive.
func callerDefaultDir(c *api.Caller) string {
	if c.Profile != "" {
		dl := filepath.Join(c.Profile, "Downloads")
		if st, err := os.Stat(dl); err == nil && st.IsDir() {
			return dl
		}
		return c.Profile
	}
	if roots := logicalDriveRoots(); len(roots) > 0 {
		return roots[0]
	}
	return "."
}

// FSList lists the machine's drives, or one folder's subfolders.
func (a *App) FSList(c *api.Caller, req api.FSListRequest) (*api.FSListResponse, error) {
	if c == nil {
		return nil, errNoCaller
	}
	if req.Drives {
		return &api.FSListResponse{Drives: listDrives()}, nil
	}
	path := strings.TrimSpace(req.Path)
	if path == "" {
		path = callerDefaultDir(c)
	}
	l, err := listFoldersFor(c, path)
	if err != nil {
		return nil, err
	}
	return &api.FSListResponse{Listing: l}, nil
}

func listDrives() []api.DriveInfo {
	roots := logicalDriveRoots()
	out := make([]api.DriveInfo, 0, len(roots))
	for _, r := range roots {
		d := api.DriveInfo{Path: r, Label: volumeLabel(r)}
		if free, total, err := driveSpace(r); err == nil && total > 0 {
			d.FreeBytes, d.TotalBytes, d.Ready = free, total, true
		}
		out = append(out, d)
	}
	return out
}

// listFoldersFor is one level of the picker. Files are not listed (the picker
// chooses a folder), hidden folders are left out, and a folder the caller may
// not list is left out rather than shown and refused.
func listFoldersFor(c *api.Caller, raw string) (*api.FolderListing, error) {
	path, err := cpBrowsePath(raw)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("cannot open %s: %v", path, err)
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", path)
	}
	if err := c.PathAllows(path, api.RightRead); err != nil {
		return nil, fmt.Errorf("%s :: %v", errFSNotListable, err)
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %v", path, err)
	}
	l := &api.FolderListing{Path: path, Folders: []api.FolderEntry{}}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		child := filepath.Join(path, e.Name())
		if c.PathAllows(child, api.RightRead) != nil {
			continue
		}
		l.Folders = append(l.Folders, api.FolderEntry{Name: e.Name(), Path: child})
		if len(l.Folders) >= fsListCap {
			break
		}
	}
	sort.Slice(l.Folders, func(i, j int) bool {
		return strings.ToLower(l.Folders[i].Name) < strings.ToLower(l.Folders[j].Name)
	})
	if parent := filepath.Dir(path); parent != path {
		l.Parent = parent
	}
	if free, total, err := driveSpace(path); err == nil {
		l.FreeBytes, l.TotalBytes = free, total
	}
	l.Writable = c.PathAllows(path, api.RightAddEntries) == nil
	return l, nil
}

// FSMkdir creates one folder inside parent, as the caller may, and makes it
// theirs.
func (a *App) FSMkdir(c *api.Caller, req api.FSMkdirRequest) (*api.FSMkdirResponse, error) {
	if c == nil {
		return nil, errNoCaller
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, errors.New("folder name required")
	}
	// A NAME, not a path: no separators, no traversal.
	if strings.ContainsAny(name, `/\:*?"<>|`) || name == "." || name == ".." {
		return nil, errors.New(`folder name cannot contain / \ : * ? " < > |`)
	}
	parent, err := cpBrowsePath(req.Parent)
	if err != nil {
		return nil, err
	}
	if st, serr := os.Stat(parent); serr != nil || !st.IsDir() {
		return nil, fmt.Errorf("cannot open %s", parent)
	}
	if err := c.PathAllows(parent, api.RightAddEntries); err != nil {
		return nil, fmt.Errorf("%s :: %v", errFSNotCreate, err)
	}
	full := filepath.Join(parent, name)
	if _, err := os.Stat(full); err == nil {
		return nil, fmt.Errorf("%s already exists", name)
	}
	started := time.Now()
	if err := os.Mkdir(full, 0o755); err != nil {
		return nil, fmt.Errorf("cannot create folder: %v", err)
	}
	// Theirs, administrator or not: the service created it as SYSTEM.
	if _, oerr := setOwnerSince(c.UserSID, full, started); oerr != nil {
		writeBackupLog("PathPicker: could not make " + c.Account + " the owner of " + full + ": " + oerr.Error())
	}
	writeInfoLog("PathPicker: " + c.Account + " created folder " + full)
	return &api.FSMkdirResponse{Path: full}, nil
}
