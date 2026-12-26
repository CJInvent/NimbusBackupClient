# Changelog

> **Naming note (2026-08-25).** Entries below this line use the old
> volume-backup operation names — `RestoreImageSelection`,
> `ListImageContents`, `CancelImageRestore`, `streamImageZip` and friends.
> Those were renamed to say what they actually do (`RestoreFilesFromVolume`,
> `ListVolumeFiles`, `CancelVolumeFileRestore`, `streamVolumeZip`) because
> "image restore" reads as "restore an image", which the client does not and
> must not do — it extracts FILES from a stored disk image. Historical entries
> are left as they shipped; see `gui/imagebrowse_core.go` for the naming rule.


All notable changes to Nimbus Backup (GUI) will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Fixed
- **Each folder job backs up into its own group** when a computer backs up
  directly to PBS. One-folder jobs all used the group named after the
  computer, so pruning could keep one job's snapshots and delete the other's.
  The first backup after this update starts a new group per folder. The old
  group stays restorable and is not pruned by new backups: remove it on PBS
  once it is no longer needed. Through NimbusControl's data path nothing
  changes.
- **Exchange logs are cleared only after a backup that holds the databases**:
  an image of every disk they are on, or a shadow-copy backup of their folders
  with nothing left out. Before, a backup of any folder did it. The log says
  which condition was not met. The step now runs after the result is reported
  and ends after 15 minutes if Exchange does not answer.
- **A backup that failed, held nothing or never ran no longer looks like one
  that worked** (security review of 2026-12-22):
  - Two jobs due in the same minute could swap results, so the failed one was
    reported as a success. Each run now carries its own identity. Any backup
    that ended also closed a console-started one still waiting; Stop marked
    every run as cancelled.
  - A local job that missed its time by two minutes never ran again until the
    service restarted. It now runs once, however late, also after a restart,
    and a start the control server could not answer is tried again after five
    minutes and appears in the history.
  - A clock that ran ahead for a moment silenced jobs until that date.
  - An emptied or unmounted folder, or exclusions that match everything, is a
    failed backup and stores nothing, so it no longer pushes out good ones.
  - A folder called "Recovery", or a file named like a Windows page file, was
    left out at any depth. Only the ones at the root of a volume are.
  - One failed read of the job list erased every local job.
  - A server changed or deleted in Setup on an upgraded install stayed in use.
  - A warning tells the control server how many files could not be read.
  - Image jobs were listed as folder backups in the local history.
- A backup that was stored but is not whole (unreadable files, a failed
  folder, VSS writers) is a warning in the history, the seven-day panel, the
  notice and the tray. It was a green "Succeeded".
- An image backup of more than about 4.4 TiB could never report its success:
  its measurements made the report larger than the control server accepts. They
  are now limited over the whole run, and dropped before the result is.
- A run's result is kept until the control server itself confirms it. A
  maintenance page, a web filter or a sign-in redirect counted as delivery.
  A wrong clock or a power cut no longer drops stored results.
- A master key that was out of reach for a moment at start no longer costs the
  stored PBS secret at the next save. A damaged `config.json` is kept, logged
  and reported ([NB-4005]) instead of making an enrolled machine a new one.
- An answer still on its way from a control server this machine has left is
  ignored; it could replace the jobs and the PBS target.
- A folder archive that is cut short is an error, not a complete restore.
- **The command-line tools tell a scheduled task the truth.** `directorybackup`
  exited 0 after a failed backup and printed no reason. Now: 0 complete, 1
  failed, 3 stored but not complete (unreadable files, VSS writers), with the
  reason on stderr and in the mail. `-backupstream` closed its index twice, so
  PBS refused it before the commit. An empty source fails.
- `nbd` sent its API token to any certificate. It now needs a valid one or a
  fingerprint, which the form also asks for.
- Alert mails with several recipients named them in one malformed address.

### Security
- **The service's data folder belongs to SYSTEM and Administrators only**, set
  before anything in it is read. Any user could create files there: a planted
  provisioning profile enrolled an unconfigured computer at that user's own
  server, whose "update" the service then installed as SYSTEM. What an ordinary
  account created there is removed unread, or reported ([NB-4005]).
- The installer started `taskkill` by its bare name from the root of the drive
  with the most free space, where users can often write. It uses the full path.
- A machine whose recorded rule says "encrypt" keeps to it while it has a
  control server but no enrollment. Encryption going from required to off is
  logged and reported.
- The PBS session gives up on a peer that accepts the connection and stays
  silent. Indexes, archives, catalogs and chunks from the storage can no longer
  crash the service, loop for ever or exhaust its memory, and a restore job
  that fails that way ends alone.
- Alternate stream names that hold a path are refused on restore.
- **Every dependency to latest, against the advisories of 2026-12-22.** Go
  1.27.5 (six standard-library advisories in 1.27.4, in `net/http`,
  `mime/multipart` and `encoding/json`), `golang.org/x/net` 0.65.0
  (CVE-2026-97044), Wails 2.17.4, Vite 8.4.5. Six `getlantern/*` helpers of
  the tray library stay where it pins them: newer ones pull OpenTelemetry and
  zap into the console, and none has an advisory.
- `.gitlab-ci.yml` rewritten: it built a GUI that no longer exists, with Go
  1.25. It now runs the repository's own gate scripts and publishes nothing.
- **The service's own files keep no permission somebody else added.** Narrowing
  `master.key`, the configuration and the other protected files removed inherited
  permissions and left explicit ones for other accounts in place, and the file's
  owner unchanged. Both are replaced now, at every start.
- The Windows tests that other users cannot open the service's files (data
  folder, master key, configuration, job list) now run in CI. They existed and
  no job named them; `scripts/ci-pins-check.sh` now fails when that happens.
- CI scans what ships: `govulncheck` covers every module, the three CLIs
  included, in the Windows view as well as the Linux one; `npm audit` blocks;
  the MSI refuses to build with WiX older than 3.14.1 (CVE-2024-29187,
  CVE-2024-29188).

### Added
- **The data path** (NimbusControl `docs/V4-DATAPATH-PROXY.md` §13). When the
  control server runs its data path, an enrolled machine reaches PBS only
  through the server's instances, and only with a grant minted for one
  operation: the portal's button and the server's dispatch carry it on
  `run_backup`; a local job and the GUI's Back up now ask `/backup-request`
  first; restore, browse and search use one browse grant from
  `/restore-request`. The machine presents its own client certificate
  (ECDSA P-256, key sealed under the same protector chain as the agent key,
  renewed when the check-in says so) and pins each instance, moving to the
  next on a connection failure or `proxy_full` and never after a refusal.
  In proxy mode the machine forgets every PBS setting it held and never asks
  for a PBS credential; the service refuses PBS settings writes; the local
  schedule leaves managed jobs to the server.
- **The GUI's Back up now asks the server first** on an enrolled machine
  (V4-RUN-AUDIT 1.3a): the run carries the server's request id, and a refusal
  is the run's error on the status panel. Unreachable server: no run, except
  under the existing outage override in direct mode.

- **Bytes actually uploaded, and the chunk counts behind them.** The PBS
  client now counts the encoded size of every chunk body PBS accepted
  (`PBSClient.UploadedBytes`), the machine engine owns its chunk counters at
  the RUN rather than per-disk, and a terminal run report carries all four
  numbers to the control plane as `controlplane.RunTotals` (`bytes_total`,
  `bytes_uploaded`, `chunks_new`, `chunks_reused`). `backup_runs.bytes_uploaded`
  read 0 on every successful run ever recorded because both terminal call
  sites passed a literal zero next to an engine that had the real figure --
  a number nobody had measured, presented as one that had been. See
  NimbusControl `docs/V4-UX.md` §0 and §6.

- The agent reports its own restores to the control server
  (`POST /api/agent/v1/restores`). A restore fetches a backup key and no backup
  run follows it, so the server's key-release audit saw it as unmatched by
  construction; the only thing separating "a person restored a file" from
  "something took the key and vanished" was one field this process chose.
  Reporting the restore means the two records have to agree. It is not proof —
  the same token writes both — so the server grades a self-report below a
  portal action taken by a named user. **A failed report never fails a
  restore.**

### Changed
- **The GUI's front end is split by screen** (GUI audit S2,
  `docs/V4-GUI-AUDIT.md` section 5). `App.jsx` (3,257 lines) is now a
  117-line root over `hooks/` (state and every call to the service),
  `screens/<name>/` (components that render what they are given) and `lib/`
  (bindings, formatting, snapshot helpers); `StatusPanel.jsx` moved into
  `screens/status/`. No JavaScript file in `src/` is over 250 lines except
  `translations.js` (S4). Nothing a person sees or does changed: the old and
  new builds were driven through 62 states against the same fake service and
  rendered the same DOM. New: `npm test` (render fixtures with text
  snapshots, and checks that no screen calls the service and no file grows
  past 250 lines), run by the Frontend Gate.
- **The installer has its real UpgradeCode** (`{1C9B5658-BD52-44F7-BD1E-41B439EB8633}`), replacing
  the upstream placeholder. Every release from here keeps it, so installs upgrade in place. A machine
  that has an MSI built with the placeholder (the test bed's dev.187) does not see this one as an
  upgrade: uninstall the old build first. Nothing was deployed with the placeholder outside the bed.
- **Smaller installer.** The MSI's cabinet is LZX instead of MSZip (`CompressionLevel="high"` on
  the `MediaTemplate`; CI now fails if the cabinet is anything else and prints the payload sizes),
  and the GUI bundles its fonts as WOFF2 only: @fontsource's stock CSS also shipped a WOFF copy of
  each face (~260 KB) that WebView2 never loads. The faces are declared in
  `gui/frontend/src/fonts.css`, and a `postbuild` check (`scripts/check-dist.mjs`) fails the build
  if a non-WOFF2 font reaches `dist` or a CSS `url()` names a missing file.

### Removed
- **Storage identity compatibility paths** (NimbusControl
  `docs/V4-FIRST-ENROLLMENT.md` section 7). A binding with no recorded
  identity strength is refused instead of matched by id (every approval
  records one; nothing deployed holds one).
- **Portal-delegated image browsing** (NimbusControl
  `docs/V4-CLIENT-CHANGES-FOR-SERVER-BROWSE.md` §1). The server reads backups
  itself; `gui/controlplane_browse.go` and its console stub are gone, and an
  `image_*` command from an old server is refused as unsupported.
- **The agent no longer writes the PBS snapshot comment** (V4-AUDITABILITY S1).
  The control server writes it (`nimbus-run:<run id>`), the only writer;
  `cpStampSnapshotNotes` and `pbscommon.SetSnapshotNotes` are gone.
- **The "split the first backup" option** (GUI audit S1; CJ's decision Q6).
  It issued one backup per part under client-built backup-ids, with French
  text that bypassed translation. `gui/backup_analysis.go`,
  `gui/backup_split_api.go`, their bindings, the `analysis:progress` event and
  the `disable_split` / `split_size_gb` settings are gone (the engine had
  stopped reading the last two). `GenerateBackupID` moved to `backup_inline.go`
  (direct mode still uses it).
- **Dead GUI code from the fork** (GUI audit S1): three handlers nothing
  called, two states nothing read, a Servers table that could never render,
  and the two VSS boxes (one could never show, the other always did). 24
  translation keys that only they used.

### Fixed
- **A successful self-update was reported as failed** (dev.261, 2026-10-27).
  The install batch wrote `echo %ERRORLEVEL%>"exit.txt"`, which cmd expands to
  `echo 0>"exit.txt"` and reads as a redirect of handle 0, so the exit code
  never reached the file and the new service reported "the installer recorded
  no result" after ten minutes. The echo is parenthesized; a test refuses a
  digit or `%ERRORLEVEL%` directly before `>`.
- **The console opened to a black window** (dev.256, release builds only).
  `screens/backup/` held `BackupActions.jsx` (the buttons) beside
  `backupActions.js` (the action factory). The release console is built on
  Windows, whose filesystem ignores case, so the extension-less import of
  `./BackupActions` resolved to the `.js` file; the screen rendered the
  factory's object and React stopped at the first render. The component is now
  `BackupButtons.jsx`, and a render test refuses two source files that differ
  only in case or extension (docs/V4-GUI-AUDIT.md 4.11).
- **Cancelling a job edit emptied the window** (GUI audit S1): it selected a
  tab named `scheduled`, which does not exist, so no pane was shown until a tab
  was clicked. It now stays on the backup tab.
- **A failed storage inventory says why, and a transient one is retried**
  (NimbusControl `docs/V4-FIRST-ENROLLMENT.md` 3.4). The error carries the
  exit status and what PowerShell printed (its position lines and echoed
  script dropped), or "timed out after 30s", with "(N attempts)" when it was
  retried: up to three attempts, 2 s then 5 s apart, none started after 40 s.
  A killed query no longer leaves the check-in waiting on a child's pipe.
- **The server's audit log records a storage authority move** (R2): after
  approvals are invalidated by a change of control server, the storage report
  carries `previous_authority` until the next approval.
- **`pbscommon` no longer writes to stdout** (§3.1): its 43 prints go
  through `DebugLogFn` (the agent's log, the server reader's TRACE relay), so
  the server's volume reader no longer has to capture stdout to keep its data
  channel clean.
- **A PBS error page is no longer read as an index or a chunk** (§3.2):
  `DownloadToBytes` and `GetChunkData` return `PBS HTTP <status> for <what>:
  <what PBS said>` instead of "bad magic" or "short chunk response".
- **Directory backups mishandled junctions, app execution aliases and
  online-only files (F-71).** Since Go 1.23 a junction is reported as an
  irregular file rather than a link, so the writer opened it: the profile's
  deny-Everyone legacy junctions ("Application Data", "My Documents", ...)
  became read errors and every profile backup was reported partial, and an
  openable junction was archived as a 0-byte file. App execution aliases were
  read errors on every Go version, and OneDrive/Azure File Sync online-only
  files were opened (downloaded, or read from a shadow copy with no provider
  behind it). Every entry is now classified by attributes and reparse tag
  before it is opened: links are never followed, aliases are skipped, and
  online-only files are listed as such without being opened
  (`skipped_online_only`; outcome `success_with_policy_exclusions`).
- **One unreadable file no longer ends the whole directory's backup (F-72).**
  A read error after the file's length is in the stream zero-fills the rest
  and records a read error naming the offset.
- **A backup source that disappears mid-run fails the run (F-74)** instead of
  committing a mostly empty snapshot as "partial" (a deleted shadow copy, a
  dropped share).
- **A split plan no longer drops files that sit directly in a selected root
  when they are not plain files (F-73)**, such as WOF-compressed files; the
  size estimate no longer counts online-only files.
- **A run interrupted by a restart, power loss, crash or service upgrade no
  longer stays "running" on the server forever (F-75).** Runs are recorded on
  disk until the server has their terminal report; a lost terminal report is
  re-sent after the next start or check-in, a run the service never saw
  finish is closed as "Interrupted", and a service stop closes its own runs.
- **Stop and service shutdown are honored during the 25-minute session-lost
  retry wait (F-76).**
- **An image backup stayed "preparing" in the portal for its whole duration**
  and then jumped to success. Only the directory engine ever called
  `OnPhase("running")`; the machine engine now fires it from the
  VSS-confirmed callback, on the same product definition -- the shadow copy
  exists and bytes are about to move. Found by the scheduled proof run on
  2026-09-15, which spent three and a half minutes moving 80 GB while every
  page showed it preparing.
- The machine engine reported `new_chunks`/`reused_chunks` as zero for the
  whole run. The counters were allocated inside `uploadWorker`, which is
  per-archive, so a second disk also restarted the live counts from zero.

## [0.3.0] - 2026-07-29

Backup job correlation, end to end: every run is now traceable from the
portal's "Back up now" click through to its PBS snapshot, with a live
timeline and pull-on-demand log detail — plus a standing PBS connectivity
indicator per machine.

### Added
- **Backup Job ID + two-stage request/ack.** A portal-triggered "Back up
  now" now carries a request ID from click through to the run report, so
  the portal can positively confirm the agent received it instead of
  inferring receipt from a check-in cycle.
- **Checkpoint audit trail.** Coarse phase-to-checkpoint mapping plus
  granular live milestone streaming (VSS requested/confirmed, per-partition
  detail) from both the directory and machine backup engines.
- **PBS finalization verification.** A run is only reported done once its
  PBS snapshot is confirmed to exist and its size matches — closes a gap
  where a run could be marked successful before PBS had actually finished
  committing it.
- **PBS snapshot notes.** The Backup Job ID was stamped onto the PBS
  snapshot itself as a `nimbus-job:<uuid>` tag, so a snapshot found in PBS
  can be traced back to the run that created it. (Superseded: the control
  server now writes the comment, `nimbus-run:<uuid>`, for every run with a
  snapshot -- see [Unreleased].)
- **Pull-on-demand full log fetch.** The portal's run report page can now
  request the agent's own local log, filtered to that run's exact time
  window (with cross-timezone handling verified against a real
  America/Chicago fixture), via the existing artifact-upload path.
- **Detailed run report page.** Stat tiles, origin, a four-checkpoint
  flowchart, and a "Fetch full log" button.
- **PBS connectivity status.** Every check-in (~120s), the agent pings its
  configured PBS server (`/api2/json/version` — a deliberately lightweight
  check, not a full snapshot listing, to avoid fleet-wide PBS load) and
  reports reachability. Surfaced on the dashboard, org detail, and a
  live-refreshing indicator on each machine's page.

### Fixed
- **Image (machine) backups never reported an outcome to the control
  plane.** The machine engine only ever posted "preparing" and then
  nothing — no success, no failure — so a fleet defaulting to any image
  backup mode never had its backup outcomes tracked server-side at all.
  Runs now always resolve to a terminal state, and a successful machine
  backup reports real PBS coordinates (not a guess), which is also what
  makes PBS snapshot-note tagging possible for that path going forward.

## [0.2.154] - 2026-07-28

### Fixed
- **Manual backups invisible in local history under the installed Windows
  service.** "Back up now" through the service build never recorded the
  run to local `JobHistory` (the GUI-standalone build always had), so a
  machine's own history list under-reported runs the portal saw fine.

## [0.2.153] - 2026-07-27

### Fixed
- **Duplicate/ghost tray icons accumulating over a session.** Root cause is
  two-layered. getlantern/systray never sets NOTIFYICONDATA's GUID, so
  Windows has no stable identity for the icon across restarts — the ONLY way
  an icon leaves the notification area is this process calling
  `Shell_NotifyIcon(NIM_DELETE)` before it exits. On top of that, our own
  Quit handler used to `os.Exit(0)` on a blind 2-second timer racing that
  cleanup, and a panic in `main()` skipped it entirely via an immediate
  `os.Exit(1)`. Every one of those exits could leak an icon that Windows then
  keeps until it's hovered or explorer.exe restarts. Fixed by waiting for
  systray's own confirmation (its `onExit` callback, which only fires after
  `NIM_DELETE` has run) before exiting on the Quit path, and by giving a
  crash a short bounded chance to do the same before its exit code — the
  crash's exit code is unaffected either way. A Task Manager kill, debugger
  stop, or power loss remains unrecoverable in userspace; restarting
  explorer.exe (or a reboot) clears anything already leaked.
- **stdlib `log` output went nowhere under the Windows service.** Nothing
  in the client ever called `log.SetOutput`, so Go's default (stderr) was
  silently discarded by the Windows SCM — a service that failed to start,
  or hit a check-in/command-result/panic error, logged exactly nothing.
  Fixed with a catch-all redirect as the first statement of both entry
  points, capturing stdlib output from every package including third-party
  deps.

## [0.2.152] - 2026-07-22

### Fixed
- **The ~10-minute stall before the first chunk of a backup.** The previous
  backup's index was loaded into a lock-free concurrent map whose sequential
  bulk-insert path is pathological: ~194,000 chunk digests took 9m37s on a
  931 GB disk (3m8s even in isolation, against 43ms for a native map). The
  digests now land in a `ChunkSet` — a native map behind an RWMutex — which
  keeps the concurrent access the upload workers need while making the load
  effectively instant. Chunk uploads are network-bound, so the lock never
  becomes the bottleneck.
- **"Backup in progress" no longer appears three times.** It was shown by the
  progress tile, the Start button and a toast simultaneously. The tile is now
  the single indicator: the redundant toasts are gone and the Start button is
  hidden while a one-shot backup runs rather than relabelling itself.
- **The Stop button now actually stops the backup.** It previously only zeroed
  the progress bar in the GUI and never told the backend anything, so the
  backup ran to completion and the only way out was killing the service —
  which leaves VSS shadow copies behind. Stop now cancels the running backup
  wherever it is in the stream: the reader aborts before the index is
  committed (so the incomplete backup is discarded by PBS) and the VSS
  snapshot and its symlink are released. A stop is reported as a stop, not as
  a failure.
- Full-volume and directory backups both honour cancellation, in service mode
  and standalone.

### Security
- `golang.org/x/text` raised to v0.39.0 across all modules that pin it,
  closing GO-2026-5970, which `govulncheck` reported as reachable through the
  chunk-download path.

### Hardened
- The previous-index parser derives its digest count from the downloaded
  length instead of trusting the index header, so a corrupt or hostile index
  cannot drive an oversized allocation or a read past the buffer. Truncated
  headers, bad magic and malformed digest regions are rejected.

### CI
- The `snapshot` package's tests never compiled on Windows (a missing
  `runtime` import in a `//go:build windows` file), which meant the VSS smoke
  test S10 had never once executed while reporting green. Fixed, and S10 is
  now a blocking gate.
- The MSI smoke tests S9/S9b now report *why* they failed instead of an
  anonymous exit code, and are now blocking gates. The named failure showed
  the defect was in the test, not the installer: the MSI starts the service,
  and the service consumes `provisioning.json` on first start and destroys it
  (it carries a one-time org token), so asserting the file exists after
  `msiexec` returns races a component designed to remove it. The same flaw
  made the stock-installer leak check fail *open* — a stock MSI that shipped
  an org token would have had it eaten by the service before the check looked.
  Both assertions now read the MSI's own File/Component tables, which is
  deterministic and proves the stronger property: what the installer ships.

## [0.2.150] - 2026-07-16

### Performance
- **One zstd encoder for the whole backup, not one per chunk.** Every chunk
  upload constructed a fresh `zstd.NewWriter` — encoder goroutines and
  multi-megabyte window state built and thrown away ~240,000 times on a 1 TB
  disk. All upload workers now share a single encoder (EncodeAll is
  concurrency-safe by contract). This was the dominant CPU/GC waste in the
  upload path and a large part of why the send rate never approached the
  link.
- **Disk reader rewritten without the append/re-slice churn.** The old chunk
  assembly re-copied every byte at least once more and produced a 4–8 MB
  allocation per chunk of GC pressure; chunks are now single fresh slices
  filled directly by reads.
- **128 MB elastic pipeline (was 32 MB).** The 60↔400 MB/s read sawtooth was
  backpressure: with only 8 chunk slots between reader and upload workers,
  the reader parked the instant the pipeline paused, then burst. 32 slots
  decouple the stages.
- The pre-upload known-chunk load (the long silent pause before chunks move)
  is now **instrumented**: the log reports the previous index's size,
  download time, and parse time separately, so if it is ever slow again the
  log says exactly where the time went.

### Added
- **VSS diagnostics finally land in the log.** They were computed and printed
  to stdout — which a Windows service doesn't have — so every snapshot
  success, failure, writer warning and shadow ID vanished. Now logged:
  snapshot creation start (volume, context, timeout), success with shadow ID
  + device path + elapsed, busy-retry and service-reset attempts, and on
  failure the exact error (HRESULT included) plus every writer in a bad
  state with its last error — the same facts Event Viewer's VSS entries
  carry.

### Fixed
- **Time remaining is byte-based and deliberately conservative.** The old
  estimate was percent-per-second between two ticks, so a burst of reused
  chunks made it claim "4m remaining" on a fresh 1 TB backup. It now uses
  the byte rate over the whole run (the disk must be READ in full regardless
  of reuse), pads ×1.15, and displays as "≥".
- **Chunk counters no longer appear twice.** Counters ride the structured
  stats channel only (the stats grid renders them once); the per-chunk
  status message that duplicated them is gone.
- **No more auto-hiding toast during backups** — the toast duplicated the
  progress card and blinked with every event, the same defect the restore
  path had. Phase changes render as a persistent line inside the card.
- **Duplicate log lines de-duplicated and re-worded for their actual
  purpose**: the backup engine logs phases verbatim and percent at ≥1%
  steps ("Backup engine: …"); the service relay logs only phase deliveries
  ("Service→GUI relay: … delivered"), confirming the callback path rather
  than restating the engine. Chunk-cadence diagnostics throttle to one line
  per 256 chunks.

### Internationalization
- **`npm run i18n-audit`** — a build-gating script that extracts every
  user-visible string (JSX text nodes, title/placeholder/aria attributes,
  toast calls) and fails on anything not routed through t(). It found and
  we fixed **66 hardcoded strings**, including the mixed-language backup
  stats card ("Données", "Dossier", "échoués") and a swath of French-only
  error toasts. The audit runs before every frontend build, so hardcoded
  text can no longer ship. Catalog now 395 keys × 3 languages, parity
  intact.

## [0.2.149] - 2026-07-16

### Fixed
- **"Package as ZIP" now actually produces a zip.** A single-file selection
  used to hit an old "one file → save it directly" shortcut that silently
  overrode the ticked option. The explicit request wins: one file becomes a
  one-entry zip.
- **Restore progress no longer parks at 5%.** Progress was per-FILE, so a
  single large file emitted once at the start and nothing until done. The
  bar now tracks BYTES landed — a 5.7 GB file moves it continuously.
- **The progress indicator no longer blinks in and out.** Scan/restore
  progress was surfaced through auto-hiding status toasts, and the actual
  bar only rendered during restores (never scans or downloads). There is now
  ONE persistent animated task bar covering scan, restore, and zip download:
  visible from the first event to completion (with a short linger at 100%),
  a travelling sheen so it reads as alive between updates, and an
  indeterminate mode for phases that can't know their size yet.

### Changed
- **Zip packaging is now a single streamed pass — zero interim storage.**
  Bytes flow PBS → chunk cache → NTFS parser → zip entry → destination; the
  old path staged the full extraction AND the zip (2× the selection's size
  in temp space, every byte touched three times). Zip entries use the Store
  method — this is packaging, not compression: image data is arbitrary
  binary, Store keeps throughput I/O-bound, and it makes the progress math
  exact (bytes in = bytes out). Entry mtimes carry the source file's mtime;
  NTFS permissions/ADS can't travel in a zip, which is why those options
  grey in zip mode.
- **Live rate and time-to-completion estimate** on the task bar for restores
  and zip downloads: "3.2 GB / 5.7 GB · 56% · 41.8 MB/s · 1m 12s left"
  (EMA-smoothed rate, emit-throttled to ~5 events/s).
- **Portal extraction mirrored**: the agent's delegated `image_extract`
  streams the zip in one pass too (single temp zip, then upload — interim
  storage halved; the server-side spool remains, inherent to the async
  browser-download design). Same `streamImageZip` core as the GUI, so the
  two paths cannot drift. Byte/rate details now appear in the service debug
  log for delegated extractions.
- Cancel covers zip downloads as well as restores (same button, same
  mechanism).

### Known limitations (stated, not hidden)
- Directory (pxar) backup zip downloads still stage before zipping — the
  pxar decoder extracts to a directory rather than handing out per-file
  streams. Volume-backup downloads are fully streaming. Portal live
  progress/ETA for delegated extraction isn't shown in the browser (the
  async command channel reports completion, not progress); it is visible in
  the machine's debug log.

## [0.2.148] - 2026-07-15

### Fixed
- **Restore progress no longer jumps to "500%" and the file actually lands.**
  The progress bar had two conventions colliding: the image/download paths
  emit 0–100 while directory restore emits 0–1, and the frontend multiplied
  everything by 100 — so an image restore's first `emit(5)` rendered as 500%.
  Progress is now 0–100 everywhere (directory restore scaled at its one
  boundary), and the frontend no longer multiplies.
- **Image restore writes directly to the destination — no more silent
  failures on large files.** It used to extract into `%TEMP%` and then copy
  to the destination, which needed the file's size TWICE and, on a nearly
  full system drive holding `%TEMP%`, could fail the staging write even when
  the destination drive had room — the symptom being "write activity, then no
  file." Files now stream straight to the destination; the space check covers
  exactly where they land. A failed extract removes the half-written file
  instead of leaving a stub.

### Added
- **Cancel button for restores.** An in-progress image restore can be
  cancelled; it stops cleanly at the next file boundary (a large file in
  flight finishes its current write). New `CancelImageRestore`.

### Changed
- **MFT download is much faster.** Chunk fetches multiplex over the single
  HTTP/2 connection to PBS, so the old 6-worker prefetch left the link mostly
  idle between round trips. The `$MFT` plan now keeps up to 32 requests in
  flight (ceiling raised to 64), staying well under the server's stream cap —
  the file table downloads far closer to link speed. This applies to
  portal-delegated browsing too (shared core).
- **Browse tab: one scrollbar, not two.** The image directory listing had a
  scroller nested inside another scroller. The directory table is now the
  only scroll region, sized to its content up to the viewport, so short
  directories show every row with no scrollbar and the panel grows to fit.

## [0.2.147] - 2026-07-15

### Added
- **Portal-delegated image browsing.** The NimbusControl web portal can now
  browse volume (disk-image) backups and download files from them, WITHOUT
  PBS credentials or encryption keys ever leaving this machine: the portal
  queues commands on the existing agent channel and the Windows service
  answers them using the exact same imagebrowse core as the local Browse tab
  — one implementation, gated by the same `file_restore` policy. New
  commands: `image_partitions`, `image_scan`, `image_dir`, `image_extract`
  (extractions stream to the server as a ZIP artifact).
- **Portal downloads are data-only by design**: the ZIP carries plain file
  bytes — no NTFS permissions, no alternate data streams (a browser download
  could not apply them anyway). Full-fidelity restore remains a local
  operation on the machine itself.

### Changed
- The image-browse layer was refactored out of the GUI-only build into a
  shared core (`imagebrowse_core.go`) used by BOTH processes; progress
  reporting is abstracted (webview events in the GUI, coarse debug-log lines
  in the service). No behaviour change for local use.

## [0.2.146] - 2026-07-15

### Fixed
- **Nothing is hidden anymore.** Browsing a big partition showed only a
  fraction of the root (6 folders on a real C: drive) for two reasons, both
  now fixed and regression-tested: (1) the full-tree scan silently capped at
  250,000 entries and — worse — filled that cap from a Go map in RANDOM
  order, so a 1.4M-record volume yielded an arbitrary subset; the cap is
  gone (the tree lives Go-side; the webview only ever gets one directory).
  (2) The metafile filter dropped ANY name starting with `$`, hiding real
  user directories like `$WINDOWS.~BT`; only the reserved NTFS metafile
  records (0–23) are excluded now. Hidden/system files were never filtered
  and remain fully visible — listing is permission- and attribute-agnostic.

### Added
- **NTFS permissions restore (BETA) — no sidecar needed for image backups.**
  The disk image already contains everything: security descriptors are read
  straight from the volume ($STANDARD_INFORMATION SecurityId → $Secure/$SDS,
  with the legacy inline $SECURITY_DESCRIPTOR attribute as fallback) and
  applied on restore via Win32 (`SetNamedSecurityInfo`). DACL always;
  owner/group attempted and downgraded to a logged warning without
  elevation; SACLs skipped by design. The full read chain is exercised
  against a real NTFS image in CI.
- **Alternate Data Streams restore.** Named $DATA streams are enumerated and
  extracted from NTFS images (byte-exact, tested against streams written via
  ntfs-3g) and written onto restored files as `path:stream`.
- **One unified restore workflow** for both backup types — the separate
  Download button is gone. One selection, one options row, one Restore
  button: Overwrite · Restore modification times (now honoured for image
  restores too) · Restore NTFS permissions · Restore ADS · **Package as
  ZIP** (routes to a Save-As picker; a single file saves direct). Options
  grey out with the REASON as their tooltip: FAT32/exFAT sources grey
  permissions+ADS (the format stores neither), directory backups grey them
  (sidecar capture on the backup side is still planned), ZIP packaging greys
  all metadata options (a ZIP can't carry them).
- Metadata application order is deliberate: data → streams → mtime →
  security descriptor LAST, since a restrictive restored DACL could lock the
  restorer out of a file it still needs to finish. Per-file metadata
  failures are warnings in the backup log; the data itself is already in
  place.

### Docs
- README.md, README.fr.md regenerated; new imagebrowse/README.md documenting
  the filesystem layers, capability interfaces, and test guarantees;
  ARCHITECTURE.md updated for the unified workflow.

## [0.2.145] - 2026-07-14

### Performance
- **Fragmented-MFT fix: the scan now downloads exactly the file table, nothing
  else.** The v0.2.144 read-ahead was image-linear, but a decade-old volume's
  $MFT is sequential only in FILE space — at every fragment boundary the
  prefetcher pulled ~64 MB of unrelated disk, which is how a ~1.2 GB file
  table turned into 4-6 minutes at 300 Mbps. The reader now takes the $MFT's
  **run list** from record 0 first (a tiny read), converts it to the exact
  set of image chunks, and downloads only those, concurrently
  (`PlanPrefetch`) — verified by a test that a plan fetches every covered
  chunk and **nothing outside it**. Expected transfer on that volume: roughly
  the MFT's size, fragmentation irrelevant.
- **Download bandwidth is now governed.** New `download_limit_mbps` config
  (0 = unlimited) alongside the existing upload limit; enforced as ONE shared
  token bucket across all concurrent chunk fetches, so prefetch parallelism
  can never exceed the configured cap. Race-detector verified.

### Added
- **File-table size shown before you click Browse** — each NTFS partition row
  now shows "File table: 1.2 GB · 47 fragments" next to its Browse button, so
  the download cost is visible up front.
- **Per-directory browsing — the 250k truncation is gone.** The full scan
  (all 1.2M+ entries) stays in the Go side; the webview now shows ONE
  directory at a time: breadcrumb navigation, a scrollable listing of
  everything at the current level, and **sortable columns — Name, Modified
  (new column), Size** — with folders carrying rolled-up sizes and click-to-
  enter navigation. Selections persist across navigation and folder
  selections count their full rolled-up size for the space preflight.

## [0.2.144] - 2026-07-13

### Performance
- **Volume browsing now saturates the pipe instead of one HTTP stream.** Chunk
  fetches from PBS were strictly serial — each 4 MB chunk waited out a full
  request round trip before the next began, which is why a fast LAN only
  showed ~120 Mbps. The image reader now prefetches: on a sequential read (the
  $MFT scan, file extraction) it keeps up to 6 concurrent chunk requests in
  flight, 16 chunks (~64 MB) ahead, with in-flight deduplication so no chunk
  is ever downloaded twice. SHA-256 verification per chunk is unchanged.
  Verified under the race detector: full 6-way concurrency observed, exactly
  one fetch per chunk, byte-identical output, and a failed prefetch surfaces
  its error on the real read instead of being swallowed.

## [0.2.143] - 2026-07-13

### Performance
- **Browsing a big NTFS partition no longer reads through the volume.** The
  file tree was built by recursive directory walking — random reads scattered
  across the partition, each pulling a 4 MB chunk from PBS, which on a 930 GB
  C: drive effectively meant downloading much of the disk. The tree is now
  built the way WizTree does it: **one sequential read of the $MFT stream**,
  with the tree reconstructed in memory from parent references. Network moved
  drops to roughly the MFT's size (typically well under 1 GB even on large
  volumes), with live "Scanning file table: N / M records" progress. Verified
  to produce the identical tree to the walk on a real NTFS image. FAT/exFAT
  volumes keep the walk — they're small.

### Fixed / Changed (theming)
- **One design language, derived from the theme.** Every hover, focus, and
  selection treatment is now computed from the current accent and base theme
  (via `color-mix`), so all 8 combinations (light/dark x 4 accents) come out
  right with no hardcoded palette. The Bootstrap-era hex colors (~60 of them)
  are gone from the markup entirely.
- **The "blueish hover" is dead.** Bare `<button>` elements had no theme
  styling at all and fell back to Chromium's UA defaults. All buttons now
  share the themed base, with accent-derived hover tones and an **outward
  focus glow** matching the control-server text fields.
- **Selections glow.** The selected snapshot card, the selected partition
  row, and the active tab all get an accent perimeter with an outward glow.
- **Info bubbles unified** on the accent style used by the Multi-PBS notice
  (`.info-box`), with themed `warn-box` / `err-box` variants for the VSS,
  split-backup, beta, and history notices. The Browse BETA box and the volume
  panel no longer render white in dark mode.
- **PBS action buttons** (Test/Edit/Delete/Set-default), **Add-server**,
  search-cancel and cancel-edit buttons now use themed semantic variants
  (danger = err color, default-star = warn color) instead of raw hex.
- **Execution mode is a proper segmented control**, themed, with the active
  side glowing — and the "Scheduled 📅 Schedule" double label is fixed (the
  responsive short/long label pair never actually swapped; both rendered).
- Backup history cards use themed ok/warn/err tints; the About call-to-action
  uses the accent.

## [0.2.142] - 2026-07-13

### Fixed
- **The GUI no longer dies when you click Download or the destination Browse
  button.** Both opened a Wails **native** dialog, which takes an uncatchable
  native COM fault in this app — the process vanished, tray icon and all, with
  no Go panic to log. A backup tool cannot ship a button that kills the
  process, so the native dialogs are retired and the picker is now rendered
  in-app over plain Go filesystem enumeration (`pathpicker.go`): drive rail
  with free space, folder navigation, New Folder, and a Save-As filename
  field. It is pure Go + DOM — it *cannot* fault the process.
- **Restore from a volume backup works.** The Restore button still went down
  the pxar path (`backup.pxar.didx`, backup type `host`), which a `vm`
  snapshot does not have — PBS answered 400 "unable to read .../host/<id>/
  owner". Restoring from an image now extracts the selected files out of the
  disk image into the destination folder, honouring Keep-structure and
  Overwrite. An image restore with nothing selected is refused rather than
  silently attempting a full-image restore.

### Added
- **Partition picker — no more auto-opening the wrong volume.** Browsing a
  disk image previously jumped into the first NTFS partition, which on a
  Windows disk is the WinRE recovery volume. Every partition is now listed
  with its number, label, type, **filesystem**, **used** and **allocated**
  size, and the user picks. Partitions we cannot read are still listed, with
  the reason in plain words.
- **FAT12/16/32 and exFAT browsing**, alongside NTFS — hand-written readers,
  no new dependencies. Verified against real images produced by `mkfs.vfat`,
  `mkfs.exfat` and `mkfs.ntfs` and populated through the kernel drivers, with
  byte-exact (SHA-256) extraction checks; the fixtures ship in
  `imagebrowse/testdata/`.
- **Used vs allocated space per partition**, read from the filesystem itself
  ($Bitmap on NTFS, the FAT on FAT, the allocation bitmap on exFAT). Shown as
  "—" rather than guessed when it can't be determined cheaply.
- **Size column for folders as well as files** in the Browse tree (folder size
  = sum of everything beneath it), and an explicit **▸/▾ expand caret** — the
  folder icon changing shape was previously the only hint a row could open.

### Notes
- **ReFS is detected but not browsable.** There is no mature pure-Go ReFS
  parser, the format is undocumented and version-dependent, and guessing at
  on-disk structures in a *restore* tool risks handing back corrupt files.
  ReFS partitions are listed and clearly labelled; full-image restore remains
  available. BitLocker volumes are likewise detected and refused with a clear
  message instead of a confusing parse failure.

## [0.2.141] - 2026-07-13

### Fixed
- **Volume browse/download now opens the reader session with the snapshot's
  ACTUAL backup type.** It was hardcoded to "host" (copied from the
  directory-restore path), but volume backups are uploaded as "vm" — so PBS
  rejected the session ("unable to read .../host/<id>/owner - No such file
  or directory"). The snapshot's backup_type now flows from the UI through
  every image-browse call.
- **Image-browse errors are now written to the backup log** (every failure
  path, with the NB-34xx code), not just shown in the GUI — required for
  local diagnostics today and control-plane log visibility later. The tree
  cache key also includes the backup type.

## [0.2.140] - 2026-07-10

### Fixed
- **Volume-backup "Browse files" button now responds.** The button could
  appear to do nothing: the handler returned silently when the backend call
  wasn't available, and `ListImageContents` returned a custom pointer-wrapper
  type. It now returns the same flat `[]SnapshotEntry` shape as the
  (working) directory lister, shows a spinner while walking, and surfaces
  any failure — missing binding, PBS error, or empty partition — as a
  visible message instead of a no-op. Truncation for very large volumes moved
  to a separate accessor so the list signature matches the proven one.

## [0.2.139] - 2026-07-10

### Added
- **File browsing inside volume (disk-image) backups.** Machine/volume
  backups are raw disk images (fixed-index `*.img.fidx`), so PBS exposes no
  file tree for them. The Browse tab can now open a disk image, read its
  partition table (GPT + MBR), and walk the NTFS filesystem to present the
  same tickable file tree as directory backups — then download individual
  files, folders (as a zip), or Ctrl/Shift multi-selections (as a zip), all
  with the same free-space enforcement as directory downloads.
  - Pure userspace parsing: no kernel mount, no driver, no admin rights.
    Only the app reads the image, read-only. Implemented as a new
    `imagebrowse` module (GPT/MBR parser + go-ntfs) layered on a new
    `pbscommon.FIDXReaderAt` that fetches only the disk blocks a listing or
    extraction actually touches — browsing a multi-TB image moves megabytes,
    not terabytes.
  - BitLocker-encrypted and non-NTFS partitions are detected and reported
    clearly ("restore the full image instead") rather than failing opaquely.
  - Very large volumes cap the in-memory tree and show a truncation notice;
    browse into subfolders to see the rest.

### Notes
- FAT/exFAT and ext4 browsing are not in this release (NTFS only); the
  partition parser already identifies them for a later pass.

## [0.2.138] - 2026-07-10

### Fixed
- **Build:** `download.go` lacked the `!service` build tag, so the Windows
  service compile pulled in GUI-only download code that references
  `resolveRestorePBS` (defined in the `!service` `main.go`) and failed.
  Downloads are a GUI feature; the file is now excluded from service builds.
  Both Windows variants (GUI + service) were cross-compiled locally to verify
  before tagging.

## [0.2.137] - 2026-07-10

### Added
- **Download from the Browse tab** — a Download button for the current
  selection: a single file downloads as-is under its own name; folders and
  multi-selections are packaged as a zip. Native save-as dialog.
- **Ctrl/Shift multi-select in the snapshot tree** — Ctrl(⌘)+click toggles a
  row, Shift+click selects the contiguous visible range (file-manager
  semantics), alongside the existing checkboxes.
- **Free-space safety for downloads** — before any bytes move, the drive is
  checked: the download is **blocked** if it cannot fit (needed > free, on
  the staging temp drive or the destination), and a **warning** asks for
  confirmation if it would push the destination drive to >= 90% usage
  (used_after = total − free + needed). Enforced in Go, pre-flighted in the
  UI; the math is unit-tested at the boundaries (85/90/100%, overfill).
- **Volume vs file backup distinction** — snapshot cards now say
  "File backup (directory)" or "Volume backup (disk image)" instead of the
  raw PBS type, and a volume snapshot shows its actual disks (from the
  archive list) with an honest explanation instead of the nonsensical
  "Loading or empty snapshot" — plus a note that file-level browsing inside
  images is being finalized.
- **System tray follows the GUI language** (was hardcoded mixed EN/FR) —
  live-updates on language change, fr/en/es. Note: the tray *menu chrome*
  colors are drawn by Windows and cannot be themed by any app.

### Changed
- **Accent colors do more work**: grid cards carry accent-tinted perimeters
  that sharpen on hover, the selected tab gets an accent fill + darker accent
  underline + accent text, informational messages are accent-tinted, and
  table headers get an accent rule. Selection highlights in the Browse tab
  (cards, tree rows) now use theme variables — fixing several hardcoded
  light-mode colors that glowed white in dark mode.
- The reserved restore checkboxes (NTFS permissions, ADS) are relabeled
  honestly: they require NTFS *sidecar capture at backup time* — the backup
  currently doesn't record ACLs/ADS, so a restore-side unlock alone cannot
  implement them. Capture is the planned prerequisite.

## [0.2.136] - 2026-07-09

### Fixed
- **Control server settings moved to the Servers tab** where they belong
  (they were under Backup — present and working, but where nobody would look
  for them, which read as "dropped"). Nothing was actually removed.

### Changed
- **Themes reworked into base mode + accent** (was: six full standalone
  palettes). The three colors — Pink, Forest, Sky — are now *accent overlays*
  on top of Light/Dark/Auto, with darker/muted shades on dark mode and
  brighter ones on light mode, so dark-mode users aren't blinded. Default
  accent is **Proxmox orange**; the Theme dropdown holds Auto/Light/Dark and
  the accents are a swatch row inside it. Picking the orange swatch (or any
  base mode) returns to the default accent.
- Default accent color for selected fields, buttons, and links is now
  **Proxmox orange** (`#e57000`), matching PVE, instead of the old blue.

## [0.2.135] - 2026-07-09

### Fixed
- **The four top tabs (Servers/Backup/Browse/About) now actually switch** —
  a CSS rule needed to hide inactive tab panes was dropped during the
  Proxmox theme rewrite, so every tab rendered stacked on one page and the
  buttons appeared to do nothing. Restored.
- **The server edit form's Save/Cancel buttons (and the rest of the
  multi-server list — table headers, status text, row action buttons) now
  respond to the language selector.** They were hardcoded French strings
  bypassing the i18n system entirely, so switching language never changed
  them — this is what was meant by "the language selection is not
  including the Save and Cancel buttons."
- **Theme toggle no longer overlaps the language switcher** — both were
  header controls with independent, colliding positioning. Rebuilt as one
  unified row (see Added).

### Added
- **Unified header controls**: Theme, Font Size, and Language are now the
  same control (a themed, animated dropdown — `components/Dropdown.jsx`),
  rendered side by side in one row, replacing the old absolutely-positioned
  theme toggle button and the flag-button language switcher.
- **Six themes**: Auto, Light, Dark, plus three new "Advanced" palettes —
  Pink, Forest, and Sky — all muted, light-based, and contrast-checked (no
  neon, no glare).
- **Three font sizes** (Small/Medium/Large, symbolized by a correspondingly
  sized "A" in the dropdown) applied globally via CSS zoom, persisted
  independently of theme.
- **OpenDyslexic font, globally, at all three sizes** — bundled at build
  time via `@fontsource/opendyslexic` (OFL-1.1 licensed), zero runtime
  network dependency.
- Renamed tabs: "PBS Configuration" -> **Servers**, "Restore" -> **Browse**
  (all three languages).
- No flash of the wrong theme or font size on launch — applied before first
  paint via an inline bootstrap script in `index.html`.

## [0.2.134] - 2026-07-09

### Added
- **Control server in the GUI** — new "Control server (NimbusControl)" card in
  Settings: configure the server URL, one-time enrollment token, and an
  optional certificate fingerprint pin; shows live connection status (server
  hostname, connected/disconnected, agent id, last check-in, last error),
  refreshed every 30 s. Settings writes flow through the service (single
  config writer); the service restarts its check-in loop on save.
- **Service ↔ control server wiring** — the check-in loop now actually starts:
  in the Windows service (`NimbusService.run`, the privileged brain) and in
  standalone GUIs. New local API routes `/controlplane/status` and
  `/controlplane/save` let the GUI display and manage it in service mode.
- **Proxmox-style theme, light + dark** — full restyle to the shared
  NimbusControl design language: dense bordered panels, dark app bar,
  PVE-blue accents, 3 px corner radius. Follows the OS by default; a ◐
  button in the header cycles auto → light → dark (persisted).

### Changed
- **CI now covers the  module** — the security job runs gosec
  and the test job runs  against  in addition
  to , so control-plane regressions can no longer pass unchecked.

### Removed
- **Client-side SMTP alerting** — `alerts.go`, the SMTP settings UI, and the
  `smtp_*`/`alert_email` config fields are gone. Failure, VSS-failure, and
  missed-backup alerting is handled by the control server, which sees runs
  from every machine and owns the recipients. Old config files with SMTP
  keys still load fine (unknown keys are ignored).

## [0.2.129] - 2026-07-07

### Added
- **NimbusControl integration (control plane)** — the client can now enroll
  with a NimbusControl server using a one-time token and check in on a
  server-tuned interval. The check-in reports scheduled-job inventory (feeds
  server-side missed-backup detection), drains queued commands
  (`run_backup` triggers the existing scheduler path, de-duplicated), and
  applies the server-resolved policy set. Fully optional: with no
  `control_server_url` configured, nothing changes.
- **VSS-aware run reporting** — backup runs report phases to the control
  plane: `preparing` at job start, `running` only once the VSS shadow copy
  is confirmed (or reading begins for non-VSS jobs), and a distinct
  `vss_failed` terminal status when snapshot creation fails, so the portal
  can alert with the on-machine runbook (chkdsk / VSS writer health)
  instead of a generic failure. Successful runs report the PBS snapshot
  identity so the server can detect PBS-side prune/GC later.
- **Policy-gated file restore** — restore browsing/extraction honors the
  hierarchical `file_restore` policy (machine > customer > server-wide,
  finest wins; default OFF under management). Standalone installs remain
  fully enabled. Enforced at the restore engine entry points so GUI and
  local API are both covered.
- New config fields: `control_server_url`, `control_enroll_token`
  (one-time, wiped after enrollment), `control_agent_id`, `control_secret`
  (sealed via the DEK/TPM secret store), `control_cert_fp` (optional pin).

### Notes
- The control-plane secret never touches disk in plaintext; the check-in
  loop fails closed (all governed features off) until the first successful
  contact with the server.

## [0.2.112] - 2026-06-03

### Changed
- **Splitting a backup into parts is now an explicit, opt-in choice instead of automatic** — a new "Split this backup into multiple parts" checkbox (one-shot directory backups) lets you split the *first* backup of a large volume into smaller, resumable parts, then run normal full backups afterwards. When it's left unchecked, no size analysis runs at all and the backup starts immediately. This removes the automatic pre-backup size scan that, on a whole-drive root like `C:\`, could walk the entire system tree before the backup even began (and ran on every scheduled run). Scheduled/recurring backups are now always full (unsplit). When you do opt into splitting, the size analysis reports folder-by-folder progress and is bounded by a generous runaway guard (a legitimate large volume — e.g. ~5 min for 1 TB — completes well within it).

### Fixed
- **Opt-in split no longer drops files sitting directly under the selected root** — if you ticked split but the volume turned out not to need splitting (below the threshold, scan incomplete, or splitting disabled), the run now falls back to a normal full backup of the selected folders instead of backing up only their subfolders.
- **The in-backup background size estimator (progress %) is now bounded too** — it can no longer leave a goroutine walking a whole drive indefinitely; a partial size just makes the percentage approximate.

## [0.2.111] - 2026-06-02

### Fixed
- **A whole-drive backup (e.g. `C:\`) no longer stalls on "Analyse de la taille…" and never starts** — before launching a one-shot directory backup the app sizes the selected folders to decide whether to auto-split. On a system-drive root this meant recursively walking the entire `C:\Windows`/`C:\Users` tree, which on a server (where antivirus scans every file open) effectively never returned, so the backup never began — the analysis just hung with no message. The size scan is now bounded by a deadline and can no longer block a backup: the backend caps the whole analysis at 30s, and the GUI caps the call at 45s, both falling back to a normal single (unsplit) backup. A timed-out, partial size estimate is treated as "incomplete" and never triggers a split. The size scan also no longer descends into directory junctions / reparse points (e.g. `C:\ProgramData\Application Data` → `C:\ProgramData`), matching what the archive writer already skips.

## [0.2.110] - 2026-05-28

### Fixed
- **Certificate trust-on-first-use (TOFU) now persists when running as a service** — when the app runs as a privileged Windows service alongside an unprivileged GUI, `config.json` (under `ProgramData`) is owned by the service, so the GUI could not overwrite it: clicking **OK** on the self-signed-certificate fingerprint dialog appeared to do nothing and the connection test kept reporting the server offline. The GUI now delegates the fingerprint write to the service over the existing authenticated local API, so the service — the single privileged writer of `config.json` — persists the pinned fingerprint. Standalone installs (no service) keep writing directly. The pin now also logs a disk read-back so any future write failure is unambiguous in the service log.

## [0.2.109] - 2026-05-28

### Changed
- **Regex file search is now case-insensitive by default** — the "regular expression" search mode was the only mode that respected case, so a query like `prix` would miss `Prix.pdf` while the name/path/glob modes already ignored case. The pattern is now compiled with a leading `(?i)` flag to match Windows expectations and the other modes; an advanced user who wants case-sensitive matching can still force it with `(?-i)` in the pattern.

## [0.2.108] - 2026-05-27

> Restore fixes from a tester's field report on v0.2.107 (service+GUI mode): wildcard search, folder picker, and path display.

### Fixed
- **File search now honours wildcards** — a query like `Prix*` was matched as a literal substring (asterisk included), so it never hit anything. Queries containing `*` or `?` are now treated as case-insensitive globs in the "file name" and "path" search modes; plain queries keep their substring behaviour.
- **Folder picker available in the GUI when a service is installed** — "Browse" for the restore destination was disabled whenever a service was present, not only in the headless service process. The interactive GUI now opens the native picker and hands the chosen path to the service; only the real session-0 service process (where the picker crashes) falls back to manual entry.
- **Destination path placeholder** now shows `C:\Restore` instead of `C:\\Restore` (the doubled backslash was a JSX literal artefact and led users to type escaped paths).

### Added
- **Search hint when the period is empty** — when no snapshot falls within the chosen From/To dates, the search now tells the user to widen the date range instead of silently returning zero results.

## [0.2.107] - 2026-05-27

> Release d'outillage : déterminisme du build et nettoyage des notes de release. Aucun changement de comportement de l'application.

### Changed
- **Toolchain de build déterministe** — la CLI Wails est épinglée sur `v2.12.0` (la version exacte que `@latest` résolvait lors du build 0.2.106, donc octets identiques), au lieu du tag flottant `@latest`. La CLI orchestrant le bundling frontend et l'embed des assets avant le `go build`, une CLI flottante rendait même l'exe non strictement reproductible. *(L'alignement de la librairie `go.mod` sur une v2.x récente reste une tâche dédiée à tester.)*
- **Notes de release** (`RELEASE_NOTES.md`) réécrites en page de statut pérenne : suppression du changelog par version gelé à v0.2.12 (redondant avec ce fichier et la section « Changes since » auto-générée) et du pied de version périmé ; correction de faits obsolètes (interface désormais **FR + EN**, support **multi-PBS**).
- **Liens VirusTotal** : le binaire soumis porte le nom de fichier versionné (`NimbusBackup-vX.Y.Z.msi`), affiché tel quel sur le rapport VirusTotal.

## [0.2.106] - 2026-05-27

> Release d'outillage de distribution : aucun changement de comportement de l'application, uniquement des mesures contre les faux positifs antivirus et de transparence sur les téléchargements Windows.

### Added
- **Empreintes SHA-256 publiées avec chaque release** — un fichier `SHA256SUMS.txt` est joint aux artefacts et le tableau des empreintes est affiché directement dans les notes de release, pour vérifier l'intégrité d'un téléchargement (`Get-FileHash <fichier> -Algorithm SHA256` ou `sha256sum -c SHA256SUMS.txt`).
- **Soumission VirusTotal automatique (best-effort)** — le pipeline de release soumet `NimbusBackup.exe` et `NimbusBackup.msi` à VirusTotal et insère les liens des rapports multi-moteurs dans les notes, par transparence en attendant le certificat de signature de code. Le lien n'est publié **que si le rapport est propre (0 détection)** : l'analyse est attendue puis vérifiée, pour ne jamais pointer vers un rapport à charge. Étape non bloquante, activée par le secret `VIRUSTOTAL_API_KEY` (ignorée s'il est absent).
- **Attestation de provenance de build** (`actions/attest-build-provenance`) — chaque artefact est accompagné d'une attestation cryptographique « ce binaire vient de ce workflow, de ce commit », vérifiable avec `gh attestation verify`. Signal de confiance gratuit et auditable pour un public sysadmin, en attendant la signature de code.

### Changed
- **Métadonnées d'éditeur Windows ajoutées au binaire de service** — `NimbusBackupSVC.exe` était compilé sans aucune information de version, un signal fort de faux positif antivirus (heuristique/ML). Il embarque désormais éditeur (RDEM Systems), nom de produit, description et version, générés via `goversioninfo` entre le build de la GUI et celui du service.
- **Versions d'outils de build** — `goversioninfo` épinglé (`v1.4.0`). La CLI Wails n'a pas pu être épinglée sur la version de la librairie (`v2.8.0` de `go.mod` ne compile pas sous Go 1.25) : elle a suivi `@latest` (résolu en `v2.12.0`) pour ce hotfix. *(Toolchain redevenu déterministe ensuite — voir [Unreleased].)*
- **Documentation des faux positifs antivirus** — lien depuis le README et les notes de release vers une page d'explication dédiée bilingue (« détecté comme virus ? » [FR](https://nimbus.rdem-systems.com/faux-positif-antivirus/) / [EN](https://nimbus.rdem-systems.com/en/antivirus-false-positive/)), en plus de la mention de la signature SignPath Foundation.

## [0.2.105] - 2026-05-26

### Fixed
- **Recherche de fichiers qui « patine » sans fin sur une partie de split de données (rapport testeur, blocage à ~96 %, appli à tuer)** — sur une recherche avec « assembler aussi les snapshots non consultés », le listing via catalogue était instantané, mais la lecture du sidecar meta (`readSnapshotMetaCheap` → `ReadVirtualFile`) parcourait l'archive de données jusqu'à *trouver* le fichier racine `.nimbus_backup_meta.json`. Sur une partie de split de données (ex. `*_D_DATA_*`), ce sidecar n'existe pas (il n'est injecté que dans l'archive de tête) : le parcours allait donc jusqu'au bout, retéléchargeant les chunks d'en-têtes répartis sur toute l'archive multi-Go, sans progression affichée — d'où l'impression de gel. La lecture du sidecar n'est désormais tentée que si le catalogue le liste réellement à la racine ; le catalogue étant construit à partir du même arbre, sa présence fait foi. Absence ⇒ meta nil, aucun parcours.
- **Bouton « Annuler » de la recherche sans effet (appli à tuer)** — l'indicateur d'annulation n'était relu qu'entre deux snapshots, jamais pendant le téléchargement d'un snapshot en cours. Une recherche bloquée sur un gros snapshot ignorait donc « Annuler ». Le lecteur d'archive à la demande (`DIDXReaderAt`) accepte maintenant un prédicat d'annulation, vérifié à chaque lecture / récupération de chunk ; l'annulation interrompt le snapshot en cours et s'affiche comme annulation utilisateur (et non comme erreur). Restauration et listing ne sont pas affectés.
- **Bouton « Parcourir » de la destination de restauration qui plante l'application en mode service** — le sélecteur de dossier natif Windows (IFileDialog) provoquait un crash COM natif (SEH/access violation) que `recover()` ne peut pas intercepter ; le durcissement précédent (recover + dossier par défaut valide) était donc insuffisant. En mode service, le sélecteur natif n'est plus ouvert : le champ de saisie du chemin de destination (déjà présent) reste le moyen fiable, et un message d'aide explicite est affiché.

## [0.2.104] - 2026-05-22

### Fixed
- **Reconnexion des serveurs PBS en certificat auto-signé (régression H-02) via épinglage à la première connexion (TOFU)** — depuis le durcissement TLS H-02 (post-0.2.97), un serveur PBS sans empreinte configurée passe en validation CA stricte ; un certificat auto-signé (qui fonctionnait en 0.2.88) est alors rejeté avec `x509: certificate signed by unknown authority` et le serveur apparaît « offline » dans la GUI, sans moyen de s'en sortir depuis l'application (rapport client Clear C2, 0.2.88 → 0.2.102). Le test de connexion détecte désormais ce cas : il récupère l'empreinte SHA-256 du certificat présenté (`pbscommon.FetchServerFingerprint`, lecture seule via une connexion non vérifiée), l'affiche dans une boîte de confirmation pour que l'utilisateur la vérifie côté PBS, puis l'épingle (`App.PinPBSServerFingerprint`, persistance côté serveur — le secret ne transite jamais, M-04) et relance le test. La lecture non vérifiée ne sert qu'à *afficher* le certificat ; l'épinglage exige une confirmation explicite, donc H-02 n'est pas régressé.

## [0.2.103] - 2026-05-22

### Fixed
- **Recherche/listing de fichiers : lecture du catalogue compact au lieu de toute l'archive de données (rapport client : ~6h pour ~800 Go sur une fenêtre de 3 jours)** — `SearchFilesInline`, `ListSnapshotContentsInline` et `ReadSnapshotMetaInline` ouvraient `backup.pxar.didx` (l'archive de données complète) et parcouraient **tout** le flux PXAR juste pour énumérer les noms de fichiers. Comme les en-têtes d'entrée sont entrelacés avec les payloads, cela retéléchargeait la quasi-totalité des chunks — par snapshot, sans réutilisation de cache d'un snapshot à l'autre — d'où des recherches de plusieurs heures. Le listing lit désormais le `catalog.pcat1.didx` compact (quelques Mo : arbre des fichiers seul) que la sauvegarde téléverse déjà, via un nouveau parseur du format `pcat1` (`pbscommon/catalog_reader.go`, durci contre les catalogues malformés). Le sidecar meta reste lu en tête de l'archive de données (parcours early-stop). Repli sur l'ancien parcours PXAR uniquement pour les snapshots legacy sans catalogue. Gain : ~heures → secondes par snapshot.

## [0.2.102] - 2026-05-22

### Fixed
- **Écritures d'état atomiques (M-03)** — `scheduled_jobs.json` / `job_history.json` / `config.json` étaient écrits par un `os.WriteFile` (truncate+write) : un crash ou une coupure en cours d'écriture laissait un fichier tronqué/à moitié écrit, illisible au démarrage suivant (perte des jobs/de l'historique). Désormais via fichier temporaire + `fsync` + `rename` atomique. *(La sérialisation des écritures concurrentes GUI+service — lost-update — reste un correctif séparé.)*

### Added
- **Logs de diagnostic backup** — suite à un rapport client où le log s'arrêtait à « Validating backup options » sans raison : la validation logue maintenant la cible PBS résolue (hôte/datastore/namespace/authid, **présence** du secret seulement — jamais le secret) et **nomme le(s) paramètre(s) manquant(s)** en cas d'échec ; une ligne `[RESULT] outcome=… dirs_ok=… new/reused/failed … read_errors/excluded … bytes …` clôt chaque run (greppable par le support).

## [0.2.101] - 2026-05-22

### Fixed
- **Backups en échec « PBS connection parameters required » en mode service avec une config multi-PBS (rapport client)** — le binaire service construisait les options de backup depuis les champs PBS legacy (`baseurl`/`authid`/`secret`/`datastore`), **vides** quand la configuration n'utilise que `pbs_servers` + `default_pbs_id`. Comme le chemin GUI standalone, il résout désormais le serveur PBS effectif via `EffectivePBS()`. Affectait le scheduler **et** les backups manuels en mode service. (Audit M-01/M-04 — divergence service/GUI.)

## [0.2.100] - 2026-05-22

Finitions audit v2 (2 correctifs, 1 release).

### Fixed
- **Catalogue PXAR : plus d'entrées fantômes sur skip (M-06)** — un fichier/sous-dossier ignoré (illisible, junction) faisait quand même ajouter une entrée `CatalogFile{}`/`CatalogDir{}` à zéro + un item goodbye de longueur nulle. La boucle n'ajoute désormais l'entrée que si quelque chose a réellement été écrit (`a.pos` a avancé) ; un dossier vide légitime avance `a.pos` et reste enregistré.
- **Restore : fichier temporaire aléatoire et exclusif (v2-H-08)** — l'extraction écrivait dans un `<fichier>.nimbus-part` prévisible ouvert en `O_TRUNC` (un process local pouvait le pré-créer/deviner). Elle utilise désormais `os.CreateTemp` (nom aléatoire, `O_EXCL`) dans le dossier de destination, puis renommage atomique. *(Le confinement d'un symlink/reparse point dans la chaîne parente de la destination reste un durcissement Windows séparé, noté dans le code.)*

### Notes
- M-02 (toggles ACL/ADS de restauration « fantômes ») : vérifié — déjà traité dans l'UI (les deux cases sont désactivées + « coming soon », jamais envoyées à `true`).

## [0.2.99] - 2026-05-22

### Fixed
- **Lint rouge (staticcheck ST1016)** — noms de receiver rendus cohérents : `PBSServer.sanitized` (`p`→`pbs`) et `BackupStatus.merge` (`agg`→`s`), pour matcher les autres méthodes de ces types. La CI golangci-lint échouait sur 0.2.97/0.2.98 (aucun changement de comportement).

## [0.2.98] - 2026-05-22

Couverture backup honnête + preuve de restore (audit Codex v2 — 6 correctifs, 1 release).

### Fixed
- **Chunk/index fail-closed (C3 / v2-H-04 — critique)** — un échec d'upload de chunk indexait quand même le digest et fermait l'index → snapshot référençant un chunk absent (non restaurable), tout en s'auto-signalant échec *après coup*. Désormais : un chunk n'est marqué connu et indexé qu'**après upload confirmé**, et tout échec d'upload **abandonne le writer avant** `CloseDynamicIndex`/`Finish` — aucun snapshot corrompu n'est committé, et seeder le dedup depuis l'index précédent (toujours vérifié) redevient sûr.
- **Auto-split n'oublie plus les fichiers racine (v2-H-01 — perte silencieuse)** — quand un dossier sélectionné dépassait le seuil via ses sous-dossiers, les fichiers posés **directement à la racine** n'entraient dans aucun snapshot, run « réussi ». Un job « reste racine » sauvegarde désormais la racine en excluant les sous-dossiers déjà couverts ; `AnalyzeBackupDirs` honore les exclusions (pas de re-split/double-couverture).
- **Agrégation auto-split + continuité (v2-H-03)** — le chemin auto-split émettait des callbacks de complétion intermédiaires et s'arrêtait au 1er split en échec. Il agrège désormais un résultat unique (helpers partagés avec le multi-dossiers), **continue les splits indépendants**, et n'émet la complétion qu'après le dernier.
- **VSS : plus de `delete shadows /all` au démarrage (v2-H-05)** — détruisait **toutes** les shadow copies de l'hôte (autres outils, DC, SQL/Exchange). Le nettoyage ne cible plus que les shadows créées par Nimbus (via le dossier symlink VSS), en best-effort par ID ; le `/all` ne subsiste que dans la reprise d'urgence mid-backup. *(À vérifier sous Windows : la forme exacte `vssadmin /shadow=` ; pire cas si rejetée = l'orphelin reste, aucun dégât collatéral.)*
- **Restore unitaire prouvé (v2-H-09)** — une restauration sélective qui ne matchait aucun chemin demandé renvoyait « terminé » avec 0 fichier. Elle échoue désormais si aucun chemin demandé (exact ou descendant) n'a été matché dans le snapshot (les dossiers ancêtres auto-créés ne comptent pas).

### Changed
- **Contrat de résultat à 4 niveaux (v2-H-02 / F-01)** — `verified_success` / `success_with_policy_exclusions` / `partial` / `failed`. Un fichier illisible ou **modifié pendant la lecture** (rétréci→zéro-paddé, ou **grossi→tronqué silencieusement**, désormais détecté) fait passer en `partial`, plus jamais « réussi ». Les auto-exclusions système attendues (pagefile, junctions) ne dégradent pas l'outcome. Les listes d'erreurs sont agrégées au niveau du run (plus de perte entre dossiers d'un bin — M-01).

### Notes
- Restent ouverts (audit v2) : durcissement destination restore (symlink parent / temp prévisible, v2-H-08), `RestoreReport` par chemin (F-03), politique d'erreurs configurable (F-05) ; et la vérification Windows du nettoyage VSS scopé.

## [0.2.97] - 2026-05-22

Durcissement sécurité (Groupe 4 — 5 correctifs, 1 release).

### Security
- **Token PBS masqué dans les logs (L-01)** — `CreateDynamicIndex` ne journalise plus le header `Authorization` en clair (redaction).
- **Pinning TLS sur tous les clients PBS (H-02)** — `ListSnapshots`/`TestConnection` posaient `InsecureSkipVerify` sans vérifier le fingerprint (seule la session backup l'épinglait), et `TestConnection` sautait même toute vérification sans fingerprint. La config TLS est centralisée (`buildTLSConfig`) : fingerprint configuré → pin SHA-256, sinon validation CA.
- **Secrets non exposés au frontend (M-04/M-05)** — les méthodes Wails (`GetConfig`, `GetConfigWithHostname`, `ListPBSServers`, `GetPBSServer`) renvoyaient les tokens PBS/SMTP à la webview. Elles renvoient désormais des copies **sanitisées** (secret retiré + marqueur `*_set`) ; la sauvegarde conserve le secret existant si le champ est laissé vide, et `TestConnection` s'appuie sur le secret stocké.
- **Bypass de validation d'URL (v2-H-07)** — `http://localhost.attacker.tld` passait la dérogation HTTP (test par sous-chaîne) et aurait reçu le token en clair. L'HTTP n'est désormais autorisé que pour un **vrai loopback** (hostname parsé + `net.ParseIP().IsLoopback()`).
- **API locale du service authentifiée (H-01 / v2-H-06)** — l'API loopback privilégiée (`127.0.0.1:18765`) n'avait **aucune authentification** : tout process local (voire une page web via POST) pouvait déclencher un backup ou lire la config. Elle exige désormais un **token local partagé** (`X-Nimbus-Token`, comparé en temps constant), **rejette les requêtes avec en-tête `Origin`** (vecteur navigateur/CSRF) et **borne la taille du corps**. Le token est généré par le service dans un fichier partagé. *(Durcissement restant, non testable hors Windows : ACL stricte sur le fichier-token pour bloquer aussi un process local hostile qui lirait le fichier.)*

### Tests
- Tests unitaires `ValidateURL` (loopback) et matcher d'exclusion (`isExcluded`).

## [0.2.96] - 2026-05-22

Correctifs suite à la revue Codex des commits du jour.

### Fixed
- **Backup-id custom non retrouvable en multi-dossiers (régression 0.2.94)** — le fix de grouping remplaçait le backup-id custom par un id dérivé du chemin, donc un `backup-id` configuré (ex. `client-prod`) ne retrouvait plus ses snapshots (la recherche restore filtre par sous-chaîne). Les ids enfants sont désormais dérivés du base id (`client-prod_C_Users`…), donc le base reste une sous-chaîne et le restore les retrouve.
- **Sidecar de statut : chemins VSS** — sous VSS, le sidecar et les listes exclus/ignorés affichaient des chemins de shadow copy (`\\?\GLOBALROOT\…`). Ils sont désormais ramenés au chemin logique d'origine.

### Tests
- Tests unitaires du matcher d'exclusion (`isExcluded` / `relExcludePath`).

### Notes
- Connu (pré-existant, correctif architectural à venir) : dans le chemin auto-split, un bin regroupant plusieurs dossiers crée encore plusieurs snapshots dans un même groupe PBS — la rétention par groupe reste imparfaite pour ces bins. Correctif visé : un snapshot multi-archives par bin.

## [0.2.95] - 2026-05-22

Auto-split configurable (Groupe 3, tranche 2).

### Added
- **`disable_split` + `split_size_gb` (config.json)** — le découpage automatique était figé à 100 Go. Il est désormais configurable : `split_size_gb` fixe à la fois le seuil de déclenchement et la taille cible par bin (**défaut 150 Go**) ; `disable_split: true` désactive complètement le découpage (un seul backup quelle que soit la taille — pertinent maintenant que la restauration ne nécessite plus de %TEMP% = taille d'archive). La preview de découpage (GUI : `AnalyzeBackup`/`CreateBackupSplitPlan`) applique exactement la même politique que le backup réel, donc l'estimation correspond au résultat.

### Notes
- UI de réglage à venir ; les options se règlent pour l'instant dans `config.json`.

## [0.2.94] - 2026-05-22

Grouping par dossier (Groupe 3, tranche 1) : rétention PBS correcte pour les backups multi-dossiers.

### Fixed
- **Backup multi-dossiers entassé dans un seul groupe PBS (rétention cassée)** — quand plusieurs dossiers étaient sélectionnés sans découpage par taille, ils partageaient tous un seul backup-id (dérivé du premier) et atterrissaient comme snapshots successifs d'un même groupe. La prune par groupe (keep-last/keep-daily) traitait alors des dossiers différents comme des versions du même objet → elle pouvait conserver N snapshots d'un dossier et **perdre les autres**. Désormais **chaque dossier sélectionné est sauvegardé dans son propre groupe** (backup-id dérivé de son chemin), donc la rétention s'applique correctement par dossier. Un dossier unique conserve le backup-id fourni (ex. job planifié). Les callbacks de complétion par dossier sont agrégés en **un seul** résultat honnête pour tout le run, préservant le contrat de statut du Groupe 0.

### Notes
- Changement de layout : les nouveaux backups multi-dossiers créent des groupes par dossier ; les anciens groupes « lumpés » restent en place (pas cassant, mais nouveaux groupes).

## [0.2.93] - 2026-05-22

Restauration par lecture paresseuse — prérequis du splitting configurable (Groupe 2).

### Changed
- **Restauration sans staging complet en %TEMP%** — la restauration téléchargeait et réassemblait l'archive PXAR **entière** dans un fichier temporaire (espace libre requis = taille de l'archive) avant d'extraire quoi que ce soit. Elle lit désormais via un `io.ReaderAt` paresseux adossé aux chunks (`DIDXReaderAt`) qui récupère les chunks **à la demande**, avec un cache LRU (le cache est indispensable : la walk PXAR fait quantité de petites lectures d'en-têtes dans un même chunk) et vérification SHA-256 de chaque chunk. Deux conséquences : (1) plus besoin de %TEMP% = taille d'archive — débloque la sauvegarde de gros disques sans découpage ; (2) la restauration **sélective** ne télécharge plus les chunks ne contenant que le payload de fichiers non sélectionnés (gain majeur pour restaurer quelques fichiers parmi de gros fichiers). Navigation, métadonnées, recherche et restauration passent toutes par ce lecteur.

### Notes
- L'accès réellement aléatoire (ne lire QUE les chunks du fichier ciblé via les tables GOODBYE du PXAR) reste un raffinement à venir : aujourd'hui la walk lit encore tous les **en-têtes**, donc une archive de très nombreux petits fichiers récupère encore la plupart des chunks.

## [0.2.92] - 2026-05-22

Exclusions utilisateur (audit H-04) + sidecar de statut, et correctif du build cassé en 0.2.91.

### Fixed
- **Build cassé en 0.2.91 (`undefined: onStats`)** — le paramètre `onStats` ajouté en 0.2.91 avait été placé sur le wrapper `backupDirectory` mais utilisé dans `backupReal`, qui ne le recevait pas → `go build` échouait. `onStats` (et la nouvelle liste d'exclusions) sont désormais threadés jusqu'à `backupReal`.

### Added
- **Exclusions utilisateur réellement appliquées (audit H-04 — critique)** — la liste « fichiers à exclure » de la GUI était acceptée, persistée et décodée mais **jamais transmise au writer PXAR** ; les motifs n'avaient donc aucun effet sur le contenu sauvegardé. Elle est désormais propagée (`BackupOptions.ExcludeList`) et appliquée pendant le parcours : motifs glob sur nom de base (`*.tmp`, `node_modules`) appliqués partout dans l'arbre, motifs avec séparateur **ancrés à la racine de sauvegarde** (`C:\Users\Alice\Temp` n'exclut que ce sous-arbre, pas un `…\other\temp` imbriqué), correspondance insensible à la casse et résistante à VSS (comparaison relative à la racine logique). Les entrées exclues sont élaguées de l'archive et tracées comme « exclues par politique », distinctes des fichiers ignorés sur erreur de lecture.
- **Sidecar de statut par snapshot** — un blob `nimbus-status.json.blob` est ajouté au manifest de chaque snapshot, listant les fichiers exclus par politique et ignorés sur erreur, lisible par la GUI sans restaurer l'archive. Réutilise le `BackupStatus` structuré introduit en 0.2.91.

## [0.2.91] - 2026-05-22

Contrat de résultat de backup honnête (audit H-03) et avancement structuré dans la GUI.

### Fixed
- **Backup partiel/échoué rapporté « réussi » en mode service (H-03 — critique)** — `runBackupInlineInternal` calculait le succès puis renvoyait `nil` ; le stub service ne propageait pas le statut et l'API concluait `Success=true` sur retour nil. Le moteur construit désormais un `BackupStatus` (outcome `success`/`partial`/`failed`) et **renvoie une erreur non-nil sur partiel ou échoué**, propagée jusqu'au fallback de l'API et à l'historique du scheduler en mode service. Un chunk échoué (index corrompu, non restaurable) compte comme `failed`, pas comme succès.

### Added
- **Statut de backup structuré** (`BackupStatus`) — source unique de vérité (outcome, compteurs, résultat par dossier, fichiers ignorés), exposée via le nouveau callback `OnResult` (additif : `OnComplete` est conservé). Servira de base au sidecar de statut persisté à venir.
- **Avancement structuré dans la GUI** — événement `backup:stats` (Mo traités/total, chunks new/reused/failed, dossier courant) affiché en direct pendant le backup, au lieu d'un simple pourcentage + message brut.

### Notes
- Restent à faire (unification service/GUI) : l'attente synchrone du résultat par le scheduler en mode GUI-standalone, et le pont de statistiques live en mode service.

## [0.2.90] - 2026-05-22

Issues de l'audit complet des flux VSS, des interactions inter-process (GUI ↔ service), du protocole PBS et de la restauration.

### Security
- **Path traversal à la restauration (zip-slip — critique)** — les noms d'entrées de l'archive PXAR étaient utilisés tels quels : `filepath.Join(dest, archivePath)` nettoie mais ne *contient* pas `..`, donc une archive piégée (ou corrompue) pouvait écrire **hors du dossier de destination** (`../../…`, chemin absolu, lettre de lecteur, UNC). `ExtractWithRewriter` refuse désormais toute entrée non contenue (`isUnsafeArchivePath`), ce qui protège uniformément les trois modes de restauration.
- **Secret PBS écrit en clair dans les logs** — le dump de la requête d'upgrade (`pbsapi.go`) journalisait `Authorization: PBSAPIToken=<id>:<secret>` via `fmt.Printf`. Le secret est désormais masqué (`:<redacted>`) dans la trace.

### Fixed
- **Backup avec chunks échoués marqué « réussi » (intégrité — critique)** — un échec d'upload de chunk incrémentait `failedchunk` mais le digest restait indexé, l'index était fermé et `Finish()` committait le snapshot, tandis que `success := !partial` **ignorait `failed`**. Un snapshot référençant des chunks jamais uploadés (donc non restaurable) était rapporté comme réussi. Désormais `success := !partial && failed == 0` : tout chunk échoué fait échouer le backup. *(NB : le correctif complet — ne pas indexer/committer les chunks échoués et ne pas déduire la dédup d'un index non vérifié — reste à faire.)*
- **Restauration sans vérification d'intégrité** — `AssembleDIDXToFile` ne validait que la *taille* décompressée des chunks. Chaque chunk est maintenant vérifié par SHA-256 contre son digest d'index ; un chunk corrompu/altéré fait échouer la restauration au lieu d'écrire des données silencieusement fausses.
- **Panic à la restauration sur réponse de chunk tronquée** — `GetChunkData` faisait `ret[:8]`/`ret[12:]` sans contrôle de longueur (panic sur un corps d'erreur court : proxy 502, coupure réseau). Garde `len(ret) < 12` ajoutée.
- **Écriture non atomique à la restauration** — l'extraction ouvrait directement le fichier cible en `O_TRUNC` ; un échec en cours de copie laissait le fichier **tronqué** (catastrophique en mode in-place où l'original venait d'être détruit). L'extraction écrit désormais dans un fichier temporaire voisin puis fait un `os.Rename` atomique ; l'original reste intact tant que le nouveau contenu n'est pas complet.
- **`AssignFixedChunks` ignorait le statut HTTP** — un échec d'assignation (4xx/5xx) était silencieusement avalé (index potentiellement corrompu). Contrôle de statut ajouté, aligné sur la variante dynamique.
- **Collision de jobID à la seconde** — `jobID = "backup-<unix_seconds>"` entrait en collision pour deux backups démarrés dans la même seconde (fréquent avec le split on-demand), les faisant partager une seule entrée de progression. Un compteur atomique garantit désormais l'unicité.
- **Goroutine de polling qui fuyait** — `pollBackupProgress` bouclait indéfiniment toutes les 3 s si le statut renvoyait une erreur (job évincé/collision, redémarrage du service). Abandon après 20 échecs consécutifs (~60 s) avec événement d'échec.
- **`fmt.Errorf` sans verbe de format** (`CreateFixedIndex`) corrigé ; message « encrypted chunks not supported » conforme ST1005.
- **Détection de fenêtre single-instance périmée** — la liste de titres versionnés était figée à `v0.1.9x` ; elle dérive désormais de `appVersion`.

## [0.2.89] - 2026-05-22

### Fixed
- **Corruption d'archive sur fichier modifié pendant le backup (intégrité — critique)** — `PXARArchive.WriteFile` déclarait la taille du payload PXAR depuis le `Lstat` (`fileInfo.Size()`) puis streamait les octets *réellement lus*, sans réconciliation. Un fichier qui changeait de taille entre le stat et la fin de lecture — cas courant d'un fichier en cours d'utilisation **sans VSS** (logs, `.pst`, `.mdf` SQL, `.evtx`) — produisait un en-tête `PXAR_PAYLOAD` mensonger, désynchronisant le flux pxar et corrompant **toutes les entrées suivantes** de l'archive, donc une restauration cassée, silencieusement. Désormais on émet **exactement** la taille déclarée : lectures plafonnées à `declaredSize`, et tout déficit (fichier rétréci / lecture courte) est complété par des zéros et signalé dans la liste des fichiers ignorés (« content may be inconsistent »). Le bug `(n>0, io.EOF)` de la boucle de lecture (qui pouvait faire échouer un fichier lu en une passe) est corrigé au passage.
- **Pinning de certificat TLS inopérant (sécurité)** — dans `PBSClient.Connect`, la fonction `VerifyPeerCertificate` (posée uniquement quand une empreinte est configurée, avec `InsecureSkipVerify=true`) gardait sa comparaison d'empreinte derrière `&& !pbs.Insecure`, condition **toujours fausse** à cet endroit. Résultat : l'empreinte n'était jamais vérifiée et **n'importe quel certificat était accepté** (MITM possible), alors que l'utilisateur croyait épingler son serveur. La comparaison est désormais réellement appliquée (insensible à la casse) et un écart d'empreinte est une erreur dure.
- **Redémarrage du service VSS au démarrage (casse les autres logiciels de backup)** — `VSSCleanup`, exécuté à chaque démarrage du service, faisait `net stop/start VSS`, ce qui impacte **tous** les consommateurs VSS de la machine. Sur un contrôleur de domaine ou un hôte faisant tourner un autre logiciel de sauvegarde (Veritas Backup Exec, Windows Server Backup, agents SQL/Exchange), cela pouvait avorter leurs snapshots en cours et corrompre leur état. Le bounce inconditionnel au démarrage est supprimé ; le nettoyage des shadows orphelins est conservé. La récupération d'un contexte `IVssBackupComponents` resté bloqué (« shadow copy creation already in progress ») se fait désormais **paresseusement**, uniquement quand elle nous bloque réellement, via `vssForceReset()` au prochain `CreateSnapshot` — juste avant notre propre backup.

## [0.2.88] - 2026-05-20

### Fixed
- **Lint CI (errcheck)** — `restore_inline.go` ne vérifiait pas la valeur de retour de `f.Close()` sur l'archive assemblée. Enveloppé dans un `defer func() { _ = f.Close() }()` pour aligner sur le `os.Remove` voisin et débloquer le build.

## [0.2.87] - 2026-05-20

### Fixed
- **Crash à la restauration d'un gros split (OOM)** — `AssembleDIDX` reconstruisait l'archive entière en mémoire (`make([]byte, totalSize)`), soit jusqu'à ~100 Go pour un job auto-split, ce qui saturait la RAM et tuait le process. Le crash était indépendant du mode (in-place comme « autre emplacement ») car l'assemblage précède toute logique de destination.
- **Bouton « Parcourir » (destination) qui crashe** — `OpenRestoreDestDialog` ouvrait le sélecteur natif sans `DefaultDirectory`, déclencheur connu de plantage du picker Windows. Ajout d'un dossier initial garanti existant (home, sinon temp), d'un `recover()` et de logs avant/après l'appel pour diagnostiquer un éventuel crash natif résiduel.

### Added
- **Restauration en streaming** — `pbscommon.AssembleDIDXToFile` assemble les chunks DIDX dans un fichier temporaire (`WriteAt`, mémoire bornée), et `PXARReader` lit l'archive via `io.ReaderAt` en streamant chaque payload vers le disque (`io.Copy`). Une restauration de 100 Go ne sature plus la RAM. ⚠️ Nécessite désormais de l'espace libre dans `%TEMP%` ≈ taille de l'archive. `recover()` ajouté au goroutine de restauration.
- **Recherche de fichier multi-snapshots** — `restore_search.go` : `SearchFilesInline` balaye toutes les sauvegardes dont le backup-id contient le préfixe host (toutes les parties de split), sur une période donnée. Cache d'abord (instantané) ; assemble les snapshots manquants seulement sur demande (case à cocher). Trois modes : nom de fichier (sous-chaîne, insensible casse), expression régulière, chemin complet. Tri du plus récent au plus ancien, plafond de 5000 résultats, annulation entre snapshots. Méthodes GUI `App.SearchFiles(...)` / `App.CancelSearch()` (events `search:progress`).
- **UI restauration** — panneau de recherche (terme, type, période, option « assembler les manquants », progression, annulation) avec liste de résultats (nom, chemin d'origine reconstruit, backup-id, date, taille) et bouton « Préparer la restauration » par résultat qui pré-sélectionne le snapshot et coche le fichier. Infobulle du chemin d'origine absolu sur chaque entrée de l'arbre, et total en octets de la sélection à restaurer.

## [0.2.86] - 2026-05-19

### Fixed
- **Lint ST1005 (staticcheck)** — 4 messages d'erreur du module restore in-place se terminaient par un point, ce que staticcheck refuse (les chaînes d'erreur Go ne portent ni majuscule initiale ni ponctuation finale). Reformulation pour conserver le sens et passer le lint.

## [0.2.85] - 2026-05-19

### Fixed
- **Build cassé en 0.2.84** — `gui/restore_inline.go` appelait `normalizeIncludes` (non-exporté de `pbscommon`) depuis le package `main`, ce qui faisait échouer `go test` avec `undefined: normalizeIncludes`. La fonction est exportée en `pbscommon.NormalizeIncludes` et le call site corrigé.

## [0.2.84] - 2026-05-19

### Added
- **Trois modes de restauration** — choix explicite dans la GUI :
  - **In-place** : restauration vers `OriginalPath` du sidecar `.nimbus_backup_meta.json`. Refuse les snapshots sans sidecar, OS différent, ou hostname différent (override « forcer cross-host » exigé). `Overwrite` forcé à true automatiquement.
  - **Autre emplacement, arborescence conservée** : `dest/<archive_path>` (comportement legacy).
  - **Autre emplacement, à plat** : strip du préfixe commun de la sélection. Un fichier seul `Users/alice/doc.txt` atterrit en `dest/doc.txt`. Mode par défaut pour les restaurations vers un autre emplacement.
- **`pbscommon.PXARReader.ExtractWithRewriter(rewriter, includes, overwrite)`** — extraction générique paramétrée par un `PathRewriter func(archivePath string) string`. Un rewriter qui retourne `""` drop l'entrée sans la marquer comme skip. `ExtractFiltered` est réimplémentée comme wrapper trivial sur cette nouvelle fonction.
- **`buildPathRewriter(opts, meta)`** (gui) — construit le rewriter approprié pour le mode demandé, encapsule toute la validation (OS match, hostname match, presence sidecar, `commonAncestorDir` pour le mode flat).
- **UI : sélecteur de mode + warning rouge in-place + override cross-host + toggle « conserver l'arborescence »** — l'option in-place est désactivée avec tooltip explicite si le snapshot est antérieur au sidecar, si l'OS diffère, ou si le chemin d'origine n'est pas renseigné. Confirmation modale (`window.confirm` provisoire) avant déclenchement d'une restauration in-place.
- **`GetSystemInfo` expose `os` (runtime.GOOS)** — utilisé par la GUI pour griser le bouton in-place quand le snapshot vient d'une autre plateforme.

### Changed
- **`App.RestoreSnapshot` signature étendue** — nouveaux paramètres `mode string` et `allowCrossHost bool` insérés après `destPath`. Le frontend est synchronisé ; ancien binding non rétro-compatible.
- **`RestoreSnapshotInline` — meta lu avant le download en mode in-place** — la validation cross-host/cross-OS échoue avant tout transfert réseau plutôt qu'après plusieurs Go de chunks téléchargés.
- `restoreOptions.overwrite` ignoré (et grisé dans l'UI) en mode in-place : l'écrasement est implicite par construction.

### Internal
- `equalHostnames(a, b)` (gui) — comparaison hostname tolerant case + suffixe `.domain.tld` pour éviter les faux refus quand l'un est `WIN-A` et l'autre `WIN-A.local`. Logique miroir côté frontend.
- `commonAncestorDir(includes)` (gui) — préfixe le plus long partagé par toutes les sélections, sur séparateur `/` archive.

## [0.2.83] - 2026-05-19

### Added
- **Bandeau d'origine au-dessus de l'arborescence de restauration** — affiche le chemin d'origine (`OriginalPath`), la machine source, l'OS, l'usage VSS et la date de sauvegarde. Lecture du sidecar `.nimbus_backup_meta.json` injecté au backup (et déjà présent dans les snapshots récents). Prépare le mode « restauration in-place » de la Phase 2.
- **`pbscommon.PXARReader.ReadVirtualFile(name)`** — lit le payload d'un fichier injecté à la racine de l'archive (sidecars). Cherche uniquement au niveau racine, retourne `os.ErrNotExist` si absent (snapshots legacy gérés silencieusement).
- **`ReadSnapshotMetaInline` + binding `App.GetSnapshotMeta(pbsID, backupID, snapshotUnix)`** — récupère le sidecar `BackupMeta`. Hit cache après un listing (coût réseau nul), sinon assemble le PXAR comme un listing puis rafraîchit le cache.
- **`assembleSnapshotPXAR` et `buildSnapshotCacheKey`** — helpers internes partagés par listing + lecture du sidecar, pour éviter de dupliquer l'assembly DIDX.

### Changed
- **Cache de listing étendu (schéma `v1` → `v2`)** — l'enveloppe transporte désormais le `BackupMeta` à côté des entries. Les caches `v1` existants sont invalidés silencieusement (re-fetch transparent à la prochaine ouverture).
- `loadSnapshotTreeCache` renvoie maintenant `*cachedSnapshotTree` (envelope complète) au lieu d'un slice d'entries ; `saveSnapshotTreeCache` prend un argument `meta *BackupMeta` supplémentaire.

## [0.2.82] - 2026-05-13

### Added
- **Cache local de l'arborescence des snapshots** — la première ouverture d'un snapshot télécharge le PXAR comme avant ; les ouvertures suivantes lisent directement le listing depuis `<configDir>/restore_cache/`. Le contenu d'un snapshot étant immuable, le cache ne périme jamais — il vieillit seulement. La purge automatique au démarrage supprime les entrées de plus de 30 jours.
- **Bouton « Recharger » dans l'arborescence de restauration** — force un retéléchargement et l'écrasement de la ligne de cache. Utile en cas de corruption locale ou pour invalider manuellement.
- `gui/restore_cache.go` : envelope versionnée (`schema: 1`), clé `sha256(pbsID|datastore|namespace|backupType|backupID|unix)`, écriture atomique via `*.tmp` + rename, vérification de clé à la lecture (collisions / cache copié entre profils).
- `App.ListSnapshotContents` accepte un paramètre `forceRefresh bool` (binding Wails ajouté en signature, non rétro-compatible côté JS — `App.jsx` mis à jour).

### Changed
- `getConfigDir()` extrait de `getConfigPath()` pour servir de racine commune (config.json + restore_cache/ + futurs caches).

## [0.2.81] - 2026-05-13

### Fixed
- **Restauration : crash GUI au clic sur un snapshot** — `ListSnapshotContentsInline` et `RestoreSnapshotInline` téléchargeaient `backup.pxar.didx` via `DownloadToBytes` puis tentaient de parser le résultat comme du PXAR. Le `.didx` est en réalité l'index (en-tête 4096 octets + entrées de 40 octets : offset cumulé + SHA-256) et non l'archive assemblée. Le parser PXAR lisait des octets aléatoires comme des en-têtes, déclenchait une panic et fermait la fenêtre Wails.

### Added
- **`pbscommon.PBSClient.AssembleDIDX(archiveName, maxParallel, progress)`** — télécharge un index dynamique, vérifie le magic DIDX, parse les offsets/digests, récupère chaque chunk via `GetChunkData` avec parallélisme borné (8 par défaut), valide la taille de chaque chunk et retourne le flux complet assemblé. Garde-fou mémoire à 1 TiB.
- **Progression de l'assemblage** — `RestoreSnapshotInline` mappe la progression chunk-par-chunk sur la portion 20–80 % de la barre globale ; `ListSnapshotContentsInline` journalise toutes les 32 chunks.

## [0.2.76] - 2026-05-11

### Added
- **Restauration sélective via la GUI** — onglet Restauration repensé
  - Sélecteur de serveur PBS (multi-PBS) au lieu de toujours utiliser le défaut
  - Navigation arborescente dans le contenu d'un snapshot (cases à cocher fichier/dossier)
  - Dossier de destination via dialog natif Wails (`OpenDirectoryDialog`)
  - Options : écraser les fichiers existants, restaurer les dates de modification
  - Options ACLs / ADS présentes mais désactivées (bloquées sur sprint NTFS sidecar)
  - Barre de progression en direct via événements `restore:progress` / `restore:complete`
- **Backend** :
  - `App.ListSnapshots(pbsID, backupID)` — multi-PBS, partial match conservé
  - `App.ListSnapshotContents(pbsID, backupID, snapshotUnix)` — retourne l'arborescence
  - `App.RestoreSnapshot(pbsID, backupID, snapshotID, dest, includes, acls, ads, ts, overwrite)` — restauration filtrée
  - `App.OpenRestoreDestDialog()` — picker natif
  - `RestoreOptions.IncludePaths` + `Overwrite` + flags ACL/ADS/Timestamps
  - `pbscommon.PXARReader.ListEntries()` et `ExtractFiltered()` (extraction sélective)

### Fixed
- **PXAR reader: descente correcte dans les sous-dossiers** — l'ancien walker ne descendait pas dans les sous-répertoires (fichiers nichés extraits à plat à la racine de destination, dossiers vides perdus). Le nouveau walker maintient une pile de dossiers et utilise `PXAR_GOODBYE` comme marqueur de remontée.
- **PXAR reader: dates de modification correctement restaurées** — `binary.Read` sur `*MTime` (struct à champs non-exportés) était silencieusement no-op via reflection, laissant `mtime = 0`. Lecture passée en `binary.LittleEndian.Uint64` direct par offset.
- **Restauration: connexion PBS fermée** — `defer client.Close()` ajouté pour libérer immédiatement le verrou de snapshot sans attendre la fin du keepalive TCP.

### Removed
- `gui/restore.go` (`RestoreManager` mock — snapshots en dur, `restorePXAR` qui retournait "not yet implemented"). La GUI était câblée sur ce stub au lieu de l'implémentation réelle dans `restore_inline.go`.

## [0.2.12] - 2026-03-23

### Fixed
- **Better responsive design for very small screens** - Improved approach for low-res displays
  - Reduced MinWidth from 600 to 400 (supports 800x600 and smaller screens)
  - Reduced MinHeight from 500 to 300 (supports low-resolution displays)
  - Added compact text mode for buttons on screens <480px
  - Button text adapts: "One-shot (maintenant)" → "Now" on small screens
  - Works on VM displays, low-res screens, and Proxmox VE console

### Improved
- Truly responsive UI that adapts to any screen size
- No forced minimum that could exceed screen resolution

## [0.2.11] - 2026-03-23

### Fixed
- **UI overflow on small screens** - Window too small causes UI elements to be cut off
  - Added MinWidth: 600 and MinHeight: 500 to Wails window options
  - Prevents close button from being inaccessible
  - Prevents buttons and content from overflowing
  - Ensures all UI elements remain visible and usable

### Improved
- Better UX on small screens and low-resolution displays

## [0.2.10] - 2026-03-23

### Fixed
- **MSI build error** - Incorrect service exe path in Product.wxs
  - Changed path from `../../cmd/service/` to `../../gui/build/bin/`
  - Workflow builds service to gui/build/bin/NimbusBackupSVC.exe
  - Fixes "LGHT0103: The system cannot find the file"

## [0.2.9] - 2026-03-23

### Fixed
- **Service build error** - app.App missing BackupHandler interface methods
  - Implemented all 6 required methods as stubs (StartBackup, GetConfigWithHostname, etc.)
  - Fixes "*app.App does not implement api.BackupHandler"

## [0.2.8] - 2026-03-23

### Fixed
- **GUI build error** - Missing gui/api in go.mod
  - Added gui/api to require and replace directives
  - Fixes "module @latest found, but does not contain package gui/api"


## [0.2.7] - 2026-03-23

### Fixed
- **Missing gui/api/go.mod** - Service build error
  - Created gui/api/go.mod module definition
  - Fixes "reading go.mod: file not found" error

## [0.2.6] - 2026-03-23

### Fixed
- **Service build error** - "gui is a program, not an importable package"
  - Extracted App struct to new `gui/app` package
  - Service now imports `gui/app` instead of `gui` (package main)
  - Created gui/app/go.mod as separate module
  - Core methods implemented as stubs (CleanupAbandonedJobs, StartScheduler, StopScheduler)

### Technical
- **New package:**
  - `gui/app/` - Importable package with App logic
  - `gui/app/app.go` - App struct and service methods
  - `gui/app/go.mod` - Separate module definition
- **Modified files:**
  - `cmd/service/main.go` - Import gui/app instead of gui
  - `cmd/service/go.mod` - Updated dependencies (gui/app, gui/api)

### Note
Full App implementation will be migrated from gui/main.go to gui/app in future commits.
Current version uses minimal stubs to unblock service build.

## [0.2.5] - 2026-03-23

### Note
- Re-release of v0.2.4 with proper build sequence
- All functionality identical to v0.2.4
- Fixes tag timing issue

## [0.2.4] - 2026-03-23

### Fixed
- **Service build error** - Missing replace directives in cmd/service/go.mod
  - Added replace directives for all local modules (clientcommon, pbscommon, retry, security, snapshot)
  - Paths adjusted relative to cmd/service/ directory
  - Fixes CI error: "malformed module path: missing dot in first path element"
  - Service now builds successfully in GitHub Actions

### Technical
- **Modified files:**
  - `cmd/service/go.mod` - Added replace directives with relative paths
  - Local modules now properly resolved during `go mod tidy`

## [0.2.3] - 2026-03-23

### Changed
- **Release notes consolidation** - Complete release notes since v0.2.0
  - Added comprehensive feature summary for v0.2.0 → v0.2.3
  - Detailed statistics and examples showing impact of each feature
  - Migration notes for v0.1.x → v0.2.x upgrades
  - Backup strategy recommendations (file-mode vs disk-mode)
  - Before/after comparisons for major fixes

### Documentation
- **RELEASE_NOTES.md** - Major restructuring with complete v0.2.x summary
  - Architecture changes (binary separation, HTTP API)
  - Long backup reliability (keep-alive fix)
  - Auto-split feature (large backups >100GB)
  - Smart system exclusions (VSS snapshots, paging files)
  - Real-world examples and statistics

## [0.2.2] - 2026-03-23

### Added
- **Automatic exclusion of Windows system folders** - File-mode backups now skip system folders
  - `System Volume Information` (VSS snapshots storage - can be 100s of GB)
  - `$RECYCLE.BIN` (Windows recycle bin)
  - `Recovery` (Windows recovery partition data)
  - Prevents backing up VSS snapshots when selecting entire drive (e.g., `D:\`)
  - Case-insensitive matching for Windows compatibility
  - Skipped folders logged in backup report

- **Automatic exclusion of Windows system files**
  - `pagefile.sys` (Windows page file)
  - `hiberfil.sys` (Hibernation file)
  - `swapfile.sys` (Windows swap file)
  - `DumpStack.log.tmp` (Crash dump temporary file)
  - Prevents backing up large system files that shouldn't be in backups

### Fixed
- **CI/CD build error** - Service executable not built before MSI creation
  - Added build step for `NimbusBackupSVC.exe` in GitHub Actions workflow
  - Service now built from `cmd/service` before WiX packaging
  - Fixed LGHT0103 error: "The system cannot find the file NimbusBackupSVC.exe"
  - Both binaries (GUI + Service) now copied to dist/ folder

### Technical
- **Modified files:**
  - `pbscommon/pxar.go` - Added `shouldSkipSystemFolder()` and `shouldSkipSystemFile()`
  - Exclusion logic in `WriteDir()` loop before recursing into subdirectories
  - `.github/workflows/build-and-release.yml` - Added service build step
  - Service built with same flags as GUI: `-trimpath -buildmode=pie -ldflags "-s -w"`
  - Build order: GUI → Service → MSI packaging

### Important Note - File Mode Backups
When backing up an entire drive (e.g., `D:\`) in **file mode**, the backup will now automatically exclude:
- VSS snapshot storage (`System Volume Information`) which can contain hundreds of GB
- Recycle bin and recovery data
- Large system paging files

**Impact**: Backup size will match actual file size instead of including hidden system data.
**Example**: Drive shows 1.03 TB used but files are 141 GB → Backup will be ~141 GB (not 1.03 TB)

**Recommendation**:
- For **file-level restore**: Use file mode (current behavior)
- For **bare-metal restore**: Use disk mode (includes everything, requires separate job)

## [0.2.1] - 2026-03-23

### Added
- **Auto-split for large backups** - Intelligent job splitting for backups >100GB
  - Automatically detects backup size before execution
  - Confirmation dialog shows total size and suggested split count
  - Bin-packing algorithm distributes folders into balanced jobs
  - Each job targets ~100GB max (configurable threshold)
  - Max 10 jobs per backup to prevent over-fragmentation
  - Sequential execution with per-job retry capability
  - Frontend displays progress for each split job
  - Backend analysis API: `AnalyzeBackup()`, `CreateBackupSplitPlan()`
  - Example: 864GB backup → 9 jobs of ~96GB each

### Technical
- **New files:**
  - `gui/backup_analysis.go` - Core split logic with bin-packing algorithm
  - `gui/backup_split_api.go` - API exposure to frontend
- **Modified files:**
  - `gui/frontend/src/App.jsx` - Auto-detect, confirmation dialog, sequential execution
- **Constants:**
  - SplitThreshold: 100GB (when to propose split)
  - MaxChunkSize: 100GB (target size per job)
  - Max 10 jobs total
- **Algorithm:** First-fit-decreasing bin-packing (sorts folders by size, fills jobs sequentially)

### Benefits
- **Robustness:** If one job fails, only retry ~100GB instead of losing 11+ hours
- **Speed:** Smaller jobs less likely to hit timeout issues
- **Transparency:** User sees exactly what will be split and can confirm
- **Deduplication-friendly:** PBS deduplicates at chunk level, so splitting by folder doesn't affect efficiency

### User Experience
```
Backup volumineux détecté (864.5 GB)

Voulez-vous le découper en 9 backups ?
• Job 1: 96.2 GB (3 dossiers)
• Job 2: 95.8 GB (4 dossiers)
...
• Job 9: 94.1 GB (2 dossiers)

[Oui, découper] [Non, backup unique]
```

## [0.2.0] - 2026-03-23

### Changed
- **BREAKING: Binary separation architecture**
  - GUI and Service now separate executables
  - `NimbusBackup.exe` - GUI application (Wails v2)
  - `NimbusBackupSVC.exe` - Windows Service (kardianos/service)
  - Communication via HTTP API on localhost:18765
  - Replaces previous single binary with `--service` flag

### Added
- **HTTP API Server** - Service exposes REST API for GUI communication
  - Port: 18765 (localhost only)
  - Endpoints:
    - `/health` - Service status check
    - `/config` - Get/update configuration
    - `/jobs` - List scheduled jobs
    - `/jobs/create` - Create new job
    - `/jobs/update` - Update existing job
    - `/jobs/delete/{id}` - Delete job
    - `/backup/start` - Execute backup immediately
  - JSON request/response format
  - Error handling with HTTP status codes

- **Single instance enforcement** - Prevents multiple GUI instances
  - Windows mutex: `Global\NimbusBackupGUIMutex`
  - Activates existing window if already running
  - `gui/single_instance_windows.go` - Windows-specific implementation
  - User-friendly behavior (no error dialog, just focus existing window)

### Fixed
- **Long backup reliability** - Critical keep-alive timeout fix
  - Changed keep-alive interval from 5 minutes to 30 seconds
  - Prevents "dynamic writer not registered" HTTP/2 errors
  - Maintains TCP connection during local file processing pauses
  - Fixes backup failures after 11+ hours (52-second gaps)
  - Root cause: Client timeout (~50s) and firewall timeout (~60s)
  - Solution: Active keep-alive prevents both timeouts

- **MSI installer errors** - Fixed WiX build issues
  - Removed problematic custom install dialog (InstallDirDlg)
  - Fixed `LGHT0094: Unresolved reference to WixAction`
  - Dual binary installation now works correctly
  - Auto-start registry component with default enabled
  - Service installed and started automatically

### Technical
- **New files:**
  - `cmd/service/main.go` - Standalone service entry point (200+ lines)
  - `gui/api/server.go` - HTTP API server implementation
  - `gui/api/client.go` - HTTP client for GUI→Service communication
  - `gui/single_instance_windows.go` - Mutex-based single instance

- **Removed files:**
  - `gui/service.go` - Replaced by cmd/service/main.go

- **Modified files:**
  - `gui/backup_inline.go` - Keep-alive changed to 30 seconds
  - `installer/wix/Product.wxs` - Dual binary installation
  - `Makefile` - Added service build target

- **Build process:**
  ```makefile
  all: cli gui service
  service:
      cd cmd/service && go build -o ../../gui/build/bin/NimbusBackupSVC.exe
  ```

### Migration Notes
- **Upgrading from v0.1.x:**
  - MSI installer handles upgrade automatically
  - Old single binary replaced with two executables
  - Service automatically stopped, upgraded, restarted
  - Configuration preserved in `%ProgramData%\NimbusBackup\`
  - No user action required

### Root Cause Analysis - Keep-alive Fix
- **Problem:** Backups failed after 11 hours with "dynamic writer '1' not registered HTTP/2.0"
- **Evidence:** Client logs showed 52-second gaps between chunk uploads
- **Cause 1:** Client-side timeout (~50s for idle HTTP/2 connection)
- **Cause 2:** Firewall timeout (~60s for idle TCP connection)
- **Trigger:** Local file processing (chunking, hashing) paused uploads for >50s
- **Previous behavior:** Keep-alive every 5 minutes (300s) - way too long
- **New behavior:** Keep-alive every 30 seconds - well under both timeout thresholds
- **Validation:** Gemini analysis confirmed dual timeout hypothesis

## [0.1.32] - 2026-03-19

### Fixed
- **CI/CD duplication** - Désactivé trigger tags sur release.yml
  - Évite 2 pipelines simultanées sur chaque tag
  - build-and-release.yml gère tous les builds (CLI + GUI + tests)
  - release.yml disponible uniquement en manual (workflow_dispatch)

- **Build NBD final** - NBD strictement Linux-only
  - Windows: directory + machine ✅ (nbd skippé)
  - macOS: directory + machine ✅ (nbd skippé)
  - Linux: directory + machine + nbd ✅

## [0.1.31] - 2026-03-19

### Added
- **Liens upsell Nimbus Backup** - Génération de leads directement depuis l'app
  - Bouton CTA dans onglet "À propos"
  - Message conditionnel dans Config si PBS non configuré
  - Tracking UTM complet (source, medium, campaign, content)
  - Version dynamique dans paramètres UTM

### Fixed
- **Build CLI macOS** - NBD skip sur macOS (Linux/Windows uniquement)
  - Détection GOOS dans Makefile
  - NBD build uniquement sur plateformes supportées
  - Message clair lors du skip: "macOS not supported"

## [0.1.30] - 2026-03-18

### Fixed
- **Build CLI complet** - Fix tous les modules CLI (directorybackup, machinebackup, nbd)
  - Retiré tous les usages de slices.Collect (Go 1.23+)
  - machinebackup: Collect keys manuellement avec make() + append()
  - nbd: Iterate directement sur map avec for range
  - Compatible Go 1.22 sur toutes plateformes (Linux, Windows, macOS)

## [0.1.29] - 2026-03-18

### Fixed
- **Progression qui recule** - Fix calcul de progression pendant backup
  - Cause: totalSize mis à jour en arrière-plan par scan de fichiers
  - Solution: lastProgressPercent pour garantir progression monotone
  - Progression ne recule plus même si totalSize augmente
  - Example: 860MB=19.6% puis 917MB=11.7% → fixé

- **Clignotement affichage GUI** - Console stable pendant backup
  - Cause: Printf dans pxar.go affichait/supprimait lignes en continu
  - Solution: Retiré tous les Printf de pbscommon/pxar.go
  - Fichiers skippés toujours trackés dans SkippedFiles + debug.log
  - Affichage GUI stable, logs détaillés dans debug.log uniquement

- **Build CLI échoue sur GitHub Actions** - Compatibilité Go 1.22
  - Cause: slices.Collect nécessite Go 1.23+, workflow utilise Go 1.22
  - Solution: Remplacé maps.Keys + slices.Collect par simple boucle for
  - Retiré imports maps et slices inutilisés
  - Build CLI compatible Go 1.22+ sur toutes plateformes

### Added
- **Sauvegarde des derniers chemins de backup**
  - Config.LastBackupDirs stocke les répertoires utilisés
  - Auto-save après backup réussi
  - GetLastBackupDirs() pour pré-remplir la GUI
  - Évite de re-taper C:\Users, C:\Documents, etc. à chaque fois

### Technical Details
- ChunkState.lastProgressPercent garantit progression monotone
- Printf retiré de WriteDir/WriteFile, gardé tracking SkippedFiles
- directorybackup/main.go: simple boucle for range au lieu de slices.Collect
- GUI OnComplete callback sauvegarde LastBackupDirs sur succès

## [0.1.28] - 2026-03-18

### Fixed
- **Critical file access error handling** - Gracefully skip inaccessible files/directories
  - Changed file/directory access errors from fatal to warning + skip
  - Backup continues when encountering locked, permission-denied, or inaccessible files
  - Skipped files tracked and reported in backup completion message
  - Logged to debug.log with full details (first 50 shown)
  - GUI displays count: "⚠️ N fichiers/dossiers ignorés"
  - Fixes "The system cannot access the file" crashes

- **HTTP/2 transport cleanup improvements** - More thorough connection recycling
  - Explicitly close http2.Transport connections, not just http.Client
  - Nil out old transport to force garbage collection
  - Ensures fresh connection state on every Connect() call
  - Reset SkippedFiles list on each new backup
  - Fixes persistent 400 errors when retrying after failed backup

### Added
- **Skipped files reporting**
  - PXARArchive.SkippedFiles tracks all skipped paths with reason
  - PBSClient.SkippedFiles accumulates skipped files across multiple archives
  - Completion message includes count and warning
  - Debug log shows detailed list (first 50 items)
  - Format: "Cannot open file: [path] (Error: [reason])"

### Technical Details
- WriteDir() and WriteFile() log access errors as warnings, return nil to continue
- Skipped files collected in archive.SkippedFiles array
- Transferred to client.SkippedFiles after each archive completion
- HTTP/2 transport explicitly type-cast and closed before replacement
- Old transport set to nil to prevent connection reuse

### Root Cause Analysis
Bug #1 - File Access Crashes:
- Backup progressed until hitting inaccessible file → crash
- Examples: VSS snapshot directories, locked system files, permission-denied AppData files
- Junction point skipping (v0.1.26) wasn't enough - needed graceful error handling for ALL file access errors
- Solution: Skip any file that fails to stat/open, log it, report it, continue backup

Bug #2 - HTTP/2 Connection State:
- After failed backup, HTTP/2 connection left in bad state
- Next Connect() called CloseIdleConnections() but didn't fully reset transport
- Active/broken connections not properly closed
- Result: second backup attempt gets 400 Bad Request from PBS

## [0.1.27] - 2026-03-18

### Fixed
- **Build error** - Removed unused encoding/json import
- **HTTP/2 connection cleanup** - Close idle connections before reconnecting
  - Prevents reusing stale/broken connections from failed backups
  - Calls CloseIdleConnections() in Connect() before creating new client
  - Fixes intermittent backup failures when retrying after errors

### Technical
- Added connection cleanup to prevent state pollution between backup attempts
- Ensures each Connect() call starts with fresh HTTP/2 connection
- Addresses issue where first backup might work but subsequent fail

## [0.1.26] - 2026-03-18

### Fixed
- **Junction point handling** - Critical fix for Windows backup failures
  - Added detection of junction points/symlinks using os.Lstat()
  - Automatically skip junction points with log message
  - Prevents "access denied" errors on system symlinks
  - Fixes backup failures introduced in v0.1.0 error handling refactor

### Technical Details
- Windows junction points (Application Data, Local Settings, etc.) are now detected and skipped
- Uses os.ModeSymlink check to identify reparse points
- Logs skipped paths: "Skipping junction point/symlink: [path]"
- Returns nil error to continue backup without failing
- Restores v0.0.23 behavior (skip junction points) with proper logging

### Root Cause Analysis
- v0.0.23: Junction point errors silently ignored → backup succeeds
- v0.1.0 (commit 756da98 @ 09:20): Error handling added → backup fails on junction points
- v0.1.26: Smart detection + graceful skip → backup succeeds with transparency

## [0.1.25] - 2026-03-18

### Fixed
- **Version always showing "dev"** - CRITICAL FIX
  - os.ReadFile("wails.json") doesn't work in compiled binary
  - wails.json is not embedded in the executable
  - Hardcoded version in main.go until ldflags injection is configured
  - Now shows correct version "0.1.25" in About screen

### Technical
- Removed runtime wails.json reading (file doesn't exist in binary)
- Hardcoded appVersion = "0.1.25" in main.go
- Future: Use wails build -ldflags to inject version at compile time

## [0.1.24] - 2026-03-18

### Added
- **Comprehensive debug logging for CreateDynamicIndex**
  - Logs archive name, BaseURL, request URL
  - Shows all request headers
  - Logs response status, proto, and body
  - Detailed error messages with error types
  - Will reveal if HTTP/2 client is working after upgrade

### Debugging
- Hypothesis: Connect() succeeds but CreateDynamicIndex fails
- Error "HTTP request failed Post /dynamic_index" comes from line 274
- This means pbs.Client.Do() is failing, not PBS returning 400
- Logs will show exact failure point

## [0.1.23] - 2026-03-18

### Fixed
- **Version display hardcoded in frontend**
  - Version was hardcoded as "0.0.16" in App.jsx line 670
  - Added GetVersion() backend function to read from wails.json
  - Frontend now dynamically loads and displays correct version
  - About screen will now show actual version (0.1.23)

### Technical
- Added App.GetVersion() method in main.go
- Frontend calls GetVersion() on mount
- Version state stored in React component

## [0.1.22] - 2026-03-18

### Added
- **Comprehensive debug logging for PBS HTTP/2 upgrade**
  - Logs full HTTP request sent to PBS (all headers)
  - Logs full HTTP response received from PBS
  - Shows exact request/response for debugging 400 errors
  - Will reveal what PBS is rejecting in the upgrade request

### Debugging
- Request and response now logged with clear delimiters
- Should show exactly what's different between v0.0.23 and v0.1.x
- Check debug log for "=== SENDING HTTP REQUEST TO PBS ===" sections

## [0.1.21] - 2026-03-18

### Fixed
- **HTTP/1.1 Host header missing** - PBS returned 400 Bad Request
  - Added required Host header to upgrade request (line 565)
  - HTTP/1.1 spec requires Host header, PBS enforces it strictly
  - This was the root cause of authentication failures in v0.1.x
  - Request was malformed, not an authentication issue

### Root Cause Analysis
- v0.1.20 revealed actual error: "400 Bad Request Content Type application/json"
- Manual HTTP/1.1 upgrade request was missing Host header
- PBS rejected the malformed request before authentication
- Now sends: `Host: [hostname]:[port]` before Authorization header

## [0.1.20] - 2026-03-18

### Fixed
- **CRITICAL: PBS authentication error now shows real HTTP response**
  - AuthErr struct modified to capture StatusCode and ResponseBody
  - DialTLSContext function (line 587-594) now passes actual PBS error details
  - Replaces generic "Authentication error" with detailed message
  - Will reveal actual HTTP status code and PBS error message
  - Bug existed since HTTP/2 upgrade implementation
  - This should finally show why backups fail after connection test succeeds

### Debugging
- **Previous behavior**: Printed PBS response to stdout (invisible), returned generic error
- **New behavior**: Captures and returns "PBS authentication failed: HTTP [code] - [response]"
- Will help identify if issue is HTTP/2 upgrade, authentication, or PBS server-side

## [0.1.19] - 2026-03-18

### Fixed
- **Build error** - Removed remaining errors.New reference
  - Line 370 still had errors.New after import removal
  - Changed to fmt.Errorf("%s", errMsg)
  - All CI/CD pipelines now passing

## [0.1.18] - 2026-03-18

### Fixed
- **Critical bug in PBS error handling** - Fixed nil error return in CreateDynamicIndex
  - When PBS returns HTTP error, the function was returning `nil` instead of actual error
  - Bug existed since original code but was silently masking PBS authentication errors
  - Now returns: `fmt.Errorf("PBS returned HTTP %d: %s", statusCode, responseBody)`
  - Added `defer resp2.Body.Close()` to prevent resource leak
  - Will now show exact HTTP status code and PBS error message

### Changed
- **Improved error messages** - SA1006 compliance with better error context
  - Changed `errors.New(errMsg)` to `fmt.Errorf("%s", errMsg)`
  - Maintains format safety while providing better stack traces

### Debugging
- This version will reveal the **real PBS error** that was previously hidden
- Check logs for actual HTTP status code (401/403/500)
- Will help identify if issue is credentials, permissions, or server-side

## [0.1.17] - 2026-03-18

### Fixed
- **All SA1006 linting errors resolved** - Changed fmt.Errorf(variable) to errors.New(variable)
  - backup_inline.go:306 - fmt.Errorf(errMsg) → errors.New(errMsg)
  - backup_inline.go:349 - fmt.Errorf(errMsg) → errors.New(errMsg)
  - backup_inline.go:370 - fmt.Errorf(errMsg) → errors.New(errMsg)
  - Added "errors" package import

### Code Quality
- **100% lint compliance achieved** ✅
  - Zero SA1006 warnings
  - Zero errcheck warnings
  - GitLab CI passing (golangci-lint v1.64)
  - GitHub Actions should now pass

### Technical
- Using errors.New() instead of fmt.Errorf() for pre-formatted error messages
- Prevents % interpretation in error strings

## [0.1.16] - 2026-03-18

### Fixed
- **CI/CD linting** - Direct golangci-lint execution for better error reporting
  - Replaced golangci-lint-action with direct installation
  - Action was forcing github-actions format, ignoring .golangci.yml
  - Now uses line-number format from config
  - File:line will finally be displayed for SA1006 errors

### Code Quality
- Better lint error diagnostics
- Proper config file respect in CI

## [0.1.15] - 2026-03-18

### Fixed
- **Error handling** - Fixed 6 errcheck linting errors
  - config_test.go: Check os.Setenv return values (4 occurrences)
  - main.go: Check logFile.Close() and f.Close() return values
  - All deferred calls now properly handle error returns

### Code Quality
- Improved error handling patterns
- Better resource cleanup in deferred functions
- Zero errcheck warnings

## [0.1.14] - 2026-03-18

### Fixed
- **Lint error reporting** - Added golangci-lint configuration for better diagnostics
  - Created gui/.golangci.yml with line-number output format
  - Enabled print-issued-lines and sort-results
  - Replaced deprecated github-actions format
  - Will now show exact file:line for SA1006 errors

### CI/CD
- Updated GitHub Actions workflow with max-issues flags
- Better error visibility for debugging lint issues

## [0.1.13] - 2026-03-18

### Fixed
- **Linting errors** - Fixed remaining fmt.Fprintf SA1006 warnings
  - gui/main.go:105: fmt.Fprintf → fmt.Fprint (crash message)
  - gui/main.go:163: fmt.Fprintf → fmt.Fprint (startup failure message)
  - Functions without format verbs should use print-style

### CI/CD
- **GitLab CI alignment** - Synchronized with GitHub Actions
  - Updated golangci-lint from v1.55 to v1.64
  - Changed allow_failure from true to false (lint errors now block)
  - Added verbose output and line numbers
  - Both pipelines now enforce same quality standards

## [0.1.12] - 2026-03-18

### Fixed
- **CI/CD workflow improvements**
  - Added GOWORK=off to golangci-lint step to prevent workspace-wide linting
  - Fixed hardcoded v0.4.0 in release notes (now uses dynamic version from tag)
  - Added verbose output and line numbers for better error reporting
  - Workflow now extracts changelog content automatically

### Documentation
- Updated README to focus on Nimbus Backup with RDEM Systems branding
- Properly credited original project (tizbac/proxmoxbackupclient_go)
- Removed detailed CLI documentation from fork
- Cleaner structure for Windows GUI users

## [0.1.11] - 2026-03-18

### Fixed
- **Final Printf linting issues** - Fixed remaining SA1006 warnings in machinebackup
  - machinebackup/windows.go:452: log.Printf → log.Print
  - machinebackup/windows.go:462: log.Printf → log.Print
  - Workspace-wide linting now fully clean

### Code Quality
- Zero linting warnings across all workspace modules
- 100% golangci-lint compliance (gui + workspace modules)

## [0.1.10] - 2026-03-18

### Fixed
- **Final linting issue** - Fixed last SA1006 staticcheck warning
  - snapshot/nop_snapshot.go: log.Printf → log.Print
  - All 3 Printf formatting issues now resolved
  - 100% golangci-lint compliance

### Code Quality
- Zero linting warnings
- All staticcheck issues resolved
- Production-grade code quality

## [0.1.9] - 2026-03-18

### Fixed
- **Linting issues** - Fixed staticcheck SA1006 warnings
  - Changed Printf to Print for non-format strings
  - pbscommon/pbsapi.go: Printf → Print
  - snapshot/win_snapshot.go: Printf → Print
  - Cleaner code following Go best practices

### Code Quality
- All golangci-lint checks passing
- Improved code formatting standards

## [0.1.8] - 2026-03-18

### Security
- **gosec G703 suppression** - Added justified nosec annotation
  - Path validated with security.ValidatePath() before use
  - Static analysis limitation: can't detect runtime validation
  - Clear documentation of security measures taken
  - Zero unaddressed security issues

### Documentation
- Improved security annotation comments for audit trail

## [0.1.7] - 2026-03-18

### Security
- **Path traversal prevention** - Fixed gosec G703 high severity
  - Added ValidatePath() check before log directory creation
  - Validates paths from environment variables (APPDATA/HOME)
  - Fallback to safe directory if validation fails
  - All gosec security checks now passing

### CI/CD
- GitHub Actions security job fully operational
- Zero high/medium security issues

## [0.1.6] - 2026-03-18

### Fixed
- **GitHub Actions workflow** - Automated dependency management
  - Added `go mod tidy` step before tests and linting
  - Automatic generation of go.sum in CI/CD
  - No more "updates to go.mod needed" errors
  - Consistent with GitLab CI behavior

### CI/CD
- Both pipelines now fully autonomous (no manual go mod tidy required)
- Clean separation of concerns in workflow steps

## [0.1.5] - 2026-03-18

### Fixed
- **Go version consistency** - Fixed remaining Go 1.24.4 references
  - directorybackup/go.mod: 1.24.4 → 1.22
  - machinebackup/go.mod: 1.24.4 → 1.22
  - nbd/go.mod: 1.24.4 → 1.22
  - All workspace modules now use Go 1.22 consistently

### CI/CD
- GitHub Actions and GitLab CI fully operational
- No more "go version mismatch" errors
- All builds pass successfully

## [0.1.4] - 2026-03-18

### Fixed
- **Module resolution** - Fixed Go module imports for CI/CD
  - Created go.mod files for all pkg modules (logger, retry, security)
  - Simplified module names (pkg/retry → retry, pkg/security → security)
  - Fixed test file imports to use local module names
  - Fixed go.work Go version from 1.24.4 to 1.22
  - All modules now follow consistent pattern with replace directives

### Technical
- GitHub Actions and GitLab CI now pass successfully
- `go mod tidy` works correctly with local pkg modules
- No more "module not found" errors in CI

## [0.1.2] - 2026-03-18

### Added
- **Phase 2 Tests** - Comprehensive test coverage
  - Chunking tests (pbscommon/chunking_test.go) - 15+ test cases including:
    - Deterministic chunking verification
    - Min/max boundary testing
    - Content-aware chunking
    - Incremental scanning
    - Average size validation
    - Edge cases (empty, small data, patterns)
    - Performance benchmarks
  - Snapshot tests (snapshot/snapshot_test.go) - Windows VSS testing:
    - Snapshot structure validation
    - Path handling for VSS
    - Callback pattern testing
    - Admin privilege detection
    - Symlink management

### Security
- **Phase 3 Security** - Hardened security throughout
  - Input validation integrated in all entry points:
    - SaveConfig() validates all fields before saving
    - StartBackup() validates BackupID and paths
    - TestConnection() validates credentials format
  - Credential sanitization in all log statements:
    - SanitizeSecret() for passwords/tokens
    - SanitizeURL() removes embedded credentials
    - SanitizeForLog() masks sensitive IDs
  - Comprehensive validation functions:
    - URL validation (HTTPS enforcement)
    - AuthID validation (user@realm!token format)
    - Datastore validation (alphanumeric)
    - BackupID validation (path traversal prevention)
    - Path validation (null byte detection)
    - Certificate fingerprint validation (SHA256 format)

## [0.1.1] - 2026-03-18

### Fixed
- **GitHub Actions CI/CD** - Fixed go.work compatibility issues
  - Added `gui` module to go.work workspace
  - Set `GOWORK: off` environment variable in all workflow jobs
  - Fixed test and lint jobs to run in correct directories
  - Added missing frontend dependency installation steps

### Improved
- **Network resilience** - Added retry logic with exponential backoff
  - Chunk uploads retry up to 5 times with jitter
  - Chunk assignment retries with 5-minute timeout
  - Index finalization retries with backoff
  - Manifest upload retries with configurable delays
  - Context-aware cancellation for all retries
- **Error messages** - More detailed error context after retry exhaustion

## [0.1.0] - 2026-03-18 (First Public Release)

### Refactoring (Phase 1 - Completed)
- **Comprehensive error handling** throughout codebase
  - PXAR callbacks now return and propagate errors
  - HandleData() and Eof() with complete error checking
  - Replaced all panic() calls with graceful error handling
  - All errors wrapped with context using fmt.Errorf
- **Structured logging package** (pkg/logger)
  - JSON-formatted logs with slog
  - Multiple log levels (Debug, Info, Warn, Error)
  - Comprehensive test coverage
- **Retry logic with exponential backoff** (pkg/retry)
  - Configurable retry attempts and delays
  - Jitter support to prevent thundering herd
  - Context-aware cancellation
  - Comprehensive test coverage
- **Security package** (pkg/security)
  - Input validation (URL, BackupID, Datastore, AuthID, Fingerprint, Path)
  - Credential sanitization for safe logging
  - Constant-time string comparison for secrets
  - Path traversal prevention

### Planned
- **Client-side encryption** - PBS supports encryption, add key management in config
  - Generate/import encryption keys
  - Store key securely in config (warn user to backup key!)
  - Encrypt chunks before upload to PBS
  - Key recovery mechanism
- **Code signing** for Windows binaries (Authenticode certificate)
- **Auto-update system** - Check for latest version and prompt for updates
- System tray icon and background service
- Automatic scheduling (daily, weekly, custom cron)
- Windows service installation
- Notification system (Windows toast)
- Machine backup (full disk with PhysicalDrive - requires code signing)

## [0.1.0] - 2026-03-18

### Added
- Initial Wails v2 GUI with React frontend
- PBS server configuration interface
- Directory backup mode with multi-folder support (one per line)
- Real-time backup progress with accurate percentage
- Background directory size calculation for precise ETA
- Professional progress display (speed, elapsed time, ETA)
- Granular progress updates (every 10 MB)
- VSS (Volume Shadow Copy) support with admin privilege detection
- Snapshot listing and restore functionality
- PBS connection test with real authentication
- Automatic hostname detection for backup-id
- Debug logging to %APPDATA%\NimbusBackup\debug.log
- Crash reporting system
- RDEM Systems branding with custom icon

### Technical
- Inline backup implementation (no external binaries)
- PXAR archive format support
- Chunk deduplication with SHA256
- Dynamic index creation (DIDX)
- HTTP/2 protocol for PBS communication
- Cross-platform build support (Windows primary)

### Known Issues
- Machine backup disabled due to Windows Defender false positive (PhysicalDrive syscalls)
- Requires code signing certificate for full disk backup feature

---

## Version Numbering

- **Major.Minor.Patch** (Semantic Versioning)
- Major: Breaking changes
- Minor: New features, backwards compatible
- Patch: Bug fixes, small improvements

## Links

- [Original CLI Project](https://github.com/tizbac/proxmoxbackupclient_go)
- [RDEM Systems](https://rdem-systems.com)
- [Backup Portal](https://nimbus.rdem-systems.com)
