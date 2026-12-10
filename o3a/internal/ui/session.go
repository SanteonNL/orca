package ui

import (
	"fmt"
	"net/url"
	"strings"

	"o3a/internal/browser"
	"o3a/internal/config"
	"o3a/internal/fhir"
)

// Session is the state every page shares: which environment and tenant are open, the clients
// for their stores, and the one place that decides whether modifying data is allowed.
type Session struct {
	Cfg         *config.Config
	Env, Tenant string
	Orca        *fhir.Client // nil until connected (or when connecting failed, see ConnectErr)
	ConnectErr  error

	// AllowProtectedWrites is --allow-protected-writes: without it, environments the
	// configuration marks as protected are strictly read-only.
	AllowProtectedWrites bool
	// BackupRoot is backupDir from the configuration: where a hard delete or a purge keeps a copy
	// of what it removes. "" when not configured: then nothing is ever written locally, and hard
	// deletes and purges say so in their confirmation phrase. Updates and soft deletes never
	// write locally; the store's history keeps the previous versions.
	BackupRoot string

	// Client factories; swappable in tests.
	NewClient         func(env, tenant string) (*fhir.Client, error)
	NewPlatformClient func(env string) (*fhir.Client, error)
	// OpenURL opens a page in the user's web browser; swappable in tests.
	OpenURL func(url string) error

	platform *fhir.Client // platform store of Env, opened on first use
}

func newSession(cfg *config.Config) *Session {
	return &Session{
		Cfg:        cfg,
		BackupRoot: cfg.BackupDir,
		OpenURL:    browser.Open,
		NewClient: func(env, tenant string) (*fhir.Client, error) {
			e := cfg.Env(env)
			if e == nil || e.Tenant(tenant) == nil {
				return nil, fmt.Errorf("no ORCA store for env %q / tenant %q in the configuration", env, tenant)
			}
			return fhir.NewClient(e.Tenant(tenant).OrcaURL), nil
		},
		NewPlatformClient: func(env string) (*fhir.Client, error) {
			e := cfg.Env(env)
			if e == nil || e.PlatformURL == "" {
				return nil, fmt.Errorf("no platform store (platformUrl) configured for env %q", env)
			}
			return fhir.NewClient(e.PlatformURL), nil
		},
	}
}

// connect switches to another environment/tenant. The platform client is dropped: it differs per env.
func (s *Session) connect(env, tenant string) {
	s.Env, s.Tenant, s.platform = env, tenant, nil
	s.Orca, s.ConnectErr = s.NewClient(env, tenant)
	if s.Orca != nil {
		s.Orca.AllowWrites = s.WritesAllowedIn(env)
	}
}

// Platform returns the client for the current environment's platform store, opening it on first
// use. It gets the same write gate as the ORCA client for updates, and can never delete.
func (s *Session) Platform() (*fhir.Client, error) {
	if s.platform == nil {
		client, err := s.NewPlatformClient(s.Env)
		if err != nil {
			return nil, err
		}
		client.AllowWrites = s.WritesAllowedIn(s.Env)
		client.ForbidDelete = true               // nothing in the platform store is ever deleted by o3a
		client.UpdateOnly = []string{"CarePlan"} // and only CarePlans are ever changed there, never Tasks
		s.platform = client
	}
	return s.platform, nil
}

// KeepsBackups reports whether hard deletes and purges keep a copy (backupDir is configured).
func (s *Session) KeepsBackups() bool { return s.BackupRoot != "" }

// IrreversiblePhrase is the confirmation phrase of an action that removes data from the store
// for good (hard delete, purge): Phrase(verb), plus " without backup" when no copy is kept.
func (s *Session) IrreversiblePhrase(verb string) string {
	if s.KeepsBackups() {
		return s.Phrase(verb)
	}
	return s.Phrase(verb) + " without backup"
}

// BackofficeCarePlanURL is the page of a platform CarePlan in the Backoffice web application of
// the current environment: <backofficeUrl>/careplans/<id>. It fails when the configuration
// has no backofficeUrl for the environment.
func (s *Session) BackofficeCarePlanURL(carePlanID string) (string, error) {
	e := s.Cfg.Env(s.Env)
	if e == nil || e.BackofficeURL == "" {
		return "", fmt.Errorf(`no Backoffice configured for %s: set "backofficeUrl" for that environment in the configuration`, s.Env)
	}
	return e.BackofficeURL + "/careplans/" + url.PathEscape(carePlanID), nil
}

// Protected reports whether env is marked "protected" in the configuration.
// An environment that is not in the configuration counts as protected.
func (s *Session) Protected(env string) bool {
	e := s.Cfg.Env(env)
	return e == nil || e.Protected
}

// WritesAllowedIn reports whether modifying features are enabled for env. Protected
// environments are read-only unless o3a was started with --allow-protected-writes.
func (s *Session) WritesAllowedIn(env string) bool {
	return !s.Protected(env) || s.AllowProtectedWrites
}

// WritesAllowed is WritesAllowedIn for the current environment.
func (s *Session) WritesAllowed() bool { return s.WritesAllowedIn(s.Env) }

// PurgeAllowed reports whether hard-deleting soft-deleted Patients is available: the current
// environment must enable it in the configuration ("allowPurge") and pass the write gate.
func (s *Session) PurgeAllowed() bool {
	e := s.Cfg.Env(s.Env)
	return e != nil && e.AllowPurge && s.WritesAllowed()
}

// WritesDisabledStatus is the status-line message shown when a modifying action is refused.
func (s *Session) WritesDisabledStatus(what string) string {
	return "[red]" + what + " is disabled in " + s.Env + " (protected).[-] Restart o3a with --allow-protected-writes to enable it."
}

// Phrase is what must be typed to confirm a modifying action; protected environments add
// their name: "delete" becomes "delete prd".
func (s *Session) Phrase(verb string) string {
	if s.Protected(s.Env) {
		return verb + " " + s.Env
	}
	return verb
}

// ModeLabel describes the write mode for the header.
func (s *Session) ModeLabel() string {
	switch {
	case s.Env == "":
		return "n/a"
	case !s.WritesAllowed():
		return "[green]read-only[-] (protected; --allow-protected-writes to enable deleting)"
	case s.Protected(s.Env):
		return "[red::b]" + strings.ToUpper(s.Env) + " WRITES ENABLED[-:-:-]"
	}
	return "read-write"
}

// OrcaLabel and PlatformLabel name the store a resource was read from, for titles.
func (s *Session) OrcaLabel() string     { return " (ORCA " + s.Env + "/" + s.Tenant + ")" }
func (s *Session) PlatformLabel() string { return " (platform " + s.Env + ")" }
