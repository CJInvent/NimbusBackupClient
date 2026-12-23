package main

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/net/http2"
)

// What a scheduled task sees of a backup: the exit code.

// fake is a minimal PBS stand-in on 127.0.0.1.
type fake struct {
	mu       sync.Mutex
	log      []string
	closed   map[string]bool
	failBlob bool
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log = append(f.log, r.Method+" "+r.URL.Path)
	switch {
	case r.URL.Path == "/previous":
		http.Error(w, "no previous backup", 400)
	case r.Method == "POST" && r.URL.Path == "/dynamic_index":
		io.WriteString(w, `{"data":1}`)
	case r.URL.Path == "/dynamic_close":
		// PBS removes the writer on close; closing it again is refused.
		if f.closed[string(body)] {
			http.Error(w, "dynamic writer '1' not registered", 400)
			return
		}
		f.closed[string(body)] = true
	case r.URL.Path == "/blob" && f.failBlob:
		http.Error(w, "no space left on device", 500)
	}
}

func startFake(t *testing.T, f *fake) (string, string) {
	ts := httptest.NewTLSServer(http.NotFoundHandler())
	cert := ts.TLS.Certificates[0]
	ts.Close()
	l, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				b := make([]byte, 1)
				h := ""
				for !strings.HasSuffix(h, "\r\n\r\n") {
					if _, err := c.Read(b); err != nil {
						return
					}
					h += string(b)
				}
				io.WriteString(c, "HTTP/1.1 101 Switching Protocols\r\n\r\n")
				(&http2.Server{}).ServeConn(c, &http2.ServeConnOpts{Handler: f})
			}(c)
		}
	}()
	s := sha256.Sum256(cert.Certificate[0])
	return "https://" + l.Addr().String(), hex.EncodeToString(s[:])
}

func runTool(t *testing.T, bin string, f *fake, stdin string, uid uint32, extra ...string) (int, string) {
	url, fp := startFake(t, f)
	args := append([]string{"-baseurl", url, "-certfingerprint", fp, "-authid", "a@pbs!t", "-secret", "x", "-datastore", "d", "-backup-id", "poc"}, extra...)
	cmd := exec.Command(bin, args...)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Dir = "/"
	if uid != 0 {
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uid, Gid: uid}}
	}
	timer := time.AfterFunc(30*time.Second, func() { cmd.Process.Kill() })
	defer timer.Stop()
	out, _ := cmd.CombinedOutput()
	return cmd.ProcessState.ExitCode(), string(out)
}

func TestTheExitCodeTellsWhatHappened(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("runs the tool as an unprivileged user, which needs root")
	}
	work, err := os.MkdirTemp("/tmp", "exitcodes")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(work) }()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.Chmod(work, 0o755))
	bin := filepath.Join(work, "cli")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	src, empty := filepath.Join(work, "src"), filepath.Join(work, "empty")
	must(os.Mkdir(src, 0o755))
	must(os.Mkdir(empty, 0o755))
	must(os.WriteFile(filepath.Join(src, "ok.txt"), []byte("ok"), 0o644))

	check := func(name string, f *fake, want int, wantCommit bool, wantText string, code int, out string) {
		t.Helper()
		f.mu.Lock()
		defer f.mu.Unlock()
		committed := false
		for _, l := range f.log {
			committed = committed || strings.HasSuffix(l, " /finish")
		}
		if code != want || committed != wantCommit || !strings.Contains(out, wantText) {
			t.Errorf("%s: exit %d (want %d), committed=%v (want %v)\n%s", name, code, want, committed, wantCommit, out)
		}
	}
	newFake := func() *fake { return &fake{closed: map[string]bool{}} }

	f := newFake()
	code, out := runTool(t, bin, f, "", 0, "-novss", "-backupdir", src)
	check("complete", f, 0, true, "", code, out)

	f = newFake()
	code, out = runTool(t, bin, f, strings.Repeat("database dump ", 1000), 0, "-backupstream", "dump.sql")
	check("stream", f, 0, true, "", code, out)

	f = newFake()
	f.failBlob = true
	code, out = runTool(t, bin, f, "", 0, "-novss", "-backupdir", src)
	check("manifest refused", f, exitFailed, false, "no space left", code, out)

	f = newFake()
	code, out = runTool(t, bin, f, "", 0, "-novss", "-backupdir", work+"/does-not-exist")
	check("source missing", f, exitFailed, false, "does-not-exist", code, out)

	f = newFake()
	code, out = runTool(t, bin, f, "", 0, "-novss", "-backupdir", empty)
	check("source empty", f, exitFailed, false, "no file was backed up", code, out)

	must(os.WriteFile(filepath.Join(src, "payroll.db"), []byte("important"), 0o000))
	f = newFake()
	code, out = runTool(t, bin, f, "", 65534, "-novss", "-backupdir", src)
	check("one unreadable file", f, exitPartial, true, "payroll.db", code, out)
}
