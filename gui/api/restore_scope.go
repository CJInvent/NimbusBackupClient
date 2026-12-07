package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Scoped restore destinations (docs/V4-LOCAL-API.md §5.2, phase P3).
//
// The service writes restored files as SYSTEM. A caller who is not an
// elevated administrator may therefore name only a destination inside their
// own profile folder, never the files' original locations, and a link inside
// that folder (a junction or symlink) that leads out of it does not count as
// inside. An administrator's restore is unscoped, as before.
//
// The profile folder is the caller's token's own (Caller.Profile, read from
// Windows, never from the request). A caller whose profile is unknown is
// refused: nothing is assumed.

const (
	errDestOutsideProfile = "[NB-3021] you can restore only into your own user folder; ask an administrator to restore elsewhere"
	errDestNotWritable    = "[NB-3026] your account cannot create files in that folder"
	errInPlaceNeedsAdmin  = "[NB-3022] restoring to the original locations needs administrator permission: use Elevate permissions"
)

// restoreDestination says where an op writes: the destination path it names,
// whether it writes back to the files' original locations, and whether it
// writes at all. An op not listed does not write and has no destination.
func restoreDestination(op string, raw json.RawMessage) (dest string, original, writes bool) {
	switch op {
	case RestoreOpRestore:
		var p RestoreParams
		_ = json.Unmarshal(raw, &p)
		return p.DestPath, RestoreMode(p.Mode) == RestoreModeOriginal, true
	case RestoreOpDownload:
		var p DownloadParams
		_ = json.Unmarshal(raw, &p)
		return p.DestPath, false, true
	case RestoreOpSpace:
		var p SpaceParams
		_ = json.Unmarshal(raw, &p)
		return p.DestPath, false, true
	case RestoreOpVolumeDownload:
		var p VolumeDownloadParams
		_ = json.Unmarshal(raw, &p)
		return p.DestPath, false, true
	case RestoreOpVolumeFileRestore:
		var p VolumeFileRestoreParams
		_ = json.Unmarshal(raw, &p)
		return p.DestDir, false, true
	}
	return "", false, false
}

// restoreScope refuses (and answers) a restore call whose destination the
// caller may not write to. It returns true when the call may proceed.
func (s *Server) restoreScope(w http.ResponseWriter, r *http.Request, op string, params json.RawMessage) bool {
	dest, original, writes := restoreDestination(op, params)
	if !writes {
		return true
	}
	c, ok := callerFrom(r.Context())
	if !ok {
		s.writeError(w, "unauthorized", http.StatusUnauthorized)
		return false
	}
	if c.Admin {
		return true
	}
	if original {
		s.writeError(w, errInPlaceNeedsAdmin, http.StatusForbidden)
		return false
	}
	if err := confineToProfile(c.Profile, dest); err != nil {
		s.writeError(w, errDestOutsideProfile+" :: "+err.Error(), http.StatusForbidden)
		return false
	}
	// Inside the profile is necessary, not sufficient: the service writes as
	// SYSTEM, so the caller's own rights on the folder are checked too.
	if err := c.PathAllows(deepestExisting(dest), RightAddEntries); err != nil {
		s.writeError(w, errDestNotWritable+" :: "+err.Error(), http.StatusForbidden)
		return false
	}
	return true
}

// confineToProfile checks that dest, after every link on its way is
// resolved, is inside profile. A destination that does not exist yet is
// judged by its deepest existing ancestor: a link there is resolved, and the
// rest is appended.
func confineToProfile(profile, dest string) error {
	if profile == "" {
		return errors.New("this caller's profile folder is unknown")
	}
	if dest == "" || !filepath.IsAbs(dest) {
		return errors.New("the destination must be a full path")
	}
	root, err := filepath.EvalSymlinks(filepath.Clean(profile))
	if err != nil {
		return fmt.Errorf("the profile folder cannot be resolved: %w", err)
	}
	real, err := resolveExisting(filepath.Clean(dest))
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(fold(root), fold(real))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return errors.New("the destination is outside the profile folder")
	}
	return nil
}

// deepestExisting is the nearest folder at or above p that exists: where a
// write to p would actually land its first new entry.
func deepestExisting(p string) string {
	cur := filepath.Clean(p)
	for {
		if st, err := os.Stat(cur); err == nil && st.IsDir() {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return cur
		}
		cur = parent
	}
}

// resolveExisting resolves links in the longest existing prefix of p and
// re-appends the part that does not exist yet.
func resolveExisting(p string) (string, error) {
	rest := ""
	cur := p
	for {
		if _, err := os.Lstat(cur); err == nil {
			real, err := filepath.EvalSymlinks(cur)
			if err != nil {
				return "", fmt.Errorf("the destination cannot be resolved: %w", err)
			}
			return filepath.Join(real, rest), nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", errors.New("the destination has no existing parent folder")
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

// fold makes the comparison case-insensitive where the file system is.
func fold(p string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(p)
	}
	return p
}
