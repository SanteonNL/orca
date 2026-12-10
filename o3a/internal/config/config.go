// Package config loads the environments, tenants and their FHIR endpoints.
package config

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Template is what --init-config writes: the shape of a configuration, with placeholders.
// There is no built-in configuration: which environments and stores exist is not part of the
// program, it is in the user's own file.
const Template = `{
  "backupDir": "",
  "environments": [
    {
      "name": "tst",
      "protected": false,
      "allowPurge": false,
      "platformUrl": "https://REPLACE-platform-store.fhir.azurehealthcareapis.com",
      "backofficeUrl": "https://REPLACE-backoffice.example.com",
      "tenants": [
        {
          "name": "tenant1",
          "orcaUrl": "https://REPLACE-orca-store.fhir.azurehealthcareapis.com"
        }
      ]
    },
    {
      "name": "prd",
      "protected": true,
      "platformUrl": "https://REPLACE-platform-store.fhir.azurehealthcareapis.com",
      "tenants": [
        {
          "name": "tenant1",
          "orcaUrl": "https://REPLACE-orca-store.fhir.azurehealthcareapis.com"
        }
      ]
    }
  ]
}
`

// Config lists the environments o3a can connect to. See Template for the format.
type Config struct {
	// BackupDir is where a hard delete or a purge keeps a copy of what it removes: the only
	// local copy of patient data o3a ever makes. Optional; it must be an absolute path, on a disk
	// that is not synced or replicated. Without it, hard deletes and purges keep no copy, and the
	// typed confirmation says so ("... without backup").
	BackupDir    string         `json:"backupDir"`
	Environments []*Environment `json:"environments"`

	Source string `json:"-"` // where it was loaded from, for messages
}

// Environment is one deployment stage (dev, tst, ...), shown in the order of the file.
type Environment struct {
	Name string `json:"name"`
	// Protected environments are read-only unless o3a is started with --allow-protected-writes;
	// they are shown in red and deleting needs the environment name in the confirmation phrase.
	Protected bool `json:"protected"`
	// AllowPurge enables hard-deleting soft-deleted Patients in this environment's ORCA stores.
	// Off unless set; meant for test environments. The write gate above still applies.
	AllowPurge bool `json:"allowPurge"`
	// PlatformURL is the platform FHIR store of this environment (used for platform CarePlans). Optional.
	PlatformURL string `json:"platformUrl"`
	// BackofficeURL is the root of the Backoffice web application for this environment, e.g.
	// https://backoffice.test.example.com. Optional; needed to open a platform CarePlan there.
	BackofficeURL string    `json:"backofficeUrl"`
	Tenants       []*Tenant `json:"tenants"`
}

// Tenant is one ORCA FHIR store within an environment.
type Tenant struct {
	Name    string `json:"name"`
	OrcaURL string `json:"orcaUrl"`
}

func (c *Config) EnvNames() []string {
	names := make([]string, len(c.Environments))
	for i, e := range c.Environments {
		names[i] = e.Name
	}
	return names
}

// Env returns the named environment, or nil.
func (c *Config) Env(name string) *Environment {
	for _, e := range c.Environments {
		if e.Name == name {
			return e
		}
	}
	return nil
}

func (e *Environment) TenantNames() []string {
	names := make([]string, len(e.Tenants))
	for i, t := range e.Tenants {
		names[i] = t.Name
	}
	return names
}

// Tenant returns the named tenant, or nil.
func (e *Environment) Tenant(name string) *Tenant {
	for _, t := range e.Tenants {
		if t.Name == name {
			return t
		}
	}
	return nil
}

// Dir is o3a's own directory, ~/.o3a: the user's config file and all output (backups) live there.
func Dir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ".o3a" // no home directory known: fall back to the current directory
	}
	return filepath.Join(home, ".o3a")
}

// UserPath is where the configuration lives: ~/.o3a/config.json.
func UserPath() string {
	return filepath.Join(Dir(), "config.json")
}

// Load finds and parses the configuration. It is loaded from o3a's own directory in the
// user's home directory:
//
//	~/.o3a/config.json
//
// Nothing is built in: without such a file o3a does not start, and says where to put one.
// Two overrides exist for running with another file: the path given with --config, else the
// path in $O3A_CONFIG.
func Load(explicitPath string) (*Config, error) {
	path := explicitPath
	if path == "" {
		path = os.Getenv("O3A_CONFIG")
	}
	if path == "" {
		path = UserPath()
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("no configuration found: create %s (o3a --init-config writes a template to fill in)", path)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}
	return Parse(data, path)
}

func Parse(data []byte, source string) (*Config, error) {
	cfg := &Config{Source: source}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields() // a misspelled "protected" must not silently unprotect an environment
	if err := dec.Decode(cfg); err != nil {
		if strings.Contains(err.Error(), `unknown field "domainUrl"`) {
			return nil, fmt.Errorf(`config %s: "domainUrl" is now called "platformUrl": rename it in every environment`, source)
		}
		return nil, fmt.Errorf("config %s: %w", source, err)
	}
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("config %s: %w", source, err)
	}
	return cfg, nil
}

func (c *Config) validate() error {
	if c.BackupDir != "" {
		if !filepath.IsAbs(c.BackupDir) {
			return fmt.Errorf("backupDir %q must be an absolute path", c.BackupDir)
		}
		c.BackupDir = filepath.Clean(c.BackupDir)
	}
	if len(c.Environments) == 0 {
		return errors.New("no environments defined")
	}
	seenEnv := map[string]bool{}
	for _, e := range c.Environments {
		if e == nil || !validName(e.Name) {
			return fmt.Errorf("environment name %q is invalid (use letters, digits, - and _)", nameOf(e))
		}
		if seenEnv[e.Name] {
			return fmt.Errorf("environment %q is defined twice", e.Name)
		}
		seenEnv[e.Name] = true
		if e.BackofficeURL != "" {
			u, err := cleanURL(e.BackofficeURL)
			if err != nil {
				return fmt.Errorf("environment %q: backofficeUrl: %w", e.Name, err)
			}
			e.BackofficeURL = u
		}
		if e.PlatformURL != "" {
			u, err := cleanURL(e.PlatformURL)
			if err != nil {
				return fmt.Errorf("environment %q: platformUrl: %w", e.Name, err)
			}
			e.PlatformURL = u
		}
		if len(e.Tenants) == 0 {
			return fmt.Errorf("environment %q has no tenants", e.Name)
		}
		seenTenant := map[string]bool{}
		for _, t := range e.Tenants {
			if t == nil || !validName(t.Name) {
				return fmt.Errorf("environment %q: tenant name is missing or invalid", e.Name)
			}
			if seenTenant[t.Name] {
				return fmt.Errorf("environment %q: tenant %q is defined twice", e.Name, t.Name)
			}
			seenTenant[t.Name] = true
			u, err := cleanURL(t.OrcaURL)
			if err != nil {
				return fmt.Errorf("environment %q, tenant %q: orcaUrl: %w", e.Name, t.Name, err)
			}
			t.OrcaURL = u
		}
	}
	return nil
}

func nameOf(e *Environment) string {
	if e == nil {
		return ""
	}
	return e.Name
}

func validName(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// cleanURL checks a base URL and strips trailing slashes. Only https is accepted: a FHIR base
// receives the bearer token, and the Backoffice shows patient data.
func cleanURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("%q is not a valid URL", raw)
	}
	if u.Scheme != "https" {
		return "", fmt.Errorf("%q must use https", raw)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%q must not contain a query or fragment", raw)
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// Init writes Template to ~/.o3a/config.json, to be filled in. It never overwrites.
func Init() (string, error) {
	path := UserPath()
	if _, err := os.Stat(path); err == nil {
		return path, fmt.Errorf("%s already exists; edit or remove it", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return path, err
	}
	return path, os.WriteFile(path, []byte(Template), 0o600)
}
