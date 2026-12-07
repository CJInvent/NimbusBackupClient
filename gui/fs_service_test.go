package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nimbusbackup/gui/api"
)

func TestFSListShowsFoldersOnlyAndTheCallersDefault(t *testing.T) {
	prof := t.TempDir()
	dl := filepath.Join(prof, "Downloads")
	for _, d := range []string{dl, filepath.Join(dl, "Zed"), filepath.Join(dl, "alpha"), filepath.Join(dl, ".hidden")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(dl, "file.txt"), nil, 0o644)
	a := &App{}
	c := &api.Caller{Admin: true, Profile: prof}

	res, err := a.FSList(c, api.FSListRequest{})
	if err != nil {
		t.Fatal(err)
	}
	l := res.Listing
	if l.Path != dl {
		t.Fatalf("the default was %s, want the caller's Downloads %s", l.Path, dl)
	}
	var names []string
	for _, f := range l.Folders {
		names = append(names, f.Name)
	}
	if strings.Join(names, ",") != "alpha,Zed" {
		t.Fatalf("folders = %v; want alpha,Zed (no files, no hidden, sorted)", names)
	}
	if !l.Writable {
		t.Fatal("a folder the caller can create in was not Writable")
	}
}

func TestFSListConfinesThePath(t *testing.T) {
	a := &App{}
	c := &api.Caller{Admin: true}
	for _, p := range []string{`\\server\share`, `//server/share`, `\\.\PhysicalDrive0`, "relative/dir"} {
		if _, err := a.FSList(c, api.FSListRequest{Path: p}); err == nil {
			t.Errorf("%q was listed", p)
		}
	}
}

func TestFSMkdirTakesANameNotAPath(t *testing.T) {
	root := t.TempDir()
	a := &App{}
	c := &api.Caller{Admin: true}
	for _, n := range []string{"", "..", "a/b", `a\b`, "a:b", "x*"} {
		if _, err := a.FSMkdir(c, api.FSMkdirRequest{Parent: root, Name: n}); err == nil {
			t.Errorf("name %q was accepted", n)
		}
	}
	res, err := a.FSMkdir(c, api.FSMkdirRequest{Parent: root, Name: "new"})
	if err != nil || res.Path != filepath.Join(root, "new") {
		t.Fatalf("mkdir: %v %v", res, err)
	}
	if _, err := a.FSMkdir(c, api.FSMkdirRequest{Parent: root, Name: "new"}); err == nil {
		t.Fatal("an existing folder was created again")
	}
}

func TestFSNeedsACaller(t *testing.T) {
	a := &App{}
	if _, err := a.FSList(nil, api.FSListRequest{}); err == nil {
		t.Fatal("listed with no caller")
	}
	if _, err := a.FSMkdir(nil, api.FSMkdirRequest{}); err == nil {
		t.Fatal("created with no caller")
	}
}
