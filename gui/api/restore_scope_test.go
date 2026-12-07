package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// V4-LOCAL-API §5.2: a caller who is not an administrator restores only into
// their own profile folder, never to the original locations, and a link inside
// the profile that leads out of it does not count as inside.

func TestConfineToProfile(t *testing.T) {
	root := t.TempDir()
	profile := filepath.Join(root, "Users", "alice")
	other := filepath.Join(root, "Users", "bob")
	for _, d := range []string{filepath.Join(profile, "Documents"), other, filepath.Join(root, "Windows", "System32")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	escape := filepath.Join(profile, "escape")
	if err := os.Symlink(filepath.Join(root, "Windows", "System32"), escape); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}

	for name, c := range map[string]struct {
		dest string
		ok   bool
	}{
		"the profile itself":               {profile, true},
		"a folder in it":                   {filepath.Join(profile, "Documents"), true},
		"a folder that does not exist yet": {filepath.Join(profile, "Documents", "restored", "2026"), true},
		"another user's profile":           {other, false},
		"a system folder":                  {filepath.Join(root, "Windows", "System32"), false},
		"dotdot out of the profile":        {filepath.Join(profile, "..", "bob"), false},
		"a sibling with the same prefix":   {profile + "-old", false},
		"a link inside it leading out":     {escape, false},
		"below a link leading out":         {filepath.Join(escape, "drivers"), false},
		"a relative path":                  {"Documents", false},
		"nothing":                          {"", false},
	} {
		err := confineToProfile(profile, c.dest)
		if c.ok && err != nil {
			t.Errorf("%s: %v, want allowed", name, err)
		}
		if !c.ok && err == nil {
			t.Errorf("%s: allowed, want refused", name)
		}
	}
	if err := confineToProfile("", profile); err == nil {
		t.Error("a caller whose profile is unknown was allowed")
	}
}

func TestWhereAnOpWrites(t *testing.T) {
	raw := func(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
	for _, c := range []struct {
		op       string
		params   json.RawMessage
		dest     string
		original bool
		writes   bool
	}{
		{RestoreOpRestore, raw(RestoreParams{DestPath: `C:\x`, Mode: "alternate_abs"}), `C:\x`, false, true},
		{RestoreOpRestore, raw(RestoreParams{Mode: "original"}), "", true, true},
		{RestoreOpDownload, raw(DownloadParams{DestPath: `C:\z.zip`}), `C:\z.zip`, false, true},
		{RestoreOpSpace, raw(SpaceParams{DestPath: `C:\x`}), `C:\x`, false, true},
		{RestoreOpVolumeDownload, raw(VolumeDownloadParams{DestPath: `C:\v.zip`}), `C:\v.zip`, false, true},
		{RestoreOpVolumeFileRestore, raw(VolumeFileRestoreParams{DestDir: `C:\r`}), `C:\r`, false, true},
		{RestoreOpSnapshots, raw(map[string]string{}), "", false, false},
		{RestoreOpSearch, raw(SearchParams{}), "", false, false},
	} {
		dest, original, writes := restoreDestination(c.op, c.params)
		if dest != c.dest || original != c.original || writes != c.writes {
			t.Errorf("%s = (%q, %v, %v), want (%q, %v, %v)", c.op, dest, original, writes, c.dest, c.original, c.writes)
		}
	}
}

// Every op that names a destination is covered: a new op with a destination
// field that restoreDestination does not know would write unscoped.
func TestEveryOpWithADestinationIsScoped(t *testing.T) {
	for _, o := range RestoreOps() {
		_, _, writes := restoreDestination(o.Name, json.RawMessage(`{"dest_path":"x","dest_dir":"x","mode":"original"}`))
		hasDest := o.Kind != OpControl && map[string]bool{
			RestoreOpRestore: true, RestoreOpDownload: true, RestoreOpSpace: true,
			RestoreOpVolumeDownload: true, RestoreOpVolumeFileRestore: true,
		}[o.Name]
		if writes != hasDest {
			t.Errorf("op %q: writes=%v but the destination table says %v", o.Name, writes, hasDest)
		}
	}
}

func TestAStandardUserRestoreIsConfinedAndAnAdministratorsIsNot(t *testing.T) {
	root := t.TempDir()
	profile := filepath.Join(root, "alice")
	if err := os.MkdirAll(profile, 0o755); err != nil {
		t.Fatal(err)
	}
	// On Windows a standard user's restore asks AccessCheck about the
	// destination, so this caller carries a real token (the test's own); a
	// caller without one is refused, which TestAStandardUser... below pins.
	user := Caller{UserSID: "S-1-5-21-1-2-3-1001", SessionID: 1, Profile: profile, Access: testUserAccess(t)}
	admin := Caller{UserSID: "S-1-5-21-1-2-3-500", SessionID: 1, Elevated: true, Admin: true}
	call := func(c Caller, op string, params any) (int, string) {
		h := newRestoreStub()
		s := NewServer(h)
		s.SetRestoreAllowedFunc(func(string) bool { return true })
		ts := serveAs(t, s, c)
		kind := "/restore/job"
		if op == RestoreOpSpace {
			kind = "/restore/query"
		}
		return do(t, ts, http.MethodPost, kind, map[string]any{"op": op, "params": params})
	}

	inside := RestoreParams{DestPath: filepath.Join(profile, "back"), Mode: "alternate_abs"}
	outside := RestoreParams{DestPath: filepath.Join(root, "bob"), Mode: "alternate_abs"}
	inPlace := RestoreParams{Mode: "original"}

	if code, body := call(user, RestoreOpRestore, inside); code != http.StatusOK {
		t.Errorf("user, inside the profile = %d %s, want 200", code, body)
	}
	if code, body := call(user, RestoreOpRestore, outside); code != http.StatusForbidden || !strings.Contains(body, "[NB-3021]") {
		t.Errorf("user, outside the profile = %d %s, want 403 NB-3021", code, body)
	}
	if code, body := call(user, RestoreOpRestore, inPlace); code != http.StatusForbidden || !strings.Contains(body, "[NB-3022]") {
		t.Errorf("user, in place = %d %s, want 403 NB-3022", code, body)
	}
	if code, body := call(user, RestoreOpSpace, SpaceParams{DestPath: filepath.Join(root, "bob")}); code != http.StatusForbidden || !strings.Contains(body, "[NB-3021]") {
		t.Errorf("user, space check outside = %d %s, want 403", code, body)
	}
	if code, body := call(admin, RestoreOpRestore, outside); code != http.StatusOK {
		t.Errorf("elevated administrator, outside = %d %s, want 200 (unscoped)", code, body)
	}
	if code, body := call(admin, RestoreOpRestore, inPlace); code != http.StatusOK {
		t.Errorf("elevated administrator, in place = %d %s, want 200", code, body)
	}
}
