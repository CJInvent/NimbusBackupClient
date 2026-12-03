# The Windows installer

`installer/wix/Product.wxs` is the one MSI definition (WiX 3.14). It installs
the service (`NimbusBackupSVC.exe`, service name `NimbusBackup`, LocalSystem,
automatic start) and the console (`NimbusBackup.exe`) under
`C:\Program Files\NimbusBackup`, with a Start-menu shortcut.

## Building

* **Releases:** CI builds the MSI (`.github/workflows/build-and-release.yml`,
  "Build MSI Installer") with the version passed to the preprocessor, so the
  package's metadata matches the tag.
* **By hand:** `scripts/build-provisioned-msi.ps1 -Version <x.y.z>` builds the
  stock installer from the two executables; with `-Profile <file>` it embeds
  an organization's enrollment profile, validated with the agent's own parser
  first (`docs/MSI-PROVISIONING.md`).

Never change `UpgradeCode`: every release keeps it, or installed machines
cannot upgrade in place.

## Provisioned copies

NimbusControl writes an organization's enrollment into a copy of the stored
release when someone downloads its installer (the `PROVISIONING_PROFILE`
property and a new PackageCode), and stamps the MSP's support contact into
the Programs and Features rows. See `installer/DEPLOYMENT.md` for deploying
it, and NimbusControl `docs/V4-CLIENT-RELEASES.md` for releases and updates.
