# v4: the local API knows who is calling

**Status (2026-12-07).** P1 to P5 built (section 10, "P1 as built", "P2 to P5
as built", "P3 completed"). What is built is proven on Linux by unit tests and
on Windows by the tests in `gui/api/access_windows_test.go`,
`gui/secrets_smoke_windows_test.go` and `gui/api/pipe_windows_test.go`, which
run in CI; what only a second machine or the bed can prove is listed under
"P3 completed" and carries ledger rows. Specified 2026-10-17. Companion to
`docs/V4-CONSOLE.md`, whose finding F1 this answers and whose decision D1 and
phase C4 it settles. Decisions are CJ's (2026-10-17) unless marked as a
recommendation.

---

## 1. The problem

The console talks to the service over HTTP on `127.0.0.1:18765`, authenticated
by a shared token in `ProgramData\NimbusBackup\api-token`. The token file's ACL
grants SYSTEM, Administrators and **INTERACTIVE**, which is every interactively
logged-on user, Remote Desktop sessions included (`api/acl_windows.go`). The
service checks the token, never the caller. Every logged-on user therefore has
the same power over a service running as SYSTEM.

The sharpest case is restore. A restore request carries its destination
(`DestPath`, or `RestoreModeOriginal` for the original paths); the service
writes there as SYSTEM and, for volume-file restores, applies the stored DACLs
(`restore_acl_windows.go`). No destination check was found in the restore
path. On a terminal server, a user who can get a file into a backup can have the
service place it in `C:\Windows\System32`. Browsing has the same shape on the
read side: any logged-on user can list every file of every profile in a backup
of the machine. Org `file_restore` policy gates both on managed machines; a
standalone install permits both. Read from the code, not reproduced on a
machine.

`V4-CONSOLE.md` makes this API the console's only path to anything, which makes
this boundary the one that matters.

## 2. Decisions (CJ, 2026-10-17)

1. **A named pipe replaces the loopback port**, provided it reduces size,
   improves security and allows UAC elevation for browse and restore. It does
   all three (sections 3, 6, 9).
2. **The service decides from the caller's Windows identity**, never from
   anything the caller says about itself.
3. **Elevation spans a browse session (option B):** the Browse tab runs in an
   elevated console window for as long as it is open; leaving the tab ends it.
   The alternative (the service remembering an approval for an unelevated
   window) was rejected: malware running as the user can inject into an
   unelevated process and inherit the approval, while Windows' integrity
   levels stop it from tampering with an elevated one.
4. **No UAC prompt on entering the tab.** The Browse tab has an
   **Elevate permissions** button near the top; the prompt appears only when it
   is pressed (section 6).
5. **The folder picker moves into the service** (V4-CONSOLE D1), listing as the
   caller (section 5.3). D1's reason for keeping it in the console was this
   finding; with caller identity, the service is the right home.

## 3. The pipe

**Name and creation.** `\\.\pipe\NimbusBackup`, created by the service at
start with `FILE_FLAG_FIRST_PIPE_INSTANCE` on the first instance, so a process
that created the name first makes the service fail loudly at start instead of
being impersonated. `PIPE_REJECT_REMOTE_CLIENTS` on every instance.

**DACL.** SYSTEM and Administrators full control; INTERACTIVE read/write (no
`FILE_CREATE_PIPE_INSTANCE`, so nobody else can add server instances);
NETWORK denied. Built with `x/sys/windows` security descriptor calls, which the
service already depends on. No new module.

**Framing.** HTTP/1.1 over the pipe, **one request per connection**. The
existing mux, handlers, `readonly.go` allowlist and `api/restore.go` gate stay
as they are; only the listener and the client transport change. One request per
connection means a connection's identity can never be confused with another's.
The server wraps the pipe in a `net.Listener` and keeps using `http.Serve`.
The client is `CreateFile` on the pipe path, `req.Write`, `http.ReadResponse`:
no `http.Transport`, no TLS, no proxy or HTTP/2 code. That is the transport
V4-CONSOLE C4 called for (prototype measured at 9,318,400 bytes with Wails'
WebView2 downloader also removed).

**Caller identity, per connection.** Before reading the request, the service
calls `ImpersonateNamedPipeClient`, opens the thread token, reads what it needs,
and calls `RevertToSelf`; then `GetNamedPipeClientProcessId`. It attaches to
the request context, and nothing else in the service may establish identity:

| Field | From |
|---|---|
| `user_sid` | `TokenUser` |
| `session_id` | `TokenSessionId` |
| `elevated` | `TokenElevation` |
| `admin` | Administrators SID present **and enabled** (`CheckTokenMembership`), which is true only in an elevated or non-UAC admin token |
| `pid`, `image` | client process id and image path, for the log only, never for a decision |
| `token` | a duplicated impersonation token, kept for the request's lifetime so section 5 can act as the caller, closed when the request ends |

**The client checks the server.** The console opens the pipe with
`SECURITY_SQOS_PRESENT | SECURITY_IDENTIFICATION`, so a server can identify the
console but not act as it. Before sending anything it calls
`GetNamedPipeServerProcessId` and refuses unless that process runs as SYSTEM
from `%ProgramFiles%\NimbusBackup\NimbusBackupSVC.exe`.

**Removed:** the token file and everything about it (`EnsureToken`,
`restrictToOwners`, `tokenTransport`, the `X-Nimbus-Token` header), port 18765,
and the Origin and custom-header CSRF defenses, which existed only because a
browser can reach a loopback port. A browser cannot open a pipe.

## 4. Who may do what

Every route gets an entry in one table in `gui/api`, in the style of
`readonly.go` and the restore op table: an undeclared route is refused, and the
declaration is where the requirement is written down. Requirements:

- **user**: any interactive caller.
- **admin**: `admin` true (elevated).
- **user, scoped**: any caller, with the effect limited to what that account
  can already reach (section 5).

| Area | Routes | Requirement |
|---|---|---|
| Status | `/status`, `/connections`, `/runs/*`, `/controlplane/status`, `/storage/identity` (GET) | user |
| Backups | `POST /backup`, `/backup/cancel` | user (as today; org policy and the unmanaged-backup gate still apply) |
| Local jobs | `/jobs` (GET), `/jobs/managed` (GET) user; `POST /jobs/run/{id}` user (the same gates as `POST /backup`, and the handshake); create, update, delete | admin |
| Settings | `/pbs/*`, `/config/save` (this computer's four backup settings only, standalone only; GUI audit S8), `/controlplane/save`, `/storage/identity` (POST), `/pbs/test`, `/pbs/discover` | admin |
| Machine facts | `/disks`, `/exchange` | user |
| Browse and restore | `/restore/*` | user, scoped; admin unscoped (section 5) |
| Folder picker | `/fs/list`, `/fs/mkdir` (new, section 5.3) | user, scoped |

**Behavior change:** settings and job writes need elevation. Today any
token holder can repoint the machine at another PBS server or control server.
The Setup screen is standalone-only after GUI audit S6, and a standalone
machine's owner is normally its administrator; the Setup and job screens get
the same Elevate button as Browse when they are not elevated (section 6.4).

## 5. Browse and restore as the caller

### 5.1 Browsing

An **admin** caller sees the whole backup, as today.

A **user** caller sees only entries their account could read. Both backup kinds
carry the source's permissions: directory backups store each entry's security
descriptor in the `nimbus-acls.json.gz.blob` side-car (`backup_meta.go`), and
volume images carry NTFS descriptors (`imagebrowse`). For every entry the
service runs `AccessCheck(storedSD, callerToken, FILE_READ_DATA)` (directories:
`FILE_LIST_DIRECTORY`) and omits what fails. An entry with no stored
descriptor is omitted for a user caller. Search applies the same filter to
every hit.

What this does and does not mean: it answers "could this account have read
this file when it was backed up", using the SIDs and groups in the caller's
token today. On a machine where the backup came from another machine, the
stored SIDs will not match local accounts and a user caller sees nothing,
which is correct.

### 5.2 Restoring and downloading

- **user**: the destination must resolve (after following junctions and
  symbolic links, `GetFinalPathNameByHandle` on the opened directory) inside
  the caller's own profile directory. Every write happens while impersonating
  the caller, so NTFS enforces the caller's own rights and files are owned by
  them. Stored DACLs are not applied for a user caller (the files get the
  destination's inherited permissions). In-place restore (`RestoreModeOriginal`)
  is refused. Only entries that passed 5.1's filter can be requested; the
  service re-checks rather than trusting the selection.
- **admin**: any destination, in-place restore, stored DACLs applied, as today.

Downloads (zip and volume-file extraction) follow the same rules, since they
are writes to a destination.

### 5.3 The folder picker

`ListDrives`, `ListFolders`, `CreateFolder` and `DefaultSaveDir` become
`/fs/list` and `/fs/mkdir`, served while impersonating the caller, so the
listing is exactly what that account can see and a created folder is created
with its rights. `DefaultSaveDir` is the caller's profile Downloads folder,
resolved from the caller's token (`SHGetKnownFolderPath` with the token). The
confinement rules of `controlplane_fsbrowse.go` (absolute local paths, no
network or device paths) apply to both callers of the lister, the portal and
the console. The 178 lines of `pathpicker.go` leave the console.

## 6. Elevation

### 6.1 The button

The Browse tab never prompts on entry. Near the top of the tab, beside the
backup list's heading, is **Elevate permissions**, with the Windows shield
symbol.

It is shown when the console window is **not elevated**, and hidden when it
is. Being a member of Administrators is not enough to hide it. By default
Windows runs administrators unelevated until they approve a UAC prompt, so a
local admin's normal window cannot restore outside their profile either. Hiding
the button for them would leave no way to elevate. Concretely:

| Who | Window | Button |
|---|---|---|
| Standard user | normal | shown; UAC asks for an administrator's credentials |
| Administrator | normal (UAC filtered) | shown; UAC asks for consent |
| Administrator | elevated, or UAC disabled | hidden |

Beside the button, one line says what changes: "Browsing shows the files your
account can read, and restores go to your own folders. Elevate to see every
file and restore anywhere." Hidden together with the button.

### 6.2 What pressing it does

The console starts a second instance of itself with `ShellExecuteEx`, verb
`runas`, arguments `--elevated-browse`, plus the theme, accent, font size,
language and the snapshot currently open, so the elevated window looks the same
and opens where the user was. Then:

- **UAC cancelled**: nothing changes; a notice says the permissions were not
  changed. No retry, no second prompt.
- **UAC approved**: the normal window hides (it keeps the tray icon) and the
  elevated window opens on the Browse tab, with an "Administrator" badge in the
  header.

### 6.3 The elevated window

- Shows the Browse tab only. Selecting any other tab, or closing the window,
  ends the session: the elevated process exits with the tab chosen, and the
  normal window, which waited on the process handle `ShellExecuteEx` returned,
  reappears on that tab.
- Has no tray icon, no scheduler or settings views, and its own single-instance
  lock and WebView2 data folder (`WebView2-admin`), so it never shares state
  with the unelevated window's web profile.
- Carries no grant or session state in the service. Every request it makes is
  judged by its token (section 3); when it exits, nothing remains to expire or
  revoke.
- If the user signs in to UAC with **another** administrator's credentials, the
  elevated window runs as that account. "Your own folders" then means that
  administrator's profile, and the log records both accounts (the window's
  token and the session's interactive user).

### 6.4 The same pattern elsewhere

Setup (standalone) and the local-jobs editor need admin under section 4. They
get the same button and the same elevated-window pattern, each showing only its
own tab. One mechanism, three entry points.

## 7. Can the console or the service be fooled?

- **A modified or replacement console** gets the rights of the account it runs
  as, because the service reads identity from Windows and ignores the request's
  claims. The console holds nothing worth stealing after V4-CONSOLE C2.
- **Malware running as the user** can use the pipe with that user's rights,
  which it already has. It cannot reach an elevated window (integrity levels),
  and there is no stored approval to ride.
- **A fake service** (a process that creates the pipe name first) is stopped
  twice: the real service refuses to start without the first instance, and the
  console verifies the server process before sending a byte.
- **The network**: refused by the pipe flag and the DACL.
- **What no design stops**: a local administrator can replace or patch the
  service itself. Program Files is writable only by administrators, and
  Authenticode signing (`docs/CODE-SIGNING.md`, pending) is what makes a
  modified binary visible.

## 8. Logging and audit

Every mutating request logs the caller's account, session, elevated flag and
client image path in the service log. Restores and downloads already report to
the control plane as first-class events (V4-STATUS, "Restores are reported");
the event gains `caller_account` and `elevated`, so the portal can tell an
administrator's restore to `System32` from a user's restore to their Documents.

## 9. Size

The console side of the pipe is a file open and two `net/http` helper calls.
With Wails' WebView2 downloader moved to the service (V4-CONSOLE D2), the
console measured 9,318,400 bytes stripped against 13,268,992 today. The service
gains the pipe listener, identity, access checks and impersonated writes
(estimated under 100 KB, using `x/sys/windows` and the standard library only)
and loses the token code.

## 10. The work, in order

These follow V4-CONSOLE's C1 to C3 (the console must already be API-only and
its own module) and replace C4's loopback client.

| # | Pull request | Tests first |
|---|---|---|
| P1 | **The pipe and the identity.** Listener, DACL, first-instance flag, per-connection identity on the request context, console client with server verification. Token file, port, Origin checks deleted. V4-CONSOLE D2's runtime check moves into the service; console built with `wv2runtime.error` | Windows CI: a client in the normal runner session gets `elevated=false`; a second pipe-name creator before the service makes the service fail to start; a remote-style connection is refused; a server not running as SYSTEM is refused by the client; a request that claims an identity in its body gets the token's |
| P2 | **The route table** (section 4). Settings and job writes require admin | Every route declared (an undeclared one refused); each admin route refused with `elevated=false` and served with `true`; `readonly.go` still applies on top |
| P3 | **Browse filtering and scoped restore** (section 5), the picker in the service | Fixture snapshots with stored descriptors for two SIDs: a user sees only theirs, search included; a destination outside the profile, a junction pointing out of it, and in-place mode are each refused for a user; a user restore runs impersonated (owner of the written file is the caller); admin unchanged |
| P4 | **The Elevate button and the elevated window** (section 6), in Browse, Setup and Jobs | Render tests: button shown for `elevated=false` (both rows of 6.1), hidden for `true`; no UAC call on tab entry (the binding is only called from the button handler); Windows CI: an elevated child started with `--elevated-browse` reports `elevated=true` to the service and exits with the chosen tab |
| P5 | **V4-CONSOLE F2.** The DEK file gets `keyacl_windows.go`'s narrow ACL; the DPAPI scope question reopened | the key file's ACL asserted on Windows CI |

### P1 as built (2026-10-20)

As specified, with these details settled in the building. Read the first two
before P3.

- **Server verification uses the SCM, not the executable's path.** §3 says the
  console refuses unless the server "runs as SYSTEM from
  `%ProgramFiles%\NimbusBackup\NimbusBackupSVC.exe`". Two things make the path
  the wrong test: the installer lets the install folder be chosen
  (`WIXUI_INSTALLDIR`), so a fixed path refuses a legitimate install; and a
  standard user cannot open a SYSTEM process to read its path at all. The
  check is (1) the pipe's **owner is SYSTEM** (the service sets `O:SY`
  explicitly; a process that is not SYSTEM cannot name SYSTEM as owner), and
  (2) `GetNamedPipeServerProcessId` equals the process id the **Service
  Control Manager** reports for `NimbusBackup` (any interactive user may query
  a service's status; only an administrator can register or repoint one,
  which §7 already places beyond any design). `api.serviceCheck`.
- **Identification level and P3's impersonated writes conflict.** §3 has the
  console open the pipe with `SECURITY_IDENTIFICATION` so an impostor cannot
  act as it; §5.2 has the service write "while impersonating the caller".
  An identification-level token can be read and used for `AccessCheck`, but
  cannot be impersonated for a write. P1 does what §3 says. **P3 needs a
  decision (CJ).** Recommendation: keep identification level, and make §5.2's
  write as SYSTEM after `AccessCheck(destination's descriptor, caller's token,
  FILE_ADD_FILE | FILE_ADD_SUBDIRECTORY)` on a handle to the opened
  destination (so the check and the write are about the same object), with
  the file's owner set to the caller (SYSTEM holds `SeRestorePrivilege`). That
  keeps §5.2's two properties (the caller's own rights decide; files are the
  caller's) without handing an impersonation token to whatever is serving the
  pipe. The alternative, a second connection at `SECURITY_IMPERSONATION` after
  the first has verified the server, exposes an elevated window's
  administrator token (P4) to a server the console has not verified on that
  connection.
- **`GET /caller`** is a new route: the identity the service read for this
  connection (`user_sid`, `account`, `session_id`, `elevated`, `admin`; pid and
  image are log-only and not on the wire). P1's tests read the service's view
  through it, and P4's button needs it. User requirement; P2's table must list
  it. Allowed under the read-only lockdown.
- **Identity is read after the first byte.** Windows refuses
  `ImpersonateNamedPipeClient` until the client has written, so the server
  connection resolves its caller on its first read: before net/http has
  parsed anything, which is what §3 needs. The client's token
  (`TOKEN_QUERY | TOKEN_DUPLICATE`) is held for the connection's life and
  closed with it; one request per connection makes that the request's life.
- **Logging (§8, the local half).** Every request that is not a GET or HEAD is
  logged with account, SID, session, elevated, admin, client pid and image. The
  control-plane event fields (`caller_account`, `elevated`) are P3's, with the
  restores they describe.
- **No `http.Client` in the console.** `api.Client` dials a connection per
  request, sets one deadline over the whole exchange, `req.Write`,
  `http.ReadResponse`, and closes the connection with the body. Tests point it
  at an `httptest` server with `api.NewClientAt(url)`; a test gives
  `Handler()` an identity with `api.FixedCallerContext`.
  `TestOnlyTestsUseFixedCallerContext` fails if any non-test file in the
  repository uses either.
- **Failing to create the pipe fails the service's start.** `NimbusService.Start`
  creates the listener before it returns; the SCM sees the error. Outside
  Windows `ListenPipe` returns `ErrPipeUnsupported`, so the Linux service view
  (which exists for the linter and tests) does not start.
- **Removed:** `EnsureToken`, `restrictToOwners` and `acl_*.go`, the token
  transport and header, `api.TokenPath` and `api.DataDir` (the data directory
  is the service's own again, `gui/config.go`), port 18765, the Origin check,
  and `X-Nimbus-Token` from log redaction. On start the service deletes an
  `api-token` file an older version left in `ProgramData\NimbusBackup`.
- **D2, the WebView2 runtime.** On start the service reads the per-machine
  `pv` value Microsoft documents for detection; if there is no runtime at or
  above Wails v2.8.0's minimum (94.0.992.31), it downloads the Evergreen
  bootstrapper over HTTPS (redirects only to `*.microsoft.com`) into a folder
  only SYSTEM and Administrators can write, requires a valid Authenticode
  signature whose signer is **Microsoft Corporation**, and runs it with
  `/silent /install` (per-machine, since it runs as SYSTEM). A failure is
  logged and retried at the next start. The console sets Wails' missing-runtime
  message to point at the service rather than "contact your administrator".
- **`wails.json` never set the WebView2 strategy.** Its `"webview2":
  {"installmethod": ...}` key is not read by the Wails CLI (v2.8.0 or the
  v2.12.0 CI installs); the strategy is `wails build -webview2`, whose default
  is `download`. That is where the shipped console's downloader came from.
  Build GUI now passes `-webview2 error`, the inert key is removed, and
  `console/deps_test.go` reads the workflow and `scripts/local-gates.sh` to pin
  the flag and the tags (`TestTheShippedTagsAreTheBuildsTags`). The same file's
  `"windows": {"manifest": {"level": "requireAdministrator"}}` is also not
  read (the console runs `asInvoker`), which P4 depends on; left for P4 to
  remove.
- **The tests**, Windows CI (S8, `gui/api/pipe_windows_test.go`). One process
  is both ends, so the pipes carry the production descriptor with the test's
  user in SYSTEM's two places (derived from `pipeSDDL`, not restated), and
  `TestThePipeSecurityDescriptorIsTheSpecs` checks the production descriptor
  entry by entry. §10's "a client in the normal runner session gets
  `elevated=false`" is built as a token Windows cannot call elevated
  (Administrators deny-only, privileges removed), because hosted runners may
  run elevated; the runner's own token is checked against what the service
  saw as well. Remote refusal is tested for each defense alone, after a
  control pipe with neither proves the runner can reach its own pipes over
  SMB. Every refusal is paired with the same setup succeeding.
  `gui/localapi_test.go` checks that `Start` fails when the pipe does, and
  `gui/webview2_windows_test.go` the signature check (a Microsoft-signed .NET
  Framework executable, a changed signer name, an unsigned binary, a tampered
  one).
- **Lint.** `gui/api` is its own module and no lint pass reached it; Lint now
  runs it in its windows view (and `scripts/local-gates.sh` does). It needed
  only a package comment and two unchecked `Close`s.
- **Size.** Console **11,463,680 to 9,932,800** bytes stripped (local, the
  V4-CONSOLE §10 method), against §9's prototype 9,318,400; the console
  carries more binding code than the prototype, as C3 found. No
  `http.Transport`, `http.Client` or TLS handshake code remains (package
  initializers only). Service 11,073,024 to 11,123,200. Budget in Build GUI:
  **10,350,000**, not 9.6 MB, set as C3 set its own (shipped expected about
  1.5% above local, plus about 270 KB).

## 11. Open

- Whether stored descriptors exist for every entry in existing directory
  backups taken before the ACL side-car was added. If not, those backups show
  nothing to a user caller (5.1), and only an elevated window can browse them.
  That is the safe direction; P3 measures how many such backups exist on the
  bed.
- Whether a terminal-server deployment wants users to restore at all. Section 5
  makes it safe; org policy can still turn it off.
- **Before P3:** identification level against impersonated writes (section 10,
  "P1 as built", second item).

### P2 to P5 as built (2026-12-03)

**Decision taken (CJ may overturn).** P1's open question (identification-level
impersonation) is answered with its recommendation: the console keeps
`SECURITY_IDENTIFICATION`; the service checks the caller's rights itself and
writes as SYSTEM; the owner of what it writes is to be set to the caller (see
"not built" below).

**P2, the route table (`gui/api/routes.go`).** Every route is registered
through `Server.handle(pattern, handler, read, write)`; the two needs are
`NeedUser`, `NeedAdmin` or `NeedNone` (method not served: 405 before the
handler). `routeMiddleware` runs inside the read-only lockdown, which keeps its
own allowlist and still answers first on a locked machine. A path that is not
clean (`..`, `.`, `//`) is refused 400, not cleaned; an unregistered path is
404 even to an administrator. An admin route refuses a standard user and a
UAC-filtered administrator with `[NB-3020]` (en/fr/es). Admin: `/config/save`,
`/controlplane/save`, `/jobs/create|update|delete/`, `/pbs/save|delete/|default|
fingerprint|test|discover`, `POST /storage/identity`. User: everything else,
including `GET /pbs/servers` (sanitized, no secret; the Backup and Restore
screens need the list for a standard user; **taken, CJ may overturn**) and
`/caller`. Tests (`routes_test.go`): the admin set equals the specified list;
each admin route refused to a standard user and a filtered administrator and
served to an elevated one; user routes open; a 405 before the handler; an
undeclared route refused; unclean paths refused; the lockdown still applies; a
source test fails if code registers a route on the mux directly. Sabotage: a
`/jobs/create` declared `NeedUser` fails two tests. The shared test caller is
now an elevated administrator; the identity tests use a standard user.

**P3, scoped destinations (`gui/api/restore_scope.go`).** A caller who is not an
administrator restores, downloads and space-checks only into their own profile
folder (`Caller.Profile`, read from the token with `GetUserProfileDirectory`,
never from the request; unknown means refused). The destination is judged
after resolving every link on its way (a junction or symlink leading out of
the profile is outside; a destination that does not exist yet is judged by its
deepest existing ancestor). Restoring to the original locations (`mode:
original`) needs an administrator. Refusals: `[NB-3021]`, `[NB-3022]` (en/fr/es).
An elevated administrator is unscoped. Tests cover the confinement (profile,
other user, system folder, `..`, a same-prefix sibling, a link out, below a
link out, relative, empty), each op's destination field, and the restore
endpoints for a user and an administrator. **Not proven on Windows:** that
`filepath.EvalSymlinks` resolves NTFS junctions the way the Linux test's
symlink stands in for (ledger rows on W3), and the time between check and
write (a destination swapped after the check) is closed only by the owner and
rights of the profile itself.

**P4, Elevate permissions.** `GetCaller`, `GetStartTab`, `Elevate(tab)` and
`EndElevated(tab)` are console bindings; `console/elevate_windows.go` starts a
second instance with `ShellExecuteEx` / `runas` (`--elevated-tab=<tab>`), waits
on its process handle and returns the tab from its exit code (a declined
prompt is `[NB-3023]`, nothing changes; a failed start `[NB-3024]`). The
elevated instance has its own single-instance id and web profile
(`WebView2-admin`), no tray, a header badge, shows its one tab, and ends with
the chosen tab when another is picked or the window is closed. The button
(`components/ElevateButton.jsx`) is drawn in Restore, Setup and the jobs
section, hidden (not disabled) when the window is elevated or the service has
not said who it is. The first window hides while the elevated one runs.
Not carried to the elevated window: the theme, accent, font size, language and
open snapshot (6.2); the elevated window starts with its own defaults. **Not
proven:** every Windows behavior (UAC prompt, the hide and return, the exit
code, the lock names), ledger rows on W3.

**P5.** `master.key` takes `restrictToServiceOnly` (SYSTEM and Administrators)
when created and on every load, so older installs are repaired; a failure is
logged, not fatal. `TestMasterKeyFileHasTheNarrowACL` (Windows CI) asserts the
ACL, and that a widened file is narrowed on the next load. The DPAPI scope
stays machine scope: the file's ACL, not the protector, is the control, and a
user-scope protector would tie the key to the SYSTEM profile and break the
service on a profile change. Taken, CJ may overturn.


### P3 completed (2026-12-07)

The three parts section 10 listed as not built are built. Choices taken where
the spec left room are marked **taken, CJ may overturn**.

**5.1, browse as the caller.** `RestoreHandler` now takes the caller
(`RestoreQuery(c, op, ...)`, `RestoreJob(ctx, c, op, ...)`), so the handler
filters by the identity the pipe read, never by the request. The pipe keeps the
caller's token in a handle of its own (`api.Access`, `access_windows.go`):
`AccessCheck` accepts an identification-level token, so the console keeps
`SECURITY_IDENTIFICATION` and the service never impersonates. An
administrator is not asked. Anyone else sees an entry only if
`AccessCheck(stored descriptor, token, FILE_READ_DATA / FILE_LIST_DIRECTORY)`
allows it **and** every directory above it does too (a readable file under a
folder the caller may not list would otherwise be reachable by name).
Fail-closed everywhere: no side-car in the snapshot, no descriptor for the
path, a descriptor that does not parse, a caller with no token handle, each
hide the entry. Directory backups read `nimbus-acls.json.gz.blob`
(`PBSClient.FetchBlob`, decrypting with the snapshot's key; cached for eight
snapshots); the descriptors are de-duplicated, so a caller costs one
`AccessCheck` per distinct descriptor, not per file (`restore_access.go`).
Search results are filtered per snapshot the same way. Disk images read the
NTFS descriptors through `imagebrowse.SecurityReader` on a standard user's
first use of a scanned partition (`imagebrowse_acl.go`), so an administrator
never pays for them; a file system with no descriptors (FAT, exFAT) shows
nothing to a standard user. A folder's rolled-up size counts files the caller
may not see, so it is shown to a standard user as 0. **Cost not measured:**
the first volume browse by a standard user reads every entry's descriptor; the
bed measures it (ledger row L-RESTORE).

**5.2, restore as the caller.** The selection is re-checked where the job
starts, not trusted: it is expanded over the snapshot's own entries to the
explicit files the caller may read, and the engine is handed only those
(`selectedForCaller`; an empty selection means the permitted files, never
everything; nothing permitted is `[NB-3025]`). `RestoreOptions.LayoutPaths`
keeps flat-mode layout following what was chosen rather than what survived the
filter. The destination is checked twice: inside the caller's profile after
resolving links (`restore_scope.go`, as before), and now by
`AccessCheck(destination folder's descriptor, token, FILE_ADD_FILE |
FILE_ADD_SUBDIRECTORY)` on the deepest existing folder (`Caller.PathAllows`,
`[NB-3026]`). Owner: after a job the files and folders it created are owned by
the caller (`SetNamedSecurityInfo` with `SeRestorePrivilege`, enabled for the
call; `owner_windows.go`), found by creation time since the job began, so a
file that was there before is not re-owned. A job outlives its connection, so
it gets its own cloned token handle (`Caller.Detached`) and releases it when it
ends. **Taken, CJ may overturn:** the check and the write are two steps (the
service writes as SYSTEM); the window between them is closed only by the
profile's own ownership, as P3's first half recorded.

**5.3, the folder picker.** `POST /fs/list` and `POST /fs/mkdir`
(`gui/api/fs.go`, `gui/fs_service.go`), user routes. A listing shows a folder
only if the caller's token may list it; `Writable` is `AccessCheck` for adding
entries; an empty path is the caller's own Downloads folder from their token's
profile (so `DefaultSaveDir` is `/fs/list` with no path). A new folder is made
where the caller may create one and is theirs. The confinement of
`controlplane_fsbrowse.go` (an absolute local path, no network or device
paths) applies. The console's four bindings are one request each and
`console/pathpicker.go` and its drive helpers are gone (the no-local-I/O test's
exemptions for them with it). Refusals `[NB-3025]` to `[NB-3027]` are in
en/fr/es. Supersedes the earlier "leave the picker in the console" decision.

**Proven where.** Unit tests (Linux): the filter, the selection expansion, the
side-car round trip, the one-check-per-descriptor property, the caller reaching
the handler, a job's token being its own and released, the routes and their
refusals, the picker's confinement. Windows CI: `AccessCheck` against real
descriptors and the process's own token, the folder descriptor check against a
deny ACE, the config files' ACL. **Not proven here:** that the stored SDDLs of
a real backup made on the bed resolve to the right answers for a real second
account (ledger rows L-RESTORE, W3), that ownership lands on a real NTFS
volume, and the volume-descriptor cost above.

### Remote clients: what is proven (2026-12-03, cause found 2026-12-07)

`PIPE_REJECT_REMOTE_CLIENTS` is the proven defense: the Windows smoke job
opens the pipe over SMB and is refused, and the same job proves the control
(an unprotected pipe is reachable that way). The descriptor's NETWORK denial
(`D;;GA;;;NU`) is a second line, and `TestThePipeRefusesRemoteClients` observes
it and does not assert it (CJ, 2026-12-07: taken, may be revisited).

**Why the denial did not refuse the runner's loopback client** (the test's
`DIAG` lines, run 47849981248 onward): an SMB connection from a machine to
itself (`\\localhost`, over `[::1]`) is not a network logon. The service read
the loopback client's token from the server side and it is the caller's own
interactive token: session 2, the interactive and logon-session SIDs, and **no
`S-1-5-2` NETWORK**. A deny on NETWORK cannot match a token that does not hold
it, so the pipe's descriptor treated the connection as the local user it is.
That is the correct result for a local user and not a hole: a client on
ANOTHER machine arrives with a network logon, carries NETWORK, is denied by
the descriptor, and is also refused by `PIPE_REJECT_REMOTE_CLIENTS`. So the
test as written cannot prove the denial on one machine, and no change to the
descriptor or the runner would make it. Proving it needs a second machine
(ledger rows W2/W3: connect from W3 to W2's pipe over SMB and expect refusal,
with the pipe's mode relaxed in a test build so only the denial is under test).
