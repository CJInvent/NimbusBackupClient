//go:build windows

package api

import (
	"os"
	"os/exec"
	"testing"

	"golang.org/x/sys/windows"
)

// These run on the Windows runner, where AccessCheck is real. The token is
// the test process's own, duplicated the way the pipe's is.
func ownAccess(t *testing.T) *tokenAccess {
	t.Helper()
	var tok windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE, &tok); err != nil {
		t.Fatalf("OpenProcessToken: %v", err)
	}
	defer func() { _ = tok.Close() }()
	a, err := newTokenAccess(tok)
	if err != nil {
		t.Fatalf("newTokenAccess: %v", err)
	}
	t.Cleanup(func() { _ = a.Close() })
	return a
}

func TestAccessCheckAnswersFromTheDescriptor(t *testing.T) {
	a := ownAccess(t)
	cases := []struct {
		name, sddl string
		right      AccessRight
		want       bool
	}{
		{"everyone may read", "O:BAG:BAD:(A;;FR;;;WD)", RightRead, true},
		{"everyone may read, add asked", "O:BAG:BAD:(A;;FR;;;WD)", RightAddEntries, false},
		{"everyone may add", "O:BAG:BAD:(A;;0x6;;;WD)", RightAddEntries, true},
		{"only a stranger", "O:BAG:BAD:(A;;FR;;;S-1-5-21-1-2-3-4)", RightRead, false},
		{"empty DACL denies", "O:BAG:BAD:", RightRead, false},
		{"explicit deny wins", "O:BAG:BAD:(D;;FR;;;WD)(A;;FR;;;WD)", RightRead, false},
	}
	for _, c := range cases {
		got, err := a.AllowsSDDL(c.sddl, c.right)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	if _, err := a.AllowsSDDL("not sddl", RightRead); err == nil {
		t.Error("a descriptor that does not parse was not an error")
	}
	if ok, err := a.AllowsSD([]byte{1, 2, 3}, RightRead); ok || err == nil {
		t.Errorf("a short binary descriptor gave %v, %v", ok, err)
	}
}

func TestAClosedAccessAnswersNoAndACloneOutlivesTheOriginal(t *testing.T) {
	a := ownAccess(t)
	c, err := a.Clone()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	_ = a.Close()
	if ok, err := a.AllowsSDDL("O:BAG:BAD:(A;;FR;;;WD)", RightRead); ok || err == nil {
		t.Fatalf("a closed access answered %v, %v", ok, err)
	}
	if ok, err := c.AllowsSDDL("O:BAG:BAD:(A;;FR;;;WD)", RightRead); err != nil || !ok {
		t.Fatalf("the clone answered %v, %v", ok, err)
	}
}

func TestPathAllowsFollowsTheFoldersOwnDescriptor(t *testing.T) {
	dir := t.TempDir()
	c := &Caller{Access: ownAccess(t)}
	if err := c.PathAllows(dir, RightAddEntries); err != nil {
		t.Fatalf("a folder the caller owns: %v", err)
	}
	if out, err := exec.Command("icacls", dir, "/deny", "*S-1-1-0:(AD,WD)").CombinedOutput(); err != nil {
		t.Fatalf("icacls deny: %v %s", err, out)
	}
	defer func() { _ = exec.Command("icacls", dir, "/remove:d", "*S-1-1-0").Run() }()
	if err := c.PathAllows(dir, RightAddEntries); err == nil {
		t.Fatal("a folder that denies creating entries was reported writable")
	}
	if err := (&Caller{}).PathAllows(os.TempDir(), RightAddEntries); err == nil {
		t.Fatal("a caller with no Access was reported able to write")
	}
}
