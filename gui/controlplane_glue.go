package main

// controlplane_glue.go — wires the NimbusControl agent (controlplane pkg)
// into the client. One file owns ALL glue so the integration surface is
// auditable in one read:
//
//   * enrollment + secret persistence (via the existing DEK/TPM store)
//   * the check-in loop (inventory from scheduled jobs, command dispatch)
//   * hierarchical policy application (fail CLOSED before first check-in)
//   * per-run phase/result reporting hooks for BackupOptions
//
// Everything is a no-op when Config.ControlServerURL is empty — standalone
// installs keep working exactly as before.

import (
	"controlplane"
	"errors"
	"fmt"
	"net/url"
	"os"
	"pbscommon"
	"runtime"
	"strings"
	"sync"
	"time"

	"nimbusbackup/gui/api"
)

var (
	cpMu     sync.Mutex // guards cpAgent/cpClient/cpStop lifecycle
	cpStop   chan struct{}
	cpAgent  *controlplane.Agent
	cpClient *controlplane.Client

	// Last-logged values for the level-triggered check-in callbacks, so they
	// log a CHANGE rather than a heartbeat. See OnPolicy / OnPBSPollSchedule.
	//
	// Their own mutex, not cpMu: the callbacks fire on the check-in goroutine
	// while StartControlPlane holds cpMu to reset them, so sharing cpMu would
	// mean a callback blocking on a lifecycle operation, and sharing nothing
	// would be a data race the detector is right to flag.
	cpLogMu                sync.Mutex
	lastPolicyLogged       *bool
	lastPollLogged         bool
	lastPollIntervalLogged int
	lastPollOffsetLogged   int
	// The scheduled PBS connectivity result last logged ("" = none since
	// start): one line per CHANGE, the first result after start included
	// (ledger F-27).
	lastPBSReachLogged string

	// Reporter hand-off between the code that KNOWS the job name
	// (executeJob) and the code that builds BackupOptions.
	// Keyed by BackupID; jobs without a fixed BackupID fall back to the
	// single pending slot — see the honest caveat in takeRunReporter.
)

// StartControlPlane enrolls (first run) and starts the check-in loop.
// Call once from service startup after config load. Returns silently when
// no control server is configured.
func (a *App) StartControlPlane() {
	cpMu.Lock()
	defer cpMu.Unlock()
	cfg := a.config
	if cfg.ControlServerURL == "" {
		writeInfoLog("[controlplane] not configured; running standalone")
		return
	}

	// Restore the last known managed job set before the loop starts, so a
	// portal run_backup naming a managed job works during the window before
	// the first check-in completes — and so an agent that cannot reach the
	// server at all still knows what it was last told to run.
	//
	// Loaded HERE, where the agent starts, rather than at service start:
	// the agent also restarts (SaveControlPlaneFromMap ->
	// RestartControlPlane), and the cache is only meaningful where the
	// agent that fills it lives.
	loadManagedJobs()
	// The data path mode the server last stated, before the first check-in
	// can restate it: a restart must not briefly behave as direct.
	initDatapathMode(cfg)

	cpClient = &controlplane.Client{
		BaseURL:         cfg.ControlServerURL,
		CertFingerprint: cfg.ControlCertFP,
		AgentID:         cfg.ControlAgentID,
		Secret:          decryptSecret(cfg.ControlSecret),
		UserAgent:       "NimbusBackupClient/" + appVersion,
	}

	// ---- one-time enrollment ------------------------------------------
	if cpClient.AgentID == 0 {
		if cfg.ControlEnrollToken == "" {
			writeInfoLog("[controlplane] no identity and no enrollment token; staying standalone")
			return
		}
		hostname, _ := os.Hostname()
		resp, err := cpClient.Enroll(controlplane.EnrollRequest{
			Token:        cfg.ControlEnrollToken,
			Hostname:     hostname,
			OSInfo:       runtime.GOOS + "/" + runtime.GOARCH,
			AgentVersion: appVersion,
		})
		if err != nil {
			writeWarnLog(fmt.Sprintf("[controlplane] enrollment failed (will retry next start): %v", err))
			return
		}
		cpClient.AgentID, cpClient.Secret = resp.AgentID, resp.Secret
		// Persist: secret sealed by the DEK/TPM store; one-time token wiped.
		a.config.ControlAgentID = resp.AgentID
		a.config.ControlSecret = encryptSecret(resp.Secret)
		a.config.ControlEnrollToken = ""
		if err := a.config.Save(); err != nil {
			writeWarnLog(fmt.Sprintf("[controlplane] WARNING: enrolled but config save failed: %v", err))
		}
		writeInfoLog(fmt.Sprintf("[controlplane] enrolled as agent %d", resp.AgentID))

		// Registering the machine's public key is part of enrolling, not a
		// later step: every secret endpoint refuses until one exists, so an
		// agent that stops here can check in forever and never receive a PBS
		// credential or a backup key. Failure is not fatal to enrollment --
		// the machine is enrolled either way, and the secret paths register
		// on demand -- but it is the first thing to know about.
		if err := ensureAgentKeyRegistered(cpClient); err != nil {
			writeWarnLog(fmt.Sprintf("[controlplane] WARNING: %v — secrets cannot be delivered to this machine until it registers a key", err))
		}
	}

	// Durable run records (F-75): open the store, then deliver whatever a
	// restart or an outage left pending -- a terminal report that never
	// landed, or a run this process never saw finish (closed as
	// interrupted). In the background: the server may be unreachable.
	if dir, err := getConfigDir(); err == nil {
		cpClient.SetInflight(controlplane.OpenInflightRuns(controlplane.InflightPath(dir)))
		go cpClient.DeliverPendingRuns()
	} else {
		writeWarnLog(fmt.Sprintf("[controlplane] run records unavailable (%v): a run interrupted by a restart will stay running on the server", err))
	}

	// The install a previous service started (self-update, §7.2 step 5).
	if finishSelfUpdateAtStart != nil {
		finishSelfUpdateAtStart(cpClient)
	}

	resetCheckinLogState()
	// The control-plane package's lines keep their severity (WARN/ERROR are
	// what reach the server), and the service opens its persistent queue of
	// those lines before the first check-in can ask for them.
	controlplane.SetLogger(controlplaneLog)
	enableLogQueue()
	cpAgent = &controlplane.Agent{
		Client:            cpClient,
		AgentVersion:      appVersion,
		BuildInventory:    a.cpBuildInventory,
		HandleCommand:     a.cpHandleCommand,
		OnManagedJobs:     applyManagedJobsFromCheckin,
		OnStorageApproval: a.applyStorageApproval,
		OnBackupKey:       applyBackupKeyFromCheckin,
		OnDatapath:        a.applyDatapathFromCheckin,
		OnPBSTarget:       a.applyPBSTargetFromCheckin,
		OnOrgSuspended:    applyOrgSuspended,
		OnBranding:        applyBranding,
		OnUpdate:          applyUpdateFromCheckin,
		HeldPBSCredential: a.heldPBSCredentialReport,
		// V4-RUN-AUDIT §4: queued WARN/ERROR lines ride the check-in, the
		// server's ack trims the queue, and the server's per-machine debug
		// deadline sets this process's level. No queue (a test, or a
		// process that never enabled one) means no batch.
		PendingLogs: func() *controlplane.LogBatch {
			if q := currentLogQueue(); q != nil {
				return q.Pending()
			}
			return nil
		},
		OnLogAck: func(seq int64) {
			if q := currentLogQueue(); q != nil {
				q.Ack(seq)
			}
		},
		OnDebugUntil: setServerDebugUntil,
		// BOTH OF THESE LOG ON CHANGE ONLY.
		//
		// They are level-triggered callbacks: the server sends policy and the
		// poll schedule on EVERY check-in so a retune propagates within one
		// cycle, which is the right wire design and means these fire every two
		// minutes whether or not anything moved. Logging each one wrote about
		// 1,400 identical lines a day between them, and the cost is not disk
		// -- it is that the service log stops being readable, so the line that
		// does matter scrolls past in a wall of lines that never change.
		//
		// The codebase already had this idiom and it simply had not been
		// applied here; see CredentialStorage on the server, which writes only
		// on change so that its timestamp means "when it changed" rather than
		// "when we last looked".
		//
		// A change is still logged at once, and the FIRST value after a
		// restart always logs because the remembered value starts unset --
		// which is what keeps "what is this agent configured with" answerable
		// from the log after any restart.
		OnPolicy: func(p controlplane.Policy) {
			if policyLogChanged(p.FileRestore) {
				writeInfoLog(fmt.Sprintf("[controlplane] policy applied: file_restore=%v", p.FileRestore))
			}
		},
		OnPBSPollSchedule: func(intervalSeconds, offsetSeconds int) {
			updatePBSPollSchedule(intervalSeconds, offsetSeconds)
			if pollScheduleLogChanged(intervalSeconds, offsetSeconds) {
				writeInfoLog(fmt.Sprintf("[controlplane] PBS poll schedule: interval=%ds offset=%ds", intervalSeconds, offsetSeconds))
			}
		},
	}
	cpStop = make(chan struct{})
	go cpAgent.Run(cpStop)
	a.startPBSPoller()
}

// policyLogChanged reports whether the applied policy differs from the last
// one logged, recording the new value. Separated from the callback so the
// change test is unit-testable without a running check-in loop.
func policyLogChanged(fileRestore bool) bool {
	cpLogMu.Lock()
	defer cpLogMu.Unlock()
	if lastPolicyLogged != nil && *lastPolicyLogged == fileRestore {
		return false
	}
	v := fileRestore
	lastPolicyLogged = &v
	return true
}

// pollScheduleLogChanged is the same test for the PBS poll schedule. Zero is
// not used as "unset": an interval of 0 is a real value the server can send,
// so the first call after a reset always reports a change via the sentinel
// below rather than by comparing against a zero value.
func pollScheduleLogChanged(intervalSeconds, offsetSeconds int) bool {
	cpLogMu.Lock()
	defer cpLogMu.Unlock()
	if lastPollLogged && lastPollIntervalLogged == intervalSeconds && lastPollOffsetLogged == offsetSeconds {
		return false
	}
	lastPollLogged = true
	lastPollIntervalLogged, lastPollOffsetLogged = intervalSeconds, offsetSeconds
	return true
}

// pbsReachLogChanged is the same test for the scheduled PBS connectivity
// result: true for the first result after a (re)start and whenever it
// differs from the last one logged.
func pbsReachLogChanged(label string) bool {
	cpLogMu.Lock()
	defer cpLogMu.Unlock()
	if lastPBSReachLogged == label {
		return false
	}
	lastPBSReachLogged = label
	return true
}

// resetCheckinLogState makes the next check-in log its values again. Called
// when the control plane starts or restarts, so "what is this agent
// configured with" stays answerable from the log after a restart or a
// config change rather than only from the run that first set it.
func resetCheckinLogState() {
	cpLogMu.Lock()
	defer cpLogMu.Unlock()
	lastPolicyLogged = nil
	lastPollLogged = false
	lastPollIntervalLogged, lastPollOffsetLogged = 0, 0
	lastPBSReachLogged = ""
	// A restarted or re-pointed control plane reports its key status afresh.
	adReport.Lock()
	adReport.sent, adReport.sig = false, ""
	adReport.Unlock()
}

// StopControlPlane halts the check-in loop (config change / shutdown).
func (a *App) StopControlPlane() {
	cpMu.Lock()
	defer cpMu.Unlock()
	if cpStop != nil {
		close(cpStop)
		cpStop = nil
	}
	cpAgent, cpClient = nil, nil
	a.stopPBSPoller()
}

// RestartControlPlane applies a changed control-server config live.
func (a *App) RestartControlPlane() {
	a.StopControlPlane()
	a.StartControlPlane()
	// Prompt an immediate first contact so the GUI status card reflects the
	// new server within seconds instead of one full interval.
	cpMu.Lock()
	ag := cpAgent
	cpMu.Unlock()
	if ag != nil {
		go ag.CheckinNow()
	}
}

// ControlPlaneStatusMap is the display snapshot for the GUI/local API.
// Never includes the secret or enrollment token.
func (a *App) ControlPlaneStatusMap() map[string]interface{} {
	cfg := a.config
	out := map[string]interface{}{
		"storage_identity": a.StorageIdentityStatusMap(),
		"configured":       cfg != nil && cfg.ControlServerURL != "",
		"server_host": func() string {
			if cfg == nil || cfg.ControlServerURL == "" {
				return ""
			}
			if u, err := url.Parse(cfg.ControlServerURL); err == nil && u.Host != "" {
				return u.Host
			}
			return cfg.ControlServerURL
		}(),
		"enrolled":             cfg != nil && cfg.ControlAgentID > 0,
		"agent_id":             int64(0),
		"connected":            false,
		"pending_enroll_token": cfg != nil && cfg.ControlEnrollToken != "",
		// F-22: shown on the status card; the service owns the flag.
		"org_suspended": orgSuspended.Load(),
		// Data path mode (docs/V4-DATAPATH-PROXY.md §13.1): the GUI hides
		// every PBS setting while it is true; the service refuses them.
		"datapath_proxy": datapathProxy(),
	}
	// Release line and self-update (V4-CLIENT-RELEASES §1.4, §7.2).
	for k, v := range selfUpdateStatus() {
		out[k] = v
	}
	if cfg != nil {
		out["agent_id"] = cfg.ControlAgentID
	}
	cpMu.Lock()
	ag := cpAgent
	cpMu.Unlock()
	if ag != nil {
		st := ag.Status()
		// policy_known says an agent exists in THIS process and has a
		// policy to report. The GUI gates on it: without it, an absent
		// policy is indistinguishable from a permissive one, which is how
		// the front end came to ignore org file-restore policy entirely.
		out["policy_known"] = true
		out["connected"] = st.Connected
		out["last_error"] = st.LastError
		out["checkin_seconds"] = st.CheckinPeriod
		out["policy_file_restore"] = st.Policy.FileRestore
		out["restrict_unmanaged_backups"] = st.Policy.RestrictUnmanagedBackups
		out["gui_read_only"] = st.Policy.GUIReadOnly
		// Distinguish "the org grants this" from "the org denies it but the
		// control server is unreachable and an admin set the local override".
		// The UI must never present the second as if it were the first.
		if bg := BreakGlassInEffect(); bg {
			out["break_glass_file_restore"] = true
			out["policy_file_restore"] = true
		}
		if !st.LastSuccess.IsZero() {
			out["last_checkin"] = st.LastSuccess.UTC().Format(time.RFC3339)
		}
		if !st.LastAttempt.IsZero() {
			out["last_attempt"] = st.LastAttempt.UTC().Format(time.RFC3339)
		}
	}
	// Who manages this machine (V4-GUI-AUDIT 2, 4.12). Only while a control
	// server is configured: standalone is the neutral name with no contact,
	// whatever a former server once said.
	if cfg != nil && cfg.ControlServerURL != "" {
		if b := brandStatusMap(); b != nil {
			out["branding"] = b
			out["organization_name"] = b["organization_name"]
		}
	}
	if checkedAt := cachedPBSCheckedAt(); !checkedAt.IsZero() {
		out["pbs_last_checked_at"] = checkedAt.UTC().Format(time.RFC3339)
	}
	if reachable := cachedPBSReachable(); reachable != nil {
		out["pbs_reachable"] = *reachable
	}
	return out
}

// SaveControlPlaneFromMap applies control-server settings (service-side
// write path, mirroring SaveConfigFromMap conventions: empty strings keep
// stored values; url cleared = disable + forget identity).
func (a *App) SaveControlPlaneFromMap(m map[string]interface{}) error {
	str := func(k string) (string, bool) {
		v, ok := m[k]
		if !ok {
			return "", false
		}
		sv, _ := v.(string)
		return strings.TrimSpace(sv), true
	}
	if u, ok := str("control_server_url"); ok {
		if u != "" {
			parsed, err := url.Parse(u)
			if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
				return errors.New("control server url must be https://host[:port]")
			}
		}
		if u == "" || u != a.config.ControlServerURL {
			// New/removed server: previous identity is meaningless there.
			// Tell the server we are leaving FIRST, while we still hold the
			// identity to say it with (V4-BETA-FIXES §1.3 part 2).
			a.leaveControlServer()
			a.config.ControlAgentID = 0
			a.config.ControlSecret = ""
		}
		a.config.ControlServerURL = u
	}
	if tok, ok := str("control_enroll_token"); ok && tok != "" {
		a.config.ControlEnrollToken = tok
	}
	if fp, ok := str("control_cert_fp"); ok {
		a.config.ControlCertFP = fp
	}
	if err := a.config.Save(); err != nil {
		return err
	}
	a.RestartControlPlane()
	return nil
}

// leaveTimeout bounds the one attempt to tell the server this machine is
// leaving; the operator is waiting on the save.
const leaveTimeout = 10 * time.Second

// leaveControlServer tells the current control server that this machine is
// leaving it, so the server retires the agent and revokes its PBS token
// instead of keeping an active twin with a live credential (ledger F-45).
//
// BEST-EFFORT. One attempt, ten seconds. A machine that cannot reach the
// server still leaves: the failure is a WARN, and the server's "possibly the
// same machine" notice covers what remains when it re-enrolls.
func (a *App) leaveControlServer() {
	cfg := a.config
	if cfg == nil || cfg.ControlServerURL == "" || cfg.ControlAgentID <= 0 {
		return
	}
	c := &controlplane.Client{
		BaseURL:         cfg.ControlServerURL,
		CertFingerprint: cfg.ControlCertFP,
		AgentID:         cfg.ControlAgentID,
		Secret:          decryptSecret(cfg.ControlSecret),
		UserAgent:       "NimbusBackupClient/" + appVersion,
	}
	if err := c.Leave(leaveTimeout); err != nil {
		writeWarnLog(fmt.Sprintf("[controlplane] could not tell the control server that this machine (agent %d) is leaving; leaving anyway: %v",
			cfg.ControlAgentID, err))
		return
	}
	writeInfoLog(fmt.Sprintf("[controlplane] told the control server this machine (agent %d) is leaving", cfg.ControlAgentID))
}

// cpBuildInventory reports every scheduled job so the server can maintain
// missed-backup expectations. Scheduling is daily-at-HH:MM, so the
// expectation interval is 24 h per enabled job.
func (a *App) cpBuildInventory() controlplane.Inventory {
	// Report an active break-glass override on every check-in. This is the
	// only way the MSP ever learns it happened: the override is admissible
	// precisely BECAUSE the server was unreachable, so the agent cannot tell
	// anyone at the time. The first reachable check-in is the first chance.
	storage := a.refreshStorageIdentity()
	storage.Bindings = nil
	inv := controlplane.Inventory{
		StorageIdentity:       &storage,
		Jobs:                  []controlplane.InventoryJob{},
		BreakGlassFileRestore: BreakGlassInEffect(),
		// Cached result from the independent PBS poller (controlplane_pbspoll.go),
		// NOT a live call — see that file's top comment for why check-in
		// stopped triggering a fresh PBS network round-trip every ~120s.
		PBSReachable: cachedPBSReachable(),
		// Where this machine is on its own network. Cheap (a syscall, no
		// I/O), and it is read on every check-in rather than cached: an
		// address that changed is the entire signal, and a cache would
		// report the old one for as long as the process lives.
		Interfaces: controlplane.LocalInterfaces(),
		// What actually protects this machine's stored secrets. Read from
		// the same cached DEK the rest of the agent uses, so it costs a
		// map lookup after the first call and cannot disagree with the
		// protector the secrets are really under.
		CredentialStorage: credentialStorageLevel(),
		// This machine's disks, so the portal can OFFER image targets
		// instead of asking for typed drive letters. Cached on a slow
		// clock (disk_inventory.go) -- enumeration touches every disk and
		// the answer changes with the hardware, not with the cycle.
		Disks: cpDisks(),
	}
	inv.SecurityWarnings = a.GetSecurityWarnings()
	jobs, err := a.GetScheduledJobs()
	if err != nil {
		return inv
	}
	for _, j := range jobs {
		if !j.Enabled {
			continue
		}
		inv.Jobs = append(inv.Jobs, controlplane.InventoryJob{
			Name:            j.Name,
			Schedule:        jobScheduleExpr(j),
			IntervalSeconds: jobIntervalSeconds(j, time.Now()),
			// The portal's Back up now on this job gets its directories'
			// backup-ids from here (data path mode).
			Sources: directorySources(j.BackupType, j.BackupDirs),
		})
	}
	return inv
}

// cpCheckPBSReachability answers the server dashboard's PBS status
// column/indicator: does this agent's own configured PBS server currently
// answer for it. nil (not Ptr(false)) when there is nothing meaningful to
// check yet -- a fresh install with no PBS configured at all -- so the
// server correctly shows "unknown" rather than a false "unreachable" for a
// machine that was never told where to back up in the first place. Uses
// the SAME Validate() bar the backup path itself already gates on
// (BaseURL/AuthID/Secret/... all present), not a looser one invented just
// for this check.
//
// Synchronous and bounded (CheckConnectivity's own 5s timeout): check-in
// already makes sequential blocking calls, and 5s is a small, bounded
// addition to a cycle that happens every ~120s -- not worth the added
// complexity of an async design for a result that check-in needs to
// include in this SAME payload anyway.
func cpCheckPBSReachability(cfg *Config) *bool {
	pbsCfg := cfg.EffectivePBS()
	if err := pbsCfg.Validate(); err != nil {
		return nil
	}
	client := &pbscommon.PBSClient{
		BaseURL: pbsCfg.BaseURL, AuthID: pbsCfg.AuthID, Secret: pbsCfg.Secret,
		Datastore: pbsCfg.Datastore, Namespace: pbsCfg.Namespace,
		CertFingerPrint: pbsCfg.CertFingerprint,
	}
	reachable, err := client.CheckConnectivity()
	if err != nil {
		// A problem with the check itself (couldn't build the request) --
		// not a real connectivity answer either way. Leave it unknown
		// rather than report a possibly-wrong true/false.
		writeErrorLog(fmt.Sprintf("[controlplane] PBS connectivity check failed to run: %v", err))
		return nil
	}
	return &reachable
}

// cpErr is the shape a failed command reports back to the portal.
//
// Untagged: the run-log and folder-picker handlers are compiled into both
// builds and use it, and one helper with two tagged copies is a worse answer
// than one helper.
func cpErr(msg string) controlplane.CommandResult {
	return controlplane.CommandResult{OK: false, Result: map[string]interface{}{"error": msg}}
}

// cpHandleCommand executes server commands. Idempotence: run_backup rides
// on the runningJobs de-dup in executeJob, so a re-delivered
// command while the job runs is a clean no-op.
func (a *App) cpHandleCommand(cmd controlplane.Command) controlplane.CommandResult {
	// No image_* commands: the server reads a backup itself and never asks a
	// machine to (NimbusControl docs/V4-BROWSE.md §14,
	// docs/V4-CLIENT-CHANGES-FOR-SERVER-BROWSE.md §1). One from an old server
	// falls through to "unsupported command" below.
	//
	// Portal-delegated LIVE filesystem browsing (list_dir) for the directory
	// job's target picker — see controlplane_fsbrowse.go.
	if res, handled := a.cpHandleFSBrowseCommand(cmd); handled {
		return res
	}
	// Portal-requested run log fetch — see controlplane_runlog.go.
	if res, handled := a.cpHandleRunLogCommand(cmd); handled {
		return res
	}
	switch cmd.Command {
	case "run_backup":
		name, _ := cmd.Payload["job"].(string)
		requestID, _ := cmd.Payload["request_id"].(string)
		// The server's own dispatch says so (docs/V4-DATAPATH-PROXY.md
		// §11.3): a scheduled run it sent, not the portal's button.
		trigger := api.TriggerPortal
		if t, _ := cmd.Payload["trigger"].(string); t == string(api.TriggerSchedule) {
			trigger = api.TriggerSchedule
		}
		// Data path mode: the grant this run is authorized with, held for
		// the run that answers this request.
		stashRunGrant(requestID, grantFromPayload(cmd.Payload))
		jobs, err := a.GetScheduledJobs()
		if err != nil {
			return controlplane.CommandResult{OK: false, Result: map[string]interface{}{"error": err.Error()}}
		}

		// Managed jobs are searched FIRST and by the server's own name.
		// The server is asking for a job it defined; finding a local job
		// that happens to share the name and running that instead would be
		// the wrong backup, taken with the wrong paths, reported against
		// the org's job.
		for _, m := range currentManagedJobs() {
			sj := managedToScheduledJob(m)
			if m.Name == name || sj.ID == name || fmt.Sprintf("%d", m.ID) == name {
				go a.executeJob(sj, requestID, trigger)
				return controlplane.CommandResult{OK: true, Result: map[string]interface{}{"note": "managed backup dispatched"}}
			}
		}

		for _, j := range jobs {
			if j.Name == name || j.ID == name {
				job := j
				go a.executeJob(job, requestID, trigger) // long work off the check-in loop
				return controlplane.CommandResult{OK: true, Result: map[string]interface{}{"note": "backup dispatched"}}
			}
		}
		return controlplane.CommandResult{OK: false, Result: map[string]interface{}{"error": "unknown job: " + name}}
	default:
		return controlplane.CommandResult{OK: false, Result: map[string]interface{}{"error": "unsupported command: " + cmd.Command}}
	}
}

// applyManagedJobsFromCheckin is the OnManagedJobs hook. Named rather than a
// closure so the check-in loop's callback list reads as a list of behaviours.
func applyManagedJobsFromCheckin(jobs []controlplane.ManagedJob) {
	applyManagedJobs(jobs)
}

// BreakGlassInEffect reports whether the local override is currently
// substituting for an unreachable control server, so the UI can say so rather
// than silently showing a capability the org disabled.
func BreakGlassInEffect() bool {
	if cpAgent == nil {
		return false
	}
	if cpAgent.CurrentPolicy().FileRestore {
		return false // granted by policy, not by the override
	}
	return cpAgent.BreakGlassEligible(emergencyFileRestoreRequested(), 0)
}

// UnmanagedBackupsPermitted is THE gate for a backup this machine authored
// itself — a local scheduler job, or one started at the console. Work sent by
// the control plane is managed by definition and never passes through here.
//
// An install with no control server is ungoverned by design: the project ships
// and is supported without NimbusControl, so an unmanaged install is a
// product, not a bypass.
func UnmanagedBackupsPermitted() bool {
	if cpAgent == nil {
		return true
	}
	allowed, viaOverride := cpAgent.UnmanagedBackupsEligible(unmanagedBackupsOverrideRequested(), 0)
	if viaOverride {
		noteUnmanagedOverrideUse()
	}
	return allowed
}

var unmanagedLogMu sync.Mutex
var unmanagedLoggedAt time.Time

// noteUnmanagedOverrideUse records that the local override took effect.
// Throttled, but never silent: overriding an administrator's policy has to
// leave a trail someone can find afterwards.
func noteUnmanagedOverrideUse() {
	unmanagedLogMu.Lock()
	defer unmanagedLogMu.Unlock()
	if time.Since(unmanagedLoggedAt) < 5*time.Minute {
		return
	}
	unmanagedLoggedAt = time.Now()
	last := cpAgent.Status().LastSuccess
	when := "never"
	if !last.IsZero() {
		when = last.Format(time.RFC3339)
	}
	msg := fmt.Sprintf("[controlplane] OVERRIDE: local AllowUnmanagedBackups flag is permitting a "+
		"locally-scheduled backup because the control server is unreachable (last successful "+
		"check-in: %s). Org policy restricts this machine to managed jobs; clear the flag once "+
		"the server is reachable again.", when)
	writeInfoLog(msg)
	writeBackupLog(msg)
}

// ErrUnmanagedBackupsDisabled is surfaced verbatim in the GUI and returned by
// the local API.
var ErrUnmanagedBackupsDisabled = errors.New(
	"backups started on this machine are disabled by your administrator; " +
		"scheduled work sent by the management server still runs")

// ErrRestoreDisabled is surfaced verbatim in the GUI.
var ErrRestoreDisabled = errors.New("file restore is disabled on this machine by your administrator")

// ---------------------------------------------------------------------------
// Run reporting hand-off
