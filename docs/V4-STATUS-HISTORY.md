# v4 Status — history (archived 2026-12-07; the current status is `docs/V4-STATUS.md`)

## HANDOFF (2026-10-20): P1 built, the local API is a named pipe

**Read first:** `docs/V4-CONSOLE.md`, then `docs/V4-LOCAL-API.md`, and in it
section 10's "P1 as built". Both are specifications with every decision
recorded. They went up together in PR #29 (spec only).

**Where the build stands (2026-10-20):** C1 (#30), C2 (#31) and C3 (#33) are
merged. **P1 is built** on `feat/local-api-p1` (PR into `v4_dev`): the named
pipe, the caller identity per connection, the console's check that the
server is the SYSTEM service, the token file and port 18765 deleted, the
WebView2 runtime installed by the service and the console built with
`-webview2 error`. Console 11,463,680 to 9,932,800 bytes stripped; budget
10,350,000. Its Windows tests run only in CI (Windows Smoke, S8 step):
nothing in a Linux sandbox can run a named pipe, so **read that step's
annotations before calling P1 done.**

What P1 settled that changes the next phases (details in V4-LOCAL-API §10):

- **P3 needs CJ's decision first:** the console opens the pipe at
  identification level (§3), which cannot be impersonated for §5.2's writes.
  Recommendation recorded there: AccessCheck on the opened destination, write
  as SYSTEM, owner set to the caller.
- The console's server check is the pipe's owner (SYSTEM) plus the SCM's
  process id for the `NimbusBackup` service, not the executable path §3 names
  (the install folder is choosable; a standard user cannot open a SYSTEM
  process).
- `GET /caller` is a new route (user requirement); P2's table must list it.
- `wails.json`'s `webview2` and `windows.manifest` keys were never read by the
  Wails CLI. The WebView2 strategy is Build GUI's `-webview2` flag, pinned by
  `console/deps_test.go`. The console has always run `asInvoker`; P4 should
  delete the inert `requireAdministrator`.
- `gui/api` now depends on `x/sys` and is linted in CI (its windows view).
- The restore destination check (NB-3013) is still the service's; P3's scoped
  restore replaces it.

**Still to ask CJ:** the shipped console size from Build GUI's step summary
(C3's and now P1's), to tighten the budget to it.

**Not done, raised in #33 (CJ's call):** the service's windows view has never
been linted by CI (33 pre-existing findings in windows-only engine files);
`build_gui.sh`, `build_gui.bat`, `Dockerfile.gui`, `build_gui_windows_docker.sh`
are fyne-era and dead; the `libgl1-mesa-dev xorg-dev` installs look vestigial;
some `gui/` tests write into the real `~/.proxmox-backup-guardian`.

**Next: V4-LOCAL-API P2** (the route table: settings and job writes require an
elevated administrator). **P5 is unblocked** and can go in either order.

**Why they exist.** CJ: the GUI should contain nothing except what talks to
the service. Measured at `835da16`: the GUI build still compiles 70 files
(13,302 lines) shared with the service, including both engines, the key vault
and the DEK unwrap; Wails binds all 83 exported `App` methods, 31 of which the
front end never calls (`StartControlPlane`, `ApplyProvisioningProfile`, ...);
seven write bindings still write `config.json` themselves when the service is
down. CI's two "no engine" checks are denylists and never saw it.

**Decided by CJ (2026-10-17), already written into the specs:**

- The console becomes its own `console/` module; every binding is one call to
  the service; the `service` build tag goes away.
- A named pipe with Windows caller identity replaces the loopback port and the
  shared token file. The service never trusts what a caller says about itself.
- A non-elevated Browse shows only the files the caller's account could read
  (stored descriptors, `AccessCheck`) and restores only into the caller's own
  profile, written while impersonating them.
- Elevation is an elevated Browse window, opened only by an **Elevate
  permissions** button near the top of the tab; the button is shown whenever
  the window is not elevated (Administrators run unelevated by default, so
  group membership alone must not hide it). No UAC prompt on entering the tab.
  Leaving the tab closes the elevated window. Setup and Jobs use the same
  pattern.
- The folder picker moves into the service, listing as the caller.
- The service installs WebView2 when missing; the console is built with
  `wv2runtime.error`. `cleanup_legacy.go` is deleted.

**Build order** (one PR each into `v4_dev`, spec, then tests, then code):

| # | What | Depends on |
|---|---|---|
| C1 (merged, #30) | Service routes the console still lacks (`/pbs/servers`, `/pbs/test`, `/pbs/discover`, `/disks`, `/exchange`, two `/status` fields, restore op `space`), and a persisted run registry replacing `job_history.json` | none |
| C2 (merged, #31) | Every binding becomes one API call; local fallbacks deleted; 31 unused bindings unbound | C1 |
| C3 (merged, #33) | `console/` module; `frontend/` moves; `service` tag removed; module allowlist, no-local-IO test and size budget replace the engine checks (the binding allowlist landed in C2) | C2 |
| P1 (built, `feat/local-api-p1`) | Named pipe, caller identity, server verification; token file and port deleted; WebView2 install moves to the service | C3 |
| P2 | Route table: settings and job writes require an elevated admin | P1 |
| P3 | Access-filtered browse, scoped restore, picker in the service | P2 |
| P4 | Elevate button and elevated windows (Browse, Setup, Jobs) | P3 |
| P5 | DEK file gets the narrow ACL (machine-scope DPAPI's stated reason is gone) | C2 |

Size, measured: console 13.27 MB before C1, 11.46 MB after C3, 9.93 MB after
P1 (the prototypes had predicted 11.0 and 9.3; the real console carries more
binding code).

**Shipped builds still carry finding F1** (any logged-on user, RDP included,
can drive the SYSTEM service, including restoring a backed-up file to any path
on a standalone install). Read from the code, not reproduced. P1 gives the
service the caller's identity; P2 and P3 are what decide from it. Until P3,
org `file_restore` policy is the only gate on managed machines.

**Already done this session:** PR #28 (LZX cabinet, WOFF2-only fonts) merged
and shipped as `v1.01.00-dev.244`: MSI 8,437,760 bytes against 10,461,184 for
dev.231. CI fails if the cabinet is not LZX or a non-WOFF2 font reaches `dist`.

**Sandbox facts that saved hours (2026-10-17):**

- `proxy.golang.org` answers, but some module zips redirect to
  `storage.googleapis.com`, which is blocked. `GONOPROXY='github.com/*,www.velocidex.com/*'`
  fetches those over git; with `GOSUMDB=off` (the checksum DB is blocked) the
  repo's `go.sum` still verifies. No mirror loop needed any more.
- Go 1.27.4 (the CI pin) builds from source in a few minutes: clone
  `golang/go` at the tag, `GOROOT_BOOTSTRAP=/usr/local/go ./make.bash`.
- `GOOS=windows CGO_ENABLED=0 go build -trimpath -tags desktop,wv2runtime.download,production`
  in `console/` (in `gui/` before C3) reproduces the shipped console within
  1.5% of its size. An unstripped
  build plus `go tool nm -size` attributes size by package;
  `-ldflags=-dumpdep` gives dependency edges, but it does not record edges kept
  alive by reflection, so confirm reachability in the symbol table.
- Release asset blobs and job logs are not reachable; the releases API lists
  sizes, and `gh api -H 'Accept: application/octet-stream' .../releases/assets/<id>`
  downloads a release asset. Actions artifacts are not downloadable.

The `gui/go.sum` item that headed this file until 2026-10-17 is closed: the
file exists, and CI fails on an untidy `go.mod` (`go mod tidy -diff`) instead
of tidying before builds.

---

**Last updated:** 2026-10-20 (handoff above). Branch: `v4_dev`.

The v4 program spans two repositories and its documentation lives in
**NimbusControl**, because most of it describes a server/client contract that
only makes sense read as one thing:

| Document | What it is |
|---|---|
| `NimbusControl/docs/V4-BRINGUP.md` | **Start here if you have real hardware.** Standing v4 up on a live server + Windows agent, in order, and what will bite |
| `NimbusControl/docs/V4-STATUS.md` | Program-wide status, what is merged, what is not started, open questions |
| `NimbusControl/docs/V4-SPEC.md` | The corrected v4 requirements. §9 holds the verified PBS cryptography — do not re-derive it |
| `NimbusControl/docs/V4-CLIENT-CONFIG.md` | Design for the next block of client work: managed jobs, PVE scheduling, GUI lockdown |
| `NimbusControl/docs/V4-AUDIT.md` | Phase B audit findings, including the two client subsystems deleted |
| `NimbusControl/docs/AGENT-API.md` | The wire contract. It is authoritative: server-side compliance parses it and fails the build if the implementation disagrees |

These design records live **here** rather than in NimbusControl, because they
describe this repository's internal architecture and nothing crosses the
wire:

| Document | What it is |
|---|---|
| `docs/V4-PIPELINE.md` | One backup pipeline, in the service. Root-causes the "GUI cannot see a scheduled backup" report, and lists what gets deleted |
| `docs/V4-RESTORE.md` | Restore moved into the service; how a restore finds its key |
| `docs/V4-GUI-AUDIT.md` | Every screen against the operating model; build order S1 to S13 |
| `docs/V4-CONSOLE.md` | The console as a client of the service and nothing else (C1 to C3) |
| `docs/V4-LOCAL-API.md` | Named pipe, caller identity, elevation, scoped browse and restore (P1 to P5) |

---

## What changed in this repository so far

- `v4_dev` branched from `master` at v0.3.2. `master` remains trunk.
- **Go pinned to exactly 1.26.5.** Not `1.26` — `setup-go` resolves a loose
  pin loosely. A `toolchain` job asserts `go env GOVERSION` *and* that
  `go.work` plus all twelve `go.mod` files declare the same version.
  `controlplane/go.mod` had been sitting on 1.22 while everything else said
  1.25, and nothing complained: a newer toolchain satisfies an older `go`
  directive silently.
- **Dev releases** from `v4_dev` as `v4.0.0-dev.<run_number>` prereleases,
  reusing the artifacts the gate jobs already built so what ships is
  byte-identical to what was tested. Numbers start near 98 because
  `github.run_number` is per-workflow; deliberate, not reset.
- **Deleted, both orphaned** (audit CLIENT-1 / CLIENT-2):
  - `gui/backup.go` — a second backup engine that shelled out and recovered
    progress by running regexes over the child's stdout. Superseded by the
    in-process engines, which emit structured milestone events.
  - `gui/jobs.go` — a second job model (`Job`/`JobManager`) persisting to
    `~/.proxmox-backup-guardian/jobs.json`, a path inherited from the upstream
    fork and meaningless for a LocalSystem service. The live path is
    `ScheduledJob` in `scheduler.go`.
- `.github/workflows/release.yml` deleted: tag trigger commented out,
  duplicated `build-and-release.yml`, pinned Go 1.22.
- `gui/wails.json` productVersion 0.2.152 → 4.0.0. It feeds both
  `main.appVersion` and the WiX ProductVersion, so every dev MSI had been
  stamping itself a full minor behind the repo's own tags.

## Where the client work stands

Items 1–3 below were the "not built" list in the previous revision. **All
three are built.** Encryption is in progress. Each has its own design record;
this is the index.

### 1. Managed configuration — **DONE**
The server owns `backup_jobs` and delivers the set on every check-in. The
client caches it in `managed_jobs.json` and fires it on schedule.

Three files, and the split is load-bearing:

| file | owner |
|---|---|
| `scheduled_jobs.json` | the user's own jobs |
| `managed_jobs.json` | the server's set — **replaced wholesale** every check-in |
| `managed_job_state.json` | fire history — the agent's |

Fire history cannot live with the managed set: that file is replaced every
check-in, so a daily job would re-fire on the first tick after each one.

Two rules, both about NOT starting backups: a job seen for the first time is
**seeded, not fired** (otherwise authoring a job at 14:00 with an 02:00
schedule backs up the whole org immediately), and a missed window **collapses
to one run** (catching up on backups whose moment has passed is pointless).

### 2. PVE calendar-event scheduling — **DONE**
`controlplane/calendar.go`, a deliberately literal port of the PHP parser. The
two are held to agreement by a **shared fixture file**,
`controlplane/testdata/calendar-fixtures.json`, byte-identical to the server's
copy with its SHA-256 asserted in both repositories.

It caught a real divergence on its first run: Go's `time.Date` rolls a
DST-nonexistent wall time **backward**, PHP rolls it **forward**. Fixed in
`normalizeForward`.

### 3. GUI lockdown — **DONE**, and it became the whole client rewire
Record: **`docs/V4-PIPELINE.md`**, including the corrections made along the
way. Outcomes:

- one backup pipeline, in the service, called by both builds' entry points
- **the GUI links no backup engine at all** — asserted in CI with `go tool nm`
  against an unstripped probe binary, because `wails build` strips symbols and
  a grep over an empty symbol table would pass while proving nothing
- `ModeStandalone`'s overload resolved by splitting it into `ModeInProcess`
  and `ModeServiceUnavailable`
- direct execution became a **service-side** toggle, not a GUI one: the
  service is what the control plane talks to, so org policy can render the
  toggle inert while the server is reachable — a GUI flag never could be
- polling is the only observation path; the status page
  (`screens/status/StatusPanel.jsx` since GUI audit S2) renders instead of
  the tab UI when locked

**Still open from this item:** `config.json` and `scheduled_jobs.json` still
inherit ProgramData's permissive ACL. (`restrictToOwners`, which narrowed only
the API token file, went with the token in V4-LOCAL-API P1.)

### 5. Crypto audit trail — **DONE**
`pbscommon.AuditLogFn`, separate from `DebugLogFn` and wired in
`gui/pbslog_glue.go` to `writeBackupLog`, which is **not level-gated** and
prefers the per-run logger. The separation is the point: whether a customer's
data was encrypted and under which key is asked at restore time, during an
incident, or by an auditor — months after whoever set `LogLevel` has forgotten
doing it, and a diagnostics channel an admin can quieten is the wrong place
for it.

One line per session (key enabled, by **fingerprint**), per index close
(crypt-mode, covering every chunk beneath it), per blob, and for the manifest.
**Never per chunk** — a 931 GB machine is ~240,000 of them. A test asserts the
raw key and the derived id_key never appear in what the hook receives.

### 4. Encryption (spec phase E) — **IN PROGRESS**
`pbscommon/crypt.go` implements the PBS chunk format, and `pbsapi.go` now
encrypts what it writes and decrypts what it reads.

Facts that cost real effort to establish and must not be re-derived from
memory — every constant was read from upstream source, and `crypt_config.rs`
lives under **`pbs-tools/`**, not `pbs-datastore/`:

- the IV is **16 bytes**. Go's `cipher.NewGCM` gives 12, and a 12-byte IV
  round-trips against itself perfectly while producing a blob PBS cannot read
- the digest is `sha256(plaintext ‖ id_key)` — the key is **appended**, and
  prepending breaks dedup silently
- `pbkdf2_hmac(enc_key, "_id_key", 10, sha256)`: the key is the *password* and
  `"_id_key"` is the *salt*, which reads backwards. Ten iterations is domain
  separation, not stretching — "hardening" it changes every digest
- encryption **short-circuits compression**, because PBS has a separate magic
  for the encrypted-and-compressed form and writing zstd under the plain
  encrypted magic yields a blob PBS accepts and cannot read

**Manifest signing is done** (`EncodeManifest`), and with it two things that
were quietly wrong:

- index entries declared `crypt-mode: "none"` while referencing encrypted
  chunks. `FileInfo::chunk_crypt_mode()` reads `none` as *expect plain
  chunks*, so a verify job would have reported corruption against intact data
- `EncodeEncryptedBlob` wrote a **zero CRC**. That came from reading
  upstream's `crc: [0; 4]` header literal without reading four lines further,
  where `blob.set_crc(blob.compute_crc())` overwrites it unconditionally for
  every variant. Chunks reach the same function via `DataChunkBuilder`, so
  upstream never emits a zero CRC and `DataBlob::decode` calls `verify_crc`.
  Now real — and it covers the **ciphertext only**, starting at
  `header_size(magic)` = 44, so the IV and tag are outside it. A CRC taken
  from byte 12 (which is right for the unencrypted paths) verifies against
  itself and against no Proxmox server.

More facts that must not be re-derived from memory: `compute_auth_tag` is an
**HMAC-SHA256 keyed with id_key**, NOT the append-the-key digest chunks use;
the signature covers canonical JSON with **both** `signature` and
`unprotected` removed; and **the manifest is signed, never encrypted** —
`proxmox-backup-client` uploads it with `encrypt: false`, because a datastore
must be able to list a snapshot's files without a key.

The signing tests are pinned to upstream's own vector
(`pbs-datastore/src/manifest.rs::test_manifest_signature`) rather than to a
round trip, per dev rule 25.

**Blobs are now encrypted too** — everything except the manifest. They were
going up in the clear from a client that was otherwise encrypting everything,
so a snapshot advertised as encrypted still exposed the ACL side-car, the
status side-car and a VM's full `qemu-server.conf`. Checked against the
consumer before changing it: `NimbusControl/scanner` opens **only**
`index.json.blob`, accounts every other blob by its manifest-declared size,
and already returns a typed `FormatError::Encrypted` for the encrypted magics.

**The encrypted-and-compressed form is implemented, and PHASE E IS
COMPLETE.** Encrypted chunks used to skip compression entirely, because zstd
output under `ENCRYPTED_BLOB_MAGIC_1_0` is a blob PBS accepts and cannot read.
The answer was to switch the magic, not to skip the compression:
`EncodeEncryptedBlobCompressed` keeps the compressed payload only when it is
shorter than the plaintext — upstream's rule — and emits
`ENCR_COMPR_BLOB_MAGIC_1_0` when it does.

**Compress, then encrypt.** Ciphertext is incompressible by construction, so
the reverse order still produces valid blobs while silently costing every
encrypted customer their whole compression ratio. A test asserts on SIZE,
since that is the only observable that separates the two orderings. On decode,
decompression happens strictly after the AEAD tag verifies, so an unauthenticated
zstd frame is never expanded.

Until now every encrypted snapshot was stored uncompressed. Existing ones stay
that way; the digest is over plaintext, so they dedup against new ones
regardless.

The `UploadChunk` wrapper collapse (audit CLIENT-3) is still outstanding and
is now more attractive: `putChunk` has been extracted, so the shared tail
already exists.

### 5. Key delivery and the verification gate (spec phase F) — **CLIENT HALF DONE**

`controlplane/backupkey.go` holds the wire types and **the gate decision as a
pure function**, in the same style as `breakglass.go` and `unmanaged.go`, so
the logic that stops a backup is testable without a server, a registry or a
Windows machine. `Client.FetchBackupKey` and `Client.ReportKeyStatus` are
wired.

**The gate exists because "not encrypted" and "could not encrypt" are
different answers.** Backing up in the clear because a key was unavailable
silently downgrades a customer who believes their data is encrypted, and on
every dashboard it looks identical to a customer who chose not to encrypt —
nobody finds out until someone reads a snapshot they assumed was protected. So
a nil `backup_key` (encryption off) proceeds unencrypted, while an advertised
key we cannot obtain or verify REFUSES to start.

That refusal points the opposite way to `restrict_unmanaged_backups`, which
defaults permissive precisely because a restrictive default silently stops
backups. The difference is observability: a refusal reports a status, carries a
detail string and shows up as a failed run, whereas a silent downgrade is not
observable at all.

`TestNeverDowngradesSilently` sweeps the entire input space rather than the
cases anyone thought of, asserting that no combination yields "back up
unencrypted" while a key is advertised — and the converse, that encryption is
never claimed without the matching key.

**TWO MODES, chosen by what the machine can support — not by preference.**

The plaintext-fallback dilemma is gone. It used to be a choice between writing
the key that decrypts every backup next to the config it protects, and not
encrypting at all. There is a third option:

| storage | behavior | trade |
|---|---|---|
| DPAPI / TPM | store the key; fetch only on a mismatch | survives a control-plane outage |
| plaintext fallback only | never write it; fetch per run, RAM only | backups need the control plane reachable |

**Why not ephemeral everywhere.** `gui/managed_jobs.go` persists the job set
specifically so the scheduler keeps working through an outage. Fetching per run
makes every encrypted backup depend on the server, which would silently reverse
that commitment — and it is the same failure already rejected when
`restrict_unmanaged_backups` was given a permissive default: a restrictive
default that *stops backups*.

`KeyStorage` replaces the old `(storedKeyID, error)` pair, because "can I write
a file" was never the question — it is whether a key written there is protected
by something a stolen disk cannot defeat, which is how `secrets.go` already
ranks its protectors. Storage-*unreadable* stays distinct from storage-*weak*:
unreadable means we cannot tell what is sitting there, so we can neither trust
it nor safely skip persisting.

Ephemeral reports `ok`, not `unavailable` — it is not a fault, and colouring a
fleet view red for machines working as designed trains operators to ignore it.

**Go is pinned to 1.26.10 (2026-10-26).** GO-2026-6809 (crypto/x509),
fixed in go1.26.10, was published after dev.256 and failed the Dependency Audit
on every branch: govulncheck reports it reachable from the console
(`main` → `fmt.Fprintf` → `x509.Certificate.Verify`).

**Earlier: 1.26.9 (2026-10-14).** The Dependency Audit job found nine
standard-library vulnerabilities reachable from this code in go1.26.6, all
fixed in go1.26.9: net/http (GO-2026-6617, -6613, -6612, -6611, -6610, -6605,
-6603), mime/multipart (GO-2026-6608), crypto/tls (GO-2026-6607), plus
net/textproto and html/template findings in the same release. The same
change moved golang.org/x/net to v0.61.0 for its HTTP/2 fixes.

**Earlier: 1.26.6, not 1.26.5.** The Dependency Audit job caught two
standard-library vulnerabilities — `GO-2026-6090` (crypto/tls) and
`GO-2026-5972` (encoding/asn1) — both reported reachable from this code:
`compressLogFile` → `io.Copy` → `tls.Conn.Read`, and `signal.Notify` →
`asn1.Unmarshal`. Both are fixed in go1.26.6.

Worth recording how this presented, because it looked like a code failure and
was not: CI went red on a commit that added no dependencies, and re-running the
previously-green `378f222` **unchanged** reproduced the same failure. A live
vulnerability database makes a passing build a statement about a moment, not
about a commit. That is correct and should not be "fixed" — a CVE published
yesterday *should* fail today's build.

`govulncheck` itself is now pinned (`GOVULNCHECK_VERSION`), like every other
tool in that workflow. The database stays live on purpose; the tool does not,
because a tool release can change output or exit codes independently of any
finding, and then red means "something changed" rather than "something is
wrong".

**WHAT WAS BUILT TO FINISH THE CLIENT HALF (2026-08-18)**

Four pieces, in dependency order — the list this document carried as "still
missing" the day before.

**1. Durable key storage — `gui/backupkey_store.go`.** The same DEK and the
same protector chain as `gui/secrets.go`, per §6: extend that store, never
stand up a second one. What is deliberately NOT shared is the failure
behavior, and that is the whole reason the file exists rather than a call to
`encryptSecret`. `encryptSecret` falls back to *storing plaintext* when the DEK
is unavailable; `decryptSecret` returns `""` on any failure so the caller cannot
tell "nothing stored" from "there is something there and we could not open it".
Both are right for a re-enterable PBS token and catastrophic for a backup key —
the first writes the value that decrypts every snapshot in the clear beside the
config, and the second makes "fetch" and "REFUSE" look identical. Every path
here fails loudly, and a machine whose only protector is `plaintext` is refused
a durable store outright rather than degraded into one.

The escrow blob is stored **alongside** the key. It arrives only in the fetch
response, and a durable agent fetches roughly twice in a machine's lifetime —
so an agent that kept only the key would have nothing to write as
`rsa-encrypted.key.blob` on any of the thousands of snapshots in between, and
the recovery path would be missing from almost every backup it protects.

The file's ACL is **narrower than the local-API token's**: LocalSystem and
local Administrators, without `S-1-5-4` INTERACTIVE. The GUI links no backup
engine, so a console user has no reason to be able to read the key that
decrypts every snapshot.

**2. The ephemeral holder — `gui/backupkey_ephemeral.go`.** There is no holder
object, and that is the design. A package-level "current ephemeral key" with a
drop-it-when-the-run-ends hook is a key that outlives its run every time the
hook does not fire — a panic, a cancelled context, an engine returning down a
path nobody updated. The lifetime is the pipeline's local variable instead: the
key exists as an argument to one backup and becomes unreachable when that call
returns, with nothing to remember to clean up. It also does **not** perform a
theatrical wipe, because in Go on Windows there is nothing honest to wipe — see
the file's own note on the GC, the pagefile, crash dumps and hibernation.

**3. The gate, driven — `gui/backupkey_gate.go`, called from
`runBackupPipeline`.** One entry point, one caller. It runs AFTER the reporters
are attached and BEFORE the engine: a refusal has to be a reported FAILED run,
because a machine that quietly stops backing up looks exactly like one that is
fine, and refusing after the engine has uploaded data refuses nothing. The run
uuid is threaded through so a key fetch names the run it is for — the release
audit matches releases against the runs that followed, and omitting the uuid is
the evasion the server deliberately flags.

**THE STATE THAT IS NOT ON THE WIRE — the subtlest thing in this phase.** The
obvious implementation reads the last check-in advertisement and treats "no
advertisement" as "no encryption". That is wrong in a way that takes years to
surface: an agent that has never reached the server, or a service that
restarted during an outage, has no advertisement either — and backing up in the
clear because nobody has told us otherwise is precisely the silent downgrade
the three-state design exists to prevent. So:

- `Agent.CurrentBackupKey()` returns the advertisement **and a `known` flag**.
  `(nil, true)` is "this org does not encrypt"; `(nil, false)` is "we have not
  been told". They are opposite instructions and must never collapse into one
  nil pointer.
- The org's answer is **persisted** (`encryption: on|off` in
  `backup-key.json`), written on every check-in that delivers `backup_key:
  null` — which is why `OnBackupKey` fires on the null case at all.
- A machine that genuinely cannot tell — enrolled, never once reached the
  server, nothing recorded — **refuses**, with a message saying it will work
  once the server has been reached once. This is narrow and self-healing, and
  it is the one place in this phase where a restrictive default stops a backup.
  **Flagged for CJ as a judgement call**, not presented as settled: the
  alternative is to back up in the clear on a machine whose org may mandate
  encryption.
- The advertisement deliberately does **not** expire with `PolicyMaxAge`.
  Durable mode's entire promise is that an encrypted machine keeps backing up
  through a control-plane outage; ageing it out would quietly convert every
  such machine into one that stops.

**4. `UploadEscrowBlob`, wired — before `UploadManifest` in both engines.**
Via `PBSClient.SetEscrowBlob` / `UploadEscrowBlobIfEncrypted`, so the escrow
bytes travel with the key they escrow rather than as another parameter threaded
down through `backupDirectory`/`backupReal`/`uploadWorker`, which is how the
two come to disagree. Unlike the ACL and status sidecars beside it, a failure
here **fails the backup**: an encrypted snapshot with no escrow blob is
recoverable only through our control plane, the single dependency the escrow
design exists to remove.

**HOW THE WIRING IS PINNED, honestly.** The decision, the store, the holder and
the wire contract are all pinned by behavior — a sweep over the decision's
whole input space, sabotage-tested failure modes on the store, a fake server for
the wire. The four *call sites* are not: they live inside `runBackupPipeline`
and two Windows-only engines, which need an App, a live PBS and a physical disk
to execute, and there is no harness here that reaches them. So
`gui/backupkey_wiring_test.go` reads the source and asserts the gate is called
before the engine, that its result reaches `BackupOptions`, that a refusal is
finalized through both reporters, and that the escrow blob precedes the
manifest in both engines. That is weaker than executing it and says so — a pin
in the same spirit as the `nm` assertion that the GUI links no backup engine.
It exists because this codebase has already been bitten by exactly the gap it
covers: reverting `UploadChunk` to encrypt-only failed nothing, because every
test exercised the helper directly. **It should be replaced by an end-to-end run
against a real PBS**, which is also what phase E's outstanding caveat asks for.

**STILL MISSING:**

- **An end-to-end run against a live PBS with encryption on.** Nothing in
  phases E or F has done this. It is phase E's stated caveat and it is now the
  next task: every piece exists, none of them have met each other outside a
  test.

## Built since 2026-08-19

All on `v4_dev` and green in CI.

### LAN interface reporting (server roadmap §5) — written, NOT PUSHED

`controlplane/netiface.go` + `Inventory.Interfaces`, reported on every
check-in from `cpBuildInventory`. Tests: `controlplane/netiface_test.go`
(`go vet` clean, suite green locally). **Not on the branch yet** — the deploy
key on this repository is still read-only, so this sits in the working tree
with the workflow change. It is additive on the wire and the server treats an
absent `interfaces` key as "no reading from this agent", so the server half
(NimbusControl migration 040) shipped without it and is not waiting on it.

What is deliberately NOT here: any attempt to discover this machine's PUBLIC
address. The server observes that from the socket the check-in arrives on. An
address the agent asserts is one the agent could be wrong or lying about, and
the readopt review depends on the difference — so there is no echo-service
call in this client and there should never be one.

### T4 client half: this machine's key, and opening what is sealed to it — written, NOT PUSHED

**This is the one that unblocked the client.** Every secret endpoint on the
current server answers 409 until the agent has registered an X25519 public
key, and the backup key now arrives SEALED (`key_sealed` + `sealed_to_key_id`,
the plaintext `key` field is gone). So the client as it stood could not obtain
a backup key at all, from any server running the current branch.

- `gui/agentkey_store.go` — keypair, and custody of the private half. Sealed
  under the SAME DEK/protector chain as the control-plane secret and the
  backup key; written, flushed and READ BACK, with the round trip proved
  through the real primitive (seal to the public half, open with the private
  one) before anything is registered against it. Unlike the backup key, a weak
  protector does not send this down an ephemeral path: there is no ephemeral
  path for an identity, and a machine that cannot keep this key across a
  restart is not degraded, it is broken. How weak it is gets reported honestly
  as `credential_storage` instead.
- `gui/agentkey_open.go` — the one place a delivery is opened, used by both the
  durable store and the ephemeral holder, so "how a delivered key is opened"
  has one answer.
- `gui/agentkey_register.go` — registers once per process, and re-registers and
  retries exactly once when the server says it has no key for us (a rebuilt
  control plane, a restored database). Once, not in a loop: a server that keeps
  refusing is a disagreement to surface, and the endpoint behind it is rate
  limited at 3/hour.
- `controlplane/agentkey.go` — wire types and RegisterKey only. The module has
  no dependencies and keeps none: the crypto lives in gui, next to the DEK.

INTEROP WAS CHECKED, not assumed. A payload sealed by the server's PHP
`sodium_crypto_box_seal` opens with this client's `nacl/box.OpenAnonymous`
(2026-09-07): 43-byte plaintext, 91-byte sealed, 48 bytes of overhead.
`TestSealedBoxOverheadMatchesLibsodium` pins the part of that a runner can
check without PHP. Then the real client was pointed at a real server and
registered a key over HTTP — which is how the server bug below was found.

**It found a server bug that had never been hit.** `keysRegister` and
`keysProve` read `$req->post`, which PHP populates only for a form-encoded
body, while this API is JSON — so every correctly-formed registration was
answered "Missing required field: key_id". The server's own T4 suite drives
the `AgentKeys` class directly, so the class was right and the route was
unreachable and nothing compared the two. Fixed on the server side with a
suite that drives the ceremony over HTTP (NimbusControl
`tests/agent_keys_wire.php`).

### The rotation ceremony — BUILT 2026-09-08, and it fixes a real dead machine

`gui/agentkey_rotate.go`, on a two-slot store (`gui/agentkey_store.go`).

**What triggers it is not a timer.** The server answers `keys/register` with
the state it assigned: the FIRST key for an agent comes back `active`, every
later one `pending`. So an agent told `pending` has learned something specific
— this server already holds an active key for this machine, it is sealing
secrets to that key, and this machine cannot open them. Machines reach that
state for ordinary reasons: a lost key file, a re-created DEK, an image
restored from before the key existed. **Before the ceremony existed such a
machine was bricked silently** — it authenticated, checked in, took commands,
and every secret endpoint handed it a payload sealed to a key it did not have.

**Two slots, because the server seals to the OLD key for the whole ceremony**,
including after `proven`. There is never an instant where the agent cannot
open what it is sent — provided it holds both private halves, which is what
the second slot is for. `openSealedToAgent` takes `sealed_to_key_id` as a HINT
and falls back to every half it holds, because failing to open a payload we
could have opened is worse than one extra scalar multiplication.

**The record follows the server, not our guess.** A machine that lost its key
file files the new key as active, registers it, and is told `pending` — so
`markAgentKeyPending` moves it into the pending slot before the ceremony runs.
Without that step the rotation generated a SECOND key, offered it, and was
refused (one rotation in flight), leaving a machine holding a key the server
had never heard of. That bug existed and a test caught it.

**Every step resumes.** The pending key is on disk before it is registered,
and each server call is idempotent, so a crash anywhere leaves a state the
next attempt walks forward from. `loadOrCreateAgentKey` returns the pending
key when there is no active one rather than minting a third.

**One dead end, reported as itself:** `ErrRotationNotOurs`, when the server is
rotating a key this machine does not hold. The challenge is sealed to a public
half whose private half is gone, guessing spends the challenge, and there is
no abandon-rotation endpoint — so it needs a person, and it says so.

Driven end to end against a real server (2026-09-08): first key active, second
pending, the challenge opens with the new half and NOT the old one, a wrong
nonce spends the challenge, an empty attestation is refused client-side before
it reaches the wire, prove → proven, promote → promoted, a repeat promote
answers `promoted:false` without error, and the retired key id can never be
re-registered.

### Credential-storage posture reporting (server roadmap §6) — written, NOT PUSHED

`gui/credential_storage.go` reports which protector this machine's secrets
actually got — `tpm`, `dpapi`, `plaintext`, or `unavailable` — in
`inventory.credential_storage` on every check-in. It reads the SAME resolved
protector the backup-key store reads (`dekSource`), so the posture the server
displays cannot disagree with the protector the secrets are really under.

The reason it exists: every fallback in `secrets.go` is silent, because none
of them may stop a backup. That is right for one machine and wrong for a
fleet — an MSP with a hundred machines otherwise believes all hundred hold
their secrets in a TPM. Two answers are deliberately not merged: `""` (say
nothing, the server keeps what it knew) and `unavailable` (the store could not
be consulted, which is a machine whose backups are about to start refusing).

Tests: `gui/credential_storage_test.go`, using the same `withProtector` /
`withBrokenDEK` injection the key-store suite uses — a Linux runner has
neither DPAPI nor a TPM, so without it every branch but `plaintext` would be
unreachable.

**Not done, and it is the other half of §6:** the last-resort store is still
`plaintext` written at mode 0600, which on Windows is not the
`/inheritance:r` + explicit-grants ACL the roadmap asks for. It is reported
honestly as `plaintext` rather than being dressed up as a hardened file. That
work is Windows ACL code only the Windows CI job can exercise.

### The restore rewire — the GUI links no engine at all

Restore moved behind the local API, matching what phase 3 did for backup. The
console asks; the service does. Record: `docs/V4-RESTORE.md`.

- `gui/api/restore.go` — the op table, the permission gate, the job registry.
  Every op declares a right and a description; an op with neither is refused.
- `gui/restore_service.go` (service) dispatches; `gui/restore_bindings.go`
  (console) delegates. They are held together by
  `gui/restore_ops_test.go`, which pins **three** lists against each other:
  what the console can ask for, what the gate declares, and what the service
  implements.
- CI asserts the property directly: a **file-set** check asks the Go toolchain
  which files each build would compile and fails if any engine file reaches the
  console build. That check cannot be vacuous — it also fails if an engine file
  is missing from the *service* side, so a rename breaks it rather than
  satisfying it.

### The image→volume rename

"Image restore" read as "restore an image", which the client does not and must
not do — it extracts **files** from a stored disk image. Bindings, ops, types
and internals were renamed to say what they do
(`RestoreFilesFromVolume`, `ListVolumeFiles`, `CancelVolumeFileRestore`,
`streamVolumeZip`). The naming rule lives in the header of
`gui/imagebrowse_core.go`: **nouns may say "image"** for the stored artifact;
**verbs say what happens to files.**

The server's own command vocabulary was NOT renamed — see the open-questions
list in `NimbusControl/docs/V4-STATUS.md`.

### Historical-key restore

A snapshot older than a key rotation is opened by fetching the key its manifest
names: `POST /api/agent/v1/backup-key/for-fingerprint`, `serverKeyForFingerprint`
in the key-source chain. The PBS fingerprint derivation is pinned against an
independent derivation *and* a shared cross-language vector, because a format
validated only against an encoder we also own proves self-consistency and
nothing else (dev rule 25).

### Restores are reported as first-class events

`controlplane/restorereport.go`, wired at the two ops that write files out of a
snapshot. This does not make the claim honest — the same token authorises the
key fetch and the report — but a lie now has to span two records instead of one
field, and the server grades it accordingly.

**A restore must never fail because its report did.** `finish()` returns
nothing at all — not an ignored error, no error to ignore — because a signature
that could return one is one somebody eventually propagates, during a recovery,
over telemetry. A test pins that signature.

### Provisioning profile v2

`ProfileVersion = 2`, carrying the org's `encryption` answer so a preconfigured
MSI lifts the never-checked-in refusal. The profile is unauthenticated, so the
seed may fill a void but never overrule an existing answer, seeds no key
material, refuses anything but `on`/`off`, and errors rather than clobbering an
unreadable record. Every answer records its source; a check-in upgrades a
provisioned one.

---

## Building and testing

**Everything except the MSI build now runs in the development sandbox**, and
should be used — it is faster than a push, and the gap caused several red
builds before it was closed.

- **Go 1.26.5** (the CI pin) comes from the `actions/go-versions` GitHub
  release assets, not `go.dev/dl` — that redirects to a host outside the
  allowlist. Fetch the asset through the API with
  `-H "Accept: application/octet-stream"`.
- **`scripts/local-gates.sh`** (`make gates`) is the gate set: gofmt, the
  three compile views, the lint passes, gosec, every module's tests.
- Since V4-CONSOLE C3 the client is **two programs in two modules**: the
  service (`gui/`, no build tag) and the console (`console/`). The three
  compile views are `gui` for linux and windows, and `console` for windows
  with `-tags desktop,wv2runtime.download,production`.
- `gui/api` and `controlplane` are dependency-free modules: `GOWORK=off
  GOPROXY=off go test -race .` works directly in the real tree.
- **golangci-lint**: one pass over `gui/` **with `unused`** (every caller is
  visible now that the tag is gone and `service.go` has no OS constraint),
  and one over `console/` with `GOOS=windows`, the view it ships in.
- The frontend lives in `console/frontend`: `npm ci && npm run i18n-audit &&
  npm test && npm run build`. `dist/` **is tracked** — rebuild and commit it.
- **gitleaks** runs locally from its GitHub release tarball. Run it before
  pushing anything containing a credential-shaped string; `.gitleaksignore`
  explains why fixtures are generated at run time rather than written as
  literals.
