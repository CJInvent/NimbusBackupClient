package main

import (
	"strings"
	"testing"
)

// POST /config/save merges this computer's four backup settings and refuses
// everything else (GUI audit S8): it used to replace the whole configuration.
func TestSaveConfigMergesOnlyTheBackupSettings(t *testing.T) {
	isolateConfigDir(t)
	resetDatapathState(t)
	a := &App{config: &Config{BaseURL: "https://pbs:8007", ControlServerURL: ""}}
	if err := a.SaveConfigFromMap(map[string]interface{}{"usevss": false, "upload_limit_mbps": 25.0,
		"exchange_aware": true, "exchange_log_truncation": true}); err != nil {
		t.Fatal(err)
	}
	c := a.config
	if c.UseVSS || c.UploadLimitMbps != 25 || !c.ExchangeAware || !c.ExchangeLogTruncation || c.BaseURL != "https://pbs:8007" {
		t.Fatalf("after save: %+v", c)
	}
	for name, m := range map[string]map[string]interface{}{
		"another setting": {"baseurl": "https://evil:8007"},
		"wrong type":      {"usevss": "yes"},
		"negative cap":    {"upload_limit_mbps": -1.0},
		"absurd cap":      {"upload_limit_mbps": 1e9},
	} {
		if err := a.SaveConfigFromMap(m); err == nil || !strings.Contains(err.Error(), "NB-1019") {
			t.Errorf("%s = %v, want NB-1019", name, err)
		}
	}
	if a.config.BaseURL != "https://pbs:8007" {
		t.Error("a refused save changed the configuration")
	}
	a.config.ControlAgentID = 12
	if err := a.SaveConfigFromMap(map[string]interface{}{"usevss": true}); err == nil || !strings.Contains(err.Error(), "NB-1018") {
		t.Errorf("an enrolled machine's save = %v, want NB-1018", err)
	}
	// No policy has arrived (no agent in this process): the configuration stands.
	if up, aw, tr := a.effectiveBackupSettings(); up != 25 || !aw || !tr {
		t.Errorf("effective settings without a policy = %v %v %v", up, aw, tr)
	}
}
