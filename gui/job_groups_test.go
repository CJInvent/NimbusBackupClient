package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Two one-folder jobs directly against PBS are two groups: in one, pruning
// keeps one job's snapshots and removes the other's (C4-03).
func TestEachFolderJobHasItsOwnGroup(t *testing.T) {
	isolateConfigDir(t)
	resetDatapathState(t)
	var mu sync.Mutex
	var ids []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := r.URL.Query().Get("backup-id"); id != "" {
			mu.Lock()
			ids = append(ids, id)
			mu.Unlock()
		}
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()
	fp := sha256.Sum256(srv.Certificate().Raw)
	var parts []string
	for _, b := range fp {
		parts = append(parts, hex.EncodeToString([]byte{b}))
	}
	a := &App{config: &Config{BaseURL: srv.URL, AuthID: "u@pbs!t", Secret: "test-only", Datastore: "ds", CertFingerprint: strings.Join(parts, ":")}}
	root := t.TempDir()
	for _, name := range []string{"Files", "Database"} {
		d := filepath.Join(root, name)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = a.runBackupPipeline(backupRequest{BackupType: "directory", BackupDirs: []string{d}, Compression: "fastest"})
	}
	mu.Lock()
	defer mu.Unlock()
	ids = slices.Compact(ids)
	if len(ids) != 2 {
		t.Fatalf("groups opened: %v", ids)
	}
	host, _ := os.Hostname()
	for i, name := range []string{"_Files", "_Database"} {
		if !strings.HasPrefix(ids[i], host+"_") || !strings.HasSuffix(ids[i], name) {
			t.Errorf("group %q: restore looks for this computer's name first", ids[i])
		}
	}
}

func TestFoldersThatDifferOnlyInAccentsAreTwoGroups(t *testing.T) {
	if a, b := GenerateBackupID("PC", "/d/\u65e5\u672c"), GenerateBackupID("PC", "/d/\u4e2d\u56fd"); a == b {
		t.Errorf("both are %s", a)
	}
	if got := GenerateBackupID("PC", "/d/My Data"); got != "PC_d_My-Data" {
		t.Errorf("an ordinary folder changed its group: %s", got)
	}
}
