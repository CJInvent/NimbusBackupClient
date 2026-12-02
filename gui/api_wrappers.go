package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"nimbusbackup/gui/api"
	"security"
)

// API wrapper methods for HTTP API compatibility
// These methods convert map[string]interface{} to typed structs

// SaveScheduledJobFromMap is an API wrapper that accepts map[string]interface{}
func (a *App) SaveScheduledJobFromMap(jobData map[string]interface{}) error {
	// Convert map to JSON then unmarshal to ScheduledJob
	jsonData, err := json.Marshal(jobData)
	if err != nil {
		return fmt.Errorf("failed to marshal job data: %w", err)
	}

	var job ScheduledJob
	if err := json.Unmarshal(jsonData, &job); err != nil {
		return fmt.Errorf("failed to unmarshal job data: %w", err)
	}

	return a.SaveScheduledJob(job)
}

// UpdateScheduledJobFromMap is an API wrapper that accepts map[string]interface{}
func (a *App) UpdateScheduledJobFromMap(jobData map[string]interface{}) error {
	jsonData, err := json.Marshal(jobData)
	if err != nil {
		return fmt.Errorf("failed to marshal job data: %w", err)
	}

	var job ScheduledJob
	if err := json.Unmarshal(jsonData, &job); err != nil {
		return fmt.Errorf("failed to unmarshal job data: %w", err)
	}

	return a.UpdateScheduledJob(job)
}

// DeleteScheduledJobFromMap is an API wrapper (same signature, just for consistency)
func (a *App) DeleteScheduledJobFromMap(jobID string) error {
	return a.DeleteScheduledJob(jobID)
}

// pinFingerprintLocal writes the pinned certificate fingerprint to the PBS server
// identified by id, in THIS process's config. It is the privileged write: in
// service mode the service (which owns config.json under ProgramData) performs it
// on the GUI's behalf via the local API, because the unprivileged GUI cannot
// overwrite a service-owned config file — TOFU pinning would otherwise never
// persist and the connection test would keep reporting the server offline.
func (a *App) pinFingerprintLocal(id, fingerprint string) error {
	if err := security.ValidateFingerprint(fingerprint); err != nil {
		return fmt.Errorf("empreinte certificat invalide: %w", err)
	}
	pbs, err := a.config.GetPBSServer(id)
	if err != nil {
		return err
	}
	pbs.CertFingerprint = fingerprint
	if err := a.config.UpdatePBSServer(pbs); err != nil {
		writeErrorLog(fmt.Sprintf("pinFingerprintLocal: could not persist fingerprint for %q: %v", id, err))
		return fmt.Errorf("%s :: %v", errFingerprintSave, err)
	}
	// Read the file back so the log states unambiguously whether the fingerprint
	// reached disk — this separates a write/permission failure from a TLS-apply bug
	// when diagnosing why a pinned certificate still tests offline.
	normalize := func(s string) string { return strings.ToLower(strings.ReplaceAll(s, ":", "")) }
	if verify := LoadConfig(); verify != nil {
		if s, gerr := verify.GetPBSServer(id); gerr == nil && s != nil && normalize(s.CertFingerprint) == normalize(fingerprint) {
			writeInfoLog(fmt.Sprintf("pinFingerprintLocal: fingerprint for %q persisted to disk OK", id))
		} else {
			onDisk := ""
			if s != nil {
				onDisk = s.CertFingerprint
			}
			writeWarnLog(fmt.Sprintf("pinFingerprintLocal: WARNING fingerprint for %q not on disk after save (on-disk=%q) — config.json unwritable or overwritten", id, onDisk))
		}
	}
	return nil
}

// PinServerFingerprint is the local-API entrypoint the service exposes so the
// unprivileged GUI can pin a fingerprint through the privileged service process,
// keeping the service the single writer of config.json. It performs the write in
// this (service) process.
func (a *App) PinServerFingerprint(id, fingerprint string) error {
	if datapathProxy() {
		return errPBSSettingsServerManaged
	}
	writeInfoLog(fmt.Sprintf("PinServerFingerprint(%s) called (service-side write)", id))
	return a.pinFingerprintLocal(id, fingerprint)
}

// SavePBSServerFromMap is the service-side write for a delegated PBS server
// upsert. It converts the map to a PBSServer, preserves the stored secret when
// the GUI sent an empty one (M-04 parity), and adds or updates by id.
func (a *App) SavePBSServerFromMap(server map[string]interface{}) error {
	if datapathProxy() {
		return errPBSSettingsServerManaged
	}
	jsonData, err := json.Marshal(server)
	if err != nil {
		return fmt.Errorf("failed to marshal pbs server data: %w", err)
	}
	var pbs PBSServer
	if err := json.Unmarshal(jsonData, &pbs); err != nil {
		return fmt.Errorf("failed to unmarshal pbs server data: %w", err)
	}
	existing, _ := a.config.GetPBSServer(pbs.ID)
	if pbs.Secret == "" && existing != nil {
		pbs.Secret = existing.Secret
	}
	writeInfoLog(fmt.Sprintf("SavePBSServerFromMap(%s) called (service-side write)", pbs.ID))
	if existing != nil {
		return a.config.UpdatePBSServer(&pbs)
	}
	return a.config.AddPBSServer(&pbs)
}

// DeletePBSServerByID is the service-side write for a delegated PBS server delete.
func (a *App) DeletePBSServerByID(id string) error {
	writeInfoLog(fmt.Sprintf("DeletePBSServerByID(%s) called (service-side write)", id))
	return a.config.DeletePBSServer(id)
}

// SetDefaultPBSByID is the service-side write for a delegated default-server set.
func (a *App) SetDefaultPBSByID(id string) error {
	if datapathProxy() {
		return errPBSSettingsServerManaged
	}
	writeInfoLog(fmt.Sprintf("SetDefaultPBSByID(%s) called (service-side write)", id))
	return a.config.SetDefaultPBS(id)
}

// SaveConfigFromMap is POST /config/save: this computer's own backup
// settings, and nothing else (docs/V4-GUI-AUDIT.md 3.6, S8). It used to
// replace the WHOLE configuration with whatever map arrived, so any holder of
// the local API token could rewrite the PBS servers or the control server by
// omission; nothing called it any more, and the console's settings were kept
// in its own memory and saved nowhere. Now it merges four keys:
//
//	usevss                   the default for a backup started here
//	upload_limit_mbps        the upload cap, megabits/s, 0 = none
//	exchange_aware           run the Exchange post-backup tasks
//	exchange_log_truncation  truncate committed Exchange logs afterwards
//
// An enrolled machine's settings are its organization's (the check-in
// policy), so it refuses there.
func (a *App) SaveConfigFromMap(configData map[string]interface{}) error {
	if datapathProxy() {
		return errPBSSettingsServerManaged
	}
	if a.config == nil {
		return errors.New("configuration not loaded")
	}
	if a.config.ControlAgentID > 0 {
		return api.Refuse(http.StatusConflict, errors.New(errSettingsManaged))
	}
	next := *a.config
	for k, v := range configData {
		switch k {
		case "usevss", "exchange_aware", "exchange_log_truncation":
			b, ok := v.(bool)
			if !ok {
				return api.Refuse(http.StatusBadRequest, fmt.Errorf("%s :: %s", errSettingInvalid, k))
			}
			switch k {
			case "usevss":
				next.UseVSS = b
			case "exchange_aware":
				next.ExchangeAware = b
			default:
				next.ExchangeLogTruncation = b
			}
		case "upload_limit_mbps":
			f, ok := v.(float64)
			if !ok || f < 0 || f > maxUploadLimitMbps {
				return api.Refuse(http.StatusBadRequest, fmt.Errorf("%s :: %s", errSettingInvalid, k))
			}
			next.UploadLimitMbps = f
		default:
			return api.Refuse(http.StatusBadRequest, fmt.Errorf("%s :: %s", errSettingInvalid, k))
		}
	}
	writeInfoLog(fmt.Sprintf("[settings] this computer's backup settings saved (vss=%v, upload=%v Mbit/s, exchange=%v, truncate=%v)",
		next.UseVSS, next.UploadLimitMbps, next.ExchangeAware, next.ExchangeLogTruncation))
	if err := next.Save(); err != nil {
		return err
	}
	a.config.UseVSS, a.config.UploadLimitMbps = next.UseVSS, next.UploadLimitMbps
	a.config.ExchangeAware, a.config.ExchangeLogTruncation = next.ExchangeAware, next.ExchangeLogTruncation
	return nil
}

// maxUploadLimitMbps matches the server's policy ceiling (Core\Policy::MBPS_MAX).
const maxUploadLimitMbps = 100000

// effectiveBackupSettings is the upload cap and the Exchange switches a run
// uses: the organization's once a policy has arrived, this computer's own
// configuration before that and on a standalone machine.
func (a *App) effectiveBackupSettings() (uploadMbps float64, exchangeAware, exchangeTruncate bool) {
	cpMu.Lock()
	ag := cpAgent
	cpMu.Unlock()
	if ag != nil {
		if p, ok := ag.ReceivedPolicy(); ok {
			return float64(p.UploadLimitMbps), p.ExchangeAware, p.ExchangeLogTruncation
		}
	}
	if a.config == nil {
		return 0, false, false
	}
	return a.config.UploadLimitMbps, a.config.ExchangeAware, a.config.ExchangeLogTruncation
}
