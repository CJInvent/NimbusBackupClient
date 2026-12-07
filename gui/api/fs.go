package api

// The folder picker, served as the caller (docs/V4-LOCAL-API.md 5.3).
//
// The picker used to list in the console process, as the user, which was right
// for what it showed and wrong for where it lived (the console does no local
// I/O). Now the service lists and creates, and answers for the CALLER: a
// folder is shown only if the caller's own token may list it, and a created
// folder is made where the caller may create and becomes theirs.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// DriveInfo is one mounted drive for the picker's drive rail.
type DriveInfo struct {
	Path       string `json:"path"`  // "C:\" (Windows) or "/" (POSIX)
	Label      string `json:"label"` // volume label, when the OS gives us one
	FreeBytes  uint64 `json:"free_bytes"`
	TotalBytes uint64 `json:"total_bytes"`
	Ready      bool   `json:"ready"` // false = present but not readable (empty card reader, etc.)
}

// FolderEntry is one subdirectory inside the browsed folder.
type FolderEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// FolderListing is one level of the picker.
type FolderListing struct {
	Path       string        `json:"path"`
	Parent     string        `json:"parent"` // "" when already at a drive root
	Folders    []FolderEntry `json:"folders"`
	FreeBytes  uint64        `json:"free_bytes"`
	TotalBytes uint64        `json:"total_bytes"`
	Writable   bool          `json:"writable"`
}

// FSListRequest asks for one folder, or the drives. An empty Path is the
// caller's own default folder (their Downloads, from their token's profile).
type FSListRequest struct {
	Path   string `json:"path"`
	Drives bool   `json:"drives,omitempty"`
}

// FSListResponse carries the drives or the listing.
type FSListResponse struct {
	Drives  []DriveInfo    `json:"drives,omitempty"`
	Listing *FolderListing `json:"listing,omitempty"`
}

// FSMkdirRequest names a folder to create inside Parent.
type FSMkdirRequest struct {
	Parent string `json:"parent"`
	Name   string `json:"name"`
}

// FSMkdirResponse is the new folder's full path.
type FSMkdirResponse struct {
	Path string `json:"path"`
}

// FSHandler is the service side of the picker. It is a separate interface, as
// RestoreHandler is, so a server built over a handler with no file system
// (a test's) answers 501.
type FSHandler interface {
	FSList(c *Caller, req FSListRequest) (*FSListResponse, error)
	FSMkdir(c *Caller, req FSMkdirRequest) (*FSMkdirResponse, error)
}

// errFSDenied is the picker refusing a folder the caller's account cannot open.
const errFSDenied = "[NB-3027] your account cannot open that folder"

func (s *Server) fsHandler(w http.ResponseWriter) (FSHandler, bool) {
	h, ok := s.app.(FSHandler)
	if !ok {
		s.writeError(w, "this agent does not serve the folder picker", http.StatusNotImplemented)
	}
	return h, ok
}

// fsStatus: a refusal about the caller's rights is 403, anything else the
// caller got wrong is 400.
func fsStatus(err error) int {
	if m := err.Error(); strings.Contains(m, "[NB-3027]") || strings.Contains(m, "[NB-3026]") {
		return http.StatusForbidden
	}
	return http.StatusBadRequest
}

func (s *Server) handleFSList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req FSListRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeError(w, fmt.Sprintf("Invalid request: %v", err), http.StatusBadRequest)
		return
	}
	h, ok := s.fsHandler(w)
	if !ok {
		return
	}
	c, ok := callerFrom(r.Context())
	if !ok {
		s.writeError(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	out, err := h.FSList(c, req)
	if err != nil {
		s.writeError(w, err.Error(), fsStatus(err))
		return
	}
	s.writeJSON(w, out, http.StatusOK)
}

func (s *Server) handleFSMkdir(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req FSMkdirRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeError(w, fmt.Sprintf("Invalid request: %v", err), http.StatusBadRequest)
		return
	}
	h, ok := s.fsHandler(w)
	if !ok {
		return
	}
	c, ok := callerFrom(r.Context())
	if !ok {
		s.writeError(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	out, err := h.FSMkdir(c, req)
	if err != nil {
		s.writeError(w, err.Error(), fsStatus(err))
		return
	}
	s.writeJSON(w, out, http.StatusOK)
}
