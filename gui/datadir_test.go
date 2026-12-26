package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"controlplane"
)

func TestForeignEntriesAreFound(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"config.json", provisioningFileName, "service.log"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := foreignEntries(dir, func(p string) bool { return filepath.Base(p) == "config.json" })
	if !slices.Equal(got, []string{provisioningFileName}) {
		t.Errorf("foreign entries %v", got)
	}
}

// The profile names the server this machine obeys and takes its updates from:
// one that an ordinary user could have written must go, not be believed.
func TestWhatAUserCouldPlantIsDisposable(t *testing.T) {
	for _, n := range []string{provisioningFileName, "update", "restore_cache", managedStateFile} {
		if !slices.Contains(disposable, n) {
			t.Errorf("%s would be read although an ordinary user made it", n)
		}
	}
	for _, n := range []string{"config.json", "scheduled_jobs.json", "master.key"} {
		if slices.Contains(disposable, n) {
			t.Errorf("%s would be deleted", n)
		}
	}
}

// The master key is out of reach for a moment at start; something then saves
// the configuration.
func TestAMomentaryKeyFailureKeepsThePBSSecret(t *testing.T) {
	isolateConfigDir(t)
	resetDEKForTest(t)
	c := &Config{BaseURL: "https://pbs.example:8007", AuthID: "a@pbs!t", Secret: "token-secret", Datastore: "d"}
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	dir, err := getConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	key := filepath.Join(dir, "master.key")
	keyBytes, err := os.ReadFile(key)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, []byte("unreadable for a moment"), 0o600); err != nil {
		t.Fatal(err)
	}
	resetDEKForTest(t)
	loaded := LoadConfig()
	if loaded.Secret != "" {
		t.Fatal("control: the secret must not open without the key")
	}
	if err := loaded.Save(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, keyBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	resetDEKForTest(t)
	loaded.openSecrets()
	if loaded.Secret != "token-secret" {
		t.Errorf("the running service has %q after the key came back", loaded.Secret)
	}
	if got := LoadConfig().Secret; got != "token-secret" {
		t.Errorf("the stored secret is now %q", got)
	}
}

func TestADamagedConfigIsNotANewMachine(t *testing.T) {
	isolateConfigDir(t)
	p, err := getConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"control_agent_id": 17, "contr`), 0o600); err != nil {
		t.Fatal(err)
	}
	statePosture.found = nil
	defer func() { statePosture.found = nil }()
	LoadConfig()
	if w := statePostureWarnings(); len(w) != 1 || !strings.HasPrefix(w[0], "[NB-4005]") {
		t.Errorf("warnings: %q", w)
	}
	if b, err := os.ReadFile(p + ".damaged"); err != nil || !strings.Contains(string(b), "17") {
		t.Errorf("the damaged file was not kept: %v", err)
	}
}

// Moved to another control server, enrollment not done: what this machine
// recorded about encryption still holds.
func TestWithoutAnAgentTheRecordedEncryptionRuleHolds(t *testing.T) {
	isolateConfigDir(t)
	withProtector(t, "dpapi")
	oldAgent, oldClient := cpAgent, cpClient
	cpAgent, cpClient = nil, nil
	defer func() { cpAgent, cpClient = oldAgent, oldClient }()
	if err := recordEncryptionRequired(&controlplane.BackupKeyAd{KeyID: strings.Repeat("a", 64)}); err != nil {
		t.Fatal(err)
	}
	a := &App{config: &Config{ControlServerURL: "https://cp.test"}}
	if key, _, err := a.resolveBackupKeyForRun("u"); err == nil && key == nil {
		t.Error("a machine that must encrypt backs up in the clear")
	}
	a.config.ControlServerURL = "" // standalone: nothing to obey
	if _, _, err := a.resolveBackupKeyForRun("u"); err != nil {
		t.Errorf("a standalone machine is refused: %v", err)
	}
}

// resetDEKForTest makes the next use of the master key read it again, as a new
// process would.
func resetDEKForTest(t *testing.T) {
	t.Helper()
	forget := func() { dekMu.Lock(); dekCached = nil; dekMu.Unlock() }
	forget()
	t.Cleanup(forget)
}
