package main

// imagebrowse_acl.go — LOCAL-API 5.1/5.2 for a stored disk image: a caller who
// is not an administrator sees and restores only the files whose NTFS
// descriptor their own token may read.
//
// The descriptors are read once per scanned partition, on a user caller's
// first use, so an administrator never pays for them. They are de-duplicated
// (a volume has a handful of distinct descriptors), so the per-caller work is
// one AccessCheck per distinct descriptor. A file system with no descriptors
// (FAT, exFAT) shows nothing to a user caller: the safe direction.

import (
	"errors"
	"fmt"

	"imagebrowse"
	"nimbusbackup/gui/api"
	"pbscommon"
)

// volumeView returns the descriptor view of a scanned partition, building it
// on first need.
func (a *App) volumeView(ref api.VolumeRef) (*aclView, *volumeTree, error) {
	key := volumeKey(ref)
	volumeTreeMu.Lock()
	t, ok := volumeTreeCache[key]
	volumeTreeMu.Unlock()
	if !ok {
		return nil, nil, ibFail(errors.New(errImgNotScanned))
	}
	volumeTreeMu.Lock()
	v := t.view
	volumeTreeMu.Unlock()
	if v != nil {
		return v, t, nil
	}

	writeBackupLog(fmt.Sprintf("ImageBrowse: reading NTFS descriptors of %s partition %d for a standard user", ref.DiskArchive, ref.PartIndex))
	built := &aclView{idx: make(map[string]int32, len(t.entries))}
	err := a.withPartition(ref.PBSID, ref.BackupID, ref.SnapshotID, ref.BackupType, ref.DiskArchive, ref.PartIndex, false,
		func(fs imagebrowse.Filesystem, _ imagebrowse.Partition, _ *pbscommon.FIDXReaderAt) error {
			sr, can := fs.(imagebrowse.SecurityReader)
			if !can {
				return nil // no descriptors on this file system: nothing visible
			}
			seen := map[string]int32{}
			for _, e := range t.entries {
				sd, err := sr.SecurityDescriptor(e.Path)
				if err != nil || len(sd) == 0 {
					continue
				}
				i, ok := seen[string(sd)]
				if !ok {
					i = int32(len(built.sd))
					seen[string(sd)] = i
					built.sd = append(built.sd, sd)
				}
				p := normACLPath(e.Path)
				built.idx[p] = i
			}
			return nil
		})
	if err != nil {
		return nil, nil, err
	}
	writeBackupLog(fmt.Sprintf("ImageBrowse: %d entries, %d distinct descriptors", len(built.idx), len(built.sd)))
	volumeTreeMu.Lock()
	t.view = built
	volumeTreeMu.Unlock()
	return built, t, nil
}

func volumeKey(r api.VolumeRef) string {
	return r.PBSID + "|" + r.BackupID + "|" + r.SnapshotID + "|" + r.BackupType + "|" + r.DiskArchive + "|" + fmt.Sprint(r.PartIndex)
}

// volumeChildren filters one directory's listing for the caller. A folder's
// rolled-up size counts files the caller may not see, so it is not shown to a
// user (0) rather than disclosed.
func filterVolumeChildren(c *api.Caller, kids []api.SnapshotEntry, v *aclView) []api.SnapshotEntry {
	if c.Admin {
		return kids
	}
	out := filterEntries(c, kids, v)
	for i := range out {
		if out[i].IsDir {
			out[i].Size = 0
		}
	}
	return out
}

// volumeSelection is selectedForCaller over a scanned partition's entries.
func (a *App) volumeSelection(c *api.Caller, ref api.VolumeRef, include []string) ([]string, error) {
	if c.Admin {
		return include, nil
	}
	v, t, err := a.volumeView(ref)
	if err != nil {
		return nil, err
	}
	return selectedForCaller(c, include, t.entries, v)
}
