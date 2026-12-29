package controlplane

import (
	"os"
	"testing"
)

func TestNullRunStoreIsPreservedAndNewRunsCanStart(t *testing.T) {
	path := storePath(t)
	if err := os.WriteFile(path, []byte("null"), 0600); err != nil {
		t.Fatal(err)
	}
	s := OpenInflightRuns(path)
	s.begin(RunReport{RunUUID: "test"}, "o")
	if content, err := os.ReadFile(path + ".damaged"); err != nil || string(content) != "null" {
		t.Fatalf("null store not preserved as .damaged: %q, %v", content, err)
	}
	if _, ok := records(t, path)["test"]; !ok {
		t.Fatal("new run was not recorded")
	}
}
