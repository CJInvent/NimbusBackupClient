package main

// Who manages this machine, for the console (docs/V4-GUI-AUDIT.md 2, 4.12):
// the organization's name and the MSP's branding and support contact, as the
// control server sends them at check-in. Display only.
//
// Kept on disk (branding.json and the logo beside config.json) so the console
// shows the right name and mark at once after a restart, before the first
// check-in. Standalone and service-down use the neutral built-in name and
// mark with no contact: that is the console's default when this is empty.
//
// The logo is fetched from the control server only (never a third party),
// only when the hash the check-in names differs from the cached copy, and
// kept only if its SHA-256 matches that hash and its bytes are an image type
// the console can draw.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"controlplane"
)

// brandSnapshot is what the console is told; also the file's shape.
type brandSnapshot struct {
	OrganizationName string `json:"organization_name"`
	ProductName      string `json:"product_name"`
	Accent           string `json:"accent"`
	LogoSHA256       string `json:"logo_sha256"`
	LogoMIME         string `json:"logo_mime"`
	SupportEmail     string `json:"support_email"`
	SupportPhone     string `json:"support_phone"`
	SupportURL       string `json:"support_url"`
}

var (
	brandState   atomic.Pointer[brandSnapshot]
	brandLoad    sync.Once
	brandFetchMu sync.Mutex // one logo download at a time
	accentRe     = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	sha256Re     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	phoneRe      = regexp.MustCompile(`^\+?[0-9 ().\-]{3,40}$`)
)

func brandFile() string {
	dir, err := getConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "branding.json")
}

func brandLogoFile() string {
	dir, err := getConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "branding-logo")
}

// currentBrand is the last branding heard (or the one stored on disk).
func currentBrand() *brandSnapshot {
	brandLoad.Do(func() {
		if brandState.Load() != nil {
			return
		}
		if p := brandFile(); p != "" {
			// #nosec G304 -- our own file under the data directory
			if b, err := os.ReadFile(p); err == nil {
				var s brandSnapshot
				if json.Unmarshal(b, &s) == nil {
					brandState.Store(sanitizeBrand(&s))
				}
			}
		}
	})
	return brandState.Load()
}

// sanitizeBrand drops anything that is not the shape it must take: the
// server validated it, but the console draws it, and this is a second gate.
func sanitizeBrand(s *brandSnapshot) *brandSnapshot {
	out := *s
	out.OrganizationName = clip(out.OrganizationName, 200)
	out.ProductName = clip(out.ProductName, 120)
	if !accentRe.MatchString(out.Accent) {
		out.Accent = ""
	}
	if !sha256Re.MatchString(out.LogoSHA256) {
		out.LogoSHA256, out.LogoMIME = "", ""
	}
	if len(out.SupportEmail) > 254 || !strings.Contains(out.SupportEmail, "@") || strings.ContainsAny(out.SupportEmail, " <>\"") {
		out.SupportEmail = ""
	}
	if !phoneRe.MatchString(out.SupportPhone) {
		out.SupportPhone = ""
	}
	if u, err := url.Parse(out.SupportURL); err != nil || u.Scheme != "https" || u.Host == "" || len(out.SupportURL) > 300 {
		out.SupportURL = ""
	}
	return &out
}

func clip(s string, n int) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s))
	if len([]rune(s)) > n {
		return string([]rune(s)[:n])
	}
	return s
}

// applyBranding is the check-in hook. It stores and persists what changed,
// and fetches the logo when its hash changed.
func applyBranding(orgName string, b *controlplane.Branding) {
	prev := currentBrand()
	next := &brandSnapshot{OrganizationName: orgName}
	if b != nil {
		next.ProductName, next.Accent = b.ProductName, strings.ToLower(b.Accent)
		next.SupportEmail, next.SupportPhone, next.SupportURL = b.SupportEmail, b.SupportPhone, b.SupportURL
		if b.LogoSHA256 != nil {
			next.LogoSHA256 = strings.ToLower(*b.LogoSHA256)
		}
	}
	next = sanitizeBrand(next)
	// The cached logo stays valid while its hash is the one named.
	if prev != nil && prev.LogoSHA256 == next.LogoSHA256 {
		next.LogoMIME = prev.LogoMIME
	}
	if prev == nil || *prev != *next {
		brandState.Store(next)
		persistBrand(next)
	}
	if next.LogoSHA256 != "" && next.LogoMIME == "" {
		go fetchLogo(next.LogoSHA256)
	}
	if next.LogoSHA256 == "" {
		if p := brandLogoFile(); p != "" {
			_ = os.Remove(p)
		}
	}
}

func persistBrand(s *brandSnapshot) {
	p := brandFile()
	if p == "" {
		return
	}
	b, err := json.Marshal(s)
	if err != nil {
		return
	}
	tmp := p + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, p)
	}
}

// fetchLogo downloads the logo, keeps it only if it is the one named, and
// records its type. A failure leaves the console on the neutral mark; the
// next check-in tries again.
func fetchLogo(want string) {
	brandFetchMu.Lock()
	defer brandFetchMu.Unlock()
	if cur := currentBrand(); cur == nil || cur.LogoSHA256 != want || cur.LogoMIME != "" {
		return // superseded, or already fetched by another check-in
	}
	cpMu.Lock()
	cl := cpClient
	cpMu.Unlock()
	if cl == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, err := cl.FetchLogo(ctx)
	if err != nil {
		writeWarnLog(fmt.Sprintf("[Branding] logo not fetched (the console keeps the neutral mark): %v", err))
		return
	}
	mime, ok := logoAccepted(b, want)
	if !ok {
		writeWarnLog("[Branding] the logo served does not match the hash the check-in named, or is not an image; not kept")
		return
	}
	p := brandLogoFile()
	if p == "" || os.WriteFile(p, b, 0o644) != nil {
		return
	}
	if cur := currentBrand(); cur != nil && cur.LogoSHA256 == want {
		next := *cur
		next.LogoMIME = mime
		brandState.Store(&next)
		persistBrand(&next)
	}
}

// logoAccepted checks the bytes against the named hash and sniffs the type
// from the content (never from a header).
func logoAccepted(b []byte, wantHex string) (string, bool) {
	sum := sha256.Sum256(b)
	if hex.EncodeToString(sum[:]) != wantHex {
		return "", false
	}
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png", true
	case bytes.HasPrefix(b, []byte("\xff\xd8\xff")):
		return "image/jpeg", true
	case len(b) > 12 && bytes.Equal(b[0:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")):
		return "image/webp", true
	case bytes.Contains(bytes.ToLower(b[:min(len(b), 1024)]), []byte("<svg")):
		// Drawn through <img>, where an SVG's scripts never run; the server
		// sanitized it on upload as well.
		return "image/svg+xml", true
	}
	return "", false
}

// brandStatusMap is the console's view: names, accent, contact, and the logo
// as a data URL (empty when there is none or it has not arrived yet).
func brandStatusMap() map[string]interface{} {
	s := currentBrand()
	if s == nil {
		return nil
	}
	out := map[string]interface{}{
		"organization_name": s.OrganizationName,
		"product_name":      s.ProductName,
		"accent":            s.Accent,
		"support_email":     s.SupportEmail,
		"support_phone":     s.SupportPhone,
		"support_url":       s.SupportURL,
		"logo":              "",
	}
	if s.LogoMIME != "" {
		if p := brandLogoFile(); p != "" {
			// #nosec G304 -- our own file under the data directory
			if b, err := os.ReadFile(p); err == nil {
				if _, ok := logoAccepted(b, s.LogoSHA256); ok {
					out["logo"] = "data:" + s.LogoMIME + ";base64," + base64.StdEncoding.EncodeToString(b)
				}
			}
		}
	}
	return out
}
