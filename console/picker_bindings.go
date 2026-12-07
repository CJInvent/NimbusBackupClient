package main

// picker_bindings.go — the folder picker's four bindings, each ONE request to
// the service (docs/V4-LOCAL-API.md 5.3). The service lists and creates as the
// caller: a folder appears only if the caller's own account may open it, and a
// new folder is made where that account may create one and becomes theirs.
// Nothing here touches the file system.

import "nimbusbackup/gui/api"

// ListDrives enumerates drives for the picker's rail. Never errors: a service
// that cannot answer leaves the rail empty, and the folder pane says why.
func (c *Console) ListDrives() []api.DriveInfo {
	d, err := c.api.FSDrives()
	if err != nil {
		writeInfoLog("PathPicker: drives: " + err.Error())
		return []api.DriveInfo{}
	}
	return d
}

// ListFolders returns the subfolders of path, for the picker's main pane. An
// empty path is the caller's own default folder.
func (c *Console) ListFolders(path string) (api.FolderListing, error) {
	l, err := c.api.FSList(path)
	if err != nil {
		return api.FolderListing{}, err
	}
	return *l, nil
}

// CreateFolder makes a new folder inside parent and returns its full path.
func (c *Console) CreateFolder(parent, name string) (string, error) {
	return c.api.FSMkdir(parent, name)
}

// DefaultSaveDir is where the picker opens if the user has no path yet: the
// caller's Downloads folder, as their token says.
func (c *Console) DefaultSaveDir() string {
	l, err := c.api.FSList("")
	if err != nil {
		return ""
	}
	return l.Path
}
