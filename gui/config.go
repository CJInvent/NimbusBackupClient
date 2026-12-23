package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"pbscommon"
	"security"
)

type Config struct {
	// ==================== MULTI-PBS SUPPORT ====================
	// New: Map of PBS servers (key = server ID, value = server config)
	PBSServers map[string]*PBSServer `json:"pbs_servers,omitempty"`
	// Default PBS server ID to use when none is specified
	DefaultPBSID string `json:"default_pbs_id,omitempty"`

	// ==================== LEGACY SINGLE PBS (Deprecated) ====================
	// These fields are kept for backward compatibility with existing config.json
	// When loaded, they are automatically migrated to PBSServers["default"]
	BaseURL         string `json:"baseurl,omitempty"`
	CertFingerprint string `json:"certfingerprint,omitempty"`
	AuthID          string `json:"authid,omitempty"`
	Secret          string `json:"secret,omitempty"`
	Datastore       string `json:"datastore,omitempty"`
	Namespace       string `json:"namespace,omitempty"`
	// sealedSecret is Secret as the file held it (sealForDisk).
	sealedSecret string

	// PBSCredentialFor names the credential Secret belongs to: the agent id,
	// auth-id and generation that ARRIVED WITH the secret in the
	// /pbs-credential response (NimbusControl V4-BETA-FIXES §1.1). Written
	// ONLY by fetchPBSCredential, together with Secret. The secret counts as
	// held only while this equals (ControlAgentID, pbs_target.auth_id,
	// pbs_target.credential_gen); comparing the auth-id alone missed every
	// re-mint under the same name (ledger F-38).
	PBSCredentialFor *PBSCredentialTuple `json:"pbs_credential_for,omitempty"`
	// PBSRefusedAt is when PBS last refused the held credential (HTTP 401),
	// unix seconds, 0 = not since it was stored. Reported on check-in.
	PBSRefusedAt int64 `json:"pbs_refused_at,omitempty"`

	// DatapathMode is the last mode the control server stated ("direct" or
	// "proxy"; empty = never told), kept so a restart behaves correctly
	// before its first check-in. See datapath_mode.go.
	DatapathMode string `json:"datapath_mode,omitempty"`

	// DataPath is set only on a TARGET built from a grant (grantTarget),
	// never on the stored config: the machine certificate and the data-path
	// instances the PBS client may open its session at.
	DataPath *pbscommon.DataPath `json:"-"`

	// ==================== BACKUP SETTINGS ====================
	// DefaultBackupMode is the org's preferred mode ("directory" or "machine")
	// as delivered by a provisioning profile. It seeds the UI's initial choice
	// on a freshly provisioned machine; it is NOT a policy and never overrides
	// what the machine has since chosen for itself.
	DefaultBackupMode string   `json:"default_backup_mode,omitempty"`
	BackupDir         string   `json:"backupdir,omitempty"`
	BackupID          string   `json:"backup-id,omitempty"`
	UseVSS            bool     `json:"usevss"`
	LastBackupDirs    []string `json:"last_backup_dirs,omitempty"` // Remember last used directories
	// UploadLimitMbps caps backup upload bandwidth in megabits/s (0 = unlimited).
	// Applied at the PBS session socket, so it covers all backup types.
	UploadLimitMbps float64 `json:"upload_limit_mbps,omitempty"`
	// DownloadLimitMbps caps restore/browse download bandwidth in megabits/s
	// (0 = unlimited). Enforced as ONE shared token bucket across all
	// concurrent chunk fetches, so prefetch parallelism cannot exceed it.
	DownloadLimitMbps float64 `json:"download_limit_mbps,omitempty"`

	// ==================== EMAIL NOTIFICATIONS ====================
	// ==================== CONTROL SERVER (NimbusControl) ====================
	// Empty ControlServerURL = standalone mode; every control-plane feature
	// becomes a no-op and local policy defaults to fully enabled.
	ControlServerURL   string `json:"control_server_url,omitempty"`
	ControlEnrollToken string `json:"control_enroll_token,omitempty"` // one-time; wiped after enrollment
	ControlAgentID     int64  `json:"control_agent_id,omitempty"`
	ControlSecret      string `json:"control_secret,omitempty"`  // sealed via encryptSecret (DEK/TPM)
	ControlCertFP      string `json:"control_cert_fp,omitempty"` // optional SHA-256 leaf pin

	ExchangeAware         bool   `json:"exchange_aware,omitempty"`          // run app-aware Exchange post-backup tasks; control-server togglable
	ExchangeLogTruncation bool   `json:"exchange_log_truncation,omitempty"` // truncate Exchange transaction logs after a successful backup; control-server togglable
	EmailFrom             string `json:"email_from,omitempty"`
	EmailTo               string `json:"email_to,omitempty"`
}

// atomicWriteFile writes data to path crash-safely: it writes a temp file in the
// same directory, fsyncs+closes it, then atomically renames it over path. A crash
// mid-write leaves the original intact instead of a truncated/half-written JSON
// (audit M-03). NOTE: this does NOT serialize concurrent GUI+service writers — a
// cross-process lock / single-writer is a separate fix for lost updates.
func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-"+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }() // no-op once the rename succeeds
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// getConfigDir returns the application's data directory, creating it if needed:
// C:\ProgramData\NimbusBackup on Windows, ~/.proxmox-backup-guardian
// elsewhere. Used as the parent for config.json, the restore cache, and any
// other persistent state.
//
// (It was api.DataDir while the console read the API token from this
// directory. The token went with V4-LOCAL-API P1, and the service is the only
// program that looks here again.)
func getConfigDir() (string, error) {
	configDir, err := dataDir()
	if err != nil {
		return "", err
	}
	// #nosec G703 -- ProgramData is a trusted Windows system environment variable, not user input
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return "", err
	}
	return configDir, nil
}

// dataDir names the data directory without creating it.
func dataDir() (string, error) {
	if programData := os.Getenv("ProgramData"); programData != "" {
		return filepath.Join(programData, "NimbusBackup"), nil
	}
	if systemDrive := os.Getenv("SystemDrive"); systemDrive != "" {
		// ProgramData unset (it has been seen in service contexts).
		return filepath.Join(systemDrive, "ProgramData", "NimbusBackup"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".proxmox-backup-guardian"), nil
}

func getConfigPath() (string, error) {
	dir, err := getConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

func LoadConfig() *Config {
	config := &Config{
		UseVSS:     true, // Default to VSS enabled on Windows
		PBSServers: make(map[string]*PBSServer),
	}

	configPath, err := getConfigPath()
	if err != nil {
		return config
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		// Config doesn't exist yet, return empty config
		return config
	}
	hardenExistingFile(configPath)

	if err := json.Unmarshal(data, config); err != nil {
		// Not "no configuration": an enrolled machine that came up like a new
		// one stopped checking in and lost its settings at the next save,
		// without a word. The file is kept for repair.
		reportStatePosture("config-damaged")
		writeErrorLog(fmt.Sprintf("[Config] config.json is damaged and could not be read (%v). It is kept as config.json.damaged; this computer runs without its settings, and no backup that needs them will run, until they are entered again or the file is restored", err))
		if err := os.Rename(configPath, configPath+".damaged"); err != nil {
			writeErrorLog(fmt.Sprintf("[Config] could not set the damaged config.json aside: %v", err))
		}
		return &Config{UseVSS: true, PBSServers: make(map[string]*PBSServer)}
	}

	// ==================== SECRETS AT REST (Phase 2) ====================
	// Decrypt stored secrets into memory. Values without the encv1 prefix are
	// legacy plaintext: note them so this load migrates the file to encrypted
	// form via the Save() below.
	needsSecretMigration := false
	migrate := func(v string) string {
		if v != "" && !isEncryptedSecret(v) {
			needsSecretMigration = true
		}
		return decryptSecret(v)
	}
	config.sealedSecret = config.Secret
	config.Secret = migrate(config.Secret)
	for _, s := range config.PBSServers {
		if s != nil {
			s.sealedSecret = s.Secret
			s.Secret = migrate(s.Secret)
		}
	}

	// ==================== AUTO-MIGRATION ====================
	// If legacy single PBS config exists (BaseURL not empty) and PBSServers is empty,
	// migrate to multi-PBS format automatically
	if config.BaseURL != "" && len(config.PBSServers) == 0 {
		// Create default PBS server from legacy config
		defaultPBS := &PBSServer{
			ID:              "default",
			Name:            "Serveur PBS Principal",
			BaseURL:         config.BaseURL,
			CertFingerprint: config.CertFingerprint,
			AuthID:          config.AuthID,
			Secret:          config.Secret,
			Datastore:       config.Datastore,
			Namespace:       config.Namespace,
			Description:     "Default PBS server (migrated from legacy config)",
		}

		// Initialize PBSServers map if nil
		if config.PBSServers == nil {
			config.PBSServers = make(map[string]*PBSServer)
		}

		config.PBSServers["default"] = defaultPBS
		config.DefaultPBSID = "default"

		// Save migrated config immediately
		_ = config.Save()
	}

	// Ensure PBSServers map is initialized
	if config.PBSServers == nil {
		config.PBSServers = make(map[string]*PBSServer)
	}

	// Persist the secrets-at-rest migration (Save() encrypts on write). Only
	// fires when a legacy plaintext secret was found, so steady-state loads
	// stay read-only.
	if needsSecretMigration {
		if err := config.Save(); err != nil {
			writeWarnLog(fmt.Sprintf("[Secrets] WARNING: failed to persist secret encryption migration: %v", err))
		} else {
			writeInfoLog("[Secrets] Migrated stored secrets to encrypted form (encv1)")
		}
	}

	return config
}

func (c *Config) Save() error {
	configPath, err := getConfigPath()
	if err != nil {
		return err
	}

	// Encrypt secrets on a COPY: the in-memory config stays plaintext (the
	// backup engines need the real values to authenticate to PBS), while the
	// file on disk only ever sees encv1 envelopes.
	onDisk := *c
	onDisk.Secret = sealForDisk(c.Secret, c.sealedSecret)
	if c.PBSServers != nil {
		onDisk.PBSServers = make(map[string]*PBSServer, len(c.PBSServers))
		for id, s := range c.PBSServers {
			if s == nil {
				continue
			}
			sc := *s
			sc.Secret = sealForDisk(s.Secret, s.sealedSecret)
			onDisk.PBSServers[id] = &sc
		}
	}

	data, err := json.MarshalIndent(&onDisk, "", "  ")
	if err != nil {
		return err
	}

	return writeServiceOnlyFile(configPath, data)
}

// sealForDisk is what the file holds for a secret: the value sealed, or the
// envelope that was read when it could not be opened. The master key can be out
// of reach for a moment (a TPM busy at boot); the empty value this left in
// memory used to be saved over the real one, and the PBS token was gone.
func sealForDisk(plain, sealed string) string {
	if plain == "" && isEncryptedSecret(sealed) && decryptSecret(sealed) == "" {
		return sealed
	}
	return encryptSecret(plain)
}

// openSecrets tries again to open what could not be opened at start.
func (c *Config) openSecrets() {
	if c.Secret == "" && isEncryptedSecret(c.sealedSecret) {
		c.Secret = decryptSecret(c.sealedSecret)
	}
	for _, s := range c.PBSServers {
		if s != nil && s.Secret == "" && isEncryptedSecret(s.sealedSecret) {
			s.Secret = decryptSecret(s.sealedSecret)
		}
	}
}

func (c *Config) Validate() error {
	// Validate BaseURL
	if c.BaseURL == "" {
		return errors.New(errServerURLRequired)
	}
	if err := security.ValidateURL(c.BaseURL); err != nil {
		return fmt.Errorf("%s :: %v", errInvalidURL, err)
	}

	// Validate AuthID
	if c.AuthID == "" {
		return errors.New(errAuthIDRequired)
	}
	if err := security.ValidateAuthID(c.AuthID); err != nil {
		return fmt.Errorf("%s :: %w", errInvalidAuthID, err)
	}

	// Validate Secret (non-empty check)
	if c.Secret == "" {
		return errors.New(errSecretRequired)
	}

	// Validate Datastore
	if c.Datastore == "" {
		return errors.New(errDatastoreRequired)
	}
	if err := security.ValidateDatastore(c.Datastore); err != nil {
		return fmt.Errorf("%s :: %w", errInvalidDatastore, err)
	}

	// Validate BackupID if present
	if c.BackupID != "" {
		if err := security.ValidateBackupID(c.BackupID); err != nil {
			return fmt.Errorf("%s :: %w", errInvalidBackupID, err)
		}
	}

	// Validate Certificate Fingerprint if present
	if c.CertFingerprint != "" {
		if err := security.ValidateFingerprint(c.CertFingerprint); err != nil {
			return fmt.Errorf("%s :: %w", errInvalidFingerprint, err)
		}
	}

	// Validate BackupDir if present
	if c.BackupDir != "" {
		if err := security.ValidatePath(c.BackupDir); err != nil {
			return fmt.Errorf("%s :: %w", errInvalidBackupDir, err)
		}
	}

	return nil
}

// ==================== MULTI-PBS HELPER METHODS ====================

// serverAssignedPBS reports whether the top-level PBS fields are the target the
// control server gave this machine (direct mode).
func (c *Config) serverAssignedPBS() bool {
	return c.ControlAgentID != 0 && c.PBSCredentialFor != nil && c.BaseURL != ""
}

// EffectivePBS returns a Config whose top-level PBS fields (BaseURL, AuthID,
// etc.) are the server backups go to.
//
// The control server's assignment wins. Without one the list wins, because the
// list is what Setup shows and edits: the top-level fields of an upgraded
// install, or of a machine that left its control server, are a copy nothing
// edits. They used to win whenever they were set, so a server changed in Setup
// was shown and tested there while backups kept going to the old one.
func (c *Config) EffectivePBS() *Config {
	if c.serverAssignedPBS() || len(c.PBSServers) == 0 {
		return c
	}
	pbs, err := c.GetPBSServer("")
	if err != nil {
		return c
	}
	cp := *c
	cp.BaseURL = pbs.BaseURL
	cp.CertFingerprint = pbs.CertFingerprint
	cp.AuthID = pbs.AuthID
	cp.Secret = pbs.Secret
	cp.Datastore = pbs.Datastore
	cp.Namespace = pbs.Namespace
	return &cp
}

// GetPBSServer returns a PBS server by ID, or the default if ID is empty
func (c *Config) GetPBSServer(id string) (*PBSServer, error) {
	// If no ID specified, use default
	if id == "" {
		id = c.DefaultPBSID
	}

	// If still empty and only one server exists, use it
	if id == "" && len(c.PBSServers) == 1 {
		for _, pbs := range c.PBSServers {
			return pbs, nil
		}
	}

	// If still empty, return error
	if id == "" {
		return nil, errors.New(errNoPBSServer)
	}

	// Get server by ID
	pbs, exists := c.PBSServers[id]
	if !exists {
		return nil, fmt.Errorf("%s :: %s", errServerNotFound, id)
	}

	return pbs, nil
}

// AddPBSServer adds a new PBS server to the configuration
func (c *Config) AddPBSServer(pbs *PBSServer) error {
	if err := pbs.Validate(); err != nil {
		return err
	}

	if c.PBSServers == nil {
		c.PBSServers = make(map[string]*PBSServer)
	}

	// Check if ID already exists
	if _, exists := c.PBSServers[pbs.ID]; exists {
		return fmt.Errorf("%s :: %s", errServerIDExists, pbs.ID)
	}

	c.PBSServers[pbs.ID] = pbs

	// If this is the first server, set it as default
	if len(c.PBSServers) == 1 {
		c.DefaultPBSID = pbs.ID
	}

	return c.Save()
}

// UpdatePBSServer updates an existing PBS server
func (c *Config) UpdatePBSServer(pbs *PBSServer) error {
	if err := pbs.Validate(); err != nil {
		return err
	}

	if _, exists := c.PBSServers[pbs.ID]; !exists {
		return fmt.Errorf("%s :: %s", errServerNotFound, pbs.ID)
	}

	c.PBSServers[pbs.ID] = pbs
	return c.Save()
}

// DeletePBSServer removes a PBS server from the configuration
func (c *Config) DeletePBSServer(id string) error {
	if _, exists := c.PBSServers[id]; !exists {
		return fmt.Errorf("%s :: %s", errServerNotFound, id)
	}

	delete(c.PBSServers, id)

	// If we deleted the default server, pick a new default
	if c.DefaultPBSID == id {
		if len(c.PBSServers) > 0 {
			// Pick the first available server as new default
			for newDefaultID := range c.PBSServers {
				c.DefaultPBSID = newDefaultID
				break
			}
		} else {
			c.DefaultPBSID = ""
		}
	}
	// With the list empty the top-level copy would be used again, and copied
	// back into the list at the next start.
	if len(c.PBSServers) == 0 && !c.serverAssignedPBS() {
		c.BaseURL, c.AuthID, c.Secret, c.sealedSecret = "", "", "", ""
		c.Datastore, c.Namespace, c.CertFingerprint = "", "", ""
	}

	return c.Save()
}

// ListPBSServers returns all configured PBS servers
func (c *Config) ListPBSServers() []*PBSServer {
	servers := make([]*PBSServer, 0, len(c.PBSServers))
	for _, pbs := range c.PBSServers {
		servers = append(servers, pbs)
	}
	return servers
}

// SetDefaultPBS sets the default PBS server ID
func (c *Config) SetDefaultPBS(id string) error {
	if _, exists := c.PBSServers[id]; !exists {
		return fmt.Errorf("%s :: %s", errServerNotFound, id)
	}

	c.DefaultPBSID = id
	return c.Save()
}
