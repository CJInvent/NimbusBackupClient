# NimbusBackupClient — Architecture

Windows backup agent for **Proxmox Backup Server (PBS)**: a Wails v2 (Go +
React) GUI plus a Windows service, one binary, controlled at fleet scale by
the **NimbusControl** server (separate repo). Upstream lineage: fork of
`tizbac/proxmoxbackupclient_go`.

**North star:** the industry-leading zero-trust Windows backup agent.
Every design decision below serves that in priority order:
**data safety → security → performance → polish.** When two sections of this
document appear to conflict, the earlier priority wins. For a backup client
the first priority is literal: a backup that silently commits torn or
truncated data is worse than one that fails loudly.

This document has three parts: the **system design** (what the thing is), the
**development rules** (laws every change must obey), and the **roadmap**
(phases from the current state to beta, including the CI smoke-test ledger).

Current version: stamped by CI from `RELEASE_LINE` and the tags
(`scripts/release-version.sh`); `console/wails.json` → `productVersion` is the
local default. This structure mirrors NimbusControl's `ARCHITECTURE.md`; the two
documents are siblings and the agent↔server wire contract lives in the
NimbusControl repo (`docs/AGENT-API.md`), with client-side notes in
`docs/CONTROL-PLANE.md`.

---

# Part I — System design

## What it is

Two programs, two Go modules (docs/V4-CONSOLE.md):

* **Console** (`console/`) — the Wails window and the tray. Runs in the
  user's session, unprivileged. A client of the service's local API and
  nothing else: its module depends on `gui/api`, Wails, systray and
  `golang.org/x/sys`, and a test fails on any other module (§5 of the spec).
  One per user session, through Wails' `SingleInstanceLock`
  (`console/gui_options.go`): a second launch shows the running window and
  exits (F-44, 2026-09-27; the hand-made mutex it replaced never detected a
  second instance).
* **Service** (`gui/`) — `NimbusBackup` Windows service, runs as
  **LocalSystem**. Owns scheduling, privileged VSS snapshots, the engines,
  the keys, the control-plane loop, and is the **single writer of
  `config.json`**.

They communicate over an authenticated loopback HTTP API (`gui/api/`, the one
package both import; V4-LOCAL-API replaces the transport with a named pipe).
Until V4-CONSOLE C3 (2026-10-19) both were one package split by a `service`
build tag; that tag no longer exists.

Backup modes: files/folders ("directory" mode, PXAR + DIDX) and full disks
("machine" mode, a bootable raw image via VSS into FIDX). Browse and restore
for both, multiple PBS targets, scheduled jobs from the service, outbound-only
attachment to NimbusControl.

## Module layout (Go workspace)

`go.work` composes the modules; `gui/go.mod` `replace` directives bind them:

| Module | Role |
|---|---|
| `gui/` | The service (package `main`). Local API package in `gui/api/`, its own module, shared with the console. |
| `console/` | The console (package `main`, its own module): Wails window, tray, the bindings (each one local-API call). Frontend in `console/frontend/` (React/Vite). |
| `pbscommon/` | PBS protocol client: HTTP/2 backup/reader sessions, fixed/dynamic index (FIDX/DIDX), chunking (buzhash), PXAR read/write, catalog, `FIDXReaderAt`/`DIDXReaderAt` lazy chunk readers, upload rate limiting. The wire layer. |
| `snapshot/` | VSS snapshot creation (Windows) via `st-matskevich/go-vss`; `nop_snapshot.go` for non-Windows; diagnostics via the package-level `LogFn` hook (declared platform-neutral — see rule 3). |
| `imagebrowse/` | Userspace file browsing INSIDE image backups: GPT/MBR parsing + NTFS/FAT/exFAT read-only filesystems behind one `Filesystem` interface over an `io.ReaderAt`. Real mkfs-made images in `testdata/`. ReFS + BitLocker detected and refused with reasons. |
| `controlplane/` | NimbusControl attachment: enrollment, check-in loop, command drain, forward-only run reporting. **Stdlib-only by law** (rule 10). |
| `machinebackup/`, `directorybackup/` | Older standalone CLI paths. The GUI's inline implementations (`gui/backup_inline.go`, `gui/machine_backup_windows.go`) are what the app actually runs — when changing backup behavior, edit `gui/`. |
| `nbd/` | Linux-only Network Block Device tooling for mounting/restoring machine images. |
| `clientcommon/`, `pkg/` (`retry`, `security`, `logger`) | Shared helpers. |

## Compile views — the single most important thing to internalize

CI has failed repeatedly on this. Until V4-CONSOLE C3, `gui/` was one package
built twice, split by a `service` build tag, and a symbol had to exist in
every combination of that tag with `windows`/`!windows`. The console is its
own module now and the tag is gone, so the real programs are three, and CI's
Compile Views (S2) vets each:

1. **service, linux** — what the linter and `go test` see.
2. **service, windows** — what ships as `NimbusBackupSVC.exe`.
3. **console, windows** (with Wails' `desktop,wv2runtime.error,production`
   tags, from Build GUI's `wails build -webview2 error`) — what ships as
   `NimbusBackup.exe`.

`//go:build windows` vs `!windows` still split platform code in `gui/`
(`secrets_windows.go`/`secrets_nonwindows.go`, `tpm_windows.go`,
`machine_backup_windows.go`, …). A symbol referenced from a file with no
constraint must exist in both service views — see rule 3 and smoke S2, both
born from real breakage. `service.go` and `service_main.go` carry no OS
constraint (kardianos/service is portable), so the Linux view is a whole
program and the linter sees every caller.

### The lint trap

`gui/.golangci.yml` runs on Linux, `GOOS=linux`, no tags. Consequences:

* The service's linter sees the **`!windows`** view only. `windows`-gated
  files are never linted (only compiled by Compile Views and the Windows
  build job). The console is linted in its Windows view, the one it ships in.
* A `windows`-only caller does **not** satisfy `unused` for a symbol declared
  in a shared file. New shared/exported helpers need a Linux-visible caller
  (this bit `writeCatLog`; fixed by also calling it from `backup_inline.go`).
* Enabled: `errcheck`, `govet`, `ineffassign`, `staticcheck` (all checks incl.
  ST1005 error-string style), `unused`. `gosec` runs separately at
  `-severity high -confidence high` (G304/G204/G703 are the recurring ones;
  mirror existing `#nosec`/`_ =` patterns).

## Process model & config flow

`config.json` lives at `C:\ProgramData\NimbusBackup\config.json` and only
the service reads or writes it. The console binds one type, `Console`
(`console/console.go`, its own module), and every binding is one call to the local API
(docs/V4-CONSOLE.md): settings, jobs and PBS servers are written by the service
(`api_wrappers.go:SavePBSServerFromMap` etc.), read back sanitized
(`GET /status`, `GET /pbs/servers`), and the console has no fallback when the
service does not answer.

Progress/stats: the engine invokes `OnProgress`/`OnStats`/`OnComplete`
callbacks, which fill the run registry (`gui/api/runs.go`); the console polls
`/runs/active` and `/runs/recent` for every run, whatever started it. The
registry keeps 30 days of finished runs in `run_history.json`. Percent is 0..1
internally, 0–100 at the API boundary.

## The console's machine context and its six states

Every screen is drawn from one value, `machineContext`
(`console/frontend/src/lib/context.js`), computed from three facts the console
already has: the control server's status (`GET /control-plane/status`), the
read-only lock, and whether the service answers. No screen asks the question
again. `useMachineContext` refreshes it every 10 s.

| State | When | What the window shows |
|---|---|---|
| `service-down` | the service does not answer | one sentence and what to do, under the neutral name and mark; nothing else |
| `standalone` | no control server is set | the full product: Status, Back up, Restore, Setup, About |
| `enrolling` | a control server is set, the machine has no identity yet | "This computer is connecting to your management server", the last failure and when it retries; no fields |
| `managed` | a control server owns this machine | Status, Back up, Restore only when the organization's policy is known and permits it, About; no Setup |
| `managed` + `restrictUnmanaged` | the organization allows only its own managed jobs | as managed; an unmanaged backup is refused with a coded notice and the window offers the organization's jobs |
| `locked` | managed and `gui_read_only` | the header and the status page only |

`org_suspended` is a flag on managed and locked, drawn as a banner, not a
state. A standalone machine is never locked. Controls a person may not use are
not drawn, and the service refuses them too (docs/V4-LOCAL-API.md).
Opacity (R1): in every managed state the window shows "Storage", "Disk 1" and
the folder name, never a PBS host, datastore, namespace or backup id; the
render tests carry sentinel values and assert none appears
(`console/frontend/test/render.test.mjs`).

## Local API — the only cross-process boundary

A named pipe, `\\.\pipe\NimbusBackup`, package `gui/api/`
(docs/V4-LOCAL-API.md §3, since P1). The service creates it at start with
`FILE_FLAG_FIRST_PIPE_INSTANCE` (a process holding the name first fails the
start) and `PIPE_REJECT_REMOTE_CLIENTS`; its descriptor is owned by SYSTEM,
denies NETWORK, and gives INTERACTIVE read/write without the right to add
server instances (`pipe_windows.go`, `pipeSDDL`). HTTP/1.1, one request per
connection. The caller is identified from Windows per connection (the server
impersonates the client just long enough to open its token: user SID,
session, elevation, Administrators membership) and nothing a request says
about itself is consulted; a connection with no identity gets 401
(`auth.go`). The console opens the pipe at identification level and refuses
to send anything unless the pipe is owned by SYSTEM and served by the
process the SCM reports for the NimbusBackup service. `GET /caller` returns
the identity the service read. The shared token file, port 18765 and the
Origin check are gone. The `BackupHandler` interface (`server.go`) is the
contract the service implements.

| Route | Purpose |
|---|---|
| `GET /status` | Service status, the console's sanitized configuration view, security warnings |
| `GET /caller` | The caller's identity as the service read it from Windows (user SID, account, session, elevated, admin) |
| `POST /backup`, `POST /backup/cancel` | Start or stop a backup |
| `GET /runs/active`, `/runs/recent?days=N`, `/runs/{id}` | What is running and what ran (30 days, kept across restarts) |
| `GET /connections` | What this machine can reach |
| `GET /jobs`, `POST /jobs/create`, `/jobs/update`, `/jobs/delete/{id}` | Local scheduled jobs (whole) |
| `GET /pbs/servers`, `POST /pbs/save`, `/pbs/delete/{id}`, `/pbs/default`, `/pbs/fingerprint`, `/pbs/test`, `/pbs/discover` | PBS servers (no token on the wire), test, TOFU discovery and pin |
| `GET /disks`, `GET /exchange` | Machine-backup targets, Exchange detection |
| `POST /config/save` | Persist full config |
| `GET /controlplane/status`, `POST /controlplane/save` | NimbusControl attachment state / settings |
| `GET/POST /storage/identity` | Storage identity status and standalone approval |
| `POST /restore/query`, `/restore/job`, `/restore/control`, `GET /restore/job/{id}` | Browse and restore, by op name from one gated table (`gui/api/restore.go`) |

All inputs cross a typed JSON boundary; `exec.Command` uses fixed command
names; no shell/SQL surface.

## NimbusControl attachment (control plane)

The agent **dials out only** (CGNAT/Starlink-safe); the server never connects
in. `controlplane/` implements: enrollment (one-time org token → per-agent
32-byte secret, sealed by the secret store below), a server-cadenced check-in
loop (inventory up; command drain — `run_backup`; resolved policy set,
**fail-closed**), and forward-only run reporting with VSS-confirmed phases
(`preparing`/`running`/`vss_failed`/terminal + the PBS snapshot triple). Glue:
`gui/controlplane_glue.go`; the loop runs in the SERVICE (or a standalone
GUI). Alerting (failure/missed/VSS) is a **server** responsibility — SMTP was
removed from the client in 0.2.130 (`smtp_*`/`alert_email` keys are ignored).

Config flags a control server reads/toggles (sanitized — secrets never
returned): `upload_limit_mbps`, `usevss`, `exchange_aware`,
`exchange_log_truncation`, `control_server_url`, `control_cert_fp`. Read-only
posture surfaced: `GetSecurityWarnings()` (CPU speculation-control / Windows
Update staleness), `GetExchangeStatus()`, `QueryExchangeLogMode()`.

## Break-glass: emergency file restore

A managed agent that cannot reach NimbusControl keeps the policy it was last
given. When that policy has file restore OFF, a technician working an incident
can be locked out at the worst possible moment: the site is down, the control
server is unreachable for the same reason, and the MSP console cannot reach the
agent either. A full MACHINE restore is unaffected — it is not behind this gate
— but pulling individual files out of a backup is.

The escape hatch is a local flag, honored only during a real outage:

    reg add HKLM\SOFTWARE\NimbusBackup /v EmergencyFileRestore /t REG_DWORD /d 1 /f

Four properties make it a break-glass rather than a policy bypass:

* **HKLM, not HKCU** — setting it requires Administrator. A per-user key would
  let any logged-in user grant themselves the capability.
* **Inert while the server is reachable.** The flag is necessary but not
  sufficient: `controlplane.BreakGlassActive` also requires that the last
  successful check-in be older than `BreakGlassMinOutage` (15 minutes — several
  consecutive missed check-ins at the 120s default cadence, so a blip does not
  count). An agent that has NEVER reached the server qualifies, which is the
  restored-into-a-dead-network case. If the server answers and says no, the
  answer is no.
* **Loud.** Every activation is written to both the debug and backup logs
  (throttled to once per 5 minutes, since the gate is consulted per call) naming
  the last successful check-in, so the decision is auditable afterwards.
* **Visible.** `GetControlServerStatus` reports `break_glass_file_restore` so
  the UI can say the capability is on because the server is unreachable, never
  presenting it as an ordinary grant.

The residual risk is deliberate and accepted: an administrator on the box can
isolate it and set the flag. That is a local admin escalating locally, which no
userland control can prevent — the design goal is that they cannot do it
*silently*. Activations are reported to the server on the next successful check-in via the
`break_glass_file_restore` inventory field (NimbusControl
`docs/AGENT-API.md`), so the trail survives the machine.

## Security model (zero-trust posture)

* **Single privileged writer** — config writes are service-only.
* **Secrets at rest** — `secrets.go`: PBS token secrets AES-256-GCM sealed
  under a random DEK (`encv1:`). DEK wrapped by a protector chain,
  strongest-that-works, round-trip-verified at creation: **TPM**
  (`tpm_windows.go`, ncrypt PCP, RSA-2048) → **DPAPI machine scope** →
  **plaintext** (loudly logged fallback). Keys auto-upgrade to a stronger
  protector on load (DEK re-wrap only). Decrypt failure ⇒ empty secret +
  "re-enter", never a crash. `master.key` sits beside `config.json`.
* **Local API auth** — shared token, constant-time compare, DACL'd token file.
* **Enrollment secrecy** — the enroll token is one-time and wiped; the agent
  secret lives in the same sealed store; the server stores sha256 only.
* **Break-glass is auditable end to end** — an active local override is
  reported to NimbusControl in the check-in inventory as
  `break_glass_file_restore`. That is the only way the MSP ever learns it
  happened: the override is admissible precisely BECAUSE the server was
  unreachable, so the agent cannot tell anyone at the time, and the first
  reachable check-in is the first opportunity.
* **Untrusted path data** — PXAR entry names and filenames parsed out of a
  backup image never reach `filepath.Join` directly; `security.SafeJoin` /
  `SafeBaseName` screen them syntactically and then prove containment, so a
  crafted or corrupted image cannot write outside the restore destination.
  This matters most in the service, which restores as LocalSystem.
* **Residual risk** — malware on an already-compromised host can request
  DPAPI/TPM unwrap in-process; posture warnings make hardware-mitigation gaps
  visible but userland cannot fully close this.

## Backup engine

Windows image backups carry the enumerated volume GUID unchanged through VSS
creation and snapshot lookup. Mount paths (including directory mounts) are display
metadata, never bare drive letters to reconstruct. Missing or invalid snapshots
abort before index commit. Writer warnings identify actual nonzero writer errors;
a healthy Last error: No error line is not a warning. PBS reachability logs use
true, false, or unknown, matching inventory semantics.

* **Directory mode** — `backup_inline.go`: streams PXAR, DIDX dynamic chunking
  with dedup, junction/locked-file skip with reporting. Each selected folder is
  its own backup group. (The opt-in "split the first backup" feature was
  removed in `docs/V4-GUI-AUDIT.md` S1.)
* **What the directory writer does with each entry** (`pbscommon/reparse.go`,
  `pbscommon/pxar.go`; NimbusControl `docs/V4-BETA-FIXES.md` §13.2, F-71 to
  F-74). Every entry is classified from its attributes and, for a reparse
  point, its tag (read with `FindFirstFile`; Go's FileInfo hides it) BEFORE it
  is opened. The mode bits cannot do this: since Go 1.23 a junction is
  `ModeIrregular` and not a directory, exactly like a WOF-compressed file.
  - Name-surrogate reparse points (junctions, mount points, symbolic links):
    never followed, never archived; an expected skip. A junction's target is
    absolute, so inside a shadow copy it points at the live volume.
  - App execution aliases and AF_UNIX sockets: nothing to read; expected skip.
  - Online-only files (`RECALL_ON_DATA_ACCESS`/`RECALL_ON_OPEN`, or `OFFLINE`
    on a reparse point): never opened (opening downloads them); listed as
    online-only in the log, completion message and status sidecar
    (`skipped_online_only`); outcome `success_with_policy_exclusions` at best,
    reported to the server as Success. Not read errors.
  - Placeholder folders are traversed; WOF, dedup and on-device cloud files are
    read (their filter supplies the data); `OFFLINE` alone is read.
  - A read error after a file's length is in the stream zero-fills the rest
    and records a read error naming the offset; the run continues (R2).
  - On any read error the writer stats the backup root; if the root is gone
    (shadow copy deleted, share dropped) the directory fails with
    `ErrSourceUnavailable` and nothing is finalized (R3).
  - Size estimates and the split plan use the same classification (R4).
  Tests: `pxar_reparse_test.go` (every platform, injected attributes) and
  `pxar_reparse_windows_test.go` (real NTFS; CI job "Reparse Smoke (F-71)").
* **Machine mode** — `machine_backup_windows.go`: per physical disk, enumerate
  partitions, VSS-snapshot mounted volumes, stream raw + snapshot regions into
  a fixed 4 MB chunk pipeline → FIDX. 8 hasher/upload workers over a **128 MB
  elastic pipeline**; one **shared zstd encoder** across workers (per-chunk
  encoder construction was the dominant upload-path CPU/GC waste). Reader
  failures abort via `readerErr` **before** the index closes — a truncated
  image is never committed. Per-destination `TryLock` prevents concurrent
  sessions on one backup group. ETA is byte-based over the whole run, padded
  ×1.15, rendered as `≥` (instantaneous rates lie under chunk-reuse bursts).
* **VSS** — `snapshot/win_snapshot.go`: `SetBackupState(false, bootable,
  VSS_BT_COPY, false)` — **copy-only, component-less, writers participate**.
  App-consistent (SQL/Exchange writers freeze during `DoSnapshotSet`) but does
  **not** truncate logs, by design, so it never disturbs other backup
  products' chains. The whole snapshot life (create, backup callback,
  release) runs on ONE locked OS thread inside one STA COM apartment
  (NimbusControl V4-BETA-FIXES §3.2, ledger F-34), one go-vss snapshotter per
  volume (F-54). Another program's in-progress shadow copy is waited out
  (three attempts a minute apart) and never deleted: no `delete shadows /all`,
  no VSS service restart (F-42). Failures are described by
  `snapshot.DescribeVSSError` as `NAME (0xCODE) during Call: sentence`,
  decoding go-vss's hex-encoded text (F-43). Writers are read AFTER the
  snapshot exists, by state number so any display language parses (F-36); a
  failed writer is a WARN line and makes the run Warning. Lines go through
  `snapshot.LogFn` (INFO), `WarnFn` and `ErrorFn`.
* **Restore** — `restore_inline.go` (+ search/cache): snapshot tree browse,
  selective restore, metadata sidecar (`.nimbus_backup_meta.json`) with
  cross-host guard.
* **Bandwidth limit** — `pbscommon` `rateLimitedConn` token bucket on the
  session TLS socket; writes ≤1 KB bypass so HTTP/2 control frames aren't
  starved.
* **Exchange (application-aware)** — detection via the registry hive (2007→
  2019 incl. v15 minor refinement); `exchange_aware` runs a post-backup EMS
  health probe on success; `exchange_log_truncation` truncates the
  **supported** way — a diskshadow writer-participating full backup whose
  `end backup` makes the Exchange writer truncate committed logs; volatile
  shadow discarded. **Never** manual `.log` deletion. Every EMS/diskshadow
  command's outcome is logged with exit code.

## Browsing files inside image backups

Directory backups have a pxar catalog; image backups are raw disks (one
`*.img.fidx` per disk), so we parse the image ourselves:

* **`pbscommon.FIDXReaderAt`** — `io.ReaderAt` over a fixed index: index
  downloaded once, 4 MB chunks fetched on demand with an LRU, each verified by
  the active PBS key-scoped chunk digest (plain SHA-256 when unencrypted). Only chunks a read touches are fetched.
* **`imagebrowse`** — GPT (authoritative) / MBR (fallback) parsing; per-
  partition boot-sector sniffing (NTFS / exFAT / FAT / BitLocker via the
  `-FVE-FS-` OEM id). NTFS via go-ntfs (pure Go, read-only). Output shaped as
  `SnapshotEntry` so the same Browse tree renders both backup types.
* **Full-tree listing is a sequential $MFT scan** (`TreeLister`, the WizTree
  technique): stream $MFT once, rebuild paths from parent references — moves
  ~the MFT's size instead of a large fraction of the volume. The fast path is
  tested to produce the identical tree to the generic walk.
* **Capability interfaces** on an opened filesystem: `TreeLister`, `Planner`
  (exact $MFT extent plan for prefetch), `StreamLister` (ADS),
  `SecurityReader` (SecurityId→$Secure/$SDS with legacy inline-0x50
  fallback). The GUI type-asserts; a missing capability is exactly what greys
  the matching restore option, with the reason shown.
* **One restore workflow** — options are best-effort per file AFTER data
  placement: mtimes, then ADS, then the security descriptor LAST (a
  restrictive DACL could lock us out of a file we still need to write streams
  onto). Metadata failures warn; the data is already safe.
* **Not a mount.** No WinFsp/Dokan, no driver, no admin — pure in-process
  byte parsing. (`nbd/` is the separate Linux-only restore path.)
* **ReFS is deliberately unsupported** — no mature pure-Go parser exists and
  guessing at undocumented structures in a restore tool risks returning
  corrupt files. ReFS and BitLocker are refused with actionable messages.
* Used vs allocated: allocated from the partition table; used from the
  filesystem ($Bitmap / FAT / exFAT bitmap), bounded, reported as unknown
  rather than guessed.
* Portal-delegated browsing: the service answers `image_partitions` /
  `image_scan` / `image_dir` / `image_extract` over the agent command channel
  (same core, same `file_restore` policy gate); extractions upload as ZIP
  artifacts, **data-only by design** (no ACLs/ADS in browser downloads).

## Why there are no native file dialogs

Wails native dialogs take an uncatchable **native COM fault** in this app: the
process dies outright — tray icon and all — no Go panic, nothing in logs,
nothing `recover()` can intercept, in BOTH processes. The picker is rendered
in the webview (`components/PathPicker.jsx`) over three plain Go methods
(`ListDrives`, `ListFolders`, `CreateFolder`) plus `DefaultSaveDir`. Pure Go +
DOM: no COM, no shell APIs, no way to fault the process. See rule 8.

## i18n & error codes

* Frontend: `gui/frontend/src/i18n/translations.js` — **fr / en / es at full
  key parity** (395 × 3 at time of writing), enforced mechanically by
  `npm run i18n-audit` (`scripts/i18n-audit.mjs`), which also fails on
  hardcoded strings in JSX and runs as `prebuild` before every frontend
  build. It found 66 hardcoded strings on first run.
* Frontend layout (GUI audit S2): `src/App.jsx` composes `hooks/` (state,
  and every call to the service through `lib/bindings.js`) and
  `screens/<name>/` (one component per file, rendering only its props).
  `npm test` renders every screen component from a fixture and compares its
  text with `test/render.snapshots.json`; it also fails a screen that calls
  the service and any JavaScript file over 250 lines.
* Backend: all user-facing Go errors are canonical `[NB-xxxx]` codes
  (`errcodes.go`): `1xxx` config, `2xxx` backup, `3xxx` restore/search. Logs
  record code + stable English base (grep-able, language-independent); the
  GUI's `localizeMessage()` swaps the base per `err_NBxxxx` keys, preserving
  any ` :: <detail>` suffix.

## Theming, font size, accessibility

Proxmox-flavored utilitarian UI, 3px radius, deliberately the **same
appearance model as the NimbusControl portal** so both surfaces match:

* `data-theme` = light|dark|(absent=auto/OS) — structural colors.
  `data-accent` = orange(default, absent)|pink|forest|sky — accent-family
  variables ONLY, two shades each (brighter on light, muted on dark) so dark
  mode is never blinded. Default accent Proxmox orange `#e57000`.
* `data-fontsize` = small|medium|large via CSS `zoom` on `<html>`
  (WebView2-only technique; this app runs nowhere else). **OpenDyslexic**
  (OFL-1.1, bundled via `@fontsource`) is the global font at all sizes — zero
  runtime network dependency, ships in the MSI.
* Zero flash of wrong theme/size: an inline `<head>` script applies both
  localStorage keys before first paint; `HeaderControls.jsx` owns changes.
* One control type for Theme/Font Size/Language: `components/Dropdown.jsx`,
  side by side in normal document flow.
* Token law, `.tab-content` law, and the header-positioning law are rules 7
  and 7a below — each earned by a real regression.

## Logging

One module, `gui/logging.go` (the per-build file name is the only thing
`logging_variant_*.go` decides); files under `C:\ProgramData\NimbusBackup\`
(`service-*.log`, `backup-*.log`, per-run `backup-<ts>-<id>.log`).

Levels, same names and order as the server's `Core\Log`:

| Writer | Label | Suppressed by |
|---|---|---|
| `writeTraceLog` | `TRACE` | level above TRACE; a server debug window never lowers to TRACE (one line per check-in: `controlplane.LogTrace`, 2026-09-27) |
| `writeCatLog` / `writeDebugLevelLog` | `DEBUG` | level above DEBUG, unless the category was enabled at launch (`-logcat pbs,chunks,security,api\|all`) |
| `writeInfoLog` | `SERVICE` | never below INFO (the settable floor) |
| `writeWarnLog` | `WARN` | never |
| `writeErrorLog` | `ERROR` | never |
| `writeBackupLog` | `BACKUP` | never -- it is the run's own record |

The level comes from `HKLM\SOFTWARE\NimbusBackup\LogLevel` (TRACE, DEBUG,
INFO; default INFO), and is lowered to DEBUG while the control server's
per-machine debug deadline is in the future (`debug_until` on check-in,
V4-RUN-AUDIT §4.3). The deadline is enforced here, so debug ends on time with
no server contact. `writeInfoLog` was called `writeDebugLog` while writing at
INFO; renamed 2026-09-22.

WARN and ERROR lines are also queued for the control plane
(`gui/logqueue.go`, service build only; V4-RUN-AUDIT §4.1): persistent,
bounded by count and bytes with a reported drop count, rate-capped per
component, delivered with the check-in and trimmed by the server's ack. Lines
are redacted (`redactLogLine`) before they are written or queued.

The `controlplane` package logs through `controlplane.SetLogger`, installed as
`controlplaneLog`, so its lines keep their severity; the stdlib `log`
redirect (`logredirect.go`) remains the catch-all for third-party output, at
INFO. `pbscommon.DebugLogFn` and `snapshot.LogFn` route shared-package
diagnostics into the same log so nothing prints into the void in a service;
`snapshot.WarnFn` and `snapshot.ErrorFn` carry the snapshot package's
failures at their own level, so they are queued for the server with the run's
uuid (they were INFO and never left the machine: ledger F-36).

Emission discipline is `docs/V4-RUN-AUDIT.md` §5 in the server repository: log
changes, not polls; collapse repeats (`controlplane.repeatGate`, `sayOnce`).

## Build & release

* `wails.json` `productVersion` is the release version.
* CI (`.github/workflows/build-and-release.yml`) on `v*` tags and PRs:
  check-deps → **security** (gosec ×2 + golangci-lint) → **test** →
  build-cli (3 OS) / build-gui (Windows: Wails GUI + service build with a
  goversioninfo `.syso` so `NimbusBackupSVC.exe` carries proper version
  metadata — an AV-false-positive mitigation) → **release** (tag-gated:
  archives, SHA256SUMS, Sigstore build-provenance attestation, VirusTotal
  links gated on 0 detections, generated notes).
* MSI via WiX (`installer/wix/`), incl. the KEEP_CONFIG uninstall dialog.
* Release flow: bump `wails.json`, commit, tag `vX.Y.Z`, push tag. A failed
  release is fixed **on the same version**: commit the fix, force-move the
  tag (rule 17).

---

# Part II — Development rules

Non-negotiable laws. A change that violates one is wrong even if it works.
Where a rule has a war story, it is cited — these are not hypotheticals.

1. **Never commit a torn or truncated backup.** Reader failures abort the
   pipeline **before** the index closes; per-destination `TryLock` forbids
   concurrent sessions on a group; run reporting is forward-only with
   VSS-confirmed phases. A loud failure beats a quiet lie — data safety
   outranks everything else in this document.
2. **The service is the single writer of `config.json`.** GUI paths delegate
   through the local API when a service is present. New settings follow the
   delegation path or they don't ship.
3. **Every referenced symbol must exist in all three real compile views**
   (linux+GUI, windows+GUI, windows+service — linux+service is not a
   shippable configuration). Declarations shared code depends on live in
   platform-neutral files; `windows`-only files hold only `windows`-only
   symbols. This applies to test files too: a `runtime.GOOS` skip does not
   stop the compiler. Both directions have burned us: `snapshot.LogFn`
   declared in a `windows`-gated file broke the entire Linux CI leg at
   v0.2.150 (test AND security jobs — lint compiles too); `unused` fails
   shared symbols whose only caller is `windows`-gated (`writeCatLog`).
   Smoke S2 exists to catch this class pre-push.
4. **VSS snapshots are copy-only and writer-participating** —
   component-less, never log-truncating, so we never disturb another backup
   product's chain. Exchange log truncation is exclusively the supported
   diskshadow path; manual `.log` deletion is forbidden.
5. **User-facing errors are `[NB-xxxx]` codes.** Logs keep the stable English
   base; the GUI localizes. No hardcoded French (or any language) in Go —
   that cleanup is done and stays done.
6. **i18n parity is enforced, not promised.** fr/en/es at equal key counts;
   no strings in JSX bypassing `t()`; `i18n-audit` gates every frontend
   build. (The multi-server table once shipped hardcoded French and ignored
   the language selector entirely; the audit found 66 such strings.)
7. **Theming via tokens only; accents are overlays, not palettes.** A literal
   color in a component rule is a review rejection. Accents override only the
   accent-family variables with per-base shades (full standalone accent
   palettes blinded a dark-mode user once — do not reintroduce them).
   7a. **Load-bearing UI laws:** `.tab-content{display:none}` +
   `.active{display:block}` is what makes the top tabs work — it was dropped
   in a theme rewrite once and every pane rendered stacked; check it first if
   tabs "do nothing". No `position:absolute` controls in the header (caused a
   real overlap of theme toggle over language switcher).
8. **No native COM dialogs. Ever.** `wailsruntime.SaveFileDialog` /
   `OpenDirectoryDialog` kill the process with an uncatchable COM fault (both
   processes; observed repeatedly). The webview PathPicker is the only
   sanctioned picker.
9. **The local API is the only cross-process boundary.** Shared token,
   constant-time compare, DACL'd token file; typed JSON in; fixed
   `exec.Command` names; secrets never in responses.
10. **The agent dials out; nothing dials in.** Enrollment tokens are one-time
    and wiped; per-agent secrets live in the sealed store; policy resolution
    is fail-closed when the server is unreachable. `controlplane/` stays
    **stdlib-only** — it is the security-critical module and its supply chain
    stays empty. New dependencies anywhere require written justification in
    this file.
11. **Secrets are sealed or absent.** Everything sensitive at rest goes
    through the `encv1:` DEK chain (TPM → DPAPI → loud plaintext fallback),
    round-trip-verified, auto-upgrading. Decrypt failure means "re-enter",
    never a crash. Nothing secret in code, logs, or commits — a PAT and PBS
    credentials have leaked into logs before; rotation is standing hygiene,
    prevention is the law.
12. **The user picks the partition — always.** Auto-selecting the first NTFS
    volume put people inside WinRE. `ListVolumePartitions` returns every
    partition with filesystem + sizes; `partIndex < 1` is an error, never a
    default.
13. **Space safety before bytes move.** Downloads/restores compute
    usage-after: BLOCK if it won't fit, WARN at ≥90%. Restore metadata is
    best-effort AFTER data placement — mtimes, then ADS, then the security
    descriptor LAST (a restrictive DACL could lock us out of a file we still
    need to write). An over-cap folder errors rather than silently partial.
14. **Image browsing is read-only forensics, and image paths are untrusted
    input.** No mounts, no drivers, no writes to the image, and no guessing:
    unsupported (ReFS) or locked (BitLocker) filesystems are refused with the
    reason. A restore tool that guesses at structures returns corrupt files
    with a straight face. Names taken from an image's own directory entries
    are attacker- or corruption-controlled — nothing in NTFS/FAT on disk
    forbids a separator or a `..` component, and `filepath.Join` RESOLVES
    `..` rather than rejecting it — so every join of backup-derived path data
    goes through `security.SafeJoin`, never `filepath.Join`.
15. **Every feature ships with tests, and CI runs them.** The smoke ledger
    (Part III, Phase 1) is law: a smoke test listed there is either green in
    CI or has an open phase item; "passes locally" is not a state. Red main
    is an incident. The class of bug a smoke would have caught, found in the
    field, adds that smoke in the fix commit.
16. **Windows-only behavior claims require Windows validation.**
    Compile-clean ≠ works: VSS, DPAPI/TPM, registry, diskshadow, icacls, and
    Exchange paths lint on Linux but prove nothing there. What can run on a
    `windows-latest` runner runs there (see smokes S6–S9); what needs real
    hardware (Exchange, TPM presence, boot-verify) is called out as a manual
    acceptance item, never silently assumed.
17. **Releases are tags, and a failed release keeps its number.** Artifacts
    come only from the tag workflow (attested, checksummed, VT-gated). When a
    tagged release fails CI, fix on the same version and force-move the tag —
    version numbers mark what shipped, not how many attempts it took.
18. **Docs move with code.** A change that alters behavior described in
    README / ARCHITECTURE / CONTROL-PLANE / the NimbusControl AGENT-API
    updates the doc in the same commit. This file's "current version" line
    and Phase 0 are part of that contract.
19. **Recurring/scheduled behavior goes through one shared primitive, never
    a bespoke timer.** `controlplane.NextAligned` is the single place "wait
    for my next turn on a server-assigned interval+offset" is computed;
    every recurring background task — the check-in loop, the
    PBS-connectivity poller — calls it rather than rolling a raw
    `time.After(interval)` loop. A naive per-task ticker resynchronizes an
    entire fleet after a shared restart event (a mass Windows Update reboot
    puts every agent back on an identical clock); epoch-aligned scheduling
    makes that free, once, for every future scheduled task, instead of a
    problem each new one has to solve again. Before adding a new recurring
    task, check whether existing code already performs the underlying work
    and only needs a schedule change: the PBS-connectivity check itself was
    not new work when its polling was decoupled from the check-in cadence
    (v0.3.1) — `pbscommon.PBSClient.CheckConnectivity` (via
    `cpCheckPBSReachability`) had existed since the original PBS-status
    feature; only its caller and cadence moved, into one dedicated file
    (`gui/controlplane_pbspoll.go`), not scattered across whatever pages or
    handlers happen to care about PBS status.
    19a. **Keep three layers separate: UI action, client scheduling, server
    directive.** A button click (`App.TestPBSConnection`) is a one-shot user
    action and must never be conflated with a recurring background poll
    just because both happen to use the same underlying client type. A
    client-side scheduler (`controlplane_pbspoll.go`) owns *when* a
    recurring task runs; it does not decide *whether* or *how often* — that
    is a directive the server hands down at check-in
    (`CheckinResponse.PBSPollIntervalSeconds/OffsetSeconds`) and the client
    applies without local override logic. Collapsing these into one
    function or one file is how a manual test action and a fleet-wide
    background poll end up accidentally sharing failure handling, timeouts,
    or logging that only makes sense for one of them.

---

# Part III — Roadmap

Phases are strictly ordered; each phase's exit criteria gate the next. Every
item lands with rules 1–18 applied.

## Phase 0 — Current state (shipped, v0.2.150)

Verified by CI on every tag; delivered since the fork:

* Service-as-brain architecture: single-writer config, authenticated local
  API with DACL'd token, live service-mode progress/stats, scheduled jobs,
  VSS cleanup at start.
* Secrets: `encv1:` AES-256-GCM under TPM→DPAPI→fallback chain with
  auto-upgrade.
* NimbusControl attachment: enrollment, check-in/command/policy loop
  (fail-closed), forward-only VSS-phase run reporting; SMTP alerting removed
  in favor of server-side alerts; portal-delegated image browsing over the
  command channel (data-only ZIPs).
* Engine: directory (PXAR/DIDX, auto-split) + machine (FIDX, 4 MB pipeline,
  shared zstd encoder, 128 MB elastic buffer, abort-before-index-close);
  upload rate limit; honest byte-based ETA; VSS diagnostics through
  `snapshot.LogFn` (nothing prints into the void in a service).
* Image browse/restore: GPT/MBR + NTFS/FAT/exFAT read-only stack, $MFT
  fast-tree with plan-driven prefetch, ADS + security descriptors, unified
  restore ordering, partition picker law, ReFS/BitLocker refusals.
* UI: full theme system (base + accent overlays, font sizes, OpenDyslexic),
  webview PathPicker (COM dialogs retired), fr/en/es i18n with the audit
  gate (395 × 3), `[NB-xxxx]` error codes.
* Release engineering: tag-driven pipeline with gosec + golangci-lint gates,
  provenance attestation, checksums, VT-gated links, MSI with KEEP_CONFIG
  uninstall, service `.syso` version metadata.

Known debts entering Phase 1: **CI executes tests for only two of the
workspace's modules** (`gui`, `controlplane`) — `pbscommon`, `imagebrowse`,
`snapshot`, and `pkg/*` suites exist but never run in CI (GOWORK=off +
per-module `go test` means dependencies compile, their tests don't);
cross-view compile breakage is caught only when the matching CI leg happens
to run (rule 3's war story); MSI install/uninstall is a manual doc
(`MSI_UNINSTALL_TEST.md`); machine-image restore has never been
boot-verified end-to-end; Authenticode signing pending (SignPath).

## Phase 1 — CI truth: the smoke-test ledger (shipped)

The control server's lesson, imported: its HTTP smoke suite found a role that
every unit test swore worked and that had never existed in the database. The
client's equivalent blind spots are below. **This table is the authoritative
ledger of smoke tests that must be in CI**; each row is either green in CI or
an open item — no third state.

**0. CI did not run on the default branch.** Before anything else: the
workflow triggered on `main`/`develop`/`github-release` and `v*` tags, but the
default branch is `master`. Every historical run was a tag run, so the entire
suite only ever executed at release time — which is how a Linux build break
reached the v0.2.150 tag instead of failing the commit that caused it. A smoke
ledger is worthless behind a trigger that never fires; `master` and PRs to it
now run every gate.

| # | Smoke test | Proves | Runner | Status |
|---|---|---|---|---|
| S1 | **Workspace test sweep** — `go test -race` across `pbscommon`, `imagebrowse`, `snapshot`, `clientcommon`, `pkg/*`, `gui/api`, and the CLI modules | The protocol layer, filesystem parsers and shared helpers pass on every push; also the only Linux compile check `nbd/`, `directorybackup/` and `machinebackup/` get | ubuntu | **green** |
| S2 | **Compile-view smoke** — `go vet` on `gui/` for linux+GUI, windows+GUI and windows+service | No symbol referenced in shared code is missing from a shippable compile view — the v0.2.150 `snapshot.LogFn` failure class, in seconds instead of at tag time. The two Windows views were previously proven only by the Windows build, 20 minutes later and behind other gates | ubuntu | **green** |
| S3 | **Local API smoke** — the real server on a real listener through the real `authMiddleware`: token absent/wrong/prefix/suffix, browser-`Origin` refusal, 1 MiB body cap, every route's auth + method gate, jobs/PBS/config/controlplane delegation, progress relay round-trip, handler-error propagation | The auth gate and every JSON contract the GUI and NimbusControl depend on, at the wire level rather than via direct method calls | ubuntu | **green** (10 tests) |
| S4 | **Control-plane loop smoke** — enroll → check-in → command drain → forward-only report, incl. 429 retry | The agent↔server contract in `docs/AGENT-API.md` survives refactors | ubuntu | **partial** — runs in CI as `controlplane` unit tests; explicit fail-closed-policy and cert-mismatch assertions still to add |
| S5 | **Image-browse fixture smoke** — real mkfs NTFS/FAT12/16/32/exFAT images in `imagebrowse/testdata`: partition parse → list → $MFT fast-tree ≡ generic walk → extract → ReFS/BitLocker refused. Plus `parser_robustness_test.go`: ~2,300 mutated images and adversarial geometries must fail, never panic, hang, or allocate from image-controlled sizes | The restore-side parsers against ground-truth filesystems AND against hostile ones — a backup image is untrusted input | ubuntu | **green via S1** (previously never executed) |
| S6 | **PXAR/index round-trip** — writer→reader byte-for-byte over a fixture tree, selective extract, virtual files; chunker determinism + size distribution; FIDX spans/EOF/bad-magic; catalog round-trip | The wire formats we write are the ones we can read back — the writer builds every directory backup and the reader is what a restore runs, so a disagreement means backups keep succeeding and only the restore fails | ubuntu | **green** — completed by the writer→reader round trip; S1 also found the chunker suite was measuring zeros (below) |
| S7 | **Secret-store smoke (Windows)** — seal/unseal through the real chain, corrupt/tampered/foreign-key degradation to "re-enter", protector auto-upgrade preserving the DEK | Dev rule 11 on real Windows crypto. Runners have no TPM, so the load-bearing assertion is that the chain does **not** fall through to `plaintext` | windows | **green** |
| S8 | **Artifact identity + local API (Windows)** — the named pipe (V4-LOCAL-API P1): the service sees the client's own token, a non-elevated client as `elevated=false`, a process holding the pipe name stops the service's listener, remote clients are refused (each defense alone, against a reachable control), the console refuses a server that is not SYSTEM's service and sends it nothing, a request claiming an identity gets its token's; the descriptor is the spec's. Shipped binaries exist, are plausible, and `NimbusBackupSVC.exe` carries CompanyName/ProductName/ProductVersion | The boundary to the SYSTEM service decides from Windows identity, and the `.syso` AV-false-positive mitigation has not silently stopped linking | windows | **pipe half new in P1** |
| S9b | **Provisioned MSI smoke** — build a preconfigured MSI from a profile, install it, assert the payload lands where the service looks; assert a malformed profile fails the BUILD; assert the stock MSI carries no profile | The provisioning contract end to end, and that one org's enrollment token cannot ship to every customer | windows | **green, non-blocking** |
| S9 | **MSI install/uninstall smoke** — `msiexec /qn` install → service registered + binaries present → uninstall with `KEEP_CONFIG` both ways → config preserved / removed accordingly | The installer customers actually run, and the uninstall contract that a customer's PBS credentials survive unless they say otherwise | windows | **green, non-blocking** — advisory until it has a track record on hosted runners |
| S10 | **VSS snapshot smoke (Windows)** — real snapshot through the production path; asserts the 0.2.150 diagnostics reach `LogFn`, then the lifecycle and cleanup | The most privileged thing the product does. The diagnostics assertion holds even where a runner refuses to snapshot — silence means the "prints into the void in a service" regression is back | windows | **green, non-blocking** — same reason |
| S11 | **Frontend gate, early** — `npm run i18n-audit`, the screen render tests (`npm test`) + full frontend build on ubuntu | Parity/hardcoded-string violations fail in a minute on a cheap runner instead of 20 minutes into the Windows Wails build, where the audit previously only ran as a `prebuild` hook | ubuntu | **green** |
| S12 | **CLI start smoke** — every `dist/proxmoxbackup-*` runs `-h` on its build OS under a portable watchdog; empty output or a startup crash fails | Cross-compiled binaries at least start (init panics, missing dynamic deps) before they reach a customer | all three | **green** |

Explicitly **out of CI**, and labeled rather than pretended: full machine-image
restore with `nbd` map + boot-verify (needs a real PBS + KVM lab — Phase 3),
Exchange health/truncation behavior (needs a real Exchange host — rule 16), and
TPM-present protector paths (runners have no TPM; S7 covers the DPAPI leg, the
TPM leg is a lab checklist item).

### What the ledger found on its first run

Landing S1 immediately produced the thing it was built to produce — bugs in
code CI had never executed:

* **The `snapshot` suite did not compile on Linux at all.** `snapshot_test.go`
  carried no build tag but referenced `SymlinkSnapshot` and
  `getAppDataFolder`, which exist only in the `windows`-gated file. The tests
  guarded themselves with *runtime* `runtime.GOOS` skips, which do not stop the
  compiler. Split into `snapshot_windows_test.go`; the module now builds and
  passes on Linux for the first time. This is dev rule 3 in the test tree
  rather than the source tree — the same class, one directory over.
* **`pkg/logger` failed 4 of its 5 tests.** `Init(w, level)` was wrapped in
  `sync.Once`, so every call after the first silently discarded its writer and
  level. Not merely a test artifact: any process that re-initializes its logger
  (after loading config, or a service restarting its sink) would keep writing
  to the original destination with no error anywhere. `Init` now rebinds, with
  the global held in an `atomic.Pointer` so `Get()` racing `Init()` is
  race-clean. Nothing in the workspace imported this package; it was deleted in Phase 4,
  logging being `writeInfoLog`/`writeBackupLog`/`writeCatLog` in `gui/`. The
  fix still mattered on the way out — shipping a helper whose entry point
  ignores its arguments is worse than either adopting or removing it.

* **`pbscommon`'s chunker suite measured nothing.** `chunkData` read
  `c.chunk_size` after `Scan` returned — but `Scan` zeroes `chunk_size`, the
  rolling hash and the window immediately before returning a boundary, so
  every chunk measured 0. The min/max and average-size tests failed once they
  finally ran; worse, `TestChunkerDeterministic` had been *passing* the whole
  time, because two runs of all-zeros compare equal. The chunker itself is
  fine: reading the boundary from `Scan`'s return value shows a 912 KB average
  against a 1 MB target over 114 chunks, which is what a content-defined
  chunker should look like. A green test that asserts nothing is worse than a
  missing one — it buys false confidence in the dedup layer.

### Security review findings

A follow-on audit of the paths Phase 1 had just made testable:

* **Volume-file restore could write outside the destination (fixed).** The
  image-restore path joined filenames taken from the image's own $MFT / FAT
  directory entries straight onto the destination. The PXAR path guards this
  exact class explicitly; the image path did not. The parsers reject a
  component equal to `..`, so a well-formed volume was never affected — but
  nothing rejected a separator INSIDE a name, and a crafted or corrupted
  image can carry `..\..\..\Windows\System32\evil.dll` in a name field,
  because that is a Windows API restriction rather than an on-disk format
  one. `filepath.Join` then resolves the `..` instead of refusing it. The
  service performs delegated restores as LocalSystem, so the ceiling was an
  arbitrary write as SYSTEM. Now routed through `security.SafeJoin` /
  `SafeBaseName` (flattening does not sanitize: `Base("..")` is `".."`).
  Refused entries are counted and reported separately from metadata
  warnings — a refused file was NOT restored, and saying otherwise would be
  a lie about backup contents.
* **PBS certificate pinning was skippable on resumed sessions (fixed).**
  `pbscommon` pinned via `VerifyPeerCertificate`, which is not invoked when a
  TLS session is resumed — while `controlplane` already used
  `VerifyConnection` for precisely that reason, with a comment saying so. The
  same defect class, ruled on in one module and not the other. Now both use
  `VerifyConnection`. Nothing sets a `ClientSessionCache` today, so this was
  defence in depth rather than a live hole; the unpinned branch also gained
  an explicit TLS 1.2 floor.
* **A certificate pin mismatch was retried for 40 seconds (fixed).** The
  control-plane retry ladder treated every transport error as transient. A
  pin mismatch is permanent — the certificate will not become the pinned one
  by waiting — so under an active MITM the agent hammered the impostor on
  every cycle while delaying the error an operator needs to see. Now a
  sentinel (`ErrCertPinMismatch`) marks it non-retryable. Side effect: the
  controlplane suite went from 60s to under 4s, because the pre-existing pin
  test had been walking that ladder.
* **"Fail-closed" was true only at startup — DECIDED: policy persists.** The
  agent denies everything before its first check-in, but once a capability is
  granted it stays in force while the server is unreachable. The mechanism to
  bound that exists (`Agent.PolicyMaxAge`, tested both ways) and is
  deliberately left OFF: an org's policy is the org's decision, and expiring
  it during an outage would revoke a capability at exactly the moment an
  incident makes it necessary — the times the control plane is unreachable
  correlate hard with the times a restore is needed. The narrow risk it left
  (an isolated machine keeps a capability an admin has since revoked) is
  addressed by making the override explicit and auditable instead — see
  break-glass below.
* **The policy did not cover the local image browser (fixed).** `file_restore`
  gated PXAR browse/restore and the PORTAL-delegated image path, but the
  GUI's own image browse and extract methods — `ListVolumePartitions`,
  `ListVolumeFiles`, `ListVolumeDirectory`, `DownloadFilesFromVolume`,
  `RestoreFilesFromVolume`, all bound straight to the frontend — checked
  nothing. An org that switched file restore off still had every one of those
  files reachable from the machine's own UI, which is the same capability on
  the same data. All five now consult `ControlPolicy()`.
* **A crafted exFAT boot sector could OOM the process (fixed).** The spec
  bounds a cluster to 32 MB — `SectorsPerClusterShift` may not exceed
  `25 - BytesPerSectorShift` — but the parser bounded
  `SectorsPerClusterShift` alone at 25, which is not the same check.
  `bpsShift=9` with `spcShift=22` yields a 2 GB `clusterSize` that passed
  every later validation, and the reader allocates a whole cluster per read
  (`readRun`, `readDirBytes`, `ExtractFile`). A 64 KB crafted boot sector was
  enough to get the process OOM-killed; with the old check restored the
  regression test dies with `signal: killed`, with the fix it passes in
  milliseconds. Browsing an image must survive a corrupted one — this is the
  DoS half of dev rule 14.
* **A crafted FAT boot sector could hang the process (fixed).** `UsedBytes()`
  walks `countOfClusters`, which came straight from the BPB. A volume can
  declare `totalSectors = 0xFFFFFFFF` while carrying a 32 KB FAT, yielding
  ~4.3e9 declared clusters — so browsing one corrupt image looped for
  billions of iterations and never returned. A cluster with no FAT entry does
  not exist, so the FAT's own size is the real bound; the declared count is
  merely a claim, and is now clamped to what the FAT can address (the FAT
  *type* is left as parsed, so a legitimate volume is never reclassified).
  Found by CI, not locally: the case completed inside the watchdog on the
  sandbox and blew past 20s on the runner, which is precisely why the harness
  drives every image under a watchdog rather than just a panic recover.
  Verified against the real mkfs FAT32/exFAT fixtures afterwards — clamping
  must not change what a good volume reports.
* **The rest of the parsers held up.** ~2,300 mutated images plus deterministic
  adversarial geometries (integer overflow in `numFATs * fatSize`, volumes
  claiming more space than the image holds, root clusters past the end,
  truncated volumes) produced no panic, hang, or unbounded allocation. Cluster-
  chain traversal already has cycle detection and bounds in both FAT and
  exFAT, and the large reads are capped (`maxFAT`, `exMaxBitmapBytes`,
  `exMaxDirBytes`, `exMaxChainCluster`). That is a real negative result, and
  it is now a permanent test (`imagebrowse/parser_robustness_test.go`, ~8s in
  S1) rather than a one-off audit. The first version of that fuzz reached only
  5.6% of the parsers because it never satisfied the filesystem sniffer —
  coverage was checked precisely because a fuzz that bounces off validation
  proves nothing, which is the same failure mode as the chunker test above.
* **Dependencies.** `npm audit` reports one high and one moderate against the
  frontend toolchain (vite `server.fs.deny` bypass on Windows alternate
  paths, launch-editor NTLMv2 hash disclosure via UNC, esbuild dev-server
  request forgery). All are DEV-SERVER only — the shipped artifact is a Go
  binary with pre-built embedded assets — but they are live risks on a
  Windows developer workstation running `wails dev`. On the Go side the
  `gui` module still pins `golang.org/x/net v0.12.0`, which predates the
  HTTP/2 Rapid Reset and CONTINUATION-flood fixes (`pbscommon` is on
  v0.23.0), and the Wails library (v2.8.0) trails the pinned CLI (v2.12.0).
  Scheduled with the Phase 4 dependency review; none is reachable from
  untrusted input in the shipped agent today.

S2 also corrected this document. It was first written to check **four**
views ({GUI, service} × {windows, linux}), and the linux+service leg failed
immediately with `undefined: NimbusService` — not a defect, but an artifact
of asserting a configuration that cannot exist: the service is a Windows
service, so on Linux there is neither a service implementation nor a `main()`.
The rule and the job now describe the three views the product actually ships.
A gate that fails on an impossible configuration teaches people to ignore
gates.

Both bugs had been in the tree, untested, across many releases. Neither was
reachable by any gate that existed before this phase.

Exit criteria met: every row is green-in-CI or consciously deferred with a
reason; the `test` job no longer stands for a tenth of the workspace; a rule-3
violation cannot reach a tag build again; and the gates run on the branch
development actually happens on.

## Phase 2 — MSI provisioning pipeline (client side shipped)

A technician images a machine and walks away, instead of typing a URL and a
token into a GUI on every endpoint. The contract is `docs/MSI-PROVISIONING.md`
— **version 1, frozen**, and the interface NimbusControl's Phase 6 implements
against. It did not exist before this phase; the client side defines it.

Shipped:

* **Profile format and parser** (`controlplane/profile.go`). https-only
  control URL, one-time org enrollment token, optional SHA-256 pin normalized
  from whatever colon-grouping was pasted, optional default backup mode.
  Unknown fields are a HARD error — a field this build does not understand may
  be load-bearing on the server, and half-applying a security profile is worse
  than refusing it. That makes adding a field a version bump, deliberately.
* **Ingestion** (`gui/provisioning.go`), run by the SERVICE before enrollment.
  Two rules, both because violating them fails silently: an already-enrolled
  agent is never re-pointed (an in-place upgrade re-delivers the same profile,
  and a machine that has been backing up for a year must not change allegiance
  quietly), and the token is destroyed on every path — applied, refused, or
  discarded — because leaving it to "retry later" turns a provisioning artifact
  into a permanent credential on the endpoint (rule 10).
* **Build pipeline** — `scripts/build-provisioned-msi.ps1` plus a WiX component
  behind a preprocessor guard, so the stock MSI is unchanged when no profile is
  supplied. The script validates with `controlplane/cmd/profilecheck`, which
  calls the agent's own parser: build-time and run-time cannot disagree about
  what a valid profile is, and a broken profile fails on the MSP's workstation
  rather than at first boot on a customer endpoint.
* **S9b** covers the preconfigured variant end to end, including the assertion
  that would otherwise fail silently — that the STOCK installer carries no
  profile. A stock MSI shipping one org's token to every customer has no
  symptom until it is someone else's incident.

Deliberately NOT claimed: `signature` is reserved and unverified. Verifying it
needs a trust anchor the agent would have to hold before it has ever contacted
the server, which is the distribution problem the installer signature already
solves. The integrity boundary is Authenticode on the MSI (Phase 4), and the
contract says so in those words rather than implying a control that is not there.

Remaining for exit: a lab-VM run proving a downloaded profile enrolls itself
on first service start against a real control server — S9b proves the payload
arrives and is intact, not that enrollment completes. The server side
(NimbusControl Phase 6) now generates profiles per org and is shipped, so the
cross-repo contract is closed on both ends and only the end-to-end demo is
outstanding.

## Phase 3 — Engine correctness milestones

1. **Multi-volume single-snapshot-set** — machine backup currently snapshots
   each volume in a separate VSS set (separate instants); a database split
   across volumes (SQL data on D:, logs on E:) is torn across volumes.
   Requires extending go-vss to `AddToSnapshotSet` all volumes before one
   `DoSnapshotSet`. Single-volume layouts are unaffected today.
2. **Restore acceptance** — the one milestone never exercised end-to-end:
   machine-image restore via `nbd` map + boot-verify in the PBS+KVM lab, as
   a documented, repeatable runbook (out-of-CI by declaration above).
3. **CBT read-time skip** — stays out of scope: upload-side dedup already
   handles unchanged chunks; a read-time skip needs a signed kernel filter
   driver.

Exit: split-volume test case captures one instant; a machine image restored
and booted, with the runbook committed.

## Phase 4 — Beta hardening

1. **Authenticode signing** — see `docs/CODE-SIGNING.md`. The SignPath OSS
   certificate named here previously does NOT apply: it requires a public
   repository under an OSI-approved license, and would show "SignPath
   Foundation" as the publisher rather than the vendor. Azure Artifact
   Signing (formerly Trusted Signing) is the fit for a commercial closed
   product; the open question is its US/Canada three-year organization
   history requirement, which is worth checking before anything else is
   built around it.

   S8 already reads `Get-AuthenticodeSignature` on both shipped binaries and
   warns while signing is unconfigured; setting the `SIGNING_CLIENT_ID`
   secret flips it to a hard failure with no workflow edit, because a release
   that silently STOPS being signed is worse than one never signed. What
   remains is identity validation (a human with the company identity) and the
   provider's own signing step. Retire the release-notes false-positive
   banner once it lands.
2. **`pkg/logger` deleted** — it was imported by nothing; logging is
   `writeInfoLog`/`writeBackupLog`/`writeCatLog` in `gui/`. Shipping a
   helper whose entry point silently ignored its arguments (fixed in Phase 1)
   and which nothing called was debt in both directions.
3. **`FEATURES_STATUS.md` resolved — deleted.** README (both languages)
   already carries the user-facing feature matrix; this file only duplicated
   it while drifting (it was pinned at v0.2.128), and ARCHITECTURE owns the
   design surface and backlog. One drift source removed rather than a second
   copy to keep in sync (rule 18).
4. **Dependency review** — written justification per direct dependency in
   this file (rule 10's clause), supply-chain pass over the Wails/go-ntfs/
   go-vss surface. Concretely: bump `golang.org/x/net` in `gui` off v0.12.0,
   align the Wails library with the pinned v2.12.0 CLI, refresh the frontend
   toolchain for the dev-server advisories, and add `govulncheck` +
   `npm audit` as CI gates so this list maintains itself. (Both now run in
   the `deps-audit` job; `npm audit` stays advisory until the breaking vite
   major bump clears the dev-server findings, then becomes blocking.)
5. **Report break-glass activations upstream — done.** The agent emits
   `break_glass_file_restore` in its check-in inventory, always (not
   `omitempty` — an absent key would be ambiguous between "no override" and
   "an agent too old to report one"), and `docs/AGENT-API.md` documents it as
   a reserved audit signal to surface, never a policy value to trust. It
   landed with the Phase 2 contract work, as planned.
6. **Docs freeze** — README, ARCHITECTURE, CONTROL-PLANE current; upgrade
   notes since 0.2.x. (The fork's French README and the Multi-PBS guides were
   removed in S13, 2026-12-03; `scripts/check-doc-links.sh` keeps the links
   honest.)

Exit = **beta**, aligned with NimbusControl v0.9.0: smoke ledger fully green,
no known data-safety or security debt, signed artifacts, provisioning
round-trip demonstrated org-to-agent.

## Persistent storage targeting (v4 development)

Image jobs carry `disk_targets`: `boot` or `device:v1:<sha256>`. Boot Drive
comes from the running Windows directory cross-referenced with boot/system
partition evidence. Split boot/system disks are refused pending explicit
multi-device support. Disk numbers and volume letters are locators only.
Windows device-associated storage identifiers (or vendor/product/unit serial)
are canonicalized and hashed; GPT disk and partition IDs plus offsets/sizes
are independent layout evidence. Devices without sufficient identity cannot
be approved. Hardware that reports duplicate identities is refused.

The service persists approved bindings and an intervention latch in
`storage-identity.json`. Discovery never approves replacement media and
reconnection never clears a refusal. Native identity/layout checks on the
opened image source run before reading backup bytes. Discovery and approval
are serialized so an older observation cannot overwrite a fresh approval.
Joined agents accept approvals only from authenticated control-plane responses;
standalone GUI approvals use the authenticated service API. A missing service
never permits a GUI write fallback. Storage errors dominate tray status and
NimbusControl fleet health, with revisioned approvals and audit records.

Acceptance queued: non-C Windows boot, external disk renumbering, replacement
and cloned partition identities, ambiguous hardware IDs, durable refusal across
restart/reconnection, joined dashboard-only resolution, standalone GUI/service
resolution, and VSS hot-plug refusal. Live read-only disk/partition/handle
checks run on DESKTOP-ND3EQI2; full installed feature acceptance follows its MSI.

Directory-run logical byte totals come from finalized PXAR manifest entries,
including jobs below the progress callback threshold. The asynchronous size
scan is only a progress estimate; it cannot supply completion/audit totals.
PBS session errors distinguish HTTP 401/403 from storage/session rejections.

Storage-state read/ACL/write failures also produce bounded, valid check-in evidence
and remain visible to the local tray/status path. The service retains the first
failure until a successful state write durably latches it; only explicit approval
clears that latch. VSS reads require the declared snapshot length: unexpected EOF
or a snapshot larger than its partition aborts before index commit.

Storage approvals are bound to their management authority. Joining, leaving, or
changing server/agent enrollment invalidates the prior bindings and resets the
approval revision; it requires approval through the new authority. An unchanged
authority survives restart without discarding a valid approval.

Backup validation failures finalize the announced control-plane and local registry
run before returning, even when no engine or PBS connection is entered. A missing
or unapproved source cannot leave a scheduled/portal run stuck in preparing.
