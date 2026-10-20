# v4: the console is a client of the service, and nothing else

**Status (2026-10-17).** Specification only; no code changes. Written against
`v4_dev` at `835da16` (dev release `v1.01.00-dev.244`). Every measurement below
was taken from that commit with the CI-pinned toolchain (`go1.26.9`), building
`GOOS=windows` with the shipped GUI tags (`desktop,wv2runtime.download,production`).
The local build is a faithful model of the shipped one: 13,268,992 bytes stripped
here against 13,459,968 shipped (the difference is CGO and the version resource).

**Progress:** C1 (PR #30), C2 (PR #31) and C3 (PR #33) merged. This document's
phases are done; its D2 was built in V4-LOCAL-API P1 (that document's section
10, "P1 as built"). Next: V4-LOCAL-API P2; P5 is also unblocked.

**Decided (CJ, 2026-10-17):** D1 (b), the folder picker moves into the service;
D2 (b), the service installs WebView2 and the console drops the downloader;
D3, `cleanup_legacy.go` is deleted. F1 became its own specification,
`docs/V4-LOCAL-API.md` (the named pipe, caller identity, the elevated Browse
window), which replaces this document's C4. Build order across both documents:
C1, C2, C3 here, then P1 to P5 there.

Companion documents: `docs/V4-PIPELINE.md` (the backup rewire, CJ's rule of
2026-08-05), `docs/V4-RESTORE.md` (the restore rewire), `docs/V4-GUI-AUDIT.md`
(the screens; this document is the Go half of its S8 and the ground S5 stands
on), `docs/INDEPENDENCE-GOALS.md`.

CJ's statement, 2026-10-17:

> The client GUI should not contain hardly anything except what interacts with
> the service. The GUI has nothing to do with direct PBS connections. All
> functional code should be in the service, the GUI is just a WebUI that
> interacts with the Service API.

The rule is not new. V4-PIPELINE.md §3 stated it for backup in August, and
V4-RESTORE.md applied it to restore. Both rewires were done, and both moved
*execution*. Everything else stayed: configuration, secrets, the control-plane
agent, scheduled-job writes, PBS management, provisioning, storage identity.
This document is the rest of the job.

---

## 1. What the GUI actually is today

### 1.1 It compiles most of the service

The GUI and the service are one Go package (`gui/`) built twice, split by the
`service` build tag. The GUI build compiles **77 files**. Seven are GUI-only
(1,631 lines). The other **70 are compiled into both binaries: 13,302
lines**, including:

| Compiled into the GUI | What it is |
|---|---|
| `backup_inline.go` (1,449 lines) | the directory backup engine, `RunBackupInline` |
| `machine_backup_windows.go` (1,222) | the image backup engine, `RunMachineBackup` |
| `controlplane_glue.go` (681) | the control-plane agent host: enrollment, check-in loop, command dispatch |
| `backupkey_store.go` (549), `backupkey_gate.go`, `backupkey_ephemeral.go` | the org backup-key vault and the verification gate |
| `agentkey_store.go` (526), `agentkey_register.go`, `agentkey_rotate.go`, `agentkey_open.go` | this machine's X25519 identity and its private key's custody |
| `secrets.go`, `secrets_windows.go`, `tpm_windows.go` | the master DEK: DPAPI and TPM unwrap |
| `pbs_credential.go` (406), `pbs_credential_open.go` | the machine's own PBS credential, applied from the server |
| `datapath_identity.go`, `datapath_mode.go`, `datapath_grant.go` | the data-path client certificate, mode and grants |
| `provisioning.go`, `provisioning_registry_windows.go` | MSI provisioning-profile ingestion |
| `managed_jobs.go`, `scheduler.go` | the managed job set and local-job file writes |
| `storage_*.go`, `disk_inventory.go` | storage identity and inventory |
| `config.go` | `config.json`, including secret decryption on load |

### 1.2 Wails makes every exported `App` method live

The GUI binds one struct to the webview: `Bind: []interface{}{app}` in
`gui_options.go`. Wails enumerates its methods by reflection, and that forces
the Go linker to keep **every exported method of `App`** and everything those
methods reach. `App` is also the service's type: the local API server calls it
through `api.BackupHandler`, and `service.go` calls it directly. So any exported
`App` method in a file without the `service` tag is a webview binding.

There are **83** of them in the GUI build. The front end calls **52**. The
other **31** are bound but never called by any screen, and several are the
service's own entry points:

`StartControlPlane`, `StopControlPlane`, `RestartControlPlane`,
`SaveControlPlaneFromMap`, `ControlPlaneStatusMap`, `ApplyProvisioningProfile`,
`SaveConfig`, `SaveConfigFromMap`, `SavePBSServerFromMap`, `DeletePBSServerByID`,
`SetDefaultPBSByID`, `PinServerFingerprint`, `TestConnection`, `ReloadConfig`,
`GetConfig`, `DiagnoseConfig`, `GetPBSServer`, `GetHostname`,
`GetScheduledJobsForAPI`, `SaveScheduledJobFromMap`, `UpdateScheduledJobFromMap`,
`DeleteScheduledJobFromMap`, `AddJobHistory`, `StorageIdentityStatusMap`,
`ApproveStorageIdentityFromMap`, `SetupSystemTray`, `MinimizeToTray`,
`ShowFromTray`, `UpdateTrayTooltip`, `OpenSaveFileDialog`, `OpenRestoreDestDialog`.

All 83 are in the shipped binary's symbol table, and they pull in what they
reach. Traced from the linker's dependency dump and confirmed in the symbol
table of the unstripped build:

| Linked into the GUI | Chain |
|---|---|
| `controlplane.(*Client).Enroll` | `App.StartControlPlane` |
| `controlplane.(*Client).RegisterKey` | `App.StartControlPlane → ensureAgentKeyRegistered` |
| `controlplane.(*Client).FetchPBSCredential` | `App.StartControlPlane → applyPBSTargetFromCheckin → withAgentKeyFetcher` |
| `crypto/x509.CreateCertificateRequest`, `crypto/ecdsa.GenerateKey` | `App.StartControlPlane → applyDatapathFromCheckin → renewDatapathIdentity` |
| `pbscommon.(*PBSClient).CheckConnectivity` | `App.StartControlPlane → startPBSPoller → runPBSPollLoop` |
| `pbscommon.(*PBSClient).TestConnection` | `App.TestConnection`, `App.TestPBSConnection` |
| `pbscommon.FetchServerFingerprint` | `App.GetServerFingerprint` |
| `controlplane.ParseProfile` | `App.ApplyProvisioningProfile` |
| `main.decryptSecret` | `main.main → NewApp → LoadConfig` (runs at every GUI start) |
| `klauspost/compress/zstd` decoder | `pbscommon`'s package `init`: importing `pbscommon` at all links it |

And because Wails calls `reflect.Type.Method`, the linker also keeps every
exported method of every type the program puts in an interface. That is why
`controlplane.(*Client).DownloadUpdate` and `RequestDatapathCert` are linked
although nothing in the GUI calls them.

This is also the answer to "why did the MSI grow 400 KB when we added the
proxy": the data-path identity code went into an untagged file, the GUI hosts
the check-in loop, and so the certificate-signing code was linked into both
binaries.

### 1.3 The GUI still behaves as a standalone client when the service is down

V4-PIPELINE.md §3.2 renamed the old standalone mode to
`ModeServiceUnavailable`, and backup and restore refuse in it. The other
bindings do not. Seven write bindings check whether the service answered and,
when it did not, **write `config.json` directly from the user's session**:
`SaveConfig`, `AddPBSServer`, `UpdatePBSServer`, `DeletePBSServer`,
`SetDefaultPBSServer`, `PinPBSServerFingerprint`, `SaveControlServerConfig` (which
then calls `SaveControlPlaneFromMap → RestartControlPlane`, so **the GUI starts
its own control-plane agent**: enrolls, checks in, renews the data-path
certificate). Others never delegate at all:

| Binding | What it does in the user's session |
|---|---|
| `SaveScheduledJob`, `UpdateScheduledJob`, `DeleteScheduledJob` | writes `scheduled_jobs.json` (GUI audit finding 3: the lock never sees these) |
| `GetScheduledJobs`, `GetJobHistory` | reads the service's files directly |
| `TestPBSConnection` | builds a `pbscommon.PBSClient` and dials PBS with the stored token |
| `GetServerFingerprint` | dials an arbitrary URL from the GUI |
| `ListPhysicalDisks` | opens `\\.\PhysicalDriveN` from the GUI |
| `GetExchangeStatus`, `QueryExchangeLogMode` | probes Exchange from the GUI |
| `GetSecurityWarnings` | probes machine posture from the GUI |
| `ListPBSServers`, `GetDefaultPBSID`, `GetConfigWithHostname`, `GetLastBackupDirs` | read the GUI's own copy of `config.json`, decrypted at startup |

`LoadConfig` runs at GUI start and calls `decryptSecret` on every stored secret.
Whether that succeeds for a standard user depends on the ACLs of `config.json`
and `master.key`, which inherit ProgramData's (V4-STATUS raised item, still
open). `secrets_windows.go` says why the DEK is DPAPI *machine* scope: "the
LocalSystem service and a user-context standalone GUI must both be able to
unwrap the same DEK". That reason ends with this work (section 7, follow-up 2).

### 1.4 Why CI said the GUI had no engine

Both checks are denylists. "Assert the GUI compiles no engine" names ten files
(`backup_pipeline.go`, `restore_inline.go`, and so on) and passes because those
ten are service-only; `backup_inline.go` and `machine_backup_windows.go` are not
on it. "Assert GUI links no engine symbols" greps eight function names and
passes because the linker pruned those eight. Neither asks the question that
matters: *what does the GUI depend on at all?*

---

## 2. The target

```
  console/  (own Go module, own main, user session)
    Wails window + tray + frontend assets
    one bound type, Console: every method is one local-API call
    depends on: gui/api, wails, systray, x/sys     ← enforced
             │
             │ local API (token-authed, 127.0.0.1:18765)
             ▼
  gui/  (the service, LocalSystem; no `service` tag any more)
    everything else: engines, agent, keys, secrets, config, jobs, PBS
```

1. **A package boundary, not a build tag.** The console is its own module
   (`console/`, with its own `go.mod`). It cannot import the service's code
   because that code is not in its module graph; a mistake is a compile error,
   not a linker accident. Build tags have already got this wrong twice in the
   GUI's direction (§1.4's engine files, §1.2's proxy identity), and they will
   keep doing so while one package means two programs.
2. **One bound type, holding nothing.** `Console` has a context, an `api.Client`
   and the tray state. Every exported method is a binding the front end uses,
   and every binding is a single call to the service. There is no `Config`, no
   decrypted secret, no file the service also writes.
3. **No fallback.** When the service does not answer, the console says so and
   does nothing (GUI audit §2, "Service down": one sentence, nothing else
   renders). The MSI always installs the service; a console without a service
   is a broken install, not a mode.
4. **The `service` build tag disappears.** `gui/` *is* the service. Files tagged
   `!service` leave it; files tagged `service` lose the tag; `windows && service`
   becomes `windows`. Every stub that existed only so the GUI view compiled is
   deleted.

---

## 3. Every binding, after

The 52 bindings the front end calls keep their names and arguments, so the
screens do not change (the restore rewire did the same). 31 are not carried
over. "NEW" marks a route the service does not have yet (section 4).

| Binding | After | Today |
|---|---|---|
| `GetSystemInfo` | `GET /status` (hostname, version); `os` and service reachability are the console's own facts. **`is_admin` removed**: no screen reads it | local |
| `GetVersion` | the console's own build stamp | local |
| `IsReadOnly` | `GET /controlplane/status` `gui_read_only` (as now, via `controlplane_policy_gui.go`) | API |
| `GetConfigWithHostname` | `GET /status` `configuration` (the handler already returns it) | local copy of `config.json` |
| `GetLastBackupDirs` | `GET /status` `configuration.last_backup_dirs` — **NEW field** | local |
| `GetSecurityWarnings` | `GET /status` `security_warnings` — **NEW field**; the service computes posture | local probe |
| `GetExchangeStatus`, `QueryExchangeLogMode` | `GET /exchange` — **NEW** | local probe |
| `ListPhysicalDisks` | `GET /disks` — **NEW**, served from the same enumeration as `disk_inventory.go` | opens the device from the GUI |
| `GetControlServerStatus` | `GET /controlplane/status`, no local fallback | API, else local |
| `SaveControlServerConfig` | `POST /controlplane/save`, no local fallback | API, else writes config and **starts an agent** |
| `GetConnections`, `GetActiveRuns`, `GetRecentRuns` | unchanged | API |
| `StartBackup`, `StopBackup` | unchanged | API |
| `GetScheduledJobs` | `GET /jobs` | reads the file |
| `SaveScheduledJob`, `UpdateScheduledJob`, `DeleteScheduledJob` | `POST /jobs/create`, `/jobs/update`, `/jobs/delete/{id}` (routes exist; this closes GUI audit finding 3) | writes the file |
| `GetJobHistory` | **removed**; the history table reads `GetRecentRuns` (section 4.2) | reads the file |
| `GetManagedJobs` | `GET /jobs/managed` — **NEW** (GUI audit S8): the organization's jobs, read-only, with their next run | none (managed jobs were not shown) |
| `RunJobNow` | `POST /jobs/run/{id}` — **NEW** (S8): Back up now on a job, through the handshake; the refusal is the call's error | none |
| `SaveBackupSettings` | `POST /config/save`, now only the four backup settings and standalone only (S8) | none (the Backup tab's fields were never saved) |
| the 14 restore bindings | unchanged (already API) | API |
| `CheckDownloadSpace` | `POST /restore/query` op `space` — **NEW op**, declared in `api/restore.go`'s table with the `file_restore` right, computed by the process that writes the bytes | local |
| `ListDrives`, `ListFolders`, `CreateFolder`, `DefaultSaveDir` | stay in the console through C3; V4-LOCAL-API P3 moves them to `/fs/list` and `/fs/mkdir`, served as the caller (D1) | local |
| `ListPBSServers`, `GetDefaultPBSID` | `GET /pbs/servers` — **NEW** (sanitized, plus the default id) | local copy |
| `AddPBSServer`, `UpdatePBSServer` | `POST /pbs/save`, no local fallback | API, else writes config |
| `DeletePBSServer`, `SetDefaultPBSServer`, `PinPBSServerFingerprint` | `/pbs/delete/{id}`, `/pbs/default`, `/pbs/fingerprint`, no local fallback | API, else writes config |
| `TestPBSConnection` | `POST /pbs/test` — **NEW**; refused in data-path proxy mode like every PBS setting | `pbscommon` client in the GUI |
| `GetServerFingerprint` | `POST /pbs/discover` — **NEW**; TLS handshake only, no token sent (as today) | dials from the GUI |
| `GetStorageIdentityStatus`, `ApproveStorageIdentity` | `/storage/identity` (exists) | API, with local `*FromMap` twins bound |
| `SetTrayLanguage` | console-local (the tray is the console's) | local |

Four files call `window.go.main.App` directly instead of through
`src/lib/bindings.js`: `StorageIdentityPanel.jsx`, `useMachineContext.js`,
`useStatusPanel.js`, and `i18nContext.jsx` (for `SetTrayLanguage`). They move
behind `bindings.js`, so that file is the one complete list the console's
binding test pins against (section 5).

---

## 4. What the service gains

### 4.1 Routes

All additive, all behind `authMiddleware`, none on the `readonly.go` allowlist
unless named:

| Route | Returns | Locked view |
|---|---|---|
| `GET /pbs/servers` | `[]PBSServer` sanitized (no secret), `default_id`; empty and `datapath_proxy: true` in proxy mode | no |
| `POST /pbs/test` `{id}` | ok or the PBS error, coded | no |
| `POST /pbs/discover` `{url}` | the leaf certificate's SHA-256 fingerprint | no |
| `GET /disks` | `[]PhysicalDiskInfo` | no |
| `GET /exchange` | `ExchangeStatus` and `ExchangeLogMode` | no |
| `GET /status` | adds `security_warnings` and `configuration.last_backup_dirs` | yes (already) |
| `/restore/query` op `space` | `SpaceCheck` | no (restore is never on it) |

`handleBackupStatus` (V4-PIPELINE §5 item 5, kept "for one release") has no
caller in `api/client.go`, the Go code or the front end today; C1 deletes it.

### 4.2 History survives a restart

`GetJobHistory` reads `job_history.json`. The status panel and `GetRecentRuns`
read the run registry, which lives in memory: after a service restart
`/runs/recent` is empty, so switching the history table to it as V4-PIPELINE
§6 step 2 planned would lose every run before the last reboot. The locked view
already has that gap today.

So the registry persists its finished runs (the last 30 days, one file, written
on each terminal transition with the existing atomic writer) and loads them at
service start. That file **replaces** `job_history.json`: the pipeline's
history write and `CleanupAbandonedJobs` move onto the registry (a run found
`running` at start is closed as interrupted, which is what
`CleanupAbandonedJobs` does to the old file), and `GetJobHistory`,
`AddJobHistory` and the file are deleted. One history, which closes GUI audit
finding 10's local half. The table's redesign stays GUI audit S11.

### 4.3 The service sheds GUI code

`tray.go` and `storage_tray_icon.go` are tagged `windows`, not `!service`, so
the service links the tray library and the Wails runtime. Measured in the
service binary: systray and its dependencies 46 KB of code, Wails 12 KB,
`image/*` 103 KB. They move to the console with `icon.go`.

---

## 5. How it is enforced

The current two checks (§1.4) are deleted, because a package boundary replaces
what they were approximating. In their place, four checks, each of which fails
rather than passes on an empty input:

1. **Module allowlist.** `go list -deps` on `console/` for `GOOS=windows`, module
   paths only. Allowed: the console itself, `…/gui/api`, Wails v2 and its
   dependency set, `getlantern/systray` and its dependency set, `golang.org/x/sys`,
   `golang.org/x/net` (Wails' HTML parser), `golang.org/x/exp`, and the standard
   library. Anything else fails, named. The list is written out in the step, as
   `readonly.go` writes out its routes: an allowlist fails on what nobody
   thought to forbid. Today the GUI depends on eleven modules outside that list
   (`controlplane`, `pbscommon`, `retry`, `security`, `snapshot`,
   `klauspost/compress`, `dchest/siphash`, `st-matskevich/go-vss`, `x/crypto`,
   `x/text`, `x/time`). Precondition: the list contains `wails/v2`, so an empty
   result cannot pass.
2. **Binding allowlist.** A Go test in `console/` lists `Console`'s exported
   methods by reflection and compares them with the names exported by
   `frontend/src/lib/bindings.js`. Both directions: a method the front end
   does not use is a binding nobody needs; a name the front end uses that the
   console lacks is a broken screen. Plus a front-end test that `window.go`
   appears only in `bindings.js`.
3. **One call per binding.** A source test over `console/*.go` (excluding
   `main.go`, `tray*.go` and, until V4-LOCAL-API P3, the picker): no `os.WriteFile`, `os.Create`,
   `os.Rename`, `os.Remove`, `registry.`, `exec.Command`, `net.Dial` outside the
   API client. Crude by design; it exists to make the next "just read the file
   here, it's quicker" a red build.
4. **Size budget.** The Build GUI job prints the console's stripped size and
   fails above a budget recorded in the workflow: **11.2 MB** after phase C3
   (set at 11,900,000 bytes from C3's measurement, §8; raised to 13,300,000
   for Go 1.27 + Wails 2.17.1, measured in the workflow comment),
   lowered by V4-LOCAL-API P1 (D2), re-measured then. A budget set close to the measured size
   turns the next unexplained 400 KB into a red build before release rather than
   a question after it.

The lint configuration simplifies with the tag: `gui/` gets one golangci-lint
pass **with `unused` enabled**, which the service code has never had (the
`--build-tags=service` pass disables it, V4-PIPELINE §5a), and `console/` gets
its own. Compile Views (S2) becomes service linux, service windows, console
windows.

---

## 6. Decisions for CJ

**D1. The folder picker.** `ListDrives`, `ListFolders`, `CreateFolder` and
`DefaultSaveDir` list and create folders for choosing a backup source or a
restore destination (178 lines, standard library plus `GetLogicalDrives`).
(a) **Keep them in the console**, reading as the user. (b) Move them to the
service, sharing `controlplane_fsbrowse.go`'s confinement rules with the
portal's browser. **Recommendation: (a), until finding F1 is fixed.** Listing
and creating folders as SYSTEM for any caller holding the shared token would
let any logged-on user enumerate every profile on a terminal server and create
folders anywhere. After F1 gives the service a caller identity, (b) is the
better design, because the service is the process that reads and writes those
paths. Either way the size effect is negligible.

**Settled 2026-10-17 (CJ):** (b), in the service, listing as the caller.
`docs/V4-LOCAL-API.md` gives the service the caller identity this waited for
(its section 5.3).

**D2. The WebView2 runtime download.** The console is built with
`wv2runtime.download`: if WebView2 is missing, Wails downloads Microsoft's
installer. That downloader links `net/http`'s full client with TLS and HTTP/2.
Measured on a prototype console (Wails, tray, API client, the real frontend):

| Prototype | Stripped |
|---|---|
| standard API client, `wv2runtime.download` (what C3 delivers) | 10,968,576 |
| minimal API client, `wv2runtime.download` | 10,936,832 |
| standard API client, `wv2runtime.error` | 10,844,160 |
| **minimal API client, `wv2runtime.error`** | **9,318,400** |

TLS leaves the console only when **both** go: Wails' downloader and our own
client's use of `http.DefaultTransport` (§ C4). WebView2 ships with Windows 11
and current Windows 10, but is not guaranteed on every Windows Server image,
which is what the downloader is for. (a) Keep the downloader: console about
11.0 MB. (b) Make the runtime the **service's** job (it already links TLS and
runs as SYSTEM; on start it checks for the Evergreen runtime and installs it
machine-wide if missing) and build the console with `wv2runtime.error`: console
about 9.3 MB. **Recommendation: (b).** It is the same rule this document
applies everywhere: the console does no installing. **Decided (CJ,
2026-10-17): (b).** Built in V4-LOCAL-API P1: console 9,932,800 bytes. The
strategy is `wails build -webview2 error` in Build GUI; `wails.json`'s
`webview2` key, which this section once cited, is not read by the Wails CLI.

**D3. `cleanup_legacy.go`.** On every GUI start it deletes a scheduled task and
an HKCU Run value left by pre-MSI versions. It has to run as the user (HKCU),
so it cannot move to the service. **Recommendation: delete it**, with
`cleanup_legacy_stub.go`. A leftover entry starts the console at login, which
is now harmless. **Decided (CJ, 2026-10-17): delete.** In C3.

---

## 7. Found while investigating, not fixed here

**F1. The local API cannot tell callers apart.** The token file grants
`INTERACTIVE` (`api/acl_windows.go`), which includes every RDP session, and the
API authenticates the token, not the caller. Restore takes a destination path
from the request (`restore_service.go`, `DestPath`, and `RestoreModeOriginal`)
and the service writes there as SYSTEM (for volume-file restores, applying the
stored DACLs, `restore_acl_windows.go`). No check on the destination was found
in the restore path. On a multi-user machine, any logged-on user who can get a file into a backup can
ask the service to put it anywhere, including `C:\Windows\System32`. Org
`file_restore` policy gates it on managed machines; a standalone install
permits it. Not verified on a machine. This document makes the local API the
console's only path to anything, which makes this boundary load-bearing. Fix
direction for its own spec: a named pipe (`\\.\pipe\NimbusBackup`) with a DACL
for INTERACTIVE and Administrators, and per-request caller identity from
`GetNamedPipeClientProcessId` and the client's token, so the service can
require Administrators for restore-to-path and confine non-admin destinations
to the caller's own profile. It also gives the console the minimal transport
C4 wants, with no port on the loopback interface.

**Specified 2026-10-17:** `docs/V4-LOCAL-API.md` (CJ chose the named pipe,
caller identity, and an elevated Browse window behind an Elevate button).

**F2. Machine-scope DPAPI.** Once no user process needs the DEK (after C2), the
reason recorded in `secrets_windows.go` for machine scope is gone. The DEK file
can take the narrow ACL `keyacl_windows.go` gives `backup-key.json`, and the
protector question can be reopened. Its own change, after C2.

---

## 8. The work, in order

Each phase is one pull request into `v4_dev`. Spec, then tests, then code;
docs move with the code.

### C1. The service API completes the surface (additive)

Section 4.1's routes and fields, section 4.2's persisted registry. No console
change; nothing calls the new routes yet.

Tests first: one handler test per route in `api/` (method, auth, sanitized
output: a fixture server with a secret must not return it); `readonly_test.go`
extended so every new route is refused while locked; the registry round trip
(write, restart, read; a `running` record at start becomes interrupted); the
`space` op declared in the restore table, so `restore_ops_test.go`'s three
lists still agree.

**Built and merged (2026-10-17, PR #30).** As specified, with these details settled in
the building:

- `GET /pbs/servers` answers `{servers, default_id, datapath_proxy}`. The
  wire type `api.PBSServerInfo` has no secret field, so the sanitization is a
  property of the type; `secret_set` says whether one is stored. Sorted by id.
- `POST /pbs/test` answers 200 with `{ok, error, cert_untrusted}` when the test
  ran, pass or fail; 404 for an unknown id, 409 in proxy mode. `cert_untrusted`
  (no fingerprint pinned and the certificate failed verification) replaces the
  console's word-matching on the error text in C2. `POST /pbs/discover` is
  refused in proxy mode too (409; there is nothing to pin), 400 for a URL
  `security.ValidateURL` refuses, 502 when the server cannot be reached.
- `GET /exchange` runs the Exchange Management Shell query only with
  `?log_mode=1`: it takes seconds, and the console already asked for it
  lazily.
- `/status` `security_warnings` is re-read at most hourly. Computed once per
  process, as the console did, a service running for months would keep
  reporting a Windows Update check from its first day.
- `configuration` is the console's whole view (`config_view.go`), not the
  five fields the service sent before; `last_backup_dirs` joins it.
- The history file is `run_history.json` beside `config.json`, written when a
  run begins as well as when it ends: a run the service dies during is then
  in the file, and is closed as interrupted at the next start. An unreadable
  file is moved to `run_history.json.unreadable`. Retention is 30 days (3,000
  runs), and `/runs/recent` accepts up to 30.
- **Moved to C2:** deleting `job_history.json`, `AddJobHistory`,
  `GetJobHistory` and `CleanupAbandonedJobs`. The console's history table
  still reads that file until C2 switches it to `GetRecentRuns`.
- `/backup/status/{id}` and `api.BackupProgress` are deleted, and the route
  left the locked allowlist with them.
- `PhysicalDiskInfo`, `ExchangeStatus` and `ExchangeLogMode` are aliases of
  the `gui/api` wire types; `PhysicalDiskInfo` had been declared twice.
- CI's Linux unit job now runs the service build's tests (`-tags service`)
  as well as the GUI build's; until now they ran only on Windows, picked by
  name.

### C2. Every binding becomes one API call (behavior change)

In place, still in `gui/` under `!service`. Every binding in section 3 is
rewritten to its "After" column. Deleted from the GUI's view:
`delegateConfigWrites`, every local fallback, `TestConnection` and
`pinFingerprintLocal`'s GUI path, `LoadConfig` at GUI start, the `config`
field from the GUI's use of `App`, the GUI's `ControlPlaneStatusMap` fallback,
`GetJobHistory` (the history table switches to `GetRecentRuns`; render snapshot
updated, nothing else about the table changes). The 31 unused bindings leave
the GUI's bound surface: the service's own entry points move behind the
`service` tag until C3 removes it, and the four tray methods and `GetHostname`,
which the GUI calls internally, become unexported.

This is the risky phase, and it is small: with the service stopped, every
write that used to succeed now returns the existing "service unavailable"
error, which today's screens already show. GUI audit S5 later replaces that
with the Service-down screen; C2 does not wait for it.

Tests first: a fake local API answering every route, and one test per binding
that it calls the expected route and nothing else; the GUI audit S8 test
(every `/jobs*` write refused while locked) moves here; the front-end render
snapshots for the history table.

Effect on size: partial. With nothing bound reaching them, the agent, the key
stores and the engines drop out of the link; what remains until C3 is whatever
the untagged files' imports drag in through package initializers (`pbscommon`'s
zstd decoder is one). The CI size step from section 5 lands here as a
print-only step, so C3's budget starts from a measured number.

**Built and merged (2026-10-18, PR #31).** As specified, with one change of mechanism and
these details settled in the building:

- **The bound type is `Console` from C2, not from C3** (`gui/console.go`,
  `console_bindings.go`). The specified mechanism, keeping `App` bound and
  moving its service methods behind the tag, does not work: several `App`
  methods were both a binding and the service's implementation, chosen by an
  `isServiceProcess` branch (`SaveScheduledJob` wrote `scheduled_jobs.json` in
  either process; also `GetConfigWithHostname`, `GetStorageIdentityStatus`,
  `StartBackup`), and re-tagging would orphan their callees in the default
  lint pass. Binding a separate type removes all 31 unused bindings at once
  without touching the service's methods. C3 moves these files into the
  module; their substance does not change.
- The binding allowlist and the "only `bindings.js` reads `window.go`" check
  of section 5 item 2 land here, not in C3:
  `TestTheBoundSurfaceIsExactlyWhatTheFrontEndUses` (both directions) and the
  render suite's `only lib/bindings.js reads the Wails bindings`. The front
  end reads `window.go.main.Console`. 51 bindings.
- `TestEveryBindingMakesExactlyItsOwnRequest`: a recording fake service, one
  case per binding (restore included), and `TestEveryBindingHasARouteCase`
  fails for a binding added without one.
- `GET /jobs` now returns the jobs whole (`api.ScheduledJob`, aliased by the
  service): it returned a five-field summary nothing read, which would have
  emptied the edit form. `ListScheduledJobs` replaces
  `GetScheduledJobsForAPI` in `BackupHandler`.
- Job writes refused while locked: `TestJobWritesAreRefusedWhileLocked`
  against the real `api.Server` (now `Handler()`), with the PBS and
  control-server writes and Start beside them.
- The client's writes go through the shared helpers, so the console shows the
  service's own sentence (the lock, the data-path refusal) instead of its JSON
  body, and a refused Start is no longer reported as "communication with the
  service failed" (`errServiceComm` is gone; NB-2007 is the client's, for a
  request that got no answer).
- The delete routes read the id from the escaped path: a delete of `a/b`
  deleted `a`, and `/jobs/delete/job-1/extra` deleted `job-1`.
- `TestPBSConnection` returns **NB-1011** when the service reports
  `cert_untrusted`; the setup screen's trust-on-first-use offer keys on it
  instead of matching "x509". Translated in all three languages.
- The history table maps runs to its old rows (`frontend/src/lib/history.js`,
  30 days, newest six shown). Runs now record `backup_dirs` and `use_vss`
  (`RunRegistry.SetRequest`) so "Run again" still has what it loads. One
  visible change: a run in progress is a row (the registry includes live
  runs; the old file never had one). `job_history.json`, `JobHistory`,
  `AddJobHistory`, `GetJobHistory` and `CleanupAbandonedJobs` are deleted.
- Deleted from the console as well as rebound: `controlplane_policy_gui.go`
  (`IsReadOnly` reads `gui_read_only` itself), `download.go` (the `space` op),
  `api/mode.go` (the console's one reachability check replaced the modes), the
  SIGINT handler that closed PBS sessions the console no longer has, and
  `App`'s `ctx`, `mode`, `apiClient` and `stopScheduler` fields (the scheduler
  owns its stop channel). `Config.sanitized` and `PBSServer.sanitized` went
  with the bindings that used them; the API's types are the sanitization now.
- The tray is console-only (`windows && !service`), so the service no longer
  links systray, Wails or `image/*` (section 4.3, early). `isAdmin`, used only
  by the pipeline, is service-tagged.
- Measured (local build as section 10, stripped): console 13,284,864 →
  11,817,472 bytes; service 11,520,512 → 11,069,952. No `App` method, agent,
  key store, config decryption or PBS client remains in the console's symbol
  table; `klauspost/compress/zstd` does, through `pbscommon`'s package init,
  until C3.

### C3. The console module (structure)

`console/` with its own `go.mod`, `main.go` (window, flags, crash report,
single-instance lock), `bindings.go` (the `Console` type), `tray.go`,
`storage_tray_icon.go`, `icon.go`, `restore_bindings.go` (already thin; it keeps
translating polled restore state into the Wails events the screens listen
for), the picker (until V4-LOCAL-API P3), the few error codes it returns itself, and a small logger
(section 9). `git mv gui/frontend console/frontend`; `wails.json` and
`build/` move with it. `restore_types.go` and `restore_wire.go` (the shapes a
restore speaks in) move into `gui/api`, since both sides use them.

In `gui/`: the seven `!service` files are gone (moved or deleted, section 9);
the `service` tag is removed everywhere; `App` loses `ctx`, `mode`,
`isServiceProcess`, `apiClient` and `lastVolumeTruncated`; `api/mode.go`'s
`ModeDetector` and the modes go if the console's one reachability check
replaces them.

CI: the four checks of section 5 replace the engine file-set and `nm` probe
steps; the Build GUI job runs `wails build` in `console/`; Frontend Gate's
working directory moves; the WiX copy steps are unchanged (same output names).
Budget set to 11.2 MB.

Expected: console about 11.0 MB stripped (prototype 10,968,576; the real
console carries more binding code than the prototype). About 2.3 MB off the
GUI, 0.6 to 0.8 MB off the MSI (bracketed by gzip and xz; LZX lands between).

**Built (2026-10-19).** As specified, with these details settled in the
building:

- **The module.** `console/go.mod`; its one project dependency is `gui/api`
  (a `replace` to `../gui/api`). Wails' and systray's dependencies are pinned
  to the versions the service's graph had selected (`go-ole` v1.3.0,
  `x/net` v0.61.0 among them), so the shipped console's dependency set did not
  move with the split and keeps the vulnerability floors set earlier. The
  service's `go.mod` lost Wails, systray and their tree.
- **Shared shapes in `gui/api`:** `restore_types.go` (with `BackupMeta` and
  `SpaceCheck`) and `restore_wire.go`. The op names are exported
  (`api.RestoreOpSnapshots` ...) and the gate's table is built from them, so
  the three lists of the old `restore_ops_test.go` are one definition;
  `api/restore_wire_test.go` pins constants against the table both ways, and
  `gui/restore_ops_test.go` now **calls** the service's dispatch for every
  declared op instead of searching its source. `DriveInfo` stays in the
  console: only the picker uses it.
- **The token path** is `api.TokenPath()` over `api.DataDir()`, one
  definition both programs resolve; the service's `getConfigDir` uses it.
- **The destination check moved into the service** (the handoff's open
  choice). `security.ValidatePath` now runs in the service for all four ops
  that write to a caller-named path (`restore` in an alternate mode,
  `download`, `volume-download`, `volume-file-restore`), before a PBS server is
  resolved, as **NB-3013** (new; translated in all three languages). The
  console checked only `restore`, and any other caller of the local API
  skipped it (F1). The console no longer imports `pkg/security`.
  `TestEveryWritingOpRefusesATraversingDestination` fails for each of the four
  when the check is removed.
- **The console's log** is `%LOCALAPPDATA%\NimbusBackup\console.log`, rolled
  to `console.log.1` past 1 MB. `crash_report.txt` moved beside it: it was
  written next to the executable, which a standard user cannot write under
  Program Files. The `-logcat` flag went with the service's logging module.
- **Error codes:** the console declares NB-1011 and NB-2011 (only a client
  reads `cert_untrusted` or fails to reach the service; the service's `unused`
  lint reported them there) and the restore argument codes. A code both
  declare must carry the same text (`console/errcodes_test.go` reads the
  service's source).
- **Kept, against §9's list:** `tray_stub.go` and `diskspace_other.go`. The
  console ships for Windows only, but its tests run on Linux CI, and these let
  them build there.
- **The tag** is gone from `gui/`: 51 files lost it, and the `!service` ones
  moved to `console/` or were deleted. `service.go` and `service_main.go` carry
  no OS constraint (`kardianos/service` is portable), so the Linux view is a
  whole program and the linter sees every caller. With `unused` on for the
  first time it found `lastVolumeKey` (written twice, never read); removed.
  `RunAsService`, `IsServiceMode` and `service_stub.go` had no callers;
  deleted. `isServiceProcess` and its test went (there is no non-service
  `App`); `logVariant` is a constant in `logging.go`.
- **The §5 checks are Go tests in `console/`**, run by the Unit Tests job and
  `scripts/local-gates.sh`, rather than workflow steps:
  `TestTheConsoleDependsOnlyOnItsAllowlist` (`go list -deps` for the shipped
  windows build, module paths written out with the reason for each; fails
  without Wails or `gui/api` in the listing), `TestTheConsoleDoesNoLocalIO`
  (exempt files named with their reasons; a stale exemption fails too). Each
  was checked by sabotage. The engine file-set and `nm` steps are deleted.
- **CI:** Compile Views is service linux, service windows, console windows
  (with the Wails tags). golangci-lint runs once over the service with
  `unused` and once over the console with `GOOS=windows`; gosec and
  govulncheck cover the console (its windows view). Build GUI builds in
  `console/`; the WiX source path moved, the output names did not.
- **Budget: 11,900,000 bytes** at C3 (13,300,000 since Go 1.27 + Wails
  2.17.1; the build workflow's comment holds that measurement), not 11.2 MB
  (which predated C2). Measured by
  §10's method: console **11,817,472 → 11,463,680** bytes stripped (C2's
  number reproduced exactly here first); service 11,069,440 → 11,073,024. The
  shipped build has run about 1.5% above the local one, so about 11.64 MB is
  expected in CI, with about 260 KB of headroom. The console's symbol table
  has no `klauspost/compress`, no `pbscommon` and no control-plane agent. It
  is about 0.5 MB above the prototype (code 4,456 KB against 4,308 KB, plus
  data); the prototype carried less binding code, as this section predicted.
- **Not done here:** the first lint of the service's *windows* view reports
  33 findings in windows-only engine files (`machine_backup_windows.go` and
  others) that no CI lint has ever seen. Not gated before or after C3; a
  separate change.

### C4. Transport and runtime (superseded)

`api.Client` stops using `http.DefaultTransport`: one request per connection,
`net.Dial` to the loopback port, `req.Write`, `http.ReadResponse`. About 30
lines, prototyped for this measurement. The service is unaffected (it serves
HTTP; it does not use the client). If D2 is (b), the runtime check moves into
the service and the console is built with `wv2runtime.error`.

Expected with D2 (b): console about 9.3 MB, 1.05 to 1.5 MB off the MSI in
total with C3. Budget lowered to 9.6 MB.

**Superseded 2026-10-17:** CJ chose the named pipe, so C4's loopback client is
not built. The transport and the runtime move are V4-LOCAL-API.md phase P1.

---

## 9. Every file the GUI compiles today, after

**Moves to `console/`** (rewritten where marked):

| File | Note |
|---|---|
| `main.go` | rewritten: window, flags, crash report, startup; no `pbscommon`, `security` or config |
| `gui_options.go` | binds `Console`, not `App` |
| `restore_bindings.go` | on `Console`; `security.ValidatePath` calls dropped (the service validates) |
| `controlplane_policy_gui.go` | `IsReadOnly` and the cached policy read |
| `tray.go`, `storage_tray_icon.go`, `icon.go` | the service stops linking systray, Wails and `image/*` |
| `pathpicker.go` | until V4-LOCAL-API P3, which moves it to the service (D1) |
| `version.go` | the console's own stamp |

**Split:**

| File | Console side | Service side |
|---|---|---|
| `app_types.go` | new `Console` type | `App` without the console fields |
| `errcodes.go` | the codes the console returns itself (`errServiceUnavailable`, `errServiceComm`, the restore argument checks) | the rest |
| `restore_types.go`, `restore_wire.go` | — | move to `gui/api` (shared shapes) |
| `storage_identity.go` | `GetStorageIdentityStatus`, `ApproveStorageIdentity` (API calls) | `StorageIdentityStatusMap`, `ApproveStorageIdentityFromMap` |
| `fileutil_core.go` | — | `evaluateSpace` serves the `space` op and the download block |
| `diskspace_windows.go` | `logicalDriveRoots`, `volumeLabel`, and its own copy of `driveSpace` (about 30 lines) for the picker, until V4-LOCAL-API P3 deletes them from the console | `driveSpace`, used by `evaluateSpace` |

**Deleted:** `announce_run_gui.go` (the no-op twin of `announce_run_service.go`),
`logging_variant_gui.go`, `download.go` (its check becomes the `space` op; its
dialog stub has no caller), `cleanup_legacy.go` and `cleanup_legacy_stub.go`
(D3), `tray_stub.go` (the console is Windows-only), and every `!windows` stub
whose only purpose was the GUI's Linux compile view.

**Stays in the service and leaves the console entirely** (no longer compiled
into any user-session binary): `admin_windows.go`, `agentkey_*.go`,
`api_wrappers.go`, `backup_inline.go`, `backup_meta*.go`, `backup_status.go`,
`backupkey_*.go`, `breakglass_windows.go`, `config.go`,
`credential_storage.go`, `controlplane_fsbrowse.go`, `controlplane_glue.go`,
`controlplane_pbspoll.go`, `controlplane_runlog.go`, `datapath_*.go`, `disk_inventory.go`,
`exchange*.go`, `image_snapshot_windows.go`, `keyacl_windows.go`,
`log_rotation.go`, `logcat.go`, `logging.go`, `logqueue.go`, `logredact.go`,
`logredirect.go`, `machine_backup_windows.go`, `managed_jobs.go`,
`org_suspended.go`, `pbs_credential*.go`, `pbs_server.go`, `pbslog_glue.go`,
`provisioning*.go`, `runreport_decide.go`, `scheduler.go`, `secposture*.go`,
`secrets*.go`, `selfupdate.go`, `snapshot_bounds.go`, `storage_handle_windows.go`,
`storage_identity_parse.go`, `storage_inventory_*.go`, `tpm_windows.go`,
`volume_mount_paths.go`.

**The console's logging.** The service's logging module stays the service's (it
pushes WARN/ERROR to the control plane, which a user process must not do). The
console writes a size-capped file under `%LOCALAPPDATA%\NimbusBackup\` with its
own lifecycle and failed API calls. It holds no secrets to redact; it logs
server ids, never URLs.

---

## 10. Measurements, for the record

Built at `835da16`, `go1.26.9`, `GOOS=windows`, `CGO_ENABLED=0`, `-trimpath`.

| Binary | Stripped bytes | gzip -9 | xz -9 |
|---|---|---|---|
| GUI today (local) | 13,268,992 | 5,297,914 | 4,123,024 |
| GUI as shipped, dev.244 | 13,459,968 | | |
| Prototype console, as C3 | 10,968,576 | 4,461,674 | 3,553,092 |
| Prototype console, as C4 with D2 (b) | 9,318,400 | 3,827,108 | 3,070,664 |
| Service today (local) | 11,464,192 | | |

Code (`T` symbols) in the GUI today: 5,280 KB; in the C3 prototype: 4,308 KB.
The largest packages present in the GUI and absent from the console:
`golang.org/x/net/http2` 121 KB, `controlplane` 81 KB, `klauspost/compress/zstd`
63 KB plus `huff0` and `fse`, `image/png` 34 KB, `x/text/unicode/norm` 28 KB,
`x/crypto/blake2b` 23 KB, the extra `crypto/ecdsa`, `rsa` and `x509` signing
paths (about 100 KB together), and 228 KB of our own `package main`.

The honest summary: most of the console's size is Wails, the Go runtime and
`net/http`. Cutting the functional code takes about 2.3 MB; the remaining
1.6 MB of decision D2 is HTTP and TLS machinery. The size was the right
telltale. The larger gain is that a process running as the logged-on user stops
holding the agent, the keys and the engines.
