package main

import (
	"errors"
	"reflect"
	"testing"

	"nimbusbackup/gui/api"
)

// fakeAccess answers from a table, counting questions: the unit under test is
// the filter, not Windows (the Windows AccessCheck is proven in the
// api package's windows tests).
type fakeAccess struct {
	allow map[string]bool
	asked map[string]int
	fail  map[string]bool
}

func (f *fakeAccess) AllowsSDDL(s string, _ api.AccessRight) (bool, error) {
	if f.asked == nil {
		f.asked = map[string]int{}
	}
	f.asked[s]++
	if f.fail[s] {
		return false, errors.New("does not parse")
	}
	return f.allow[s], nil
}
func (f *fakeAccess) AllowsSD([]byte, api.AccessRight) (bool, error) { return false, nil }
func (f *fakeAccess) Clone() (api.Access, error)                     { return f, nil }
func (f *fakeAccess) Close() error                                   { return nil }

func testMeta() *BackupFileMeta {
	return &BackupFileMeta{
		SDDLs: []string{"MINE", "OTHERS", "", "BROKEN"},
		Entries: []FileMetaEntry{
			{Path: "Users", IsDir: true, SDDLIdx: 0},
			{Path: "Users/me", IsDir: true, SDDLIdx: 0},
			{Path: "Users/me/a.txt", SDDLIdx: 0},
			{Path: "Users/me/b.txt", SDDLIdx: 0},
			{Path: "Users/me/secret.txt", SDDLIdx: 1},
			{Path: "Users/other", IsDir: true, SDDLIdx: 1},
			{Path: "Users/other/open.txt", SDDLIdx: 0}, // readable, but under a folder the caller may not list
			{Path: "Users/me/nodesc.txt", SDDLIdx: 2},
			{Path: "Users/me/broken.txt", SDDLIdx: 3},
		},
	}
}

func testEntries() []api.SnapshotEntry {
	var out []api.SnapshotEntry
	for _, e := range testMeta().Entries {
		out = append(out, api.SnapshotEntry{Path: "/" + e.Path, IsDir: e.IsDir})
	}
	out = append(out, api.SnapshotEntry{Path: "/Users/me/unlisted.txt"}) // in the archive, not in the side-car
	return out
}

func userWith(f *fakeAccess) *api.Caller {
	return &api.Caller{UserSID: "S-1-5-21-9", Account: "PC\\me", Access: f}
}

func paths(es []api.SnapshotEntry) []string {
	var out []string
	for _, e := range es {
		out = append(out, normACLPath(e.Path))
	}
	return out
}

func TestUserSeesOnlyWhatTheirAccountCouldRead(t *testing.T) {
	v := aclViewFromMeta(testMeta())
	f := &fakeAccess{allow: map[string]bool{"MINE": true}, fail: map[string]bool{"BROKEN": true}}
	got := paths(filterEntries(userWith(f), testEntries(), v))
	want := []string{"Users", "Users/me", "Users/me/a.txt", "Users/me/b.txt"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("visible = %v, want %v", got, want)
	}
	// secret.txt (denied), other/ and its child (parent denied), nodesc.txt
	// (no descriptor), broken.txt (does not parse), unlisted.txt (not in the
	// side-car): none shown.
}

func TestAnAdministratorSeesEverythingWithoutAsking(t *testing.T) {
	f := &fakeAccess{}
	c := &api.Caller{Admin: true, Access: f}
	all := testEntries()
	if got := filterEntries(c, all, aclViewFromMeta(testMeta())); len(got) != len(all) {
		t.Fatalf("administrator saw %d of %d", len(got), len(all))
	}
	if len(f.asked) != 0 {
		t.Fatalf("an administrator should need no check, asked %v", f.asked)
	}
}

func TestNoTokenOrNoSidecarShowsNothingToAUser(t *testing.T) {
	es := testEntries()
	if got := filterEntries(&api.Caller{UserSID: "S-1"}, es, aclViewFromMeta(testMeta())); len(got) != 0 {
		t.Fatalf("a caller with no Access saw %v", paths(got))
	}
	empty := &aclView{idx: map[string]int32{}}
	if got := filterEntries(userWith(&fakeAccess{allow: map[string]bool{"MINE": true}}), es, empty); len(got) != 0 {
		t.Fatalf("a snapshot with no side-car showed %v", paths(got))
	}
	if got := filterEntries(userWith(&fakeAccess{}), es, nil); len(got) != 0 {
		t.Fatalf("a nil view showed %v", paths(got))
	}
}

func TestOneCheckPerDistinctDescriptor(t *testing.T) {
	f := &fakeAccess{allow: map[string]bool{"MINE": true}}
	filterEntries(userWith(f), testEntries(), aclViewFromMeta(testMeta()))
	if f.asked["MINE"] != 1 {
		t.Fatalf("MINE asked %d times for many files; the dictionary should make it one", f.asked["MINE"])
	}
}

func TestSelectionIsExpandedToPermittedFilesOnly(t *testing.T) {
	v := aclViewFromMeta(testMeta())
	f := &fakeAccess{allow: map[string]bool{"MINE": true}}
	// A whole folder is selected: its unreadable child must not ride along.
	got, err := selectedForCaller(userWith(f), []string{"Users/me"}, testEntries(), v)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Users/me/a.txt", "Users/me/b.txt"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("files = %v, want %v", got, want)
	}
	// Naming a denied file directly is refused, not silently widened.
	if _, err := selectedForCaller(userWith(f), []string{"Users/me/secret.txt"}, testEntries(), v); err == nil {
		t.Fatal("a denied file was accepted")
	}
	// An empty selection is the whole snapshot for an administrator, and the
	// permitted files for a user: never everything.
	all, err := selectedForCaller(userWith(f), nil, testEntries(), v)
	if err != nil || !reflect.DeepEqual(all, want) {
		t.Fatalf("empty selection gave %v, %v", all, err)
	}
}

func TestSidecarRoundTrip(t *testing.T) {
	raw, err := SerializeFileMeta(testMeta())
	if err != nil {
		t.Fatal(err)
	}
	v, err := parseACLSidecar(raw)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeAccess{allow: map[string]bool{"MINE": true}}
	if got := paths(filterEntries(userWith(f), testEntries(), v)); len(got) != 4 {
		t.Fatalf("after a round trip through the side-car: %v", got)
	}
	if _, err := parseACLSidecar([]byte("not gzip")); err == nil {
		t.Fatal("garbage parsed")
	}
}
