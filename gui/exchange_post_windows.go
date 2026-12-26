//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// exchangeTaskTimeout ends a hung Exchange shell or diskshadow, which would
// otherwise hold up every later backup to the same destination.
const exchangeTaskTimeout = 15 * time.Minute

// Exchange post-backup tasks: database health checks and log truncation.
//
// Two tags, both load-bearing. Windows because Exchange is; SERVICE because
// only the service runs backups (docs/V4-PIPELINE.md §3.1), and these run
// AFTER a successful one. Leaving them in exchange_windows.go put an
// automation that runs diskshadow.exe and PowerShell against live Exchange
// databases inside the front end, where nothing could ever call it.
//
// exchange_windows.go keeps detection and the log-mode query, because the GUI
// still displays both.

// runExchangePostBackup runs the enabled app-aware tasks after a successful
// backup. Version-independent (EMS). Best-effort; every outcome is logged.
func runExchangePostBackup(version string, healthCheck, truncate bool, run exchangeRun) {
	if healthCheck {
		ps := emsPreamble + "Get-MailboxDatabase -Status | Select-Object Name,Mounted,BackupInProgress,LastFullBackup | Format-List"
		runExchangeCommand("database health", "powershell.exe", "-NonInteractive", "-Command", ps)
	}
	if truncate {
		runExchangeLogTruncation(run)
	}
}

// runExchangeLogTruncation truncates committed Exchange transaction logs the
// SUPPORTED way: a writer-participating VSS full backup via diskshadow whose
// end-backup causes the Exchange writer to truncate logs for the databases on
// the snapshotted volumes. It never deletes .log files directly (that corrupts
// the database). The shadow is volatile - discarded immediately - because we
// only want the truncation side effect; the databases were already captured by
// the main backup, which run.holds checks. If anything fails, diskshadow simply
// does not truncate.
func runExchangeLogTruncation(run exchangeRun) {
	paths := exchangePaths()
	if run.Machine {
		disks, err := ListPhysicalDisks()
		if err != nil {
			writeErrorLog(fmt.Sprintf("[Exchange] log truncation skipped: cannot list the disks: %v", err))
			return
		}
		for _, d := range disks {
			for _, imaged := range run.Disks {
				if strings.EqualFold(d.Path, imaged) {
					run.Volumes = append(run.Volumes, d.Letters...)
				}
			}
		}
	}
	if err := run.holds(paths); err != nil {
		writeWarnLog(fmt.Sprintf("[Exchange] log truncation skipped, logs are kept: %v", err))
		return
	}
	vols := exchangeVolumes(paths)

	var sb strings.Builder
	sb.WriteString("set context volatile\r\n")
	sb.WriteString("set verbose on\r\n")
	fmt.Fprintf(&sb, "writer verify {%s}\r\n", exchangeWriterGUID)
	sb.WriteString("begin backup\r\n")
	for i, v := range vols {
		fmt.Fprintf(&sb, "add volume %s alias exvol%d\r\n", v, i)
	}
	sb.WriteString("create\r\n")
	sb.WriteString("end backup\r\n")

	tmp, err := os.CreateTemp("", "nimbus-exch-*.dsh")
	if err != nil {
		writeErrorLog(fmt.Sprintf("[Exchange] log truncation: cannot create diskshadow script: %v", err))
		return
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()
	if _, err := tmp.WriteString(sb.String()); err != nil {
		_ = tmp.Close()
		writeErrorLog(fmt.Sprintf("[Exchange] log truncation: cannot write diskshadow script: %v", err))
		return
	}
	_ = tmp.Close()

	writeInfoLog(fmt.Sprintf("[Exchange] log truncation: running diskshadow for volumes %v", vols))
	runExchangeCommand("log truncation (diskshadow)", "diskshadow.exe", "/s", tmpPath)
}

// exchangePaths returns this server's database files and log folders.
func exchangePaths() []string {
	ps := emsPreamble +
		"Get-MailboxDatabase -Server $env:COMPUTERNAME -ErrorAction Stop | ForEach-Object { 'P=' + $_.EdbFilePath.PathName; 'P=' + $_.LogFolderPath.PathName }"
	ctx, cancel := context.WithTimeout(context.Background(), exchangeTaskTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "powershell.exe", "-NonInteractive", "-Command", ps).Output()
	if err != nil {
		writeErrorLog(fmt.Sprintf("[Exchange] could not query the databases: %v", err))
		return nil
	}
	var paths []string
	for _, line := range strings.Split(string(out), "\n") {
		if p, ok := strings.CutPrefix(strings.TrimSpace(line), "P="); ok {
			paths = append(paths, p)
		}
	}
	return paths
}

// runExchangeCommand executes one task and logs its full outcome (with exit
// code on failure).
func runExchangeCommand(label, name string, args ...string) {
	ctx, cancel := context.WithTimeout(context.Background(), exchangeTaskTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 10 * time.Second // a child that keeps the pipe open
	out, err := cmd.CombinedOutput()
	trimmed := strings.TrimSpace(string(out))
	if err != nil {
		code := ""
		if ee, ok := err.(*exec.ExitError); ok {
			code = " (exit " + strconv.Itoa(ee.ExitCode()) + ")"
		}
		writeErrorLog(fmt.Sprintf("[Exchange] TASK FAILED: %s%s: %v", label, code, err))
		if trimmed != "" {
			writeInfoLog(fmt.Sprintf("[Exchange] %s output: %s", label, truncateForLog(trimmed, 3000)))
		}
		return
	}
	writeInfoLog(fmt.Sprintf("[Exchange] task OK: %s", label))
	if trimmed != "" {
		writeCatLog(catSecurity, fmt.Sprintf("[Exchange] %s output: %s", label, truncateForLog(trimmed, 3000)))
	}
}

func truncateForLog(s string, max int) string {
	if len(s) > max {
		return s[:max] + "…(truncated)"
	}
	return s
}
