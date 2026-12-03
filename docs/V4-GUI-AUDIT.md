# v4: audit of the client GUI against the operating model

**Status (2026-12-03).** S1 and S2 are built and merged; S3 to S13 are
built (`feat/v4-finish-client`; section 5, "S3 as built" to "S13 as built").
S13 is built ("S13 as built"). The Windows tray check and Appendix D's five
facts need the bed (ledger). Written against `v4_dev` at `226595c`;
every line number below is `gui/frontend/src/App.jsx` at that commit unless
another file is named, so after S1 the App.jsx line numbers past the removed
blocks are stale by up to a few hundred lines. CJ's answers of 2026-10-09 are
recorded in section 7 and applied below.

**Changed by two later specifications (2026-10-17).** `docs/V4-CONSOLE.md`
makes the console a separate module whose every binding is one call to the
service, and `docs/V4-LOCAL-API.md` replaces the loopback port with a named
pipe that knows the caller. Effects on the rows below: S8's Go half (local-job
writes only through the local API, and the test that the GUI links no job
writer) is V4-CONSOLE C2 and its module allowlist; S8 keeps the screens. S6
(Setup), S8 (Jobs) and S10 (Restore) each gain an **Elevate permissions**
button, shown only while the window is not elevated, which opens that tab in
an elevated window; no screen prompts for UAC on entry (V4-LOCAL-API section
6). In S10, a non-elevated Browse shows only the files the caller's account
could read and restores only into the caller's own profile (V4-LOCAL-API
section 5). The in-app folder picker moves into the service (V4-LOCAL-API P3).
Finding 3 closes in V4-CONSOLE C2. **Closed (C2, 2026-10-18):** the job
bindings call `/jobs/create`, `/jobs/update` and `/jobs/delete/{id}`, and the
test that they are refused while locked is
`gui/console_bindings_test.go:TestJobWritesAreRefusedWhileLocked`. The history
card reads `GetRecentRuns` (section 3.8's single source); its redesign is
still S11.

Companion documents: client `docs/V4-PIPELINE.md`, `docs/V4-RESTORE.md`;
NimbusControl `docs/V4-CLIENT-CONFIG.md`, `V4-AUDITABILITY.md`,
`V4-PBS-OPACITY.md`, `V4-ORG-SURFACE.md`, `V4-FIRST-ENROLLMENT.md`,
`V4-RUN-AUDIT.md` (1.3a, the handshake), `V4-UX.md`, `V4-FRONTEND.md`.

CJ's brief (2026-10-09): standalone clients are an edge case and the code this
was forked from was not built for a client-server model. Audit every GUI
process, and every component, field, button and text in it, for (1) whether it
belongs in a client-server product and (2) whether it is clear and consistent
in one design language built for that model.

---

## 0. How to read this document

**Verdicts.** `KEEP`, `CHANGE` (stays, but differently), `REMOVE` (gone in
every state), `HIDE-M` (absent when the machine is managed, present when
standalone), `STANDALONE` (the standalone-only control; same as HIDE-M, used
where the element exists only for that case).

**Rule names used in the "Spec" column.**

| Tag | Source |
|---|---|
| R1 | CJ ruling 2026-10-09: an organization's people never see PBS (server, datastore, namespace, snapshot path, which server) |
| R2 | CJ ruling: encryption is a switch for organization users; the level is superadmin-only |
| R3 | CJ ruling: a GUI-started backup asks the server first (`V4-RUN-AUDIT.md` 1.3a) |
| R4 | CJ ruling: the run's UUID is the "Run ID"; "job" means the schedule or definition |
| PIPE | client `docs/V4-PIPELINE.md` (the GUI renders, the service executes) |
| CFG | `V4-CLIENT-CONFIG.md` (managed vs local jobs, GUI lock, standalone toggle) |
| AUD | `V4-AUDITABILITY.md` (nothing only in an agent log) |
| OPQ | `V4-PBS-OPACITY.md` (the client never builds or asks for a PBS identifier) |
| ENR | `V4-FIRST-ENROLLMENT.md` (a new machine reports no errors) |
| UX | `V4-UX.md` section 8 (portal navigation rules and vocabulary) |
| PREF | CJ's standing preference: tiles, not tables with their own scrollbars |

**Evidence.** "Verified" means read in the code at the commit above. "Confirm on
the bed" means the code says so but only a Windows machine (agent 11 or 12) can
prove what the screen shows; those are listed in Appendix D and nothing is
built on them until confirmed.

---

## 1. What the audit found (ranked)

1. **The product still presents itself as the upstream vendor's product.**
   Header subtitle on every screen ("Backup client for Proxmox Backup Server -
   RDEM Systems"), a remote logo fetched from `nimbus.rdem-systems.com` on every
   About open, two order-storage links with tracking parameters, a copyright
   line, the MSI's Programs and Features help/about/contact links, the
   Wails author block. Section 3.11 and Appendix A.
2. **An organization user is shown PBS on the Servers, Backup, Restore and status screens.** The Servers
   tab is entirely PBS; the Restore tab starts from a PBS server picker and a
   typed backup-id; the locked status page prints the PBS host and datastore;
   snapshot cards, search hits and history rows print the backup-id; 31 catalog
   strings per language say "PBS" or "Proxmox". R1 forbids all of it.
3. **Managed jobs are invisible, and local-job writes bypass the lock.** The
   Backup tab lists only `scheduled_jobs.json`; the server's jobs live in
   `managed_jobs.json` and no GUI binding reads them (verified: `GetScheduledJobs`
   reads one file). A managed machine therefore shows a Scheduled-jobs list that
   omits its real jobs. Separately, `SaveScheduledJob`, `UpdateScheduledJob` and
   `DeleteScheduledJob` are Wails bindings that write the file from the GUI
   process (`scheduler.go` has no build tag), so the local-API allowlist in
   `readonly.go` never sees them: under `gui_read_only` the GUI hides the
   controls and nothing refuses the write (CFG 5.1, "the GUI hides, the service
   refuses").
4. **An enrolled machine is told to configure a PBS server.** `pbs_target` from
   the check-in is written to the legacy single-server fields
   (`applyPBSTargetFields`), but `ListPBSServers` returns only the multi-server
   map (`config.go:473`). So a healthy managed machine shows "Configure your
   first PBS server to start backups" and a Restore picker reading "No server
   configured". Confirm on the bed (Appendix D).
5. **The user types the PBS backup-id** (Backup tab 2508, Restore tab 2858) and
   the client falls back to the hostname. OPQ 3.4 ends both.
6. **The Start button and the Restore tab ignore the operating model.** Start posts directly, never
   consults `restrict_unmanaged_backups` (the status already carries it,
   `controlplane_glue.go:331`), and a refusal arrives as a toast that vanishes
   after five seconds. R3 adds the handshake and the refusal reason must be a
   state on screen, not a toast. The Restore tab never reads `policy_file_restore`
   (verified: the string does not occur in the front end), so it is drawn in full
   on a machine whose organization forbids file restore and the service refuses
   each call; CFG 5.1 and UX 8.1 rule 4 want the browser absent.
7. **Messages are ephemeral and mostly emoji.** 92 `showStatus` calls, every one
   auto-hiding after 5 s, rendered at the bottom of the active tab, below the
   fold on a normal window. About 210 emoji characters in `App.jsx`, most of them decoration; nine native
   `confirm`/`alert` dialogs.
8. **Hardcoded French and duplicate catalog keys.** Ten live literals and thirteen dead fallbacks bypass
   `t()` (Appendix B); the Servers tab uses two parallel key sets for the same
   buttons (`test`/`testBtn`, `edit`/`editBtn`, `statusTesting`/`testing`...).
9. **Dead code from the fork.** Three unreferenced handlers (`handleSaveConfig`,
   `handleTestConnection`, `handleLoadConfigFile`), two unused states, a Servers
   table that can never render (it sits inside the `pbsServers.length === 0`
   branch and maps over that empty list), a mode test that can never be true
   (line 2564, see 3.6), and the dead tab name `'scheduled'` (line 2685).
10. **Auditability gaps (AUD 0).** Security-posture warnings exist only in the
    agent log and a GUI banner and are never reported; the local job-history file
    is a second history with different content from the server's.

---

## 2. The context every screen is drawn from

Today each screen decides for itself what the machine is: `cpStatus` (polled
every 30 s), `readOnly` (a second, separate 30 s poll), `systemInfo` (read once
at mount), and several places read none of them. Result: no screen knows
whether it is managed.

**Proposal: one context object, computed once, passed down.** No new endpoint:
everything is already in `GetControlServerStatus()` and `IsReadOnly()`.

| Field | Source | Meaning |
|---|---|---|
| `serviceUp` | `GetSystemInfo().service_available` / poll failure | the local service answers |
| `managed` | `cpStatus.enrolled` (agent id > 0) | a control server owns this machine |
| `enrolling` | `cpStatus.configured && !enrolled` | URL set, token pending or in flight |
| `standalone` | `!cpStatus.configured` | no control server at all |
| `locked` | `IsReadOnly()` (`gui_read_only`) | status page only |
| `suspended` | `cpStatus.org_suspended` | org suspended; scheduled runs do not start |
| `restrictUnmanaged` | `cpStatus.restrict_unmanaged_backups` | org forbids work not authored by the server |
| `fileRestore` | `cpStatus.policy_file_restore` | org permits file restore on this machine |
| `policyKnown` | `cpStatus.policy_known` | a policy has arrived; absent means "unknown", never "permitted" |

States, and what the GUI is in each:

| State | Condition | The GUI is |
|---|---|---|
| Standalone | `standalone` | the full product, the edge case (section 5.2 of CFG; the service toggle still governs unmanaged work) |
| Enrolling | `enrolling` | a status screen with one sentence and no errors (ENR 0) |
| Managed | `managed` | the design target: a status and request front end |
| Managed, locked | `managed && locked` | the status page only (3.2) |
| Managed, suspended | `managed && suspended` | Managed, plus a banner; Start refused with the reason |
| Service down | `!serviceUp` | one sentence: the backup service is not answering, with what to do; nothing else renders |

`managed` and `standalone` are the two columns used in every table below.
Where a verdict says only one word it applies to both.

---

## 3. The processes

Each section: what the screen does today (element by element, with line
numbers), the verdict, then the two states side by side. "M" is managed,
"S" is standalone. Where the two are identical the table says "both".

### 3.1 First run and enrollment

What a new machine shows today. There is no first-run screen: the window opens
on the Servers tab (initial state, line 81) whatever the machine is.

| Moment | Today | Spec | Target |
|---|---|---|---|
| Installed from an MSI with a provisioning profile, before the first check-in | Servers tab: control-server block with the URL filled in and an empty token box; below it the PBS welcome box "Configure your first PBS server to start backups" | ENR 0: nothing is wrong, nothing may look wrong. R1: no PBS | **Enrolling** screen: one sentence, "This computer is connecting to your management server.", no fields, no error |
| During enrollment | Same, plus "Not enrolled" in the status line | ENR 0 | Same screen; if the attempt failed, the failure in plain words and the next step (3.4) |
| Enrolled, storage not yet assigned | PBS welcome box still shown; Restore picker reads "No server configured" (finding 4) | ENR R3: waiting is a state with neutral wording | Status screen, storage tile "Not assigned yet" (neutral dot), no error |
| Enrolled, devices not yet approved | `StorageIdentityPanel` titled by `status.error ? storageError : storageTitle` | ENR R3, R4 | Neutral "Awaiting device approval" until a real error exists (3.10) |
| Hand-installed, no profile (standalone) | Control-server block and PBS forms, nothing explains which is optional | CFG 5.2: standalone is supported but the edge case | Status screen with a "Set up this computer" panel offering the two paths: connect to a management server, or add your own backup storage (3.4, 3.5) |

| Element | Verdict | Why |
|---|---|---|
| Initial tab `servers` (line 81) | CHANGE | M and enrolling open on Status; S opens on Status too, with the setup panel |
| Welcome box (1980-1996) | HIDE-M, REMOVE its vendor link | Shown on an enrolled machine today (finding 4); wording "your first PBS server" violates R1 |
| "Don't have a PBS server yet? Order Nimbus Backup storage" + `utm_` link (1985-1994) | REMOVE | Third-party sales link carrying the app version; see 3.11 |

### 3.2 The status page, which is also the locked view

`StatusPanel.jsx` (310 lines) is already the right shape: three polled
endpoints, nothing executable. It is rendered instead of the tabs when the org
sets `gui_read_only` (line 1893). Its audit is mostly about R1 and wording.

| Element | Today | Spec | Verdict |
|---|---|---|---|
| Subtitle `hostname={config['backup-id']}` (1894) | Prints the PBS backup-id, not the computer's name | OPQ 3.4, R1 | CHANGE: the OS hostname (`hostname` state already holds it) |
| Connection tile "Control server" (229) | Host name, last check-in, raw `last_error` | R1 does not cover the management server; Q3 decides what it shows | CHANGE: connected / not connected and last check-in; host under a "details" disclosure |
| PBS tiles: title `p.name`, lines `p.host`, `p.datastore` (237-249) | Names the PBS server and datastore | **R1** | CHANGE: M shows one tile "Backup storage" with a state (reachable, not reachable, not checked yet) and a last-checked time; S shows name and host as today |
| `panelNoDestinations` empty text | Appears on a machine awaiting provisioning | ENR 0 | CHANGE: "Backup storage has not been assigned yet." (neutral) |
| Live run: name `run.job_name \|\| run.backup_id` (109) | Falls back to the PBS backup-id | OPQ, R4 | CHANGE: job name, else "Manual backup"; show the Run ID (short, copyable) |
| Live run: trigger prints the raw word (`schedule`, `portal`, `manual`...) (115) | Developer vocabulary | UX 2: "started from the portal" | CHANGE: translated phrases (Scheduled, Started from the portal, Started on this computer, At startup) |
| Live run: chunks "new / reused" (118) | Counter pair with no label meaning | none | CHANGE: keep under "Details"; the headline is percent, data, elapsed |
| Seven-day rollup keyed by `toISOString().slice(0,10)` (137) | Groups by **UTC** day, so an evening run in Texas lands on tomorrow | none | CHANGE: group by local day |
| Rollup shows the worst outcome of the day | Correct and documented (comment above `rollupByDay`) | none | KEEP |
| Detail table of 10 rows, result shows raw `r.error` (278-300) | Does not run NB codes through `localizeMessage`, which exists only inside `App` | A: errors say what happened | CHANGE: one shared message localizer (4.3); rows as tiles (PREF) |
| `panelManagedNotice` | Explains the lock | none | KEEP |
| Locked view renders no header controls (1893-1895) | A locked user cannot change language or text size | presentation only, no service call | CHANGE: render `HeaderControls` (theme, size and font, language) |
| Storage identity panel in the locked view | Present (`readOnly` prop) | CFG 5 | KEEP |

M versus S: identical except the storage tile (above). The locked view is a
managed state by definition; a standalone machine has no organization to lock it.

### 3.3 The frame: header, tabs, banners, header controls

| Element | Today | Spec | Verdict |
|---|---|---|---|
| Title `appTitle` with a shield emoji (1902) | "Nimbus Backup" | branding (CFG 6) | CHANGE: no emoji; name from branding (4.12) |
| Subtitle `appSubtitle` (1903) | "Backup client for Proxmox Backup Server - RDEM Systems" in all three languages | R1 (names PBS), vendor | REMOVE |
| Tabs `servers, backup, restore, about` as clickable `div`s (1935-1947) | Not focusable, no role | accessibility; UX 8.1 rule 4 | CHANGE: buttons with tab roles. M: Status, Back up, Restore (only if `fileRestore`), About. S: Status, Back up, Restore, Setup, About |
| Suspended banner (1910) | `<p class="card" role="alert">` | F-22 | KEEP; Start must also say why it refuses (3.6) |
| Security warnings banner (1927-1934) | English strings from Go, agent-log only | AUD 0 | CHANGE: 3.10 |
| Header controls: theme (auto/light/dark), accent swatches, text size, language with flag emoji | Persisted in `localStorage` | none | KEEP; language list shows names only (a flag is a country); the **A** dropdown gains the font choice (4.10); default accent from branding when managed (4.12) |

### 3.4 Connecting to the control server

| Element | Today | Spec | Verdict |
|---|---|---|---|
| Section title and hint (1953-1954) | "Control server" | UX vocabulary | CHANGE: "Management server" |
| Status line: dot, host, "Connected", "Agent ID 12", last check-in, raw `last_error` (1955-1967) | Prints the numeric agent id and any transport error | ENR 0, AUD 0 | CHANGE: M shows connected / not connected and last check-in; id and host in "Details". A failure reads "Could not reach the management server. It will retry every N seconds." plus the code |
| URL, enrollment token, certificate fingerprint inputs and Save (1968-1976) | Always visible, also after enrollment | Provisioning supplies these (`provisioning.go`); typing them is the hand-install exception | M: REMOVE (they cannot be changed once enrolled; re-enrollment is the portal's, UX 11). Enrolling: read-only. S: shown in the setup panel, fingerprint under "Advanced" |
| Token cleared after Save (`setCpForm`, 255) | Good | | KEEP |
| `pending_enroll_token` returned by `ControlPlaneStatusMap` | Never read by the GUI | | USE: it is the "enrolling" signal |
| Status polled every 30 s; errors swallowed (`catch`, 244) | A stopped service looks like the last known state forever | | CHANGE: the context (section 2) records `serviceUp` and the screen says so |

### 3.5 The PBS server forms

Two copies of the same form (2050-2166 for no servers, 2229-2320 for some), plus
a server table that cannot render (2001-2047, inside the empty-list branch).

| Element | Today | Spec | M | S |
|---|---|---|---|---|
| The whole Servers tab | Nine fields, list, test/edit/default/delete | R1, CFG 2 (server-defined configuration is authoritative and read-only on the client); `pbs_target` already writes the target | **REMOVE** | CHANGE to "Backup storage" setup (below) |
| Server name | free text | | | KEEP |
| Server ID (+ placeholder `pbs-ssd`) | Developer identifier typed by the user | OPQ: no identifiers typed | | REMOVE (generate silently) |
| URL, Auth ID, Secret | `https://pbs-ssd.example.com:8007`, `backup@pbs!token-name`, uuid placeholder | | | KEEP; label "API token ID" and "Secret" |
| Datastore | free text | | | KEEP |
| Namespace (optional) | free text | | | KEEP under "Advanced" |
| Certificate fingerprint | free text; the TOFU flow can fill it | | | KEEP under "Advanced"; the pin prompt (`tofuConfirm`) becomes an in-app dialog |
| Description | free text | | | REMOVE |
| Secret placeholder `'•••••••• (laisser vide pour conserver le token actuel)'` (2101, 2280) | French literal, bypasses `t()` | i18n parity | | CHANGE |
| List columns: name, URL, datastore/namespace, status; buttons Test, Edit, Set default (star), Delete | Four emoji buttons per row | PREF | | CHANGE: one tile per server |
| "Multi-PBS" info box with the example `C:\ -> PBS big-data \| C:\Users -> PBS SSD` (2172-2174) | Describes per-path routing. No screen offers it: `StartBackup` takes no server argument and `ScheduledJob` has no server field (verified) | | | REMOVE |
| Two key sets for the same labels: `test`/`testBtn`, `edit`/`editBtn`, `statusTesting`/`testing`, `statusOnline`/`online`, `statusNotTested`/`untested`... | The dead branch uses one set, the live branch the other | | | MERGE |
| Delete uses native `confirm` (751), TOFU uses `window.confirm` (802) | Native dialogs | 4.2 | | CHANGE |
| "Tip: get your API token from the PBS interface" box (2163) | Useful for S | | | KEEP (S only) |

Decided (section 7, Q2): standalone shows exactly one storage server.

### 3.6 A one-time backup (including the handshake, R3)

Today the Backup tab is one form that serves two different processes, "run now"
and "create a schedule", joined by a toggle labelled "Execution mode" (2363).
The portal separates them (UX section 1): *Run Backup Now* opens a dialog with
**Use a schedule** or **Custom**, and nothing starts until Confirm.

| Element | Today | Spec | Verdict |
|---|---|---|---|
| Backup type select, emoji options (2353-2359) | Folders / whole disks | UX 1: Image or Folders | KEEP, no emoji; labels "Folders" and "Whole disks (image)" |
| "Execution mode" segmented toggle: one-shot / scheduled (2363-2381) | Changes what the lower half of the form and the main button mean | UX 8.1 rule 1: a page answers one question | REMOVE: "Back up now" and "Scheduled jobs" become two sections (3.7) |
| Directories textarea, one path per line, typed (2437-2447) | Free text | `V4-JOB-TARGETS.md`: pick, do not type | CHANGE: folder picker (`PathPicker` exists, used today only for the restore destination) |
| Exclusions textarea | Folders only; hidden for image (correct, comment at 2426) | JOB-TARGETS section 4 | KEEP |
| Whole-disk warning box and disk checkboxes ("Boot drive", "Storage device", size) | Works | | KEEP |
| **Backup ID** input, placeholder "Leave empty to use hostname" (2508-2516) | The user types the PBS backup-id; empty falls back to the hostname | **OPQ 3.4, R1** | **REMOVE** (M and S: in S the service allocates it locally) |
| "Use VSS" checkbox | Jargon | | CHANGE wording: "Back up open files (VSS)" |
| Upload limit (Mbps) | Works | | KEEP |
| Exchange section, shown only when Exchange is installed | Works | | KEEP |
| VSS "administrator required" box, condition `systemInfo.mode === 'Standalone' && !is_admin` (2564) | **Can never be true.** `GetSystemInfo` returns `a.mode.String()`, which is "Service Mode", "Service Unavailable" or "In-Process (service)" (`api/mode.go:53`); the spec renamed the mode (PIPE 3.2). The engine runs in the service as LocalSystem, so the user's admin status is irrelevant | PIPE 3.2 | REMOVE |
| VSS "the service is available" info box, `service_available` (2571) | Appears whenever the service answers, i.e. always | | REMOVE |
| "Split the first backup" toggle (2579) and its hardcoded French flow (`executeSplitBackup`, 939-1024) | Issues one `StartBackup` per part with client-built backup-ids (`CreateBackupSplitPlan(backupDirs, backupID)`), confirm and alert text in French | OPQ 3.4, R3, R4; **CJ decided: remove** | **REMOVE** in every state, with `gui/backup_analysis.go` (453 lines) and `gui/backup_split_api.go` (104 lines), their Wails bindings, the `analysis:progress` listener and the `splitFirstBackup*` strings. Nothing else calls them (grepped). About 530 lines that are still 91-98% upstream, so it also shortens the distance (`docs/UPSTREAM-DISTANCE.md`) |
| Progress card (2594-2662): percent, bar, ETA, speed, elapsed, data, chunks, current folder, phase | Fed by the 3 s `/runs/active` poll (PIPE 3.5), the right design | PIPE 3.5 | KEEP; emoji removed; show the Run ID once known |
| Start button "Start backup" (2666-2672) | Posts `StartBackup(type, dirs, drives, excludes, backupId, vss, "")` with no server round trip | **R3** | CHANGE: see handshake below |
| Stop button, drawn only in one-shot mode, disabled at 0% (2675) | The poll shows any run's progress, so Stop works on a scheduled run in the default mode; switching the toggle to "scheduled" removes the button while the run continues | | CHANGE: Stop lives on the progress card of any running run (hidden when locked) |
| Re-run on a failed history row (2796-2809) | Copies directories, backup-id and VSS into the form and scrolls; not the type, exclusions or disks, and it does not switch tab | | CHANGE: "Run again" sends the same request (3.8) |

**The handshake, as the GUI sees it** (`V4-RUN-AUDIT.md` 1.3a). The wire and the
server half belong to the server session and the service's `StartBackup`; the GUI
owns what the person sees:

1. The person presses **Back up now** after choosing a job or a Custom definition.
2. Button becomes "Asking the server..." (no spinner emoji). The service makes
   the request and starts the run on the delivered path.
3. Accepted: the progress card appears with the Run ID. Same card as a scheduled
   or portal-started run (PIPE 3.5): there is no "as if".
4. Refused: a notice that **stays** (4.3), above the button, with the server's
   reason in the person's language: the organization does not allow backups
   started on a computer; the organization is suspended; this computer was
   deactivated; the server cannot be reached. The last is the only one with
   a way forward (the registry override, PIPE 3.1), and the notice says so only
   when the service reports the override is available.
5. Standalone: no handshake, the service starts the run directly.

When `restrictUnmanaged` is known to be set, **Custom is not drawn** and only
the managed jobs can be chosen (UX 8.1 rule 4). While the policy is not yet
known (`policyKnown` false) the screen shows the full choice and the service
decides; absent never means permitted for any other policy.

| | Managed | Standalone |
|---|---|---|
| Choice | A managed job, or a local job, or Custom, subject to `restrictUnmanaged` | A local job or Custom |
| Server round trip | Yes (R3) | None |
| Backup ID field | Gone | Gone (service allocates) |
| Refusal | Persistent notice with the server's reason | Service-side toggle refusal (`AllowUnmanagedBackups`), same notice style |

### 3.7 Scheduled jobs: local jobs and how managed jobs appear beside them

| Element | Today | Spec | Verdict |
|---|---|---|---|
| Whole list visible only in "scheduled" mode (2693) | Hidden behind the toggle | | CHANGE: its own section, always visible |
| Job tile: name, time, "Au demarrage" (hardcoded French, 2708), directories | Name is generated as `Backup <backupId>` (1066) and cannot be set; no last/next run though `LastRun`, `NextRun` and `Enabled` exist in `ScheduledJob` | CFG 2: managed jobs and local jobs are first-class and distinguished | CHANGE: name field; last run, next run; "Created on this computer" label |
| **Managed jobs** | **Not shown.** `GetScheduledJobs` reads `scheduled_jobs.json` only; managed jobs are in `managed_jobs.json`, held by the service (`managed_jobs.go`) | **CFG 2**, finding 3 | ADD: tiles labelled "Set by your organization", read-only, with schedule, last/next run and a **Back up now** button (goes through the handshake). No Edit, no Delete |
| Schedule: a time of day and "run at startup" (2385-2424) | Daily only | CFG 3: PVE calendar events replace `HH:MM`; the server derives expected intervals from the schedule a local job reports | CHANGE: presets that compile to a calendar expression (Daily at, Weekdays at, Every N hours); see Q8 |
| Edit: loads the job into the shared form (2722-2735) | Works; the form title says "Edit mode" in a warning box | | CHANGE: edit in place on the tile |
| Cancel edit: `setActiveTab('scheduled')` (2685) | **There is no such tab.** The four panes are servers, backup, restore and about, so every pane becomes inactive and the window shows the header and the tab strip over an empty body until a tab is clicked | | FIX (S1): stay on Back up |
| Delete (2738-2752) | No confirmation, immediate | UX 4 | CHANGE: in-app confirm naming the job |
| Writes: `SaveScheduledJob`, `UpdateScheduledJob`, `DeleteScheduledJob` are Wails bindings that write `scheduled_jobs.json` from the GUI process (`scheduler.go:102, 195, 242`) | Bypass the local API, so the lock's allowlist never sees them (finding 3). V4-CLIENT-CONFIG 5.3 also wants this file out of the logged-on user's reach | CFG 5.1 | **CHANGE**: the GUI binding calls `/jobs/create`, `/jobs/update`, `/jobs/delete` (they exist, `server.go:98-100`); the service writes. Then a locked GUI is refused by the allowlist with no new code |
| Job's PBS backup-id (`BackupID` in `ScheduledJob`, entered by the user) | Typed | OPQ 3.4: for a local scheduled job the client asks the server once per source when the job is saved (`backup-source`) | CHANGE: not a field; saving needs the server; offline save shows a reason |

| | Managed | Standalone |
|---|---|---|
| Managed jobs | Listed, read-only | Never exist |
| Local jobs | Only when the org does not set `restrict_unmanaged_backups` (Q4); otherwise the section is absent | Always |
| Local job ids | Server-assigned (OPQ 3.4) | Allocated by the service |

### 3.8 History and a run's detail (R4)

| Element | Today | Spec | Verdict |
|---|---|---|---|
| History card: last 6 entries from `GetJobHistory` (the local `job_history` file), scrolling box `maxHeight 400px`, refreshed every 10 s (2768-2810) | The service writes this file; the GUI re-reads it | PIPE 3.4: history is `/runs/recent`, served by the service. Two sources of truth today: the Backup tab reads the file, the status page reads `/runs/recent` | CHANGE: one source, `GetRecentRuns`; stop reading the file |
| Row: status emoji, `job.name`, `toLocaleString('fr-FR')` (2785), `localizeMessage(job.message)` | The date is French in every language | | CHANGE: locale of the chosen language |
| Row has no detail | No way to see duration, trigger, bytes, error text in full, or the Run ID | R4, AUD 4 ("Run ID" shown to everyone who may open the run) | ADD: a tile that opens to start/end, duration, how it started, data sent, result with what to do, and **Run ID** with a copy button, labelled "Run ID" and nothing else |
| Name of a custom run | `manual:HOSTNAME` for console-started runs | UX 1.2: "Manual backup" (portal) / "Manual backup (console)" | CHANGE with the server's naming |
| "Re-run" (failed only) | Fills the form | | CHANGE: "Run again" for any finished run; same request |
| "View in portal" link | none | CJ declined: organization users cannot authenticate to the portal, and a scoped one-machine session is a feature of its own that widens scope against the zero-trust goal | NOT BUILT. Revisit only as that feature |

| | Managed | Standalone |
|---|---|---|
| Source | `/runs/recent` | `/runs/recent` |
| Run ID | Yes | Yes (the service mints it) |

### 3.9 Restore: finding a backup, browsing, searching, files, volumes, download

The engine is already in the service (`V4-RESTORE.md`); this is only what the
screen asks and shows. The unresolved question is whether the tab exists at all
on a managed machine (Q1). The rows give the verdict for the tab as it would
exist if it does.

| Element | Today | Spec | Verdict |
|---|---|---|---|
| Tab always drawn | `policy_file_restore` is never read (finding 6) | CFG 5.1, UX 8.1 rule 4 | CHANGE: M draws the tab only when `fileRestore` is true; S always |
| Beta box: "Restore is in beta" with checks and a cross (2824-2834) | Permanent banner | | REMOVE; the limitations are already carried by the disabled options and their reasons (`restoreMatrix`) |
| **PBS server picker** (2837-2855) | "Source PBS server" | **R1** | M REMOVE; S only if Q2 keeps several servers |
| **"Backup ID to restore"** input (2858-2866) | Typed, defaults to the hostname, French placeholder "hostname ou ID personnalise" (2863) | **OPQ 3.4, R1** | **REMOVE**. The page starts at "Backups of this computer": the service resolves the ids it knows for this computer's sources (a new read op beside the existing `/restore/query` ops) |
| "List snapshots" button | Explicit step | | REMOVE: the list is the first thing shown |
| Snapshot cards: `snap.time` with a camera emoji, `snap.backup_id`, type (3018-3040) | Prints the PBS backup-id on every card | R1, OPQ | CHANGE: date and time, "Whole disk image" or "Files and folders", job name |
| Search panel: name / regex / path, date range, "assemble missing" (2874-2990) | Crawls snapshots from a **prefix of the backup-id** (`SearchFiles(pbsID, hostPrefix, ...)`); "assemble missing" is index-building jargon | The browse design puts search on the server (`V4-BROWSE.md`, nimbus-browse decisions) | Decided (Q1): M has no search (server-side browse owns it); S keeps it, searches this computer only, and "assemble missing" becomes "Include backups not yet indexed (slower)" |
| Origin banner: original path, machine, saved at, client version, VSS (3049-3071) | Sidecar data; three `t(...) \|\| 'Source d'origine'` French fallbacks | | KEEP content; remove fallbacks |
| Tree with expand carets, checkboxes, folder sizes, shift/ctrl selection | Good | | KEEP |
| Volume flow: disk list -> partitions table -> Browse files -> directory table with breadcrumbs | Good function. Disk names are archive file names (`String(d).replace('.img.fidx','')`, 3109, 3123, 3178) | R1: "not a snapshot path" | CHANGE: "Disk 1 (boot)" from the reported disk list; partition table KEEP; `p.reason` shown as visible text (it already is) |
| Three native `window.alert` calls for volume errors (1567, 1585, 1624) and `confirm` for in-place restore (1351) and download-space (1754) | Native dialogs | 4.2 | CHANGE: in-app |
| Mode picker: restore in place / to another location; in-place warning; cross-computer checkbox | In-place disabled with a reason when the OS or sidecar rules it out (good) | | KEEP; the cross-computer checkbox is removed for M (Q1: restoring another computer's backup belongs in the portal); S keeps it |
| Destination field + Browse; "Keep original folder structure" (hardcoded fr fallbacks 3370) | Works | | KEEP; remove fallbacks |
| Options: overwrite, timestamps, ACLs (beta tag), alternate streams, "Package as zip" | `Package as zip` silently changes the main button from Restore to Download without changing its label (3427, 3433-3440) | | CHANGE: two buttons, "Restore to folder" and "Download as zip" |
| Progress bar (`nc-taskbar`) with bytes, rate, ETA | Good | | KEEP |
| Bottom info box "Pick the source PBS server, enter a Backup ID, then list snapshots" (3468-3470) | Instructions for the old flow | | REMOVE |
| Scroll boxes: tree 360 px, search results 320 px, directory table | Inner scrollers | PREF is stated for portal pages | KEEP for trees and directory listings (a tree cannot be tiled); tell CJ in Q10 |

| | Managed | Standalone |
|---|---|---|
| Tab exists | Only if `fileRestore` (Q1) | Yes |
| Starts from | "Backups of this computer" | "Backups of this computer" |
| Server picker | None | Only if several servers are kept |
| Backup ID | None | None |
| Whole-machine restore | Not behind the file-restore gate (PIPE 3.1); the audit does not change it | Same |

### 3.10 Storage identity, security warnings, the suspended banner, Exchange

| Element | Today | Spec | Verdict |
|---|---|---|---|
| Storage identity panel: a `<details>` open only when `status.error` is set; summary `storageError` or `storageTitle` | A first-run machine that has not been approved yet has no error, but the server-side bug of 2026-10-08 set one (ENR section 1) | ENR R3/R4: waiting is neutral | CHANGE: three states, neutral "Awaiting device approval", approved, and error. Error only for the ENR R4 causes |
| `status.error` printed as the Go string | English only | ENR R2: the text is en/fr/es and says what happened | CHANGE: render by code through the shared localizer |
| Devices: model, `Number(size).toLocaleString()` followed by "B" (raw bytes), Evidence disclosure with device id, disk id, path, partition ids | Raw identifiers and byte counts | | CHANGE: model and formatted size; evidence stays collapsed |
| Approve button and checkboxes, hidden when `status.joined` | M approves in the portal (correct); S approves here | CFG, ENR | KEEP |
| "Dashboard" link built from `dashboard_url` + `/agents/<id>` | Organization users cannot sign in to the portal (CJ, 2026-10-09), so the link leads nowhere they can use | | CHANGE: no link; the sentence says who approves ("Your administrator approves this computer's disks.") |
| Security-posture banner (`GetSecurityWarnings`, Windows only): two English sentences from Go | Logged once to the agent log and drawn as a banner. **Never reported to the server** (the only callers are `main.go:206` and the binding) | **AUD 0**: nothing only in an agent log; localization | CHANGE: report with the inventory so the machine page shows it; the GUI renders it from a code in the user's language |
| Suspended banner (`orgSuspendedBanner`) | Drawn in both the full and the locked views | F-22 | KEEP |
| Exchange section (aware, log truncation, log-mode readout) | Machine-specific, shown when installed | | KEEP; remove the emoji prefixes |

### 3.11 About

| Element | Today | Spec | Verdict |
|---|---|---|---|
| Logo `<img src="https://nimbus.rdem-systems.com/logo.webp">` (3482) | A network request to a third party every time the tab opens | privacy; vendor | REMOVE; the branding logo when managed, a neutral bundled mark otherwise (4.12) |
| "Order Nimbus Backup storage" button with `utm_source=NimbusGui&utm_campaign=version-<ver>` (3495) | Sales link, tracks versions | | REMOVE |
| Features list, Technology list ("Wails", "No GPU", "Modern interface") (3515-3535) | Marketing copy from the fork | | REMOVE |
| `copyright`: "(c) 2026 RDEM Systems" and a link to `nimbus.rdem-systems.com` (3541-3542) | Upstream vendor | | CHANGE: owner and product line from branding (4.12), a neutral line when standalone; the credit line below is separate |
| `basedOn`: "Based on proxmoxbackupclient_go by tizbac"; `techStack` | The project is GPL-3 and derived from that work; most of the shared code is RDEM's (`docs/UPSTREAM-DISTANCE.md`) | license: notices stay with derived code | **KEEP** as a "Credits and licenses" line naming **Tiziano Bacocco (proxmoxbackupclient_go) and RDEM Systems**, with the GPL-3 text; nothing else on this tab is required. Revisit only when the files listed in the distance document are replaced |
| Version | Shown | | KEEP, add build and the computer's name |
| (new) Support contact | none | CFG 6 branding | ADD from branding when managed (4.12) |

Not on screen but in the product (Appendix A): Programs and Features help, about
and contact links in the MSI, the Wails author block, the release-notes
generator, the fyne-cross app id.

### 3.12 The tray menu

`tray.go`: tooltip, **Show window**, a disabled **Status** line, **Quit**. No
specification existed (`V4-UX.md` section 9); CJ approved this proposal on
2026-10-09 and added that a running backup must show its percentage.

| Element | Today | Verdict |
|---|---|---|
| Open | "Show window" | KEEP, reworded "Open Nimbus Backup" |
| Status line (disabled item) and tooltip | Static text and the storage-fault latch (`updateStorageTray`) | CHANGE: while a run is in flight, **"Backing up: 42%"** in both the tooltip and the status item, refreshed from `/runs/active` (the same 3 s poll the window uses); idle, "Last backup OK, 2 h ago, next 02:00" from `/runs/recent`; a real storage fault stays, neutral words until it is an error |
| **Quit** | Closes the window process; the service keeps running, but the word reads as "stop backing up" | CHANGE: "Close (backups keep running)" |
| Language | Follows the GUI language (`SetTrayLanguage`) | KEEP |

**Theme and font.** The tray menu and tooltip are drawn by Windows, not by the
web view, so they cannot follow the GUI's font or color choice. The themed
surface is the Status tab, one click from "Open". A small themed popup window
from the tray icon would be possible, but it is a second window with its own
polling and layout, which is machinery for a menu that already answers the
question; not planned unless CJ asks for it.

### 3.13 Every status and error message

92 `showStatus` call sites. By kind:

| Kind | Examples | Problem | Rule (4.3) |
|---|---|---|---|
| Progress as a toast | `searchingSnapshots`, `loadingSnapshotContents`, `volumeReadingParts`, `splitAnalyzing` | Replaced by the next toast; vanishes at 5 s | Inline state on the control that started it |
| Success | `statusServerAdded`, `scheduleCreated`, `snapshotsFound` ("n found"), `entriesLoaded` | Noise: the list that appeared is the confirmation | Drop where the screen already shows the result |
| Error with raw text | `showStatus('error ' + err)` at 914, 1117, 1133, 1159, 1190, 1411 | Go error string, English, no next step. Only strings containing `[NB-nnnn]` are localized (`localizeMessage`, 642) | Always a code, localized text, what to do |
| "No runtime" | `errNoRuntime` guard in 13 handlers | Reachable only in a browser without Wails (development); dead for a user | Guard once at startup, not per handler |
| French | `Backup n/m termine`, `echoue`, `Voulez-vous reessayer` in the split flow (996-1019) | Bypasses `t()` | Gone with the split flow (section 7, Q6) |
| Placement | Rendered at the bottom of the active pane (2344, 2815, 3472) | Below the fold at normal window sizes | Next to the control |

Keep: `localizeMessage` and the `[NB-xxxx] :: detail` contract with `errcodes.go`;
it is the right mechanism and only needs to be shared (StatusPanel, the storage
panel and the security banner do not use it).

---

## 4. The design language

Rules every screen follows. They are proposals CJ can veto one by one; each
exists because a specific defect above needs it. Wording is taken from the
portal (`V4-UX.md`); step S4 first diffs this table against the portal's
translation files and reports mismatches rather than guessing.

### 4.1 One name per thing

| Thing | The word | Never |
|---|---|---|
| The computer the person is at | **This computer** | machine, host, client, agent |
| The server that manages it | **Management server** | control server, control plane, NimbusControl |
| Where backups go (M) | **Backup storage** | PBS, Proxmox, datastore, namespace, server |
| Where backups go (S) | Backup storage server (name, address) | PBS (except in the one field that asks for a PBS token) |
| A schedule or definition | **Job** ("Nightly") | task, plan, schedule (as a noun for the whole) |
| One execution of a job | **Run**; its UUID is the **Run ID** | Backup Job ID, backup job, execution |
| Starting one now | **Back up now**; a custom one is a **Manual backup** | one-shot, execution mode, start |
| A dated, restorable copy | **Backup** ("Backup of 9 Oct 2026, 02:00") | snapshot (portal staff pages may keep it) |
| Whole-disk copy | **Whole disk (image)** | machine backup, volume, fidx |
| A job from the server / from here | **Set by your organization** / **Created on this computer** | managed / local, unmanaged |
| The list of past runs | **History** | journal, log |

### 4.2 Buttons and dialogs

* Verb and object, sentence case: *Back up now, Save job, Delete job, Restore to
  folder, Download as zip, Cancel.* One primary button per section.
* A button that changes meaning with a toggle is two buttons (the Restore/zip
  case, 3.9).
* Destructive actions open an in-app dialog that names the thing ("Delete job
  Nightly?") with the consequence. No native `confirm` or `alert` (nine today).
  Pinning a certificate shows the fingerprint in an in-app dialog.

### 4.3 Status, notices and errors

* Three kinds: **progress** (inline on the control that started it, no timer),
  **result** (stays until the next action or dismissal), **error** (stays until
  dismissed).
* An error says **what happened, what to do, and the code**: *"Could not start
  the backup. Your organization does not allow backups started on this
  computer. Ask your administrator. [NB-xxxx]"*. Never a raw exception string,
  never English in a French window.
* Placed next to the control, not at the bottom of the pane.
* A waiting state is not an error (ENR 0): neutral dot, neutral words.
* One localizer (`localizeMessage`, moved out of `App`) used by every component.

### 4.4 Hidden versus disabled

* If the machine's state or the organization's policy makes a control
  impossible and the person cannot change that, it is **not rendered** (UX 8.1
  rule 4, PIPE 4, CFG 5.1). The service refuses it anyway.
* A control is **disabled with its reason shown as visible text** only when the
  person can fix the cause (no folder chosen; no disk ticked; in-place restore
  not possible for this backup). A tooltip is never the only place a reason lives.
* Policy defaults differ and the GUI follows them: `restrict_unmanaged_backups`
  unknown means permitted; `file_restore` unknown means denied (PIPE 3.1).

### 4.5 Emoji are symbols for data, not decoration

CJ, 2026-10-09: emoji stay as symbols (the backup stat glyphs), and overuse goes.
One module, `symbols`, holds the whole allowed set; a glyph appears only through
it, and each carries an accessible text label.

| Allowed | Where | Glyphs |
|---|---|---|
| Metric symbols | The progress card and the status page's live run | speed, time elapsed or remaining, data size, chunks, current folder, phase |
| State symbols | A run's result and a connection or storage state: one per state | success, failure, warning, in progress |
| Not allowed | Buttons, tabs, section and card headings, hint and info boxes, labels, menu items, the application title, the language list (names only, no flags), placeholders | everything else |

Today there are about 210 emoji characters in `App.jsx`. Most are decoration (shield in the title,
rocket, calendar, clock, bulb, folder, camera, pencil and bin on buttons, `i` and
bulb on every info box) go. A word and a coloured dot still carry state where a
symbol is not drawn. The audit script (S7) rejects an emoji outside `symbols`.

### 4.6 Time, size, locale

One `format` module: dates and times in the language selected in the GUI (not
`'fr-FR'`), local day boundaries, byte sizes through one function (no raw
`Number(bytes).toLocaleString() + ' B'`).

### 4.7 Identifiers

The GUI never shows or asks for a PBS identifier (R1, OPQ). It shows the
**Run ID** (copyable) and the computer's OS hostname. A support person needs
nothing else from the screen.

### 4.8 Layout

Tiles, not tables with their own scrollbars (PREF). Trees and directory
listings keep their inner scroller because a tree cannot be tiled. Tabs are
buttons. Every control has a label bound to it.

### 4.9 Translation

en, fr and es in parity (the build already fails otherwise). No
`t('key') || 'literal'` (thirteen dead fallbacks today, Appendix B) and no literal
text: the audit script is extended to catch both (S4).

### 4.10 Typography

CJ, 2026-10-09: OpenDyslexic as the only face reads as comical, and the default
should be a professional font that suits the product.

* **Default: Inter**, bundled locally with `@fontsource/inter` (OFL-1.1, the same
  mechanism that bundles OpenDyslexic today, so no new kind of dependency; no
  network fetch, as the window works offline). Weights 400, 500, 700; latin and
  latin-extended so French and Spanish accents render in-face. Tabular numerals
  (`font-variant-numeric: tabular-nums`) on every percentage, size and rate so
  progress does not jiggle. Fallback stack: "Segoe UI", system UI, Arial.
* **Second font: OpenDyslexic**, kept as the accessibility choice and renamed in
  the menu "Easy-read (OpenDyslexic)".
* **Where the choice lives:** in the **A** dropdown (`HeaderControls`), which
  today lists only text size. It gains a second group, "Font", beneath the three
  sizes; the trigger still shows the **A**. Stored beside the size under
  `nimbus.font`; `index.html`'s pre-paint script applies it as `data-font` so
  there is no flash. CSS: the default `--nc-font` becomes Inter's stack and
  `html[data-font="easyread"]` restores the OpenDyslexic one. `--nc-font-mono` is
  unchanged.
* **Locked view:** the dropdown is shown there too (3.2), since it is
  presentation only.
* **Tests:** a render test that both options exist and that the stored value
  selects the attribute; the font files are present in the build output.

### 4.11 Small files

CJ, 2026-10-11: many small files, not a few large ones that have to be searched.
Rules, enforced by the audit script (S4) once S2 has split `App.jsx`:

* No file in `gui/frontend/src` over 250 lines; one screen per folder
  (`screens/<name>/`), one component per file, hooks and helpers in their own
  files; `translations.js` becomes one file per language per screen.
* A component takes props and renders; it does not fetch. Fetching lives in a hook.
* No two files in one folder may differ only in case or extension
  (`BackupActions.jsx` beside `backupActions.js`). Imports omit the extension,
  and the release console is built on Windows, whose filesystem ignores case:
  there `./BackupActions` found `backupActions.js` first, the screen rendered
  the action factory's object, and dev.256 opened to a black window
  (2026-10-26). The render tests enforce it.
* The script reports the five largest files on every build so growth is visible.
* The same rule is proposed for new Go files (soft limit 400 lines, reported, not
  failed) and is part of the independence program (`docs/INDEPENDENCE-GOALS.md`).

### 4.12 Branding

The agent receives, from the control server, with the check-in:
`product_name`, `logo` (a small image the agent downloads from the control server
and caches), `accent` (a color that becomes the default accent), and a support
contact (`support_email`, `support_phone`, `support_url`; any may be empty).
Where it appears: the header title, the About tab, the first-run screen, the tray
tooltip and the window title. A field that is empty is not drawn. Standalone and
service-down use the neutral built-in name and mark, with no contact. The
logo is never fetched from a third party (3.11). Open for the spec: whether the MSI
property strings (Programs and Features) can be stamped by the provisioned-MSI
build, since an MSI cannot read the check-in.

---

## 5. Build order

Smallest and safest first. Each step is one pull request into `v4_dev`; CJ merges.
**Every pull request targets the next MSI**, the one that already carries ENR
R1/R2/3.4, OPQ 3.4 (server-assigned backup-ids), the handshake and the removal of
the client's snapshot-comment stamp. Each PR body says "MSI: next" and names
the server PR it depends on, if any. Spec, then tests, then code; docs move with
the code.

There is no JavaScript test runner in the front end today (`package.json` has
only `dev`, `build`, `preview`, `i18n-audit`). Rather than add one, steps from S2
on make each process a props-only component, so `node --test` with
`react-dom/server` (already installed) can render any state from fixtures. No new
dependency.

| # | Pull request | Tests (written first) | Depends on |
|---|---|---|---|
| S1 | **Dead code and two bugs.** Delete `handleSaveConfig`, `handleTestConnection`, `handleLoadConfigFile`, `selectedPBSID`, `restoreProgress`, the unreachable server table (2001-2047), the two VSS boxes (2564, 2571), and the **split-backup feature** (toggle, handler, listener, strings, `backup_analysis.go`, `backup_split_api.go`; CJ's Q6). Fix the cancel-edit tab (2685). **`GenerateBackupID` moves from `backup_analysis.go` into `backup_inline.go` before the file is deleted:** the main backup path calls it (`backup_inline.go` 692, 775). It is deleted later by "ids from the grant" (NimbusControl `docs/V4-PBS-OPACITY.md` section 9.1). No other change | `npm run build` (runs the i18n audit); a script that lists the `t()` keys used before and after: only removals expected; Go build and tests still pass with the two split files gone (nothing else in them is referenced; `GenerateBackupID` was, and moved) | none |
| S2 | **Split `App.jsx` by process** into `screens/<name>/` folders obeying 4.11 (no file over 250 lines): Status, Backup, Jobs, History, Restore, Setup, About; hooks `useMachineContext`, `usePolling`; modules `format`, `messages`. No behavior change | Per-component render fixtures; rendered-text snapshot per component taken from the S1 build, must be identical | S1 |
| S3 | **Remove the upstream vendor** from the GUI, installer, workflow release text and metadata (Appendix A); keep the GPL credit line; add the branding fields (4.12) | A build step failing on `rdem`, `utm_` or any external image or link in `src/`, allowlisting only the credit URL; a CI grep over `installer/` for the same | The server's branding fields (section 6); until they exist, ship the neutral name and no contact |
| S3b | **Distance from the fork, tier 1** (`docs/UPSTREAM-DISTANCE.md`): rename the Go module path, replace the logo and icon bytes, delete upstream screenshots and build scripts, untrack the four committed binaries | Build; Go gates; a CI check failing on any import of the old module path or any tracked `.exe` | S3 |
| S4 | **Translation hygiene and typography**: live French literals to keys; merge the duplicate key sets; delete the thirteen dead `\|\| 'literal'` fallbacks; local dates and sizes through `format`; the font choice of 4.10; extend `i18n-audit.mjs` to reject `\|\| '...'`, non-ASCII string literals in JS, and native dialogs | Fixture files in `scripts/` with one failing sample per new rule; the font render test of 4.10 | S2 |
| S5 | **Context, Status and the six states** (section 2): Enrolling, Service-down, Standalone setup panel; Status as the default tab; the 3.2 changes (hostname, one "Backup storage" tile, trigger words, local days, shared localizer, header controls in the locked view) | Render tests for each state. **R1 gate:** fixtures contain a PBS host, datastore, namespace and backup-id; for every managed state the rendered text may contain none of them. Local-day grouping unit test with a 22:00 America/Chicago run. Storage fixture of finding 4 renders no welcome box | S2 |
| S6 | **Setup**: Servers tab removed for managed; standalone gets the reduced form (Q2), one list, no Server ID or Description, no Multi-PBS box | M renders no Setup; S form field list asserted; finding-4 fixture | S5, Q2 |
| S7 | **Notices**: one component replaces the 92 `showStatus` calls; emoji only through `symbols`; native dialogs replaced; errors carry codes | The audit script rejects `showStatus(`, `window.confirm`, `window.alert` and any emoji outside the `symbols` module (4.5); render test: an error notice has no timer | S4 |
| S8 | **Back up and Jobs**: "Back up now" and "Scheduled jobs" as two sections; Backup ID field and mode toggle removed; managed jobs listed read-only; local-job writes only through the local API; Stop on the progress card | Go: every `/jobs*` write route refused while locked (extend `readonly_test.go`); a file-set test that the GUI build links no job writer (the PIPE 3.1 method); new read route returns the managed set; render tests for M, S and `restrictUnmanaged` | S5; the read route (section 6) |
| S9 | **Handshake states**: asking, accepted, each refusal reason as a persistent notice | A fake local API per refusal reason; render per state | S8; the server's `backup-request` and the service `StartBackup` PR |
| S10 | **Restore**: "Backups of this computer", policy gate, no backup-id or server picker, new cards, "Disk 1 (boot)", two buttons, no beta box | R1 gate over restore fixtures (cards, search hits, disk names); tab absent when `fileRestore` false or unknown (M); two buttons asserted | Q1; OPQ 3.4 server-assigned ids; the "list this computer's backups" read op |
| S11 | **History and run detail** with the Run ID, single source `/runs/recent`, "Run again" | The label "Run ID" present and "Backup Job ID" absent in all three languages; render of detail tile | S8 |
| S12 | **About, tray (with the running percentage), storage panel, security warnings**: neutral first approval, localized storage error, security warning as a reported code | Tray text table test, including the "Backing up: n%" string in en, fr, es; storage states render | Server field for the warning report; ENR R2 wording |
| S13 | **Leftover documents** (Appendix C) | Link check over the remaining docs | none |


**S1 as built (2026-10-16).** As the row says, plus what the removals left
dead: the `SaveConfig` and `TestConnection` bindings in `App.jsx` (only the
deleted handlers used them; the Go methods stay until S6 decides the
standalone form), the card that held the unreachable table (its heading
duplicated the form's below it), the `disable_split` and `split_size_gb`
config fields and their `BackupOptions` twins (nothing had read them since
the engine stopped auto-splitting), and the split-plan test
(`backup_split_reparse_test.go`). The background size scan's runaway guard
kept its value and is now `sizeScanBudget` beside `classifyEntry` and
`GenerateBackupID` in `backup_inline.go`. The cancel-edit fix stays on the
backup tab. Translation keys: 24 removed in each language (the split strings,
the dead handlers' status lines, the unreachable table's labels, the VSS
boxes); the before/after list of `t()` keys shows removals only.

**S2 as built (2026-10-17).** `App.jsx` (3,257 lines after S1) is a 117-line
root. The layout:

* `lib/`: `bindings.js` (every Wails binding, read once at load as before),
  `format.js`, `messages.js` (`localizeMessage`), `snapshots.js` (what a
  snapshot is, the tree, in-place and cross-host rules).
* `hooks/`: all state and every call to the service. `usePolling`,
  `useMachineContext` (the control server's status and the lock, both 30 s;
  section 2's derived states are computed in S5, where the screens use them,
  not before), `useStatusMessage`, `useAppData`, `useSecurity`,
  `usePbsServers`, `useControlServerForm`, `useBackupForm`, `useBackupRun`
  (the 3 s run poll), `useScheduler`, `usePicker`, `useRestoreState` and
  `useRestore`, `useStatusPanel`.
* `screens/<name>/`: `frame`, `status`, `setup`, `backup`, `jobs`, `history`,
  `restore`, `about`. One component per file, rendering its props; the
  handlers that call the service are action files beside them
  (`serverActions.js`, `backupActions.js`, `restore/*Actions.js`), made per
  render over the current state exactly as they were inside `App`.
  `StatusPanel.jsx` moved to `screens/status/` and split the same way
  (`useStatusPanel` + `StatusPanelView`).

The tabs did not change: Jobs and History are folders, but still render on
the Backup tab, as they did. `translations.js` (1,444 lines) is not split:
S4 merges its duplicate key sets first, and splitting before that would be
done twice. `index.css` is outside the 250-line rule's test (JavaScript
only). `components/` is untouched; `StorageIdentityPanel` and `PathPicker`
still call the service themselves (S12 and S10 take them).

**How "no behavior change" was shown.** The row above asks for snapshots
"taken from the S1 build". A component that did not exist in S1 cannot be
rendered from it, so the proof was done on the whole window instead: both
builds were served side by side, loaded in Chromium against the same fake
service (every binding with fixed answers, a fixed clock, Chicago time), and
driven through the same twelve scenarios: locked and locked in French, no
storage server, editing a server, a run in flight with Exchange, the form in
every mode including editing and cancelling a job, a file backup's tree with
expand, select, shift- and ctrl-select, in place and cross-host, a disk image
through partitions, folders, breadcrumbs, sorting and back, a search and
"prepare restore", About in French, and every banner. After each of the 62
steps the body's HTML and every form control's value were compared. They
were identical, except one attribute: S1 left an empty `style=""` on the
folder field after switching from a machine backup back to a folder backup,
because React reused the machine branch's `div`; S2's two branches are
different components, so the element is new. Nothing renders differently.
The harness was a one-off and is not committed; the render tests are what
guards the screens from here: `npm test` renders every screen component from
a fixture (70 cases, en, fr and es) and compares its text with
`test/render.snapshots.json`, and fails a screen that reaches the bindings or
a JavaScript file over 250 lines. The Frontend Gate runs it.

**S3 as built (2026-12-02).** The upstream vendor is gone from the console,
the installer and the metadata; the console speaks for the MSP.

* **Branding from the control server.** NimbusControl now sends
  `organization_name` and `branding` (product name, accent, logo by SHA-256,
  support e-mail, phone and https page) at every check-in, and stamps the
  contact into each provisioned MSI's Programs and Features rows
  (`Releases\MsiInject::stampArp`, through the Property table's IDT form
  because MSI SQL cannot quote an apostrophe). That answers 4.12's open
  question. The service (`gui/branding.go`) sanitizes what it is told,
  persists it beside `config.json` so a restart shows it at once, fetches the
  logo from `/branding/logo` over the pinned connection only when its hash
  changes, and keeps it only if the bytes match the hash and sniff as PNG,
  JPEG, WebP or SVG. The status map carries it (logo as a data URL) only while
  a control server is configured; standalone is the neutral name and mark.
* **The console.** `lib/brand.js` and `useBrand`: the header shows the MSP's
  mark and name and "Managed for <organization>" (the locked view gets the
  header too); About shows the mark, name, version, the support contact
  (`AboutSupport`, each line only when set) and the GPL credit and license
  line; the brand accent becomes the DEFAULT accent through a CSSOM rule on
  `:root:not([data-accent])`, so a person's own pick in the header still wins
  (the swatch reads "Default", no longer "Default (orange)"); the window title
  is the product name. The first-run box lost the storage offer; the
  storage-order button, the vendor's logo URL, its site link and the
  "(c) RDEM Systems" line are gone, with `chooseBackupUrl`, `copyright`,
  `orderStorage*` and `noPBSYet` in all three catalogs. `t()` takes
  `{name}` parameters.
* **Checks.** `scripts/vendor-audit.mjs` (in `prebuild` and `npm test`) fails
  on "rdem", "utm_" or any http(s) origin in `src/` and `index.html` except
  the credit's repository, SVG namespaces and RFC 2606 example hosts in form
  placeholders; `test/vendor.test.mjs` has a failing sample per rule. A CI
  step greps `installer/`, `console/wails.json` and `console/*.go`.
* **Installer and metadata.** Publisher "Nimbus Backup"; no ARP links in the
  stock package; the Start-menu marker key is `HKCU\Software\NimbusBackup\Console`
  (its component GUID is generated from the key path, so this is safe across
  the major upgrade); the version resources and `wails.json` carry the neutral
  name and the GPL; the console's crash report points at the support contact
  on the About tab. `installer/DEPLOYMENT.md`, a pre-v4 fork document that
  told people to put a PBS secret in a file, is replaced by the provisioned-MSI
  procedure.
* **Not in S3:** the tray's text (S12 takes it with the running percentage);
  the module path, logo and icon bytes and upstream screenshots (S3b); the
  remaining fork documents (S13).

**S3b as built (2026-12-02).** Tier 1 of `docs/UPSTREAM-DISTANCE.md`:

* Module paths: `nimbusbackup/gui`, `nimbusbackup/gui/api`,
  `nimbusbackup/console` (were `github.com/tizbac/proxmoxbackupclient_go/...`),
  in every import and `go.mod`; every module builds and tests.
* The application and tray icon (`console/build/windows/icon.ico`, 16 to
  256 px) is new artwork: the console's neutral shield mark. The unused
  upstream icon bytes (`clientcommon/icon.go`) and logo (`gui/logo.webp`) are
  deleted.
* Deleted: the upstream screenshots, the root build scripts (`build*.bat`,
  `build*.sh`, from the Fyne era), `installer/wix/build.bat` (CI and
  `scripts/build-provisioned-msi.ps1` build the MSI),
  `installer/config.example.json` (a pre-v4 config with a PBS secret in it)
  and `installer/BUILD_INSTRUCTIONS.md`; `installer/README.md` is rewritten.
  No compiled binary is tracked any more (the four the distance document
  found were already gone).
* The GPL credit names both upstream copyright holders, as section 6 of the
  distance document requires while their code remains: the About credit line
  and the binaries' copyright resources say "Tiziano Bacocco, RDEM Systems and
  Nimbus Backup contributors". That is attribution, not branding, and both
  audits allow exactly those lines.
* `scripts/fork-distance-check.sh` (CI and `scripts/local-gates.sh`) fails on
  an import of the old module path, a tracked `.exe` or `.dll`, or "rdem" or
  "tizbac" in tracked code, build or installer files outside a copyright or
  credit line.
* Left as it is: the single-instance mutex name in `clientcommon`
  (`proxmoxbackupclient_go`), because changing it would let an old and a new
  console run side by side during an upgrade; it is invisible.

**S4 as built (2026-12-02).**

* **Catalog.** The thirteen dead `t('key') || 'literal'` fallbacks are gone;
  the live French literals ("Au démarrage", the restore source placeholder)
  are keys; the language menu shows each language in its own name without
  flags. The parallel Servers-tab key sets had already gone with S1's dead
  branch; a sweep found 26 more keys nothing referenced and removed them
  (the `err_NB*` keys stay: `localizeMessage` builds their names). The
  service's French strings are coded: `[NB-1012] PBS server not found`, and
  the file search's progress line is `[NB-3014]` / `[NB-3015]` with its
  figures, worded by the console.
* **Format.** One module (`lib/format.js`): `formatBytes` (the status page's
  compact form everywhere), `fmtRate`, `fmtDuration`, `fmtEta` and
  `formatDateTime(value, language)`, which writes dates in the window's
  language (`en-US`, `fr-FR`, `es-ES`), never `'fr-FR'` or the system's.
  `statusFormat.js` keeps only the day rollup and the reachability state.
  Snapshot cards and the contents heading format `unix`; `time` stays the
  service's stable string, used to name a download.
* **Typography (4.10).** Inter is the default face (400, 500, 700; latin and
  latin-extended; WOFF2, bundled, `@fontsource/inter`), with "Segoe UI",
  system UI and Arial behind it; "Easy-read (OpenDyslexic)" is the second
  choice, in a "Font" group under the text sizes in the A menu, stored as
  `nimbus.font`, applied as `html[data-font="easyread"]` by `lib/font.js`
  and by index.html's pre-paint script. Changing figures are set in tabular
  numerals.
* **Audit.** `scripts/i18n-audit.mjs` is importable (`auditSource`) and has
  two new rules over every `.js` and `.jsx` but the catalog: a dead fallback,
  and a non-ASCII letter in a string literal (a line opts out only with an
  `i18n-ok:` reason). `scripts/i18n-audit-fixtures/` holds one failing sample
  per rule and `test/i18n-audit.test.mjs` runs them; `test/font.test.mjs`
  checks the default, the stored Easy-read choice and its attribute, the
  pre-paint script, the CSS, and that both faces are in the build output.
* **Moved to S7:** rejecting native dialogs. The audit rejects them in the
  same change that replaces the six that remain, so the gate is green at
  every step.

**S5 as built (2026-12-02).**

* **One context** (`lib/context.js`, `machineContext`): the state
  (`service-down`, `locked`, `enrolling`, `managed`, `standalone`) and the
  flags of section 2, from the control server's status, the lock and whether
  the service answers. `useMachineContext` now records `serviceUp` (a failed
  read used to be swallowed) and asks every 10 s. A standalone machine is
  never "locked": it has no organization to lock it.
* **The window per state.** Service down: one sentence and what to do, under
  the neutral name and mark. Enrolling: "This computer is connecting to your
  management server.", and when an attempt failed, that it cannot be reached
  and when it retries, with the localized code; no fields. Locked: the header
  and the status page. Managed and standalone: tabs from `tabsFor` (managed:
  Status, Back up, Restore only when the policy is known and permits it,
  About; standalone adds Setup), as buttons with tab roles; Status is the
  default; a tab the state stops showing falls back to Status. Standalone's
  Status tab opens with "Set up this computer" and its two paths.
* **The status page (3.2).** The computer's own hostname (not the backup id);
  "Management server" connected or not and the last check-in, its address and
  last error (localized) under Details; on a managed machine one "Backup
  storage" tile (reachable, not reachable, not checked yet, or "has not been
  assigned yet", neutral) that names no server; the "managed" notice only
  when locked. The live run: job name or "Manual backup" (never the backup
  id), the trigger in words, a short Run ID, chunks under Details. The
  seven-day rollup groups by this computer's days; recent runs are tiles,
  their errors through `localizeMessage`.
* **Tests.** Render cases for every state; the **R1 gate** renders every
  managed case from fixtures that carry a server host, datastore, namespace
  and backup id and fails if any reaches the markup; finding 4 (storage not
  assigned: neutral, no welcome box); a 22:00 Chicago run lands on its own
  day; the context's states and tabs.
* **Taken from S6:** a managed machine has no Setup tab any more (it is not
  in `tabsFor`). S6 keeps the standalone form's reduction and 3.4's
  management-server card.

**S6 as built (2026-12-02).** Setup is a standalone machine's tab only
(S5 took it away from managed machines).

* **Management server (3.4).** Titled "Management server", with what it is
  for; the address and the one-time enrollment token, the fingerprint under
  Advanced; a connection line only once an address is set, its error
  localized. No agent id. Once enrolled the machine is managed and the tab
  is gone, so nothing here can change an enrolled identity.
* **Backup storage (3.5, Q2).** One server: name, address, "API token ID",
  secret (the French "keep the current token" placeholder is a key now),
  datastore; namespace and fingerprint under Advanced. No Server ID (still
  generated from the name), no description, no "Multi-PBS" box. The
  configured server is a tile (test, edit, delete), and the form shows only
  while there is none or one is being edited. An older configuration holding
  more than one keeps a tile each and "Use for backups" in place of the
  default star.
* 31 catalog keys the old forms and table used are gone.
* **Left for S7:** the delete confirmation and the certificate pin prompt are
  still native dialogs; S7 replaces every one.

**S7 as built (2026-12-02).**

* **Notices (4.3).** `lib/notices.js` is the rule set as a pure reducer:
  *progress* is replaced by whatever happens next; a *result* (ok, info or
  warning tone) stays until the next action or Dismiss; an *error* stays
  until Dismiss, and a later progress or result does not hide it. No timer
  anywhere (a test reads the five files and fails on `setTimeout` or
  `setInterval`). `hooks/useNotices` gives every action maker one `notify`
  (`progress`, `ok`, `info`, `warn`, `error`, `dismiss`); each message goes
  through `localizeMessage`, so an `[NB-nnnn]` error from the service reads
  in the window's language with its code, and an `Error` object shows its
  message, not `Error: ...`. The 92 `showStatus` calls are all `notify`
  calls; `useStatusMessage`, `StatusNotice` and the info line duplicated in
  the progress card are gone.
* **Deviation from 4.3, "next to the control".** The notice is one sticky
  line directly under the tabs (`screens/frame/Notice.jsx`), always in view
  whatever the scroll position, carrying its state's symbol, its words and
  Dismiss; an error is announced as an alert. One place for the whole
  window, because a persisting error must stay visible when the person
  moves to another tab, and the same rule holds on every screen. The
  per-control busy states (spinners, "Restoring...") stay where they were.
* **Dialogs (4.2).** `hooks/useDialog` and `components/Dialog` replace every
  native dialog: restore in place ("Overwrite and restore", Cancel
  focused), the 90 % drive warning before a download, deleting a backup
  storage server ("Delete server", Cancel focused) and the self-signed
  certificate pin, which shows the fingerprint ("Trust and pin"). Escape
  cancels; a second question answers the first with no. The three
  `window.alert` calls in disk-image browsing were duplicates of the error
  notice and are gone.
* **Symbols (4.5).** `lib/symbols.js` holds the thirteen allowed glyphs
  (speed, elapsed, remaining, data, chunks, folder, phase; success, failure,
  warning, running; file, disk), each with a label key in all three
  languages; `components/Sym` draws one with `role="img"` and that label.
  Every other emoji is gone from 40 files: buttons, headings, tabs, menu
  items, the theme menu's icons, info boxes and the default-server star
  (now the word, "Main (Default)"). The restore beta box's supported and
  unsupported lines keep their meaning as success and failure symbols.
* **The audit (`scripts/i18n-audit.mjs`).** Three new rules, each with a
  fixture that must fail: `showStatus(` (the retired helper),
  `native-dialog` (`window.confirm`, `alert`, `prompt`, or a bare call of
  one), and `emoji` (any Extended_Pictographic character outside
  `lib/symbols.js`, comments included; © ® ™ are not emoji). The notice
  rule now reads `notify.x('literal')`.
* **Tests.** `test/notices.test.mjs` (the reducer's rules, the symbol per
  state, no timers, every symbol labelled in en/fr/es); render cases for
  Notice (result, progress, error in French) and Dialog (dangerous, and the
  default words in Spanish).
* **Errors still to word (S8 to S11).** A few call sites still prefix a
  service error with "Error:" or "Connection failed"; the service's
  `[NB-nnnn]` codes are localized, but the "what to do" sentence per error
  (4.3's second bullet) is each screen's step.

**S8 as built (2026-12-02).** The Back up tab is three sections and the
mode toggle is gone.

* **The run in flight** (any trigger) is the progress card, with **Stop** on
  it; there is no other Stop.
* **Back up now** ("Custom", 3.6): what to take (`useTargets`: folders and
  exclusions, or whole disks), "Back up open files (VSS)", and the button.
  No Backup ID: the console sends none, `/backup` keys the run by the
  machine's name, and in data path mode the grant names what PBS sees. Not
  drawn on a managed machine whose organization restricts unmanaged
  backups (`ctx.restrictUnmanaged`, known only once a policy has arrived).
* **Jobs** (3.7): tiles. The organization's (`GET /jobs/managed`, new,
  read-only, with each job's next occurrence in its own time zone) say "Set
  by your organization" and offer **Back up now** only. This computer's say
  "Created on this computer" and offer Back up now, Edit (in place of the
  tile) and Delete (in-app dialog naming the job). Each shows its schedule
  in words, what it takes, its last run (from the history, by name) and
  its next. **New job** opens the same editor. Local jobs are drawn only
  where Back up now is (Q4).
* **Schedules (Q8).** `lib/schedule.js` presets compile to the calendar
  event managed jobs use: every day at, weekdays at, once a week (day and
  time), every N hours (1, 2, 3, 4, 6, 8, 12), or only at startup; "also at
  startup" is a box. An expression no preset makes (`*-*-01 03:00`) is kept
  and shown as it is. The service stores it in `ScheduledJob.Schedule`
  (new), computes the next run with `controlplane.ParseCalendar`, and tells
  the server the largest gap between occurrences as the job's expected
  interval (a weekday job is not late over a weekend; it was a flat day).
  A job saved before keeps its daily `scheduleTime` and runs on it.
* **The service validates a local job** (`gui/job_schedule.go`): a name
  (NB-1013), unique on this machine case-insensitively, the organization's
  job names included because `run_backup` looks managed jobs up first
  (NB-1014); a valid schedule (NB-1015); a schedule or startup (NB-1016).
  It assigns a new job's id and keeps `lastRun` across an update.
  `/jobs/create` and `/jobs/update` answer a coded refusal as 400 with the
  code alone, so the console can translate it.
* **Back up now on a job** is `POST /jobs/run/{id}` (new; refused while
  locked, not on the allowlist): the organization's jobs go through the
  handshake as managed, this computer's after the local gate as unmanaged.
  **The server now checks the managed claim** (NimbusControl `a573ae6`):
  `managed: true` lifted `restrict_unmanaged_backups` on the machine's word;
  the job must now be one of the enabled jobs that apply to the machine.
* **This computer's backup settings** (upload limit, Exchange tasks) were
  fields on this tab that nothing saved: the console kept them in memory.
  On a managed machine they are now the organization's, as policy keys
  `upload_limit_mbps`, `exchange_aware` and `exchange_log_truncation`
  (NimbusControl `ee87ffa`), applied once a policy has arrived
  (`effectiveBackupSettings`). On a standalone machine they are a card on
  the Setup tab, saved through `POST /config/save`, which **no longer
  replaces the whole configuration**: it merges these keys (and `usevss`),
  refuses any other (NB-1019) and refuses on an enrolled machine (NB-1018).
* **The default language** was French on every new install (the fork's).
  It is the stored choice, else this computer's, else English.
* **Removed:** `useBackupForm`, `BackupModeField`, `ScheduleOptions`,
  `BackupButtons`, `BackupSettings`, `ScheduledJobs`, 26 catalog keys.
* **Tests.** Go: local job validation, calendar next run and interval,
  managed job views, unknown job ids, the narrow settings save, the
  received policy carrying the settings, `/jobs/run/` and `/jobs/managed`
  refused while locked, the bindings' routes. Front end: schedule presets
  round-trip and wording, render cases for standalone, managed and
  restricted Back up tabs, every tile, the editor and the picker; every
  coded Go error has en/fr/es text (`test/errcodes.test.mjs`; the disk
  image codes are listed for S10, which rewords them).

**S9 as built (2026-12-02).** What the person sees of the handshake
(V4-RUN-AUDIT 1.3a).

* **Asking.** On a managed machine the button reads "Asking the server..."
  while the request is out (standalone: "Starting...").
* **The answer comes back with the request.** `/backup` used to answer
  200 at once and run the gate and the handshake in its goroutine, so a
  refusal surfaced later as a failed run. It now runs them first
  (`PrepareManualBackup`) and answers a refusal as its error (409 with the
  code), with no run registered; the run then starts under the request id
  (`RunManualBackup`). `POST /jobs/run/{id}` does the same.
* **Refused.** Each reason is a code with a sentence that says what to do,
  shown as an error notice that stays until dismissed: suspended (NB-2014),
  restricted to managed backups (NB-2015), data path busy or in
  maintenance (NB-2016), not ready (not provisioned, key required; NB-2017),
  deactivated (401/403; NB-2018), server unreachable (NB-2019; under the
  outage override the run goes ahead instead, as before), anything else
  with the server's words as detail (NB-2020); a job already running is
  NB-2021.
* **Accepted.** "Backup starting." and the progress card from the active
  run poll, the same card as every other trigger.
* **Tests.** Go: each refusal code maps to its NB code; `/backup` refused by
  the handshake answers 409 with the code and registers no run, and an
  answered one runs under the request id. Front end: every handshake code
  reads in en, fr and es with its detail kept; a refused notice in French.

**S10 as built (2026-12-02).** The Restore tab starts at "Backups of this
computer" and asks for nothing first.

* **The list is the first thing shown**, read when the tab first opens
  (Refresh beside it), newest first. No storage server picker (standalone
  keeps one server, Q2; an older configuration with several restores from
  its default), no Backup ID field, no "List snapshots" button, no beta box,
  no instructions box for the old flow.
* **"This computer's" is the service's to resolve**: a snapshots query
  that names no backup-id. Through the data path the listing is the
  machine's own namespace already, and the browse grant now comes with what
  each group is (NimbusControl `041edc9`: `sources`, the machine's id and
  each directory it has backed up, display data beside the grant), so each
  card says "C:\Users\alice\Documents" or "Whole disk (image)". Direct to
  PBS, a datastore may hold other computers, so only this computer's groups
  are kept: its name (whole, or as the first part of a split group
  `NAME_...`; `NAME0` is another computer), a configured id, and its local
  jobs' ids. Search with no prefix uses the same filter.
* **Cards**: when, and what it is of. No backup id anywhere; a download's
  default file name is the backup's time, not its id.
* **Disks** in a whole-disk backup are "Disk 1", "Disk 2", by their place
  in the job (`drive-sata<n>.img.fidx` is not shown). Deviation: "(boot)"
  is not added, because a snapshot does not record which target was the
  boot drive; the partition table beside it shows the EFI and Windows
  partitions.
* **Search** is standalone only (Q1: on a managed machine finding files
  across backups is the server's browse); its option reads "Include backups
  not yet indexed (slower)" and it searches this computer's backups.
* **Another computer's backup in place**: a standalone computer may still
  do it deliberately (the box); a managed one is told it is done from the
  management portal and the button is blocked (Q1).
* **Two buttons**: "Restore to folder" (or "Restore in place") and
  "Download as zip", which needs a selection and says so. The "Package as
  zip" box that silently turned Restore into Download is gone, and the
  option matrix no longer greys options for it.
* **Fixed**: clicking a folder's name toggled it twice (found in S2); the
  origin banner's time is formatted in the window's language; tooltips
  and headings no longer say PBS or snapshot.
* **Codes**: the disk-image and download errors (NB-3401 to 3431) put their
  paths and sizes after " :: " now, so they translate without losing them,
  and have en/fr/es text; another-image-operation-running got its own code
  (NB-3431, it shared 3430 with zip failures). French error strings left in
  the service (search patterns, restore modes, the configuration's field
  checks) are coded English (NB-1020 to 1024, 3016 to 3018).
* **Not here**: the Elevate button and the caller-scoped browse are
  V4-LOCAL-API P3 and P4.
* **Tests.** Go: this computer's snapshots direct (other computers and
  longer names excluded) and through the data path (sources attached); the
  browse grant's sources parsed. NimbusControl: the browse grant's sources
  and `BackupIds::known`. Front end: R1 over the managed restore screen with
  a whole-disk backup open (no backup id, no archive name; "Disk 1" and the
  directory shown), render cases for the header (managed: no search), the
  list loading and empty, the managed cross-computer block, the two
  buttons.

**S11 as built (2026-12-02).** The history is the service's run registry
(the status page's source too; C2 already stopped reading the file), the
newest ten, as tiles.

* **A tile** shows the run's state symbol, its name ("Manual backup" in the
  window's language for a run with no job) and when; a failed one its
  localized error. Opened: started, ended, how long, how it started (in
  words), data read, the result (a success reads "Backup finished." in the
  window's language rather than the engine's English line; a failure its
  coded error), and the **Run ID** with **Copy**.
* **The Run ID** is the id the management server knows the run by: the
  registry now records the control plane's `run_uuid` (`SetRunUUID`), so
  the person and their provider name the same run; a standalone run shows
  the registry's own id. "Run ID" in all three languages; no "Backup Job
  ID" anywhere.
* **Run again**, for any finished run, sends the same request: a job's run
  backs that job up now (`RunJobNow`, the organization's or this
  computer's, through the handshake); a manual run sends what it was asked
  to take. The registry now keeps a disk run's targets as asked ("boot",
  not the resolved device path) and a folder run's exclusions, so the
  repeat is the same backup; a validation failure records its request too.
  A run whose job is gone says so.
* **Run names**: the portal already shows a console run as "Manual backup"
  with "A person at the machine" as how it started, so no server change.
* **Tests.** Go: the request (targets, exclusions) and the Run ID survive a
  restart. Front end: the row mapping (Run ID from `run_uuid`, no backup id,
  lists always lists), the duration, "Run ID" present and "Backup Job ID"
  absent in en/fr/es, the opened tile.

**S12 as built (2026-12-03).** About, the tray, the storage panel and the
security warnings.

* **Tray.** Its words are a table in `console/tray_text.go` (en, fr, es;
  `tray_text_test.go` runs on Linux). `console/tray_poll.go` polls: the
  active run every 3 s; the last result, next run, product name and storage
  fault every 60 s. `console/tray.go` draws "Open <product>", a status line
  ("Backing up: n%" while a run is in flight), and "Close (backups keep
  running)". The product name is the brand's on a managed machine.
* **About.** Version and **build**: the commit the binary was built from is
  stamped with `-X main.appBuild=<sha>` (the release workflow and `make
  gui`), returned by `GetBuild` (first seven characters, empty for a local
  build) and drawn beside the version only when there is one ("Version
  1.01.03 · Build a1b2c3d"; "Build" / "Build" / "Compilación"). Marketing
  lists are gone; the computer's name, support contact and credits stay.
* **Storage panel** (`components/StorageIdentityPanel.jsx`): awaiting,
  approved and error states, errors localized by code, no link to the
  server, and a sentence saying who approves (this window on a standalone
  computer, the administrator on a managed one). Storage errors are coded
  NB-2030 to NB-2035.
* **Security warnings** are coded (NB-4001 to NB-4003), sent in the
  inventory as `security_warnings`, and shown by the server on the machine
  page (NimbusControl `fc6024e`). Local jobs send their calendar `schedule`
  in the inventory too.
* **Tests.** `tray_text_test.go` (every string in all three languages, the
  percentage line); render cases for the storage panel in its four states
  (awaiting standalone with checkboxes, awaiting managed, approved
  collapsed, error in French); `S12: the storage panel draws no link and no
  checkbox on a managed machine`; `S12: the About tab shows the build...`;
  the `GetBuild` binding in `console_bindings_test.go`.
* **Not proven yet (needs Windows).** The tray's status line in flight, at
  idle, with a storage fault and with the service stopped; the brand's name
  on a managed machine; the language switch. These are ledger rows on W1.

**S13 as built (2026-12-03).** Appendix C, read and settled.

| File | Done |
|---|---|
| `MULTI_PBS_GUIDE.md`, `MULTI_PBS_USER_GUIDE.md` | Removed. French guides to a feature the console no longer exposes; vendor links; nothing in them that `ARCHITECTURE.md` or the server docs lack. |
| `README.fr.md` | Removed. It described multi-server selection and disabled options that no longer exist and was not maintained in parity; `README.md` is the reference. |
| `RELEASE_NOTES.md` | Removed. A fork status page (standalone `.exe`, multi-PBS); `CHANGELOG.md` and the release's "Changes since" carry history. |
| `MSI_BUILD_GUIDE.md` | Refreshed: current paths, the machine-backup section replaced by what the MSI contains, an example version. |
| `MSI_UNINSTALL_TEST.md` | Rewritten in English against `Product.wxs` (the `KEEP_CONFIG` dialog, the real data files, the silent switch). |
| `ARCHITECTURE.md` | Added "The console's machine context and its six states"; the docs-freeze line no longer names removed guides. |
| `CHANGELOG.md` line 104 | The stale "image backups don't yet report the real backup-time" statement is no longer in the file; nothing to edit. |
| Link check | `scripts/check-doc-links.sh` (every relative Markdown link must resolve; run by hand and by the rule sweep, not yet a CI job). |

Appendix D's five facts need the bed (W1 and W2); they are ledger rows
`D-1` to `D-5` and are not answered here. Facts 1 and 3 are covered by
the state tests in code (an enrolled machine renders no welcome box;
`ListSnapshots` resolves through the machine's storage), but "proven by
reading code" is what the appendix says is not enough.

**Found while proving it, not fixed (no behavior change in S2).** Clicking a
folder's *name* in a file backup's tree toggles it twice (the name and its
row both handle the click), so nothing happens; the caret works. For S10.
---

## 6. What this needs from outside the GUI

Listed so the server session and the service work are not duplicated.

| Need | Where | For |
|---|---|---|
| `organization_name` and **branding** (product name, logo, accent, support contact; 4.12) in `ControlPlaneStatusMap` / the check-in | server + `controlplane_glue.go` | 3.1, 3.3, 3.4, 3.11 |
| A read-only route that returns the managed job set (`currentManagedJobs()`), added to the `readonly.go` allowlist only if the locked view ever needs it (it does not: keep it off) | `gui/api` | 3.7 |
| Local-job writes go through `/jobs/create`, `/jobs/update`, `/jobs/delete`; GUI binding bodies replaced | `gui/scheduler.go` | 3.7, finding 3 |
| A restore read op: backups of this computer, resolved by the service from server-assigned source ids | `restore_service.go`, `/restore/query` | 3.9 |
| Server-assigned backup-ids and `backup-source` | server + service | 3.6, 3.7, 3.9 |
| The handshake (`backup-request`) and refusal reasons as codes | server + service `StartBackup` | 3.6 |
| Security-posture warnings reported with the inventory, as codes | `secposture_windows.go`, inventory | 3.10 |
| Storage-identity error as a code with en/fr/es text (ENR R2) | `storage_state.go` | 3.10 |
| Run detail fields the tile shows (bytes uploaded, ended_at, error code) already in `RunsResponse`; confirm `bytes_uploaded` | `gui/api/runs.go` | 3.8 |

---

## 7. Decisions (CJ, 2026-10-09)

The ten questions of the first draft, with the answers and what each changed.

| # | Question | Answer | Effect in this document |
|---|---|---|---|
| 1 | Restore tab on a managed machine | Yes, when the organization permits | 3.9: drawn only when `fileRestore` is true; starts at "Backups of this computer"; no cross-computer restore; search follows the server-side browse design |
| 2 | Standalone PBS | Reduced form, one storage server | 3.5: Name, address, API token ID and secret, datastore; namespace and fingerprint under Advanced; no Server ID, Description or Multi-PBS box. S6 |
| 3 | Management server address on a managed machine | Organization name, state, last check-in; address under Details | 3.2, 3.4. Needs `organization_name` in the status (section 6) |
| 4 | Local jobs on a managed machine | Only while the organization does not restrict unmanaged backups | 3.7, 3.6. S8 |
| 5 | Branding and credit | Keep crediting tizbac if the core is still shared; measure it. Follow-up (2026-10-11): **the agent receives branding**; all RDEM code must go, tizbac's stays as reference only | Branding is a requirement: section 4.12 and section 6. Distance: `docs/UPSTREAM-DISTANCE.md` and `docs/INDEPENDENCE-GOALS.md`; the credit stays for as long as any shared file does (3.11) |
| 6 | Split first backup | Remove it; list everything else shared with the fork; make distance | 3.6: REMOVED (about 530 shared lines). The list and a tiered plan are in `docs/UPSTREAM-DISTANCE.md`. Tier 1 (mechanical) is proposed as step S3b below |
| 7 | Tray | Approved; show the backup percentage; themed like the GUI with font and color | 3.12: percentage added; a native menu cannot take the GUI theme, so the Status tab is the themed surface (a popup is not planned) |
| 8 | Local schedule input | Presets that compile to the calendar expression | 3.7 |
| 9 | Portal link on a run | No: organization users cannot sign in, and a scoped session is a separate feature that widens scope against the zero-trust goal | 3.8 row marked NOT BUILT; 3.10 loses its dashboard link; S11 without it |
| 10 | Design-language defaults | Emoji stay as data symbols (stats, status), weed out the rest. (Trees and listings keep an inner scroller: no objection raised.) | 4.5 rewritten around a `symbols` module |

Also decided: a second font under the **A** selector and a professional default
(Inter), 4.10.

**Added to the build order: S3b, distance from the fork.** Tier 1 of
`docs/UPSTREAM-DISTANCE.md`, as its own pull request after S3: rename the Go
module path (13 files import it), replace `gui/logo.webp` and the icon bytes in
`clientcommon/icon.go`, delete the three upstream screenshots and the upstream
build scripts, remove the four compiled binaries tracked in git, and add a CI
check that fails on a new file importing the old module path. Test: the build,
the Go gates, and that check.

**Decided 2026-10-11:** the agent receives branding (4.12); all RDEM-authored code is
to be replaced and Tiziano's code is kept only as a behavior reference. That work
starts **after the features reach full stability** and is specified in
`docs/INDEPENDENCE-GOALS.md`; it does not change S1 to S13 except for the rule in
4.11 (small files) and S3b.

---

## Appendix A: the nine leads from the handoff, verified

| # | Lead | Result |
|---|---|---|
| 1 | Upstream vendor in the product | **Confirmed and wider.** Logo fetched from `nimbus.rdem-systems.com` (3482); order-storage CTA with `utm_` (3495); first-run link with `utm_` (1987); footer link (3542); `chooseBackupUrl` in all three catalogs (`translations.js` 348, 852, 1356); `appSubtitle` on every screen; `copyright` "(c) 2026 RDEM Systems"; `installer/wix/Product.wxs` 152-155 (Programs and Features help, about, update-info and contact link to the vendor's site, repository and e-mail); `gui/wails.json` author block; `gui/main.go:183` website line; `.github/workflows/build-and-release.yml` release body (1580-1631) and attestation comment (1499); `build_gui_windows_docker.sh:21` app id; `installer/DEPLOYMENT.md`; `docs/RESTORE_GUIDE.md`; `CHANGELOG.md`; `MULTI_PBS_USER_GUIDE.md`. Not all of these are in the GUI; S3 covers GUI, installer and metadata, S3b the shared module path and assets, S13 the documents. Shared code is measured in `docs/UPSTREAM-DISTANCE.md`. The workflow's own repository path `rdemsystems/NimbusBackupClient` is CJ's to decide |
| 2 | PBS forms contradict R1 | **Confirmed**, 3.5. On an enrolled machine the form is not used: `pbs_target` writes the legacy single-server fields, and the Servers tab reads the multi-server map, which is empty (finding 4) |
| 3 | "Backup ID" contradicts opacity | **Confirmed** at 2508 (Backup) and 2858 (Restore), plus the job tile, history rows, snapshot cards and search hits |
| 4 | Restore starts from PBS concepts | **Confirmed**, 3.9 |
| 5 | "Execution mode" and the mode name | **Confirmed.** The label is wrong (two processes in one toggle) and `systemInfo.mode === 'Standalone'` (2564) can never be true: the string comes from `ExecutionMode.String()` (`api/mode.go:53`) which returns "Service Mode", "Service Unavailable" or "In-Process (service)". The initial state `mode: 'Standalone'` (lines 84 and 535) is the only place the word survives |
| 6 | Dead tab name | **Confirmed**, line 2685; also the only caller of `setActiveTab` with a name outside the four panes |
| 7 | Emoji carry meaning | **Confirmed**, about 210 characters; status colors always have words beside them, so the rule is removable without loss |
| 8 | Leftover fork documents | Appendix C |
| 9 | One 3,556-line component | **Confirmed**; S2 |

New findings beyond the nine: managed jobs invisible and direct job writes
(3.7); `policy_file_restore` ignored (3.9); the Multi-PBS box promises routing
that does not exist (3.5); the Start button ignores `restrict_unmanaged_backups`
(3.6); StatusPanel prints PBS host and datastore and the backup-id as the
computer's name (3.2); UTC day grouping (3.2); locked view has no header
controls (3.2); security warnings never reported (3.10); two history sources
(3.8); the Servers tab's duplicate key sets (3.5).

## Appendix B: text outside the catalog

Live (shown to a user, bypass `t()`):

| Line | Text |
|---|---|
| 996, 1001, 1006-1007, 1019 | Split-backup progress and retry prompt in French |
| 2101, 2280 | Secret placeholder in French |
| 2708 | "Au demarrage" |
| 2785 | `toLocaleString('fr-FR')` |
| 2863 | Placeholder "hostname ou ID personnalise" |
| `HeaderControls.jsx:106` | Language names with flag emoji (names are correct; flags go) |

Dead fallbacks (the key exists in fr, en and es; the literal can never show,
and the audit script does not look for it): 1583, 1617, 3064, 3066, 3068, 3082,
3085, 3299, 3310, 3366, 3369, 3370, 3381.

Go strings shown in the GUI: security-posture warnings (`secposture_windows.go`),
the storage-identity `error`, and `errNoPBSServer` / "serveur PBS ... introuvable"
(`config.go:485, 403`, French inside an English error).

## Appendix C: leftover documents at the repository root

| File | Lines | Verdict |
|---|---|---|
| `MULTI_PBS_GUIDE.md` | 348 | REMOVE: French implementation guide for a feature the GUI will no longer expose (Q2) |
| `MULTI_PBS_USER_GUIDE.md` | 266 | REMOVE: end-user guide to Multi-PBS, vendor links |
| `README.fr.md` | 36 | Compare with `README.md` (141 lines, updated 2026-09-08); keep only if maintained in parity, otherwise REMOVE |
| `RELEASE_NOTES.md` | 37 | CHANGE or REMOVE: "Status and notes" page from the fork; `CHANGELOG.md` carries history |
| `MSI_BUILD_GUIDE.md` | 258 | KEEP after a read for current paths; check the vendor references |
| `MSI_UNINSTALL_TEST.md` | 175 | KEEP; French; test notes for the uninstall dialog |
| `ARCHITECTURE.md` | 958 | KEEP (updated 2026-09-28); add the GUI context and states once S5 lands |
| `CHANGELOG.md` line 104 | | The statement "machine (image) backups don't yet report the real backup-time" is flagged stale in the handoff; check against `gui/` before editing |

S13 reads each in full before deleting anything; this table is from titles, line
counts and dates only.

## Appendix D: not proven by reading code

Needs a Windows machine from the bed (agent 11 in org 2, agent 12 in org 3, which
CJ operates). Nothing is built on these until confirmed.

1. An enrolled machine shows the first-run "Configure your first PBS server" box
   and "No server configured" in the Restore picker (finding 4; from
   `applyPBSTargetFields` and `ListPBSServers`).
2. Whether a logged-on user's GUI can actually write `scheduled_jobs.json` on a
   locked machine. The code path bypasses the allowlist; the file's DACL decides
   whether the write succeeds (CFG 5.3 notes the file inherits ProgramData's
   default today).
3. Whether `ListSnapshots("")` on an enrolled machine resolves the target from
   the legacy fields (`EffectivePBS`) or fails with `errNoPBSServer`.
4. What the tray status item displays at idle.
5. `gui/go.sum`: the client `docs/V4-STATUS.md` heading says `gui/` has none; not
   checked, since no Go change is part of this document.
