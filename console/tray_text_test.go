package main

import (
	"strings"
	"testing"
	"time"
)

// GUI audit S12: the tray's words, in each language, with the running
// percentage ("Backing up: n%") and the idle summary.
func TestTrayLines(t *testing.T) {
	now := time.Date(2026, 12, 2, 14, 0, 0, 0, time.Local)
	last := now.Add(-2 * time.Hour)
	next := time.Date(2026, 12, 3, 2, 0, 0, 0, time.Local)
	run := trayState{Product: "Acme Backup", Running: true, Percent: 42, NextAt: &next}
	for lang, want := range map[string]string{"en": "Backing up: 42%", "fr": "Sauvegarde : 42 %", "es": "Copiando: 42 %"} {
		status, tip := trayLines(lang, run, now)
		if status != want || tip != "Acme Backup: "+want {
			t.Errorf("%s running: %q / %q", lang, status, tip)
		}
	}
	idle := trayState{LastAt: &last, LastOK: true, NextAt: &next}
	if status, tip := trayLines("en", idle, now); status != "Last backup OK, 2 h ago, next Thu 02:00" || !strings.HasPrefix(tip, "Nimbus Backup: ") {
		t.Errorf("idle: %q / %q", status, tip)
	}
	incomplete := trayState{LastAt: &last, LastOK: true, LastWarn: true}
	if status, _ := trayLines("en", incomplete, now); !strings.HasPrefix(status, "Last backup incomplete") {
		t.Errorf("an incomplete backup reads %q", status)
	}
	failed := trayState{LastAt: &last, LastOK: false}
	if status, _ := trayLines("fr", failed, now); status != "Dernière sauvegarde échouée, il y a 2 h" {
		t.Errorf("failed (fr): %q", status)
	}
	if status, _ := trayLines("es", trayState{}, now); status != "Aún no hay copias" {
		t.Errorf("never (es): %q", status)
	}
	if status, _ := trayLines("en", trayState{StorageFault: true, LastAt: &last, LastOK: true}, now); status != "Disks need attention" {
		t.Errorf("storage fault: %q", status)
	}
	if status, _ := trayLines("en", trayState{ServiceDown: true, NextAt: &next}, now); status != "The backup service is not answering" {
		t.Errorf("service down: %q", status)
	}
	today := now.Add(3 * time.Hour)
	if status, _ := trayLines("en", trayState{NextAt: &today}, now); !strings.HasSuffix(status, "next 17:00") {
		t.Errorf("next today: %q", status)
	}
	long := trayState{Product: strings.Repeat("x", 200)}
	if _, tip := trayLines("en", long, now); len([]rune(tip)) > trayTooltipMax {
		t.Errorf("tooltip of %d runes exceeds the shell's limit", len([]rune(tip)))
	}
	o, _, c, _ := trayMenu("en", "")
	if o != "Open Nimbus Backup" || c != "Close (backups keep running)" {
		t.Errorf("menu: %q / %q", o, c)
	}
	if o, _, _, _ := trayMenu("fr", "Acme Backup"); o != "Ouvrir Acme Backup" {
		t.Errorf("menu (fr, branded): %q", o)
	}
	for lang := range trayStrings {
		for k := range trayStrings["en"] {
			if _, ok := trayStrings[lang][k]; !ok {
				t.Errorf("%s lacks %s", lang, k)
			}
		}
	}
}
