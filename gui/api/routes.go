package api

import (
	"log"
	"net/http"
	"path"
	"strings"
)

// The route table (docs/V4-LOCAL-API.md §4, phase P2).
//
// Every route the service serves is registered through Server.handle, which
// is also where its requirement is written down: there is no second place to
// forget. A path that was not registered this way is not served, and
// TestNoRouteBypassesTheTable fails if code registers one on the mux directly.
// The requirement is checked against the caller's Windows identity
// (caller.go) and nothing the request says about itself.

// Need is what a route asks of its caller.
type Need int

const (
	// NeedNone: the route does not serve this kind of request at all.
	NeedNone Need = iota
	// NeedUser: any interactive caller. The effect is still limited to what
	// that account may reach where the route says so (P3's scoped browse and
	// restore).
	NeedUser
	// NeedAdmin: the Administrators group present and enabled in the token,
	// which is true only in an elevated token (or a non-UAC administrator).
	NeedAdmin
)

// route is one declared path. Read applies to GET and HEAD, Write to every
// other method; a route with NeedNone for the kind of request it receives is
// refused with 405 before its handler runs.
type route struct {
	path   string
	prefix bool // a pattern ending in "/" matches everything beneath it
	read   Need
	write  Need
}

// handle registers pattern with its handler and its requirements.
func (s *Server) handle(pattern string, h http.HandlerFunc, read, write Need) {
	s.routes = append(s.routes, route{path: pattern, prefix: strings.HasSuffix(pattern, "/"), read: read, write: write})
	s.mux.HandleFunc(pattern, h)
}

// errNeedsAdmin is the refusal of an admin route to a caller whose token is
// not an elevated administrator's; the console words it by its code.
const errNeedsAdmin = "[NB-3020] this needs administrator permission: use Elevate permissions"

// cleanPath reports whether p is already in the form the mux would serve: no
// "//", "." or ".." segment.
func cleanPath(p string) bool {
	if p == "" || p[0] != '/' {
		return false
	}
	c := path.Clean(p)
	if strings.HasSuffix(p, "/") && c != "/" {
		c += "/"
	}
	return c == p
}

// lookup finds the declared route for a cleaned path: an exact match first,
// then the longest declared prefix, which is how the mux resolves it too.
func (s *Server) lookup(p string) (route, bool) {
	best, found := route{}, false
	for _, rt := range s.routes {
		if !rt.prefix && rt.path == p {
			return rt, true
		}
		if rt.prefix && strings.HasPrefix(p, rt.path) && (!found || len(rt.path) > len(best.path)) {
			best, found = rt, true
		}
	}
	return best, found
}

// routeMiddleware refuses a request the table does not allow its caller.
// It runs inside authMiddleware (a caller exists) and outside the read-only
// lockdown, whose allowlist is a second, narrower gate on top.
func (s *Server) routeMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A path that is not already clean is refused rather than cleaned:
		// the table is consulted on exactly the path the mux will serve.
		if !cleanPath(r.URL.Path) {
			s.writeError(w, "bad path", http.StatusBadRequest)
			return
		}
		rt, ok := s.lookup(r.URL.Path)
		if !ok {
			s.writeError(w, "not found", http.StatusNotFound)
			return
		}
		need := rt.write
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			need = rt.read
		}
		if need == NeedNone {
			s.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		c, ok := callerFrom(r.Context())
		if !ok {
			s.writeError(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if need == NeedAdmin && !c.Admin {
			log.Printf("[API] refused %s %s: needs an elevated administrator; %s (%s) elevated=%t admin=%t",
				r.Method, r.URL.Path, c.Account, c.UserSID, c.Elevated, c.Admin)
			s.writeError(w, errNeedsAdmin, http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
