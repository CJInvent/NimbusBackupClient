package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// serveAs serves the production stack with the identity c on every connection.
func serveAs(t *testing.T, s *Server, c Caller) *httptest.Server {
	t.Helper()
	ts := httptest.NewUnstartedServer(s.Handler())
	ts.Config.ConnContext = FixedCallerContext(c)
	ts.Start()
	t.Cleanup(ts.Close)
	return ts
}

var (
	standardUser  = Caller{UserSID: "S-1-5-21-1-2-3-1001", Account: `TESTHOST\user`, SessionID: 1}
	elevatedAdmin = Caller{UserSID: "S-1-5-21-1-2-3-500", Account: `TESTHOST\admin`, SessionID: 1, Elevated: true, Admin: true}
	// A UAC-filtered administrator: the Administrators group is deny-only in
	// the token, so Admin is false until they elevate (§6.1).
	filteredAdmin = Caller{UserSID: "S-1-5-21-1-2-3-500", Account: `TESTHOST\admin`, SessionID: 1, Admin: false}
)

// The admin routes are the §4 table's: settings and job writes. This list is
// the specification's, written a second time; routes.go is the code's.
var wantAdminWrites = []string{
	"/config/save", "/controlplane/save", "/jobs/create", "/jobs/delete/", "/jobs/update",
	"/pbs/default", "/pbs/delete/", "/pbs/discover", "/pbs/fingerprint", "/pbs/save", "/pbs/test",
	"/storage/identity",
}

func TestTheAdminRoutesAreTheSpecifiedOnes(t *testing.T) {
	s := NewServer(newStub())
	var got []string
	for _, rt := range s.routes {
		if rt.write == NeedAdmin || rt.read == NeedAdmin {
			got = append(got, rt.path)
		}
	}
	sort.Strings(got)
	if strings.Join(got, " ") != strings.Join(wantAdminWrites, " ") {
		t.Errorf("admin routes\n got  %v\n want %v", got, wantAdminWrites)
	}
}

func TestAdminRoutesRefuseAStandardUserAndAFilteredAdministrator(t *testing.T) {
	for name, c := range map[string]Caller{"standard user": standardUser, "UAC-filtered administrator": filteredAdmin} {
		ts := serveAs(t, NewServer(newStub()), c)
		for _, p := range wantAdminWrites {
			target := p
			if strings.HasSuffix(p, "/") {
				target += "x"
			}
			code, body := do(t, ts, http.MethodPost, target, map[string]interface{}{})
			if code != http.StatusForbidden || !strings.Contains(body, "[NB-3020]") {
				t.Errorf("%s: POST %s = %d %s, want 403 with NB-3020", name, target, code, body)
			}
		}
	}
}

func TestAdminRoutesAreServedToAnElevatedAdministrator(t *testing.T) {
	ts := serveAs(t, NewServer(newStub()), elevatedAdmin)
	for _, p := range wantAdminWrites {
		target := p
		if strings.HasSuffix(p, "/") {
			target += "x"
		}
		if code, body := do(t, ts, http.MethodPost, target, map[string]interface{}{}); code == http.StatusForbidden || code == http.StatusNotFound || code == http.StatusUnauthorized {
			t.Errorf("elevated: POST %s = %d %s, want the handler's answer", target, code, body)
		}
	}
}

func TestUserRoutesAreOpenToAStandardUser(t *testing.T) {
	ts := serveAs(t, NewServer(newStub()), standardUser)
	for _, p := range []string{"/status", "/caller", "/connections", "/runs/active", "/runs/recent", "/jobs", "/jobs/managed",
		"/pbs/servers", "/disks", "/exchange", "/controlplane/status", "/storage/identity"} {
		if code, body := do(t, ts, http.MethodGet, p, nil); code == http.StatusForbidden || code == http.StatusNotFound || code == http.StatusUnauthorized {
			t.Errorf("GET %s as a standard user = %d %s", p, code, body)
		}
	}
	for _, p := range []string{"/backup", "/backup/cancel", "/jobs/run/j1", "/restore/query", "/restore/job", "/restore/control"} {
		if code, body := do(t, ts, http.MethodPost, p, map[string]interface{}{}); code == http.StatusForbidden || code == http.StatusNotFound || code == http.StatusUnauthorized {
			t.Errorf("POST %s as a standard user = %d %s", p, code, body)
		}
	}
}

func TestAMethodTheRouteDoesNotServeIsRefusedBeforeTheHandler(t *testing.T) {
	ts := serveAs(t, NewServer(newStub()), elevatedAdmin)
	for _, c := range [][2]string{{http.MethodPost, "/status"}, {http.MethodPost, "/runs/active"}, {http.MethodGet, "/jobs/create"}, {http.MethodGet, "/backup"}} {
		if code, _ := do(t, ts, c[0], c[1], nil); code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s = %d, want 405", c[0], c[1], code)
		}
	}
}

func TestAnUndeclaredRouteIsRefusedEvenToAnAdministrator(t *testing.T) {
	s := NewServer(newStub())
	// Registered on the mux behind the table's back, as a careless later
	// change would: the table must still refuse it.
	s.mux.HandleFunc("/sneaky", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	ts := serveAs(t, s, elevatedAdmin)
	for _, m := range []string{http.MethodGet, http.MethodPost} {
		if code, _ := do(t, ts, m, "/sneaky", nil); code != http.StatusNotFound {
			t.Errorf("%s /sneaky = %d, want 404", m, code)
		}
	}
}

func TestAPathThatIsNotCleanIsRefusedNotCleaned(t *testing.T) {
	ts := serveAs(t, NewServer(newStub()), standardUser)
	for _, p := range []string{"/jobs/run/../create", "/jobs/run/./x", "//jobs/create", "/jobs/delete/../../status/", "/runs/../jobs/create"} {
		if code, _ := do(t, ts, http.MethodPost, p, map[string]interface{}{}); code != http.StatusBadRequest && code != http.StatusMovedPermanently {
			t.Errorf("POST %s = %d, want 400", p, code)
		}
	}
}

func TestTheReadOnlyLockdownStillAppliesOnTopOfTheTable(t *testing.T) {
	s := NewServer(newStub())
	s.SetLockedFunc(func() bool { return true })
	ts := serveAs(t, s, elevatedAdmin)
	if code, _ := do(t, ts, http.MethodPost, "/jobs/create", map[string]interface{}{}); code != http.StatusForbidden {
		t.Errorf("an elevated administrator on a locked machine: POST /jobs/create = %d, want 403", code)
	}
	if code, _ := do(t, ts, http.MethodGet, "/status", nil); code != http.StatusOK {
		t.Errorf("GET /status while locked = %d, want 200", code)
	}
}

// Nothing may register a route except through Server.handle: that is the
// declaration. The test reads the package's own sources.
func TestNoRouteBypassesTheTable(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || f == "routes.go" {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "mux.HandleFunc(") || strings.Contains(string(b), "mux.Handle(") {
			t.Errorf("%s registers a route on the mux directly; use s.handle with its requirement (routes.go)", f)
		}
	}
}
