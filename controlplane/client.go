package controlplane

import (
	"bytes"
	"context"
	"controlplane/telemetry"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// Client talks to NimbusControl. All calls are outbound HTTPS; the server
// never dials in (CGNAT/Starlink safe). Authentication after enrollment is
//
//	Authorization: Bearer <agent_id>.<secret>
//
// The secret is handed out exactly once at enrollment — persist it via the
// TPM-backed secret store, never plaintext on disk.
type Client struct {
	BaseURL string // e.g. https://nimbus.dpsol.com
	AgentID int64
	Secret  string

	// Optional SHA-256 pin of the control server's certificate (hex).
	// Empty = system trust store (the normal case behind HAProxy with a
	// real certificate).
	CertFingerprint string

	// UserAgent is sent on every request; defaults to "NimbusBackupClient".
	UserAgent string

	// httpOnce guards httpc's lazy construction below -- see http()'s own
	// comment for why this exists: RunReporter fires every phase/milestone
	// report on its own goroutine (client.go's post()/RunReporter.Event()),
	// so two calls to http() from a freshly-constructed Client with no
	// httpc yet WILL race on the plain "if nil, construct" check this used
	// to be, without this.
	httpOnce sync.Once
	httpc    *http.Client

	// inflight is the durable run-record store (inflight.go, F-75). nil in
	// tests and tools that do not need it: runs are then reported from
	// memory only, as before it existed.
	inflight *InflightRuns
}

// MaxBodyBytes mirrors the server's request cap; responses are read with
// the same bound so a MITM'd or broken server can't balloon agent memory.
const MaxBodyBytes = 256 << 10

// ErrCertPinMismatch reports that the server presented a certificate other
// than the pinned one. It is a PERMANENT condition — callers must not retry it.
var ErrCertPinMismatch = errors.New("controlplane: certificate fingerprint mismatch")

// http lazily builds the shared *http.Client, exactly once, safe for
// concurrent callers. FOUND BY THE RACE DETECTOR, not by inspection: every
// RunReporter call (Preparing/Running/Success/Event/...) fires its report
// on its own goroutine, so two of them landing close together on a
// freshly-constructed Client -- completely normal, e.g. Preparing()
// immediately followed by the first Event() -- used to race on a plain
// "if c.httpc != nil { return }" check with no synchronization at all.
func (c *Client) http() *http.Client {
	c.httpOnce.Do(func() {
		tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
		if c.CertFingerprint != "" {
			want := strings.ToLower(strings.ReplaceAll(c.CertFingerprint, ":", ""))
			// verifyPin enforces the SHA-256 leaf match. It is wired through
			// VerifyConnection (NOT VerifyPeerCertificate) because the latter is
			// skipped on resumed TLS sessions — VerifyConnection runs on every
			// handshake including resumptions, so a mismatched or substituted
			// certificate is always rejected even though the system trust store
			// is bypassed (the pin is the trust anchor). This also satisfies
			// gosec G123.
			verifyPin := func(cs tls.ConnectionState) error {
				if len(cs.PeerCertificates) == 0 {
					return ErrCertPinMismatch
				}
				got := sha256.Sum256(cs.PeerCertificates[0].Raw)
				if hex.EncodeToString(got[:]) != want {
					return ErrCertPinMismatch
				}
				return nil
			}
			tlsCfg = &tls.Config{
				MinVersion: tls.VersionTLS12,
				// #nosec G402 -- deliberate certificate pinning; verification is done by VerifyConnection, not the system trust store
				InsecureSkipVerify: true,
				VerifyConnection:   verifyPin,
			}
		}
		c.httpc = &http.Client{
			Timeout: 60 * time.Second,
			// The server never redirects a POST. Following one turns it into
			// a GET of another page, whose 200 reads as "received".
			CheckRedirect: func(_ *http.Request, via []*http.Request) error {
				if via[0].Method != http.MethodGet {
					return http.ErrUseLastResponse
				}
				if len(via) >= 10 {
					return errors.New("stopped after 10 redirects")
				}
				return nil
			},
			Transport: &http.Transport{TLSClientConfig: tlsCfg, ForceAttemptHTTP2: true},
		}
	})
	return c.httpc
}

// MaxLogoBytes bounds a fetched logo, as the server bounds an upload.
const MaxLogoBytes = 2 << 20

// FetchLogo downloads the MSP's logo from /branding/logo over the same pinned
// connection as every other call (the route is public, so no credentials are
// sent). The caller checks the bytes against the hash the check-in named.
func (c *Client) FetchLogo(ctx context.Context) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.BaseURL, "/")+"/branding/logo", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("controlplane: logo: HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, MaxLogoBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxLogoBytes {
		return nil, errors.New("controlplane: logo larger than 2 MiB")
	}
	return b, nil
}

// Enroll redeems a one-time token for an identity. On success the caller
// MUST persist resp.AgentID + resp.Secret via the secure store before
// making any other call.
func (c *Client) Enroll(req EnrollRequest) (*EnrollResponse, error) {
	var resp EnrollResponse
	if err := c.post("/api/agent/v1/enroll", req, &resp, false); err != nil {
		return nil, err
	}
	if resp.AgentID <= 0 || resp.Secret == "" {
		return nil, fmt.Errorf("controlplane: malformed enroll response")
	}
	return &resp, nil
}

// Checkin is the heartbeat: reports inventory, drains the command queue,
// and returns the current interval + policy. Call every CheckinSeconds.
func (c *Client) Checkin(req CheckinRequest) (*CheckinResponse, error) {
	var resp CheckinResponse
	if err := c.post("/api/agent/v1/checkin", req, &resp, true); err != nil {
		return nil, err
	}
	return &resp, nil
}

// FetchBackupKey retrieves this agent's backup key material.
//
// CALL ONLY ON A MISMATCH. The server rate limits this to 3/hour per agent, and
// that limit is a design statement rather than a throttle: an agent that fetches
// more often is failing to persist what it was given, and the limit makes that
// visible instead of letting it hide inside normal traffic.
//
// A 404 means no key is assigned — distinct from an error, and distinct again
// from an empty body, which is why the server never returns one.
//
// The request carries the mode and the run this fetch is for. Sending an empty
// body would still return the key — the server defaults mode to durable and
// accepts a missing run_uuid — but a fetch with no run behind it is exactly the
// shape a stolen agent token produces, so an honest agent names its run.
func (c *Client) FetchBackupKey(req BackupKeyRequest) (*BackupKeyMaterial, error) {
	if req.Mode == "" {
		req.Mode = KeyModeDurable
	}
	var out BackupKeyMaterial
	if err := c.post("/api/agent/v1/backup-key", req, &out, true); err != nil {
		// A 409 here is not a transient conflict: it is this server saying it
		// has no public key to seal to, which no amount of retrying reaches.
		// The caller registers one and asks again.
		return nil, asKeyRequired(err)
	}
	return &out, nil
}

// ReportKeyStatus tells the server what this machine found in its own key
// storage, and learns whether that matches what was assigned.
//
// The server cannot recompute any of this — whether DPAPI unsealed, whether a
// TPM was present, whether the stored key round-tripped are facts only this
// machine has. What it can do, and does, is compare the key_id.
func (c *Client) ReportKeyStatus(rep KeyStatusReport) (*KeyStatusResponse, error) {
	var out KeyStatusResponse
	if err := c.post("/api/agent/v1/key-status", rep, &out, true); err != nil {
		return nil, err
	}
	return &out, nil
}

// ReportRun posts a phase change. Safe to retry: the server upserts by
// RunUUID and its state machine is forward-only.
func (c *Client) ReportRun(r RunReport) error {
	// Measurements never decide whether the result arrives: a report the
	// server would refuse for its size goes without them.
	if r.Telemetry != nil {
		if b, err := json.Marshal(r); err == nil && len(b) > maxRunReportBytes {
			logf(LogWarn, "run %s: the report is %d bytes with its telemetry, over what the server accepts; sent without it", r.RunUUID, len(b))
			r.Telemetry = nil
		}
	}
	var ack struct {
		OK      bool   `json:"ok"`
		RunUUID string `json:"run_uuid"`
	}
	if err := c.post("/api/agent/v1/runs", r, &ack, true); err != nil {
		return err
	}
	// Anything in front of the server can answer 200: a maintenance page, a
	// web filter, a sign-in page. Only the server names the run back.
	if !ack.OK || !strings.EqualFold(ack.RunUUID, r.RunUUID) {
		return errNotAcknowledged
	}
	return nil
}

// maxRunReportBytes leaves room under the server's 256 KiB request limit.
const maxRunReportBytes = 200 << 10

// errNotAcknowledged: the answer to a run report did not come from the control
// server, so the report is kept.
var errNotAcknowledged = errors.New("controlplane: the answer to the run report is not the control server's")

// PostRunEvent appends one granular milestone line to a run's checkpoint
// timeline (POST /api/agent/v1/runs/{uuid}/events) -- detail ReportRun's
// coarse phase transitions cannot carry (a specific partition finishing,
// a VSS sub-step). Additive alongside the server's own coarse mapping,
// never a replacement for it.
func (c *Client) PostRunEvent(runUUID string, ev RunEvent) error {
	return c.post("/api/agent/v1/runs/"+runUUID+"/events", ev, nil, true)
}

// ProgressResult is the server's answer to a progress sample.
type ProgressResult struct {
	Applied         bool `json:"applied"`
	ProgressSeconds int  `json:"progress_seconds,omitempty"`
}

// PostRunProgress sends one live sample (POST /api/agent/v1/runs/{uuid}/
// progress). ONE attempt, bounded by ProgressTimeout: a late sample is worth
// nothing, and the backup must never wait on it.
func (c *Client) PostRunProgress(runUUID string, p *telemetry.Progress) (ProgressResult, error) {
	var out ProgressResult
	if p == nil {
		return out, nil
	}
	body, err := json.Marshal(p)
	if err != nil {
		return out, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), ProgressTimeout)
	defer cancel()
	err = c.onceCtx(ctx, "/api/agent/v1/runs/"+runUUID+"/progress", body, &out, true)
	return out, err
}

// PostCommandResult completes a command (idempotence contract: only 'sent'
// commands accept a result; anything else is a 404 we treat as done).
func (c *Client) PostCommandResult(id int64, res CommandResult) error {
	err := c.post(fmt.Sprintf("/api/agent/v1/commands/%d/result", id), res, nil, true)
	if he := (*httpError)(nil); asHTTPError(err, &he) && he.status == 404 {
		return nil // already resulted / expired — not an error for the caller
	}
	return err
}

// ---------------------------------------------------------------- plumbing

type httpError struct {
	status int
	msg    string
	// code is the server's machine-readable discriminator, empty when it sent
	// none. It exists because a status is a CLASS of failure, not a failure:
	// /pbs-credential answers 409 both for "you have not registered a key"
	// and for "this server provisions nothing for you", and those demand
	// opposite responses -- register and retry, versus keep what you have and
	// wait. Matching on the English sentence instead would make a typo fix on
	// the server a fleet-wide behavior change.
	code string
	// ours: the body was the server's own {"error": ...}, not somebody
	// else's page.
	ours bool
}

func (e *httpError) Error() string { return fmt.Sprintf("controlplane: HTTP %d: %s", e.status, e.msg) }

func asHTTPError(err error, out **httpError) bool {
	he, ok := err.(*httpError)
	if ok {
		*out = he
	}
	return ok
}

// postDelays is post's retry ladder. A variable only so tests of what
// happens AFTER the retries give up do not each wait 40 seconds; guarded,
// because reporters from other tests may still be posting when one swaps it.
var (
	postDelaysMu sync.RWMutex
	postDelays   = []time.Duration{0, 2 * time.Second, 8 * time.Second, 30 * time.Second}
)

func retryLadder() []time.Duration {
	postDelaysMu.RLock()
	defer postDelaysMu.RUnlock()
	return postDelays
}

// post sends JSON with retry. Backoff ladder: 2s, 8s, 30s (+ jitter) on
// 429/5xx/transport errors — per the contract, never tight-loop. 4xx other
// than 429 is returned immediately (retrying a rejected payload is noise).
func (c *Client) post(path string, in, out interface{}, authed bool) error {
	body, err := json.Marshal(in)
	if err != nil {
		return fmt.Errorf("controlplane: encode: %w", err)
	}

	var last error
	for attempt, base := range retryLadder() {
		if base > 0 {
			time.Sleep(base + jitter(base/2))
		}
		last = c.once(path, body, out, authed)
		if last == nil {
			return nil
		}
		var he *httpError
		if asHTTPError(last, &he) && he.status != 429 && he.status < 500 {
			return last // non-retryable
		}
		// A pin mismatch is permanent, not transient: the certificate on the
		// other end will not become the pinned one by waiting. Retrying it
		// burned ~40s per call, and under an active MITM meant hammering the
		// impostor on every cycle while delaying the error the operator needs
		// to see.
		if errors.Is(last, ErrCertPinMismatch) {
			return last
		}
		_ = attempt
	}
	return last
}

// Leave tells the server this machine is leaving it (POST
// /api/agent/v1/leave, V4-BETA-FIXES §1.3). ONE attempt, bounded by timeout:
// it runs on the operator's save path, and a machine that cannot reach the
// server must still be able to leave -- the caller logs a WARN and goes.
func (c *Client) Leave(timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return c.onceCtx(ctx, "/api/agent/v1/leave", []byte("{}"), nil, true)
}

func (c *Client) once(path string, body []byte, out interface{}, authed bool) error {
	return c.onceCtx(context.Background(), path, body, out, authed)
}

func (c *Client) onceCtx(ctx context.Context, path string, body []byte, out interface{}, authed bool) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	ua := c.UserAgent
	if ua == "" {
		ua = "NimbusBackupClient"
	}
	req.Header.Set("User-Agent", ua)
	if authed {
		if c.AgentID <= 0 || c.Secret == "" {
			return fmt.Errorf("controlplane: not enrolled")
		}
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %d.%s", c.AgentID, c.Secret))
	}

	resp, err := c.http().Do(req)
	if err != nil {
		return fmt.Errorf("controlplane: transport: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxBodyBytes))
	if err != nil {
		return fmt.Errorf("controlplane: read: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Server error bodies are {"error": "..."} — surface the message.
		var e struct {
			Error string `json:"error"`
			Code  string `json:"code"`
		}
		_ = json.Unmarshal(data, &e)
		ours := e.Error != ""
		if !ours {
			e.Error = http.StatusText(resp.StatusCode)
		}
		return &httpError{status: resp.StatusCode, msg: e.Error, code: e.Code, ours: ours}
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("controlplane: decode: %w", err)
		}
	}
	return nil
}

// jitter returns a uniform random duration in [0, max) from crypto/rand —
// no math/rand seeding concerns, and the amounts are tiny.
func jitter(max time.Duration) time.Duration {
	if max <= 0 {
		return 0
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return max / 2
	}
	return time.Duration(n.Int64())
}

// NewRunUUID returns a RFC 4122 v4 UUID for RunReport.RunUUID.
func NewRunUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand failing is a broken platform; timestamp fallback keeps
		// uniqueness good enough to not lose a run report.
		now := time.Now().UnixNano()
		for i := 0; i < 8; i++ {
			b[i] = byte(now >> (8 * i))
		}
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// PostCommandArtifact streams a file to the control server as the binary
// artifact of a completed command: a run's log excerpt (fetch_run_log), the
// only artifact the server accepts now that it reads backups itself. Separate
// from PostCommandResult because command results are small JSON by contract
// (the server enforces a small body cap on them); artifacts are bulk data
// with their own, larger cap and disk-backed handling server-side.
func (c *Client) PostCommandArtifact(id int64, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open artifact: %w", err)
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return err
	}

	if c.AgentID <= 0 || c.Secret == "" {
		return fmt.Errorf("controlplane: not enrolled")
	}
	req, err := http.NewRequest(http.MethodPost,
		strings.TrimRight(c.BaseURL, "/")+fmt.Sprintf("/api/agent/v1/commands/%d/artifact", id), f)
	if err != nil {
		return err
	}
	req.ContentLength = st.Size()
	req.Header.Set("Content-Type", "application/zip")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %d.%s", c.AgentID, c.Secret))

	resp, err := c.http().Do(req)
	if err != nil {
		return fmt.Errorf("upload artifact: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("artifact upload rejected: HTTP %d: %s", resp.StatusCode, string(body))
	}
	return nil
}
