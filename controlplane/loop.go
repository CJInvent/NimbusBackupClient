package controlplane

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Status is a point-in-time snapshot of control-plane connectivity for
// display surfaces (GUI status card, local API). Connected means the most
// recent check-in attempt succeeded.
type Status struct {
	Connected     bool      `json:"connected"`
	LastAttempt   time.Time `json:"last_attempt"`
	LastSuccess   time.Time `json:"last_success"`
	LastError     string    `json:"last_error,omitempty"`
	CheckinPeriod int       `json:"checkin_seconds"`
	Policy        Policy    `json:"policy"`
}

// Agent runs the check-in loop and owns the current Policy. It is the only
// long-lived control-plane object; construct one in the service and keep it
// for the process lifetime.
//
//	agent := &controlplane.Agent{
//	    Client:         client,                  // enrolled Client
//	    BuildInventory: buildInventoryFromJobs,  // called each check-in
//	    HandleCommand:  dispatchCommand,         // idempotent!
//	    OnPolicy:       applyPolicy,             // optional push notification
//	    OnPBSPollSchedule: applyPBSPollSchedule, // optional push notification
//	}
//	go agent.Run(stopCh)
type Agent struct {
	Client *Client

	// retired is set when this agent is no longer the machine's (Retire).
	retired atomic.Bool

	// BuildInventory produces the current job list every cycle so the
	// server's missed-backup expectations always track reality.
	BuildInventory func() Inventory

	// AlternateWANURL overrides the echo service for tests. Empty means
	// AlternateWANURL (ipecho.net/plain).
	AlternateWANURL string

	// HandleCommand executes one server command and returns its result.
	// MUST be idempotent — see Command docs. Runs on the loop goroutine;
	// long work (run_backup) should dispatch and return promptly.
	HandleCommand func(Command) CommandResult

	// OnPolicy is invoked whenever a check-in delivers the policy set
	// (i.e. every cycle). Optional; CurrentPolicy() is always available.
	OnPolicy func(Policy)

	// OnPBSPollSchedule is invoked whenever a check-in delivers a PBS-poll
	// interval/offset (i.e. every cycle) — the GUI's independent PBS
	// poller (gui/controlplane_pbspoll.go) wires this up to stay aligned
	// with the server-assigned schedule without the check-in loop itself
	// knowing anything about PBS. Same "push notification" shape as
	// OnPolicy, same reason: whoever owns the reacting behavior should own
	// the callback, not this loop.
	OnPBSPollSchedule func(intervalSeconds, offsetSeconds int)

	// OnBackupKey is invoked whenever a check-in delivers the `backup_key`
	// block — which is every cycle, INCLUDING the cycles where it is null.
	//
	// The null case is the one that matters and the reason this is a push
	// callback rather than a getter the backup path polls: null means the org
	// has turned encryption OFF, and somebody has to write that down. An agent
	// that only reacted to non-null advertisements would keep an obsolete key,
	// and — worse — could not later tell "encryption is off" apart from "I have
	// never heard from the server", which are opposite instructions at backup
	// time.
	OnBackupKey func(*BackupKeyAd)

	// OnManagedJobs is invoked whenever a check-in delivers the
	// server-defined job set (i.e. every cycle). Same push shape as
	// OnPolicy, same reason: whoever owns the reacting behavior owns the
	// callback, not this loop.
	//
	// The slice is the COMPLETE set. A handler must replace what it holds,
	// not merge — deletion has no representation other than absence.
	OnManagedJobs     func([]ManagedJob)
	OnStorageApproval func(*StorageApproval)

	// OnPBSTarget is invoked whenever a check-in delivers `pbs_target` --
	// every cycle, INCLUDING the cycles where it is nil, and for exactly the
	// reason OnBackupKey is pushed rather than polled.
	//
	// nil DOES NOT MEAN "stop backing up" and it does not mean "back up
	// somewhere else". It means this server provisions nothing for this
	// machine: no client token owner configured, the organization not
	// attached to a datastore, or -- routinely and temporarily -- the vault
	// locked, which is a state roadmap §2 requires check-in to survive. A
	// handler that treated nil as an instruction would wipe a hand-configured
	// PBS the first time a superadmin signed out. The handler is passed nil
	// anyway, rather than being skipped, so that "the server said nothing"
	// and "the server was never reached" stay distinguishable to whoever
	// owns the reacting behavior.
	OnPBSTarget func(*PBSTarget)

	// OnDatapath receives the check-in's `datapath` block every cycle (nil
	// from an older server). Applied before OnPBSTarget and before commands:
	// a run_backup in this response must run under the mode it shipped with.
	OnDatapath func(*DatapathCheckin)

	// HeldPBSCredential reports, on every check-in, which PBS credential this
	// machine holds (auth-id, generation, last refusal) -- never the secret.
	// nil return = none held; the field is then omitted.
	HeldPBSCredential func() *HeldPBSCredential

	// PendingLogs returns the queued WARN/ERROR lines to deliver with this
	// check-in, or nil when there are none. OnLogAck is then told the
	// highest sequence the server has stored, so the queue can be trimmed;
	// it is called only after a SUCCESSFUL check-in that carried a batch.
	PendingLogs func() *LogBatch
	OnLogAck    func(ackSeq int64)

	// OnDebugUntil receives the server's debug deadline on every successful
	// check-in (0 = off). Every cycle, including when it is 0, for the same
	// reason OnBackupKey is pushed: turning debug OFF must reach the machine.
	OnDebugUntil func(until int64)

	// OnOrgSuspended receives the organization's suspended flag on every
	// successful check-in, false included, so a reactivation reaches the
	// machine the same way a suspension does.
	OnOrgSuspended func(suspended bool)

	// OnBranding receives the organization's name and the MSP's branding on
	// every successful check-in (an empty name and nil from an older server).
	OnBranding func(orgName string, b *Branding)

	// OnUpdate receives the check-in's `update` and `agent_line` every cycle
	// (both nil from an older server; update nil when there is nothing to
	// install). Self-update and the line check live behind it.
	OnUpdate func(offer *UpdateOffer, line *AgentLine)

	AgentVersion string

	// PolicyMaxAge optionally bounds how long a delivered policy stays in
	// force without confirmation. Zero (the default) keeps the historical
	// behavior: the last policy the server delivered stays in force
	// indefinitely while the server is unreachable.
	//
	// That default is fail-closed only at STARTUP. Once a capability has been
	// granted, an agent that can no longer reach the control server keeps it
	// forever — so an attacker who blocks egress to the control plane (trivial
	// from the same LAN) freezes the policy at whatever was last granted, and
	// a revocation issued afterwards never lands. Setting PolicyMaxAge makes
	// the grant expire instead, at the cost of losing server-granted
	// capabilities during a genuine outage. That is a real availability
	// tradeoff, which is why it is a knob and not a hardcoded timeout.
	PolicyMaxAge time.Duration

	policy   atomic.Value // Policy
	policyAt atomic.Value // time.Time — when policy was last confirmed
	// backupKey holds the last delivered advertisement, WRAPPED, because a
	// nil *BackupKeyAd is a meaningful value here ("encryption is off") and
	// atomic.Value cannot distinguish a stored nil pointer from nothing
	// stored. The wrapper is what makes "the server said no key" and "the
	// server has never been reached" different answers.
	backupKey atomic.Value // backupKeyBox
	interval  atomic.Int64 // seconds, server-driven
	// checkinOffset is this agent's assigned slot in the check-in grid
	// (see NextAligned). Defaults to 0 (aligned to the epoch itself) until
	// the first check-in response assigns a real value — an agent that has
	// never talked to the server has nothing to stagger against yet.
	checkinOffset atomic.Int64

	// burstSeconds/burstUntil are the temporary fast cadence described on
	// CheckinResponse. Held as a DEADLINE the agent enforces itself, so an
	// unreachable or crashed server cannot leave this machine polling fast
	// forever -- the window simply runs out.
	burstSeconds atomic.Int64
	burstUntil   atomic.Int64 // unix seconds; 0 = no burst
	mu           sync.Mutex   // serializes forced check-ins with the loop
	checkinGate  repeatGate   // collapses a repeating check-in failure (V4-RUN-AUDIT §5.5)

	statusMu sync.Mutex
	status   Status
}

// Status returns the latest connectivity snapshot (safe from any goroutine).
func (a *Agent) Status() Status {
	a.statusMu.Lock()
	defer a.statusMu.Unlock()
	st := a.status
	st.CheckinPeriod = int(a.interval.Load())
	st.Policy = a.CurrentPolicy()
	return st
}

func (a *Agent) recordAttempt(err error) {
	a.statusMu.Lock()
	defer a.statusMu.Unlock()
	a.status.LastAttempt = time.Now()
	if err != nil {
		a.status.Connected = false
		a.status.LastError = err.Error()
		return
	}
	a.status.Connected = true
	a.status.LastError = ""
	a.status.LastSuccess = a.status.LastAttempt
}

// CurrentPolicy returns the policy currently in force.
//
// Before the first successful check-in it returns the SAFE defaults
// (everything off) — deny by default. If PolicyMaxAge is set and the last
// confirmation is older than that, it reverts to those same safe defaults
// rather than continuing to honor a grant the server has had no chance to
// revoke. With PolicyMaxAge unset, the last delivered policy stays in force
// for as long as the server is unreachable (see the field docs).
func (a *Agent) CurrentPolicy() Policy {
	p, ok := a.policy.Load().(Policy)
	if !ok {
		return Policy{} // zero value: FileRestore=false — deny by default
	}
	if a.PolicyMaxAge > 0 {
		at, ok := a.policyAt.Load().(time.Time)
		if !ok || time.Since(at) > a.PolicyMaxAge {
			return Policy{}
		}
	}
	return p
}

// ReceivedPolicy is the policy in force and whether the server has delivered
// one at all (in this process, and not expired under PolicyMaxAge). A
// setting the organization owns applies only when this says so; before it,
// the machine's own configuration stands.
func (a *Agent) ReceivedPolicy() (Policy, bool) {
	p, ok := a.policy.Load().(Policy)
	if !ok {
		return Policy{}, false
	}
	if a.PolicyMaxAge > 0 {
		at, ok := a.policyAt.Load().(time.Time)
		if !ok || time.Since(at) > a.PolicyMaxAge {
			return Policy{}, false
		}
	}
	return p, true
}

// backupKeyBox wraps the advertisement so a stored nil pointer is
// distinguishable from an empty atomic.Value. See the field comment.
type backupKeyBox struct{ ad *BackupKeyAd }

// CurrentBackupKey returns the last advertised backup key and whether the
// server has ever told us anything at all.
//
// THE SECOND RETURN IS NOT A CONVENIENCE. (nil, true) means the org does not
// encrypt — back up in the clear. (nil, false) means this agent has never
// completed a check-in, so it does not know whether the org encrypts, and
// treating that as "encryption off" is precisely the silent downgrade the whole
// gate exists to prevent. The caller must resolve `false` from somewhere else
// (persisted state) or refuse.
//
// Unlike CurrentPolicy this does NOT expire with PolicyMaxAge. A machine with a
// stored key is meant to keep backing up through a control-plane outage — that
// is the entire difference between durable and ephemeral mode — so ageing the
// advertisement out would quietly convert every durable machine into one that
// stops backing up when the server is unreachable.
func (a *Agent) CurrentBackupKey() (*BackupKeyAd, bool) {
	box, ok := a.backupKey.Load().(backupKeyBox)
	if !ok {
		return nil, false
	}
	return box.ad, true
}

// PolicyIsStale reports whether the in-force policy has been downgraded to the
// safe defaults because it could not be reconfirmed. Surfaced so the UI can
// explain WHY a capability disappeared instead of looking broken.
func (a *Agent) PolicyIsStale() bool {
	if a.PolicyMaxAge <= 0 {
		return false
	}
	if _, ok := a.policy.Load().(Policy); !ok {
		return false
	}
	at, ok := a.policyAt.Load().(time.Time)
	return !ok || time.Since(at) > a.PolicyMaxAge
}

// Run blocks, checking in on the server-provided cadence until stop closes.
// Failures never kill the loop: the agent keeps working offline and the
// next successful check-in resynchronizes everything (policy, commands).
//
// The FIRST check-in fires immediately (unchanged from before this schedule
// existed) — a freshly (re)started agent should announce itself and pick up
// pending commands right away, not sit idle for up to a full interval.
// EVERY check-in after that waits on NextAligned rather than a flat
// interval-after-last-run sleep, so the loop self-corrects onto the
// server-assigned grid within one cycle even after an arbitrary-length
// restart delay — see schedule.go's doc comment for why this matters for a
// fleet that reboots together (e.g. after Windows Update).
func (a *Agent) Run(stop <-chan struct{}) {
	a.interval.Store(120) // contract default until the server says otherwise
	a.CheckinNow()
	for {
		wait := a.nextWait(time.Now())
		select {
		case <-stop:
			return
		case <-time.After(wait):
		}
		a.CheckinNow()
	}
}

// applyBurst takes the burst window out of one check-in response.
//
// Both halves or neither. A cadence with no deadline is the one shape this
// must never hold, so a response carrying only one of them CLEARS the window
// rather than guessing the other -- and an already-expired deadline clears it
// too, which is what lets the server end a window by simply saying nothing.
func (a *Agent) applyBurst(resp *CheckinResponse) {
	if resp.BurstSeconds >= 1 && resp.BurstUntil > time.Now().Unix() {
		a.burstSeconds.Store(int64(resp.BurstSeconds))
		a.burstUntil.Store(resp.BurstUntil)
		return
	}
	a.burstUntil.Store(0)
}

// nextWait is how long to sleep before the next check-in.
//
// Ordinarily the epoch-aligned grid slot (schedule.go), which is what keeps a
// fleet that rebooted together from checking in together. Inside a burst
// window it is the burst interval, PLAIN -- aligning a two-second cadence to
// a grid would herd every browsing machine onto the same second for no
// benefit, and the window is short and single-machine by construction.
//
// The deadline is checked HERE, on every cycle, rather than cancelled by a
// later response: that is what makes the window survivable when the server
// does not come back.
func (a *Agent) nextWait(now time.Time) time.Duration {
	if until := a.burstUntil.Load(); until > now.Unix() {
		s := a.burstSeconds.Load()
		if s < 1 {
			s = 1
		}
		return time.Duration(s) * time.Second
	}
	return NextAligned(now, int(a.interval.Load()), int(a.checkinOffset.Load()))
}

// Retire ends this agent's say over the machine: nothing it is still waiting
// for is applied, and it checks in no more.
func (a *Agent) Retire() { a.retired.Store(true) }

// CheckinNow performs one check-in cycle (also callable out-of-band, e.g.
// right after a config change, without waiting for the ticker).
func (a *Agent) CheckinNow() {
	if a.retired.Load() {
		return
	}
	// BEFORE the lock, and bounded: a third party's slowness must neither
	// hold the check-in lock nor delay the check-in beyond the lookup's own
	// timeout. Failure just omits the field this cycle.
	altWAN := ""
	if a.CurrentPolicy().ReportAlternateWAN {
		url := a.AlternateWANURL
		if url == "" {
			url = AlternateWANURL
		}
		if ip, err := LookupAlternateWAN(context.Background(), nil, url); err == nil {
			altWAN = ip
		}
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	req := CheckinRequest{AgentVersion: a.AgentVersion, AlternateWANIP: altWAN}
	if a.BuildInventory != nil {
		inv := a.BuildInventory()
		req.Inventory = &inv
	}

	if a.PendingLogs != nil {
		req.Logs = a.PendingLogs()
	}
	if a.HeldPBSCredential != nil {
		req.PBSCredential = a.HeldPBSCredential()
	}

	t0 := time.Now()
	resp, err := a.Client.Checkin(req)
	if a.retired.Load() {
		// The machine moved to another server, or this one was removed, while
		// the answer was on its way. It must not configure what replaced it.
		logf(LogInfo, "a late check-in answer from a control server this machine has left was ignored")
		return
	}
	a.recordAttempt(err)
	if err != nil {
		// WARN, once per distinct failure: an outage used to write this line
		// every two minutes for its whole length. The gate emits it when it
		// starts or changes, and one INFO line when it ends.
		if line := a.checkinGate.fail(fmt.Sprintf("check-in failed (will retry next cycle): %v", err)); line != "" {
			logf(LogWarn, "%s", line)
		}
		return
	}
	if line := a.checkinGate.ok(); line != "" {
		logf(LogInfo, "check-in %s", line)
	}
	// R6 (F-75): the server is reachable, so deliver any run report a
	// restart or an outage left pending. Off the check-in's lock: a slow
	// delivery must not hold the next check-in.
	go a.Client.DeliverPendingRuns()
	// TRACE: one line per check-in, what went and what came back (never a
	// value that could be a secret: counts and presence only).
	logf(LogTrace, "check-in ok in %dms: sent inventory=%v logs=%d pbs_credential=%v; got commands=%d managed_jobs=%d pbs_target=%v backup_key=%v storage_approval=%v debug_until=%d org_suspended=%v log_ack=%d datapath_proxy=%v",
		time.Since(t0).Milliseconds(), req.Inventory != nil, logEntryCount(req.Logs), req.PBSCredential != nil,
		len(resp.Commands), len(resp.ManagedJobs), resp.PBSTarget != nil, resp.BackupKey != nil,
		resp.StorageApproval != nil, resp.DebugUntil, resp.OrgSuspended, resp.LogAckSeq, resp.Datapath.Proxy())
	if req.Logs != nil && a.OnLogAck != nil {
		a.OnLogAck(resp.LogAckSeq)
	}
	if a.OnDebugUntil != nil {
		a.OnDebugUntil(resp.DebugUntil)
	}
	// Before commands, like policy: a run_backup in this response is manual
	// work and is attempted anyway, but the scheduler must see the flag the
	// server sent with it, not the previous cycle's.
	if a.OnOrgSuspended != nil {
		a.OnOrgSuspended(resp.OrgSuspended)
	}
	if a.OnBranding != nil {
		a.OnBranding(resp.OrganizationName, resp.Branding)
	}
	if a.OnUpdate != nil {
		a.OnUpdate(resp.Update, resp.AgentLine)
	}

	if resp.CheckinSeconds >= 30 { // refuse absurd values; floor at 30 s
		a.interval.Store(int64(resp.CheckinSeconds))
	}
	a.applyBurst(resp)
	// Offset has no meaningful floor/ceiling of its own — NextAligned already
	// normalizes any value mod the current interval, so an offset larger
	// than (or equal to) the interval is harmless, not a value to reject.
	a.checkinOffset.Store(int64(resp.CheckinOffsetSeconds))

	// Policy is applied BEFORE commands run, so a command executes under
	// the policy that shipped alongside it.
	a.policy.Store(resp.Policy)
	a.policyAt.Store(time.Now())
	if a.OnPolicy != nil {
		a.OnPolicy(resp.Policy)
	}
	// The backup key advertisement lands with policy and before commands, for
	// the same reason: a run_backup command delivered in this response must be
	// gated by the key state that shipped alongside it, not by the previous
	// cycle's.
	a.backupKey.Store(backupKeyBox{ad: resp.BackupKey})
	if a.OnBackupKey != nil {
		a.OnBackupKey(resp.BackupKey)
	}
	// Managed jobs land with policy, before commands, for the same reason:
	// a run_backup command naming a managed job must find that job already
	// applied rather than racing the check-in that delivered it.
	if a.OnStorageApproval != nil {
		a.OnStorageApproval(resp.StorageApproval)
	}
	if a.OnManagedJobs != nil {
		a.OnManagedJobs(resp.ManagedJobs)
	}
	if a.OnPBSPollSchedule != nil {
		a.OnPBSPollSchedule(resp.PBSPollIntervalSeconds, resp.PBSPollOffsetSeconds)
	}
	// The target lands before commands for the third time in this function
	// and the same reason: a run_backup delivered in THIS response must find
	// the destination this response named, not the previous cycle's.
	if a.OnDatapath != nil {
		a.OnDatapath(resp.Datapath)
	}
	if a.OnPBSTarget != nil {
		a.OnPBSTarget(resp.PBSTarget)
	}

	if n := len(resp.Commands); n > 0 {
		// This log line is the one thing standing between "a command went
		// missing" and "nobody can tell whether it was ever received" — see
		// the incident this was added for: three run_backup commands sat at
		// 'sent' for 15+ hours with no trace anywhere that the client had
		// (or hadn't) seen them. Cheap and only fires when there's actually
		// something to report — silent on every empty check-in.
		ids := make([]string, 0, n)
		for _, c := range resp.Commands {
			ids = append(ids, fmt.Sprintf("%d:%s", c.ID, c.Command))
		}
		logf(LogInfo, "check-in delivered %d command(s): %s", n, strings.Join(ids, ", "))
	}

	for _, cmd := range resp.Commands {
		res := CommandResult{OK: false, Result: map[string]interface{}{"error": "no command handler"}}
		if a.HandleCommand != nil {
			res = a.safeHandle(cmd)
		}
		// Log the DISPATCH outcome (ok/fail + why) regardless of what
		// happens next. This is the log line that would have shown, in real
		// time, that a run_backup command was accepted and handed off —
		// distinct from and logged BEFORE the separate PostCommandResult
		// call below, so a process restart between the two still leaves a
		// trace of how far the command got.
		if res.OK {
			logf(LogInfo, "command %d (%s) dispatched OK", cmd.ID, cmd.Command)
		} else {
			logf(LogWarn, "command %d (%s) dispatch FAILED: %v", cmd.ID, cmd.Command, res.Result)
		}
		if err := a.Client.PostCommandResult(cmd.ID, res); err != nil {
			logf(LogWarn, "command %d result post failed: %v", cmd.ID, err)
		} else {
			logf(LogDebug, "command %d result posted (ok=%v)", cmd.ID, res.OK)
		}
	}
}

// safeHandle isolates handler panics — a bad command payload must not take
// down the check-in loop (or the service around it).
func (a *Agent) safeHandle(cmd Command) (res CommandResult) {
	defer func() {
		if r := recover(); r != nil {
			logf(LogError, "command %d handler panicked: %v", cmd.ID, r)
			res = CommandResult{OK: false, Result: map[string]interface{}{"error": "handler panic"}}
		}
	}()
	return a.HandleCommand(cmd)
}

// logEntryCount is the number of queued log lines a check-in carried.
func logEntryCount(b *LogBatch) int {
	if b == nil {
		return 0
	}
	return len(b.Entries)
}
