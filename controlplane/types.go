// Package controlplane implements the NimbusControl agent contract
// (NimbusControl docs/AGENT-API.md, v1). Standard library only (telemetry is
// this module's own measuring package).
package controlplane

import "controlplane/telemetry"

// EnrollRequest — POST /api/agent/v1/enroll (one-time token).
type EnrollRequest struct {
	Token        string `json:"token"`
	Hostname     string `json:"hostname"`
	OSInfo       string `json:"os_info,omitempty"`
	AgentVersion string `json:"agent_version,omitempty"`
}

// EnrollResponse — the ONLY time the secret crosses the wire. Callers must
// hand Secret to the TPM-backed secret store immediately.
type EnrollResponse struct {
	AgentID        int64  `json:"agent_id"`
	Secret         string `json:"secret"`
	CheckinSeconds int    `json:"checkin_seconds"`
}

// InventoryJob feeds server-side missed-backup detection: the server derives
// a standing expectation per (agent, job) from IntervalSeconds. REQUIRED for
// every enabled job or dead machines go unnoticed.
type InventoryJob struct {
	Name string `json:"name"`
	// Schedule is the job's calendar event (preferred: the server derives
	// the expected interval from it). IntervalSeconds is the fallback for a
	// server that cannot parse it.
	Schedule        string `json:"schedule,omitempty"`
	IntervalSeconds int    `json:"interval_seconds"`
	// Sources are a DIRECTORY job's directories, exactly as the job names
	// them. In data path mode this is how the portal's Back up now on a
	// local job gets a backup-id for each (AGENT-API "The grant object").
	// Empty for image jobs.
	Sources []string `json:"sources,omitempty"`
}

// Inventory is display + expectation telemetry. Server-side it is bounded
// (64 KB / depth 6 / 2000 elements) and sanitized; keep it lean regardless.
type Inventory struct {
	Jobs            []InventoryJob `json:"jobs"`
	StorageIdentity *StorageStatus `json:"storage_identity,omitempty"`
	// SecurityWarnings are this machine's security posture findings, coded
	// ("[NB-4001] ..."), so the portal's machine page shows them (they were
	// only in the agent log; GUI audit 3.10).
	SecurityWarnings []string `json:"security_warnings,omitempty"`

	// BreakGlassFileRestore reports that this agent is honouring its LOCAL
	// emergency override (see breakglass.go) because the control plane has
	// been unreachable — i.e. file restore is active here even though the
	// resolved policy says otherwise.
	//
	// Emitted ALWAYS, not omitempty: an absent key would be ambiguous between
	// "no override" and "an older agent that cannot report one", and the whole
	// point of the field is an audit trail. Reserved in the server contract
	// (NimbusControl docs/AGENT-API.md) as an audit signal to SURFACE, never a
	// policy value to trust — the agent is reporting what it did while the
	// server was unreachable.
	BreakGlassFileRestore bool `json:"break_glass_file_restore"`

	// PBSReachable is this agent's own report of whether ITS configured PBS
	// server answered a lightweight connectivity check performed around
	// this same check-in cycle (see pbscommon.PBSClient.CheckConnectivity).
	// Pointer, not plain bool: omitted (nil) means "no reading this cycle"
	// -- an agent that has no PBS configured yet, or one whose check hasn't
	// run -- which the server must NOT confuse with a confirmed false. A
	// confirmed unreachable is Ptr(false), not omission.
	PBSReachable *bool `json:"pbs_reachable,omitempty"`

	// CredentialStorage is which protector this machine's stored secrets
	// actually got: tpm | dpapi | plaintext | unavailable. See
	// gui/credential_storage.go for why the fallback level, not the
	// attempted one, is what goes on the wire.
	//
	// This is NOT what selects durable vs ephemeral key delivery -- the
	// agent asserts that mode on /backup-key, derived from the same
	// underlying fact (backupkey_store.go). Both are recorded on purpose:
	// a client claiming `durable` while reporting `plaintext` is a
	// disagreement the server can see.
	CredentialStorage string `json:"credential_storage,omitempty"`

	// Interfaces is this machine's LAN interfaces and their unicast
	// addresses -- the half of address tracking only the machine can see
	// (NimbusControl V4-SECURITY-ROADMAP §5). The PUBLIC address is NOT
	// here and must never be: the server observes that itself, from the
	// socket the check-in arrived on, and the entire value of it is that
	// the agent cannot influence it.
	//
	// omitempty, unlike BreakGlassFileRestore above, and for the opposite
	// reason: absent means "this agent produced no reading" -- an older
	// client, or a host whose interface list could not be read -- which the
	// server records as nothing rather than as "this machine has no
	// addresses". A machine really holding no reportable address is
	// indistinguishable from that here, and is also a machine that just
	// reached us over a network, so the ambiguity costs nothing.
	Interfaces []NetworkInterface `json:"interfaces,omitempty"`

	// Disks is this machine's physical disks and the drive letters on each,
	// so the portal's image-job picker can OFFER them instead of asking an
	// operator to type a letter for a machine they are not sitting at. See
	// NimbusControl docs/V4-JOB-TARGETS.md section 1.1.
	//
	// SIZE ONLY, NO LABEL. The agent's own PhysicalDiskInfo carries a
	// rendered Label; it is deliberately not on the wire. A label is display
	// text belonging to whichever UI shows it, and the portal composes its
	// own from these three fields. (The agent's happens to be French, which
	// is a client bug fixed separately -- but even correct, a portal
	// repeating a machine's display string is a portal that inherits that
	// machine's language, spelling and version.)
	//
	// omitempty, same reasoning as Interfaces above: absent means "no
	// reading" -- an older client, or enumeration that failed -- which is
	// not the same claim as "this machine has no disks", and only one of
	// those should ever overwrite a good list the server already holds.
	Disks []InventoryDisk `json:"disks,omitempty"`

	Extra map[string]interface{} `json:"extra,omitempty"`
}

// InventoryDisk is one physical disk as the portal needs it: which disk,
// how big, and which drive letters live on it. Letters are display-only. StorageIdentity reports the independently
// verified device and partition evidence used for persistent target binding.
type InventoryDisk struct {
	DiskNumber int   `json:"disk_number"`
	SizeBytes  int64 `json:"size_bytes"`
	// Letters as the machine spells them, e.g. ["C:", "E:"]. Never nil on
	// the wire: a disk with no letters is a real, reportable thing (an
	// unformatted or fully-unlettered spindle), and null vs [] should not
	// be a distinction the server has to think about.
	Letters []string `json:"letters"`
}

// NetworkInterface is one interface and the unicast addresses it holds.
// Loopback and link-local are excluded before this is built (netiface.go):
// every machine has them and they identify none of them.
type NetworkInterface struct {
	Name      string   `json:"name"`
	Addresses []string `json:"addresses"`
}

type CheckinRequest struct {
	AgentVersion string     `json:"agent_version,omitempty"`
	Inventory    *Inventory `json:"inventory,omitempty"`

	// Logs carries this machine's queued WARN and ERROR lines, oldest first
	// (V4-RUN-AUDIT §4.1). Absent when nothing is queued. Rides the check-in
	// on purpose: no new timer, no new connection, and a machine that cannot
	// check in could not have delivered them any other way either.
	Logs *LogBatch `json:"logs,omitempty"`

	// PBSCredential reports the PBS credential this machine holds (never the
	// secret) so the server can show a machine stuck on an outdated or
	// refused one. Absent when none is held. V4-BETA-FIXES §1.1.
	PBSCredential *HeldPBSCredential `json:"pbs_credential,omitempty"`

	// AlternateWANIP is what an internet echo service saw this machine as,
	// sent only while policy.report_alternate_wan is on and only when the
	// lookup succeeded. A different fact from the address the server observes
	// on the socket: that one is private behind a branch VPN or private WAN.
	AlternateWANIP string `json:"alternate_wan_ip,omitempty"`
}

// LogBatch is one delivery from the agent's persistent WARN/ERROR queue.
type LogBatch struct {
	// Queue names this instance of the agent's queue file. With Seq it is
	// the idempotency key: a queue that had to be recreated restarts its
	// sequence, and its new lines must not collide with -- and be discarded
	// as duplicates of -- the old queue's.
	Queue   string     `json:"queue"`
	Entries []LogEntry `json:"entries"`
	// Dropped is the CUMULATIVE number of lines this machine's queue has
	// discarded to stay within its caps, since the queue was created. A
	// queue that drops silently is a queue that lies; the server shows the
	// number beside what did arrive.
	Dropped int64 `json:"dropped"`
}

// LogEntry is one WARN or ERROR line. Seq is monotonic per machine and is the
// idempotency key: a batch resent after a lost response is stored once.
type LogEntry struct {
	Seq       int64  `json:"seq"`
	At        string `json:"at"`    // RFC 3339, UTC, the agent's clock
	Level     string `json:"level"` // "warn" | "error"
	Component string `json:"component"`
	Message   string `json:"message"`
	// RunUUID ties a line to the backup run it happened inside, so it shows
	// on that run's report rather than only in the machine's stream.
	RunUUID string `json:"run_uuid,omitempty"`
}

// Command from the server queue. Handlers MUST be idempotent: a command
// stays 'sent' until its result is posted, so a crash mid-command means it
// is visible server-side but will not be re-delivered — and expires in 24 h.
type Command struct {
	ID      int64                  `json:"id"`
	Command string                 `json:"command"`
	Payload map[string]interface{} `json:"payload"`
}

// Policy is the resolved client-capability set (agent > org > global >
// default). MUST be re-applied on every check-in — values change server-side.
type Policy struct {
	// FileRestore=false: the GUI must hide/disable its restore browser and
	// the local API must refuse restore operations on this machine.
	FileRestore bool `json:"file_restore"`

	// RestrictUnmanagedBackups=true: the agent must refuse backups it
	// authored ITSELF — its local scheduler's jobs and anything started at
	// the console — and run only work this control plane sent it. It does
	// not gate restore, and it does not stop a run already under way.
	//
	// Note the polarity. Every other capability here is named for the
	// PERMISSION, so a Policy zero value denies everything and an agent that
	// has never checked in fails closed. This one is named for the
	// RESTRICTION, so the zero value PERMITS. That is deliberate: failing
	// closed here means a machine that cannot reach the server stops backing
	// up, which is the outcome the product exists to prevent. See
	// unmanaged.go, and the key's note in NimbusControl Core\Policy.
	RestrictUnmanagedBackups bool `json:"restrict_unmanaged_backups"`

	// GUIReadOnly=true: the console opens as a status panel and nothing
	// else, and the local API refuses every mutating call. It does NOT stop
	// the machine backing up -- scheduled work and control-plane commands
	// never touch that API. Same restriction-named, permissive-by-default
	// polarity as the field above, for the same reason: failing closed here
	// would lock the console of every unmanaged install.
	GUIReadOnly bool `json:"gui_read_only"`

	// ReportAlternateWAN=true: ask an internet echo service what the
	// internet sees this machine as, on every check-in, and report it as
	// alternate_wan_ip. The zero value is OFF: an organization that never set
	// this must not have its machines contact a third party. Display-only on
	// the server; see alternate_wan.go.
	ReportAlternateWAN bool `json:"report_alternate_wan"`

	// RunProgressSeconds is how often a running backup sends a live progress
	// sample (POST /runs/{uuid}/progress, docs/V4-RUN-TELEMETRY.md §3.3).
	// The zero value is OFF: an older server that never sends this key never
	// receives samples it would not accept.
	RunProgressSeconds int `json:"run_progress_seconds"`

	// This machine's backup settings, set by its organization: they replace
	// the same fields of the local configuration once a policy has arrived
	// (App.effectiveBackupSettings). UploadLimitMbps caps backup upload in
	// megabits/s, 0 = none. ExchangeAware runs the Exchange post-backup
	// tasks; ExchangeLogTruncation also truncates committed logs. The zero
	// values are no cap and both off.
	UploadLimitMbps       int  `json:"upload_limit_mbps"`
	ExchangeAware         bool `json:"exchange_aware"`
	ExchangeLogTruncation bool `json:"exchange_log_truncation"`
}

// ManagedJob is one server-defined backup job. Field names mirror
// docs/AGENT-API.md exactly; this type is the wire contract, not a
// convenience shape.
type ManagedJob struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Scope is informational: "org", "group" or "agent". The agent runs
	// every job it is sent regardless of scope -- see the accumulation note
	// on CheckinResponse.ManagedJobs.
	Scope       string   `json:"scope"`
	BackupType  string   `json:"backup_type"` // "directory" | "machine"
	BackupDirs  []string `json:"backup_dirs"`
	DiskTargets []string `json:"disk_targets"`
	ExcludeList []string `json:"exclude_list"`
	UseVSS      bool     `json:"use_vss"`
	Compression string   `json:"compression"`
	// Schedule is a PVE/systemd calendar event, or empty for a job that
	// runs only when the server triggers it.
	Schedule string `json:"schedule"`
	// Timezone is an IANA name, or empty to evaluate Schedule in this
	// machine's own zone.
	Timezone string `json:"timezone"`
}

type CheckinResponse struct {
	StorageApproval *StorageApproval `json:"storage_approval,omitempty"`
	Commands        []Command        `json:"commands"`
	CheckinSeconds  int              `json:"checkin_seconds"`
	Policy          Policy           `json:"policy"`

	// CheckinOffsetSeconds is this agent's assigned slot within the
	// check-in interval's epoch-aligned grid (see NextAligned in
	// schedule.go). Server-computed (Nimbus\Agents\PollSchedule),
	// deterministic per agent ID -- reconnecting or restarting never
	// reassigns it. Zero is a valid offset, not "unset".
	CheckinOffsetSeconds int `json:"checkin_offset_seconds"`

	// BurstSeconds/BurstUntil are a TEMPORARY fast cadence for ONE machine,
	// used while somebody is browsing it from the portal (NimbusControl
	// docs/V4-JOB-TARGETS.md section 3). A command answered at the next
	// ordinary check-in means up to two minutes per click, which is not a
	// picker anybody would use.
	//
	// BURST IS A DEADLINE, NOT A MODE. BurstUntil is a unix time, and the
	// agent returns to its ordinary cadence when that time passes EVEN IF
	// THE SERVER NEVER SPEAKS AGAIN. A portal that crashed mid-browse, or a
	// technician who closed a laptop, must not leave a machine polling every
	// second forever -- and a cadence that can only be cancelled by the thing
	// that set it is exactly that failure waiting to happen.
	//
	// Not subject to the ordinary 30s floor: the floor exists to stop a
	// misconfigured server hammering a fleet forever, and a bounded window on
	// one machine is the case it was never aimed at.
	BurstSeconds int   `json:"burst_seconds,omitempty"`
	BurstUntil   int64 `json:"burst_until,omitempty"`

	// PBSPollIntervalSeconds/PBSPollOffsetSeconds are the server-assigned
	// schedule for the INDEPENDENT PBS-connectivity poll (see
	// gui/controlplane_pbspoll.go) -- decoupled from the check-in cadence
	// above specifically so a live PBS network round-trip does not run on
	// every ~120s check-in across a whole fleet. Same NextAligned grid
	// mechanism, same PollSchedule server-side offset assignment, just a
	// separate (longer) interval.
	PBSPollIntervalSeconds int `json:"pbs_poll_interval_seconds"`
	PBSPollOffsetSeconds   int `json:"pbs_poll_offset_seconds"`

	// PBSTarget is where this machine backs up and under which identity, or
	// nil when this server does not provision automatically.
	//
	// NIL IS NOT AN INSTRUCTION -- see the type's own comment. It means "this
	// server has nothing to say about your PBS settings", which is the state
	// of a machine whose organization is not attached to a datastore yet, and
	// also of every machine for as long as the vault is locked. Reading it as
	// "back up somewhere else" would wipe a hand-configured PBS the first time
	// a superadmin signed out.
	//
	// The SECRET is deliberately absent and always will be. AuthID is the
	// change detector: fetch from /pbs-credential when it does not match the
	// auth-id whose secret we already hold.
	PBSTarget *PBSTarget `json:"pbs_target"`

	// OrgSuspended: this machine's organization is suspended in the portal
	// (NimbusControl AGENT-API.md, F-22). Check-in keeps working so the
	// machine can say why its backups fail; the server has disabled the
	// org's PBS tokens, which is the real control. While true the service
	// skips SCHEDULED runs and says "Backups suspended by your provider"; a
	// run somebody asked for is still attempted (PBS refuses it). Absent from
	// an older server, which reads as false.
	OrgSuspended bool `json:"org_suspended"`

	// OrganizationName and Branding say who manages this machine
	// (NimbusControl AGENT-API.md; docs/V4-GUI-AUDIT.md 2 and 4.12):
	// display only. Branding is nil from an older server, which means the
	// neutral built-in name and mark with no contact.
	OrganizationName string    `json:"organization_name"`
	Branding         *Branding `json:"branding,omitempty"`

	// LogAckSeq is the highest log sequence the server has stored for this
	// machine. The agent trims its queue up to it. It acknowledges what is
	// STORED, not what this request carried, so a batch whose response was
	// lost is trimmed by the next check-in's answer instead of resent forever.
	LogAckSeq int64 `json:"log_ack_seq"`

	// DebugUntil is the unix time until which this machine should log at
	// DEBUG, or 0 when debug is off (V4-RUN-AUDIT §4.3). A DEADLINE, like
	// BurstUntil: the agent drops back to its own level when it passes even
	// if the server never speaks again, because debug left on is how a disk
	// fills. Set per machine by an operator in the portal and audited there.
	DebugUntil int64 `json:"debug_until"`

	// ManagedJobs is the complete set of server-defined backup jobs for
	// this agent, delivered fresh on every check-in.
	//
	// AUTHORITATIVE AND WHOLESALE. The agent replaces its managed set with
	// this list; it does not diff and merge. Deletion has no other
	// representation -- a removed job shows up only as an absence, so an
	// agent that merged would keep running a job the org deleted, forever,
	// with no way for the server to say otherwise.
	//
	// Jobs ACCUMULATE across org, group and agent scope rather than
	// overriding one another, so several entries here is the normal case
	// and running only the most specific would silently stop backing up
	// whatever the broader scope named.
	//
	// Locally-created jobs are NOT in this list and are not affected by it.
	ManagedJobs []ManagedJob `json:"managed_jobs"`

	// BackupKey names WHICH key this machine must encrypt under. The
	// IDENTIFIER and the org's PUBLIC escrow key — never the material, which
	// moves through POST /backup-key and only on a mismatch.
	//
	// A NIL POINTER IS MEANINGFUL AND IS NOT THE SAME AS A FAILURE: it means
	// encryption is not enabled for this org, so back up in the clear. An org
	// whose key we cannot obtain is a different state entirely and must refuse
	// to start. Collapsing the two silently downgrades a customer who believes
	// their backups are encrypted, and looks identical to the configured case
	// on every dashboard. See BackupKeyDecision in backupkey.go.
	BackupKey *BackupKeyAd `json:"backup_key"`

	// Datapath says whether this server routes backups and restores through
	// its data path (NimbusControl docs/V4-DATAPATH-PROXY.md). nil from an
	// older server, which is direct. See datapath.go.
	Datapath *DatapathCheckin `json:"datapath"`

	// Update is the release this machine should install, nil when there is
	// nothing to do; AgentLine is its version against the server's line
	// (NimbusControl docs/V4-CLIENT-RELEASES.md §1.4, §7). See update.go.
	Update    *UpdateOffer `json:"update"`
	AgentLine *AgentLine   `json:"agent_line"`
}

// RunStatus values — the server's state machine is forward-only
// (preparing -> running -> terminal); replays can never regress it.
type RunStatus string

const (
	// StatusPreparing: job accepted, VSS snapshot NOT yet confirmed.
	StatusPreparing RunStatus = "preparing"
	// StatusRunning: send ONLY after the VSS shadow copy exists. The
	// portal's "backing up" state is defined as VSS-confirmed.
	StatusRunning RunStatus = "running"
	// StatusVSSFailed: VSS creation failed — terminal, own alert runbook.
	StatusVSSFailed RunStatus = "vss_failed"
	StatusSuccess   RunStatus = "success"
	StatusWarning   RunStatus = "warning"
	StatusFailed    RunStatus = "failed"
)

// RunReport — POST /api/agent/v1/runs. Post the same RunUUID at every phase
// change. The PBS snapshot triple on success is what lets the server detect
// PBS-side GC/prune later — omit it and the run is never reconciled.
type RunReport struct {
	RunUUID string `json:"run_uuid"`
	// RequestID is set ONLY for a run the server itself requested (a
	// portal "Back up now" click resolves to a run_backup command whose
	// payload carries request_id — see cpHandleCommand's "run_backup"
	// case). Empty for scheduled and unattributed-manual runs, which is
	// correct, not a gap: the server never issued a request for those.
	// Sent on every report for the run, not just the first — the server
	// only needs it once to ack, but sending it every time means a lost
	// first report still lets a later one carry the link.
	RequestID string `json:"request_id,omitempty"`

	// JobID is the SERVER's backup_jobs.id for the managed job this run
	// belongs to, echoed back from the check-in that delivered the job. Zero
	// means no managed job (ad-hoc, unmanaged, engine-initiated) and is
	// legitimately omitted -- an identity is present or it is not, unlike the
	// measurements below.
	//
	// Reported so history attaches to the JOB rather than to its NAME. A name
	// is a label an operator edits, and managed jobs accumulate across scope
	// (org + group + machine), so two jobs called "Nightly" can run on one
	// machine in one hour. See docs/V4-RUN-AUDIT.md section 1.2.
	JobID int64 `json:"job_id,omitempty"`

	// Trigger is what STARTED this run: "schedule", "portal", "manual" or
	// "service". Sent on every report, never omitted -- an absent trigger is
	// stored as "service", and silently defaulting is how the server ended up
	// inferring four states from whether request_id happened to be set.
	//
	// Reported, never acted on: nothing server-side branches behavior on it.
	Trigger string `json:"trigger"`

	JobName    string    `json:"job_name"`
	BackupType string    `json:"backup_type"` // "directory" | "machine"
	Status     RunStatus `json:"status"`
	StartedAt  string    `json:"started_at"` // ISO 8601 (RFC 3339)
	FinishedAt string    `json:"finished_at,omitempty"`

	// MEASURED QUANTITIES ARE POINTERS, AND THEY DO NOT CARRY omitempty.
	//
	// These were plain int64 with omitempty, which silently erased a real
	// measurement: a fully deduplicated backup uploads ZERO bytes -- the
	// steady state for most machines on most nights -- and the field vanished
	// from the JSON, so the server stored NULL and the portal showed a dash.
	// "Nothing changed" and "never reported" became the same row.
	//
	// nil marshals to null and means NOT KNOWN YET, which Preparing() honestly
	// is. A pointer to 0 marshals to 0 and means measured, and zero.
	BytesTotal    *int64 `json:"bytes_total"`
	BytesUploaded *int64 `json:"bytes_uploaded"`
	// The dedup story, and the same pointer rule: a run that reused every
	// chunk it needed sends chunks_new = 0, and 0 is the answer, not a
	// missing field. nil is what Preparing() honestly knows.
	ChunksNew     *int64 `json:"chunks_new"`
	ChunksReused  *int64 `json:"chunks_reused"`
	PBSServer     string `json:"pbs_server,omitempty"`
	PBSDatastore  string `json:"pbs_datastore,omitempty"`
	PBSNamespace  string `json:"pbs_namespace,omitempty"`
	PBSBackupType string `json:"pbs_backup_type,omitempty"` // "host"
	PBSBackupID   string `json:"pbs_backup_id,omitempty"`
	// Same rule as the byte counts: a snapshot time is a measurement of when
	// the artifact exists, and nil means not known yet.
	PBSBackupTime *int64 `json:"pbs_backup_time"`
	ErrorSummary  string `json:"error_summary,omitempty"`
	LogTail       string `json:"log_tail,omitempty"` // <=16 KB

	// Telemetry is the terminal summary (docs/V4-RUN-TELEMETRY.md §4.3,
	// §5.4): the run's average speeds, its bottleneck verdict and, for an
	// image backup, each disk's read profile. omitempty IS right here:
	// absent means "this client reports none", which an older client, a
	// failed run and a non-terminal report all honestly are.
	Telemetry *telemetry.Report `json:"telemetry,omitempty"`
}

// RunEvent — POST /api/agent/v1/runs/{uuid}/events. One granular milestone
// line for a run's checkpoint timeline: a specific partition finishing, a
// VSS sub-step. Checkpoint must be one of the four the server recognizes
// (backup_start, snapshot_vss, disks_partitions, finalization) or the
// server rejects it outright — this drives which section of the portal's
// timeline the line appears under, so getting it wrong is a real error,
// unlike Level, which the server silently normalizes to "info" if invalid
// rather than rejecting the whole milestone over a cosmetic field.
type RunEvent struct {
	Checkpoint string `json:"checkpoint"`
	Level      string `json:"level,omitempty"` // "info" | "warning" | "error"; server defaults to info
	Message    string `json:"message"`
}

type CommandResult struct {
	OK     bool                   `json:"ok"`
	Result map[string]interface{} `json:"result,omitempty"`
}

// Branding is the MSP's branding and support contact, as the control server
// sends it at every check-in. An empty field is not drawn. The logo is named
// by its SHA-256 (nil = none) and fetched from /branding/logo only when the
// cached copy's hash differs.
type Branding struct {
	ProductName  string  `json:"product_name"`
	Accent       string  `json:"accent"`
	LogoSHA256   *string `json:"logo_sha256"`
	SupportEmail string  `json:"support_email"`
	SupportPhone string  `json:"support_phone"`
	SupportURL   string  `json:"support_url"`
}
