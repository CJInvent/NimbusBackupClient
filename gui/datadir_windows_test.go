package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestTheDataFolderIsClosedToUsers(t *testing.T) {
	if !isAdmin() {
		t.Skip("needs an administrator, as the service is")
	}
	dir := filepath.Join(t.TempDir(), "NimbusBackup")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := protectDataDir(dir); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(dir, "provisioning.json")
	if err := os.WriteFile(inside, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{dir, inside} {
		sd, err := windows.GetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		sddl := sd.String()
		// Exactly two entries: SYSTEM and Administrators.
		if strings.Count(sddl, "(A;") != 2 || !strings.Contains(sddl, ";;;SY)") || !strings.Contains(sddl, ";;;BA)") {
			t.Errorf("%s: %s", p, sddl)
		}
	}
	if !ownedByService(dir) {
		t.Error("the folder does not belong to Administrators")
	}
}
