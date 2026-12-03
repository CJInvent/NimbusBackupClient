package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"controlplane"
)

// docs/V4-GUI-AUDIT.md 4.12: the console shows the MSP's branding from the
// check-in; the logo comes from the control server only, only when its hash
// changed, and only if the bytes are the ones named.

func resetBrand() {
	brandState.Store(nil)
	brandLoad = sync.Once{}
}

func TestBrandingIsSanitizedAndPersisted(t *testing.T) {
	isolateConfigDir(t)
	resetBrand()
	t.Cleanup(resetBrand)
	applyBranding("Acme\x07 Dental", &controlplane.Branding{
		ProductName: "Acme Backup", Accent: "#AABBCC",
		SupportEmail: "help@msp.example", SupportPhone: "+1 (936) 555-0100",
		SupportURL: "http://msp.example/insecure",
	})
	b := brandStatusMap()
	if b["organization_name"] != "Acme Dental" || b["product_name"] != "Acme Backup" || b["accent"] != "#aabbcc" {
		t.Fatalf("names/accent: %+v", b)
	}
	if b["support_url"] != "" || b["support_email"] != "help@msp.example" || b["support_phone"] != "+1 (936) 555-0100" {
		t.Fatalf("an http support page must not be drawn: %+v", b)
	}
	for _, bad := range []controlplane.Branding{{Accent: "red"}, {SupportEmail: "<x>@y"}, {SupportPhone: "call me"}, {SupportURL: "javascript:alert(1)"}} {
		bad := bad
		applyBranding("", &bad)
		got := brandStatusMap()
		if got["accent"] != "" || got["support_email"] != "" || got["support_phone"] != "" || got["support_url"] != "" {
			t.Errorf("not dropped: %+v -> %+v", bad, got)
		}
	}
	// A restart reads it back before any check-in.
	applyBranding("Acme Dental", &controlplane.Branding{ProductName: "Acme Backup"})
	resetBrand()
	if b := brandStatusMap(); b == nil || b["product_name"] != "Acme Backup" {
		t.Fatalf("not read back from disk: %+v", b)
	}
	// An older server sends nothing: the neutral name.
	applyBranding("", nil)
	if b := brandStatusMap(); b["product_name"] != "" || b["logo"] != "" {
		t.Fatalf("no branding must mean neutral: %+v", b)
	}
}

func TestLogoIsFetchedOnlyWhenItsHashChangesAndOnlyIfItMatches(t *testing.T) {
	isolateConfigDir(t)
	resetBrand()
	t.Cleanup(resetBrand)
	png := []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("x", 64))
	sum := sha256.Sum256(png)
	good := hex.EncodeToString(sum[:])
	var mu sync.Mutex
	hits := 0
	serve := png
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/branding/logo" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected request %s (auth %q)", r.URL.Path, r.Header.Get("Authorization"))
		}
		mu.Lock()
		hits++
		b := serve
		mu.Unlock()
		_, _ = w.Write(b)
	}))
	defer srv.Close()
	cpMu.Lock()
	prev := cpClient
	cpClient = &controlplane.Client{BaseURL: srv.URL, AgentID: 1, Secret: "s"}
	cpMu.Unlock()
	t.Cleanup(func() { cpMu.Lock(); cpClient = prev; cpMu.Unlock() })

	waitLogo := func() string {
		for i := 0; i < 100; i++ {
			if l, _ := brandStatusMap()["logo"].(string); l != "" {
				return l
			}
			time.Sleep(10 * time.Millisecond)
		}
		return ""
	}
	applyBranding("Acme", &controlplane.Branding{ProductName: "Acme Backup", LogoSHA256: &good})
	if l := waitLogo(); !strings.HasPrefix(l, "data:image/png;base64,") {
		t.Fatalf("logo not cached: %q", l)
	}
	applyBranding("Acme", &controlplane.Branding{ProductName: "Acme Backup", LogoSHA256: &good})
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	n := hits
	mu.Unlock()
	if n != 1 {
		t.Fatalf("the same hash must not be fetched again (%d fetches)", n)
	}

	// A new hash whose bytes do not match: not kept, no logo drawn.
	other := strings.Repeat("ab", 32)
	applyBranding("Acme", &controlplane.Branding{ProductName: "Acme Backup", LogoSHA256: &other})
	time.Sleep(100 * time.Millisecond)
	if l, _ := brandStatusMap()["logo"].(string); l != "" {
		t.Fatalf("a logo that does not match its hash was drawn")
	}
	// Not an image: refused even when the hash matches.
	html := []byte("<html><script>x</script></html>")
	hs := sha256.Sum256(html)
	hh := hex.EncodeToString(hs[:])
	if _, ok := logoAccepted(html, hh); ok {
		t.Fatal("HTML accepted as a logo")
	}
	// The logo removed: the cached file goes too.
	applyBranding("Acme", &controlplane.Branding{ProductName: "Acme Backup"})
	if _, err := os.Stat(brandLogoFile()); !os.IsNotExist(err) {
		t.Fatalf("the cached logo outlived its removal: %v", err)
	}
}
