# Deploying Nimbus Backup

Machines are deployed from the control server, NimbusControl. Nothing about a
backup server, a token or a secret is typed on a machine or written into a
file by hand.

## One machine, or a handful

On the organization's page in NimbusControl, **Installer** downloads an MSI
that already carries the organization's enrollment (a one-time token, the
control server's address and its certificate fingerprint). Run it; the
service enrolls on its first start and the machine appears in the
organization's fleet. Silent:

```powershell
msiexec /i NimbusBackup-<org>.msi /qn /norestart
```

The same download page offers a **deployment script** for GPO, Intune or an
RMM tool: it fetches the current release with the organization's deploy token
and installs it silently, and it is safe to run again (it upgrades in place or
does nothing).

## What the installer does

* Installs the service (`NimbusBackup`, LocalSystem, automatic start) and the
  console under `C:\Program Files\NimbusBackup`.
* Writes the enrollment profile to `C:\ProgramData\NimbusBackup\`; the service
  applies it once and deletes it (`docs/MSI-PROVISIONING.md`).
* Programs and Features shows the MSP's support contact when NimbusControl has
  one set (Settings, Branding); the stock package carries none.

## Updates and removal

The control server offers updates at check-in and the service installs them
silently (NimbusControl `docs/V4-CLIENT-RELEASES.md`). To remove a machine,
retire it in NimbusControl first (that revokes its storage credential), then:

```powershell
msiexec /x NimbusBackup-<version>.msi /qn
```

## Where to look when something is wrong

* The machine's page in NimbusControl: its runs, its WARN and ERROR lines
  (delivered with each check-in) and a log fetch on demand.
* On the machine: `C:\ProgramData\NimbusBackup\service-*.log` and `backup-*.log`.
