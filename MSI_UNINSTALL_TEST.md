# MSI uninstall: test of the "keep the configuration?" dialog

**Status (2026-12-03):** built in `installer/wix/Product.wxs`; the four tests
below run on the bed (ledger rows `MSI-U1` to `MSI-U4`).

## What it does

Removing the product shows one extra dialog (`NimbusUninstallDlg`, only when
`REMOVE="ALL"` and the removal is not an upgrade) with two choices, stored in
the `KEEP_CONFIG` property:

* **Keep the configuration** (`KEEP_CONFIG=1`, the default): `C:\ProgramData\NimbusBackup`
  stays, so a reinstall picks up where it left off.
* **Delete the configuration** (`KEEP_CONFIG=0`): the `DeleteConfigFolder`
  custom action removes the folder (it runs as the system account, before
  `RemoveFiles`, and only when `REMOVE="ALL" AND NOT UPGRADINGPRODUCTCODE AND
  KEEP_CONFIG="0"`).

Silent removal: `msiexec /x NimbusBackup.msi /qn KEEP_CONFIG=0 /L*V uninstall.log`
(default keeps the folder).

What lives in `C:\ProgramData\NimbusBackup\` (the files are named in `gui/` and
`controlplane/`): `config.json`, `storage.json`, `storage-identity.json`,
`scheduled_jobs.json`, `managed_jobs.json`, `managed_job_state.json`,
`run_history.json`, `runs-inflight.json`, `pending.json`, `logqueue.json`,
`provisioning.json`, `branding.json`, `backup-key.json`, `agent-key.json`,
`datapath-identity.json`, `master.key`, and the logs.

## Tests

Use a machine with an installed MSI, one PBS server (standalone) or an
enrollment (managed), and at least one scheduled job.

1. **Uninstall, keep.** Remove from Apps and features; leave "Keep the
   configuration" selected. Expect: the install folder and the service are
   gone, the Start menu entry is gone, and `C:\ProgramData\NimbusBackup`
   still holds `config.json` and `scheduled_jobs.json`.
2. **Uninstall, delete.** Same, choose "Delete the configuration". Expect:
   `C:\ProgramData\NimbusBackup` does not exist.
3. **Upgrade.** Install the next version over the current one. Expect: no
   uninstall dialog, the data folder and every file in it unchanged, the
   service running the new version.
4. **Cancel.** Start the removal and cancel at the dialog. Expect: still
   installed, service running, data intact.

Also check the Windows Event Viewer for installer errors and that the
registry keys under the product's `HKLM\SOFTWARE` path are removed after test 2.

## Troubleshooting

* **The dialog does not appear.** `REMOVE="ALL"` was not true (an upgrade or a
  repair). Log with `msiexec /x NimbusBackup.msi /L*V uninstall.log`.
* **The folder survives `KEEP_CONFIG=0`.** Search `uninstall.log` for
  `DeleteConfigFolder`; check the `InstallExecuteSequence` entry.
* **Access denied on `C:\ProgramData`.** The action must run with
  `Impersonate="no"` (the system account); it does.

## Build

The workflow `.github/workflows/build-and-release.yml` builds the MSI (see
`MSI_BUILD_GUIDE.md`); locally, `candle.exe` then `light.exe` in `installer/wix`.
