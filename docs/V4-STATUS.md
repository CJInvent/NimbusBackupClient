# v4 Status — NimbusBackupClient

**Last updated:** 2026-12-07. Branch `feat/v4-audit-ready` on top of `v4_dev`.

The earlier, much longer record is `docs/V4-STATUS-HISTORY.md`. The traceability matrix for all three repositories is NimbusControl's `docs/V4-TRACEABILITY.md` (732 rows, 0 open); this repository's specifications are rows in it.

## Where it stands

All five phases of `docs/V4-LOCAL-API.md` are built, including section 5 (browse and restore as the caller, the folder picker in the service): its "P3 completed" section says what was built and what only the bed can prove. The console does no local I/O (`console/source_test.go`); the folder picker is four one-request bindings (`console/picker_bindings.go`).

CLIENT-CONFIG 5.3 layers 2 and 3 are built: `config.json` and `scheduled_jobs.json` are service-only (`gui/serviceonly_file.go`), and the service restores a changed file and reports `[NB-4004]` (`gui/configguard.go`).

macOS is dropped (V4-CLIENT-RELEASES D8): not in CI, the Makefile or the release matrix.

The console's catalogs are split per screen and language (`console/frontend/src/i18n/catalog/<lang>/<group>.js`) and its styles per section (`src/styles/NN-*.css`), so every console file stays within 250 lines; `npm test` enforces it.

## What this container could not run

The Windows-only code (AccessCheck, ownership, the config ACL, the pipe) is compiled for Windows and run by CI's Windows jobs, not here. CI is the proof; the bed's ledger (L-LOCAL, L-RESTORE) is the live proof.

## Open

* `NimbusRecovery`'s `CLIENT_REF` must be re-pinned to the client commit that carries this branch once it is merged.
* Code signing is deferred (`docs/CODE-SIGNING.md`): it needs a person with a company identity.
* Client PR #35 is superseded and should be closed.
