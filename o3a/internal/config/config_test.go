package config

import (
	"encoding/json"
	"o3a/internal/config/configtest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDirIsDotO3aInHome(t *testing.T) {
	home := t.TempDir()
	configtest.UseHome(t, home)
	if got, want := Dir(), filepath.Join(home, ".o3a"); got != want {
		t.Errorf("Dir() = %q, want %q", got, want)
	}
}

// The template --init-config writes must itself be a loadable configuration.
func TestTemplateIsValid(t *testing.T) {
	cfg, err := Parse([]byte(Template), "template")
	if err != nil {
		t.Fatalf("template is invalid: %v", err)
	}
	if e := cfg.Env("prd"); e == nil || !e.Protected {
		t.Error("the template should show a protected environment")
	}
}

// What the settings of an environment mean is checked against the fixture, not the built-in file.
func TestParseReadsEnvironmentsAndTheirSettings(t *testing.T) {
	cfg, err := Parse([]byte(configtest.JSON), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(cfg.EnvNames(), " "); got != "dev tst act prd" {
		t.Errorf("environments = %q (file order must be kept)", got)
	}
	for _, e := range cfg.Environments {
		if e.Protected != (e.Name == "prd") || e.AllowPurge != (e.Name == "tst") {
			t.Errorf("%s: protected=%v allowPurge=%v", e.Name, e.Protected, e.AllowPurge)
		}
		if e.PlatformURL != "https://platform."+e.Name+".example" {
			t.Errorf("%s: platformUrl = %q", e.Name, e.PlatformURL)
		}
	}
	if got := strings.Join(cfg.Env("act").TenantNames(), " "); got != "fxc mck dmo" {
		t.Errorf("act tenants = %q", got)
	}
	if got := cfg.Env("act").Tenant("fxc").OrcaURL; got != "https://fxc.orca.act.example" {
		t.Errorf("act/fxc orcaUrl = %q", got)
	}
	if cfg.Env("nope") != nil || cfg.Env("act").Tenant("nope") != nil {
		t.Error("unknown environment or tenant must be nil")
	}
}

func TestConfigIsLoadedFromTheO3aDirectoryInHome(t *testing.T) {
	home := t.TempDir()
	configtest.UseHome(t, home)
	t.Setenv("O3A_CONFIG", "")
	path := filepath.Join(home, ".o3a", "config.json")

	// Nothing is built in: without a file there is no configuration, and the error says where
	// one belongs.
	if _, err := Load(""); err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "--init-config") {
		t.Fatalf("Load without a config file = %v, want an error naming %s", err, path)
	}

	// --init-config puts a template there, which loads.
	if got, err := Init(); err != nil || got != path {
		t.Fatalf("Init = %q, %v", got, err)
	}
	cfg, err := Load("")
	if err != nil || cfg.Source != path {
		t.Fatalf("Load after init: source %q, err %v", cfg.Source, err)
	}

	// That file is the configuration: an edit to it is what gets loaded, and it is never overwritten.
	edited := []byte(`{"environments":[{"name":"mine","tenants":[{"name":"t","orcaUrl":"https://t.example"}]}]}`)
	if err := os.WriteFile(path, edited, 0o600); err != nil {
		t.Fatal(err)
	}
	if cfg, err = Load(""); err != nil || strings.Join(cfg.EnvNames(), " ") != "mine" {
		t.Fatalf("Load did not use the edited ~/.o3a/config.json: %v, %v", cfg, err)
	}
	if _, err := Init(); err == nil {
		t.Error("Init overwrote an existing config")
	}
	if now, _ := os.ReadFile(path); string(now) != string(edited) {
		t.Error("the user's config was changed")
	}

	// Only config.json counts: a file with another name in that directory is not picked up.
	os.Remove(path)
	other := filepath.Join(home, ".o3a", "config.default.json")
	os.WriteFile(other, edited, 0o600)
	if _, err := Load(""); err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("Load with only config.default.json = %v, want the no-configuration error", err)
	}
	os.Remove(other)
	if err := os.WriteFile(path, edited, 0o600); err != nil {
		t.Fatal(err)
	}

	// A custom file: other names, order kept, an extra protected environment, trailing slash trimmed.
	custom := filepath.Join(home, "custom.json")
	os.WriteFile(custom, []byte(`{"environments":[
	  {"name":"sandbox","tenants":[{"name":"one","orcaUrl":"https://one.example/"}]},
	  {"name":"live","protected":true,"platformUrl":"https://platform.example",
	   "tenants":[{"name":"b","orcaUrl":"https://b.example"},{"name":"a","orcaUrl":"https://a.example"}]}]}`), 0o600)
	t.Setenv("O3A_CONFIG", custom)
	if cfg, err = Load(""); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(cfg.EnvNames(), " "); got != "sandbox live" {
		t.Errorf("environments = %q", got)
	}
	if got := strings.Join(cfg.Env("live").TenantNames(), " "); got != "b a" {
		t.Errorf("tenants = %q (file order must be kept)", got)
	}
	if got := cfg.Env("sandbox").Tenant("one").OrcaURL; got != "https://one.example" {
		t.Errorf("orcaUrl = %q", got)
	}
	// --config wins over $O3A_CONFIG.
	if cfg, err = Load(path); err != nil || cfg.Source != path || cfg.Env("mine") == nil {
		t.Errorf("--config did not take precedence: source %q, err %v", cfg.Source, err)
	}

	// Mistakes are rejected rather than guessed at.
	for name, bad := range map[string]string{
		"typo in protected": `{"environments":[{"name":"prd","protcted":true,"tenants":[{"name":"a","orcaUrl":"https://a.example"}]}]}`,
		"http url":          `{"environments":[{"name":"x","tenants":[{"name":"a","orcaUrl":"http://a.example"}]}]}`,
		"duplicate env":     `{"environments":[{"name":"x","tenants":[{"name":"a","orcaUrl":"https://a.example"}]},{"name":"x","tenants":[{"name":"a","orcaUrl":"https://a.example"}]}]}`,
		"no tenants":        `{"environments":[{"name":"x","tenants":[]}]}`,
		"no environments":   `{"environments":[]}`,
	} {
		if _, err := Parse([]byte(bad), "test"); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestLastEnvironmentIsRemembered(t *testing.T) {
	home := t.TempDir()
	configtest.UseHome(t, home)
	cfg, err := Parse([]byte(configtest.JSON), "fixture")
	if err != nil {
		t.Fatal(err)
	}

	// Nothing stored yet: nothing to reopen.
	if last := LoadLast(); last != (Last{}) || cfg.Valid(last) {
		t.Errorf("LoadLast without a file = %+v", last)
	}
	if err := SaveLast("act", "fxc"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".o3a", "last.json")); err != nil {
		t.Errorf("not stored in ~/.o3a: %v", err)
	}
	if last := LoadLast(); last != (Last{Env: "act", Tenant: "fxc"}) || !cfg.Valid(last) {
		t.Errorf("LoadLast = %+v", last)
	}

	// What was remembered may no longer exist in the configuration: then it is not reopened.
	for _, gone := range []Last{{"act", "nope"}, {"nope", "fxc"}, {"act", ""}} {
		if cfg.Valid(gone) {
			t.Errorf("%+v counts as valid", gone)
		}
	}
	// A damaged file is the same as none.
	os.WriteFile(filepath.Join(home, ".o3a", "last.json"), []byte("{not json"), 0o600)
	if last := LoadLast(); cfg.Valid(last) {
		t.Errorf("damaged file gave %+v", last)
	}
}

// The home directory lookup differs per system; UseHome has to cover all of them, or these
// tests would read and write the real ~/.o3a of whoever runs them on Windows.
func TestUseHomeRedirectsTheHomeDirectoryOnEverySystem(t *testing.T) {
	home := t.TempDir()
	configtest.UseHome(t, home)
	got, err := os.UserHomeDir()
	if err != nil || got != home {
		t.Fatalf("os.UserHomeDir() = %q, %v; want %q", got, err, home)
	}
	for _, name := range []string{"HOME", "USERPROFILE"} { // what Unix and Windows read
		if os.Getenv(name) != home {
			t.Errorf("%s is not redirected", name)
		}
	}
	if Dir() != filepath.Join(home, ".o3a") {
		t.Errorf("Dir() = %q", Dir())
	}
}

// The old name of platformUrl is refused with a message that says what to do.
func TestTheOldDomainURLKeyIsExplained(t *testing.T) {
	_, err := Parse([]byte(`{"environments":[{"name":"x","domainUrl":"https://p.example","tenants":[{"name":"a","orcaUrl":"https://a.example"}]}]}`), "old.json")
	if err == nil || !strings.Contains(err.Error(), `"domainUrl" is now called "platformUrl"`) {
		t.Errorf("err = %v", err)
	}
}

// backupDir is optional; when set it must be an absolute path.
func TestBackupDir(t *testing.T) {
	cfg, err := Parse([]byte(`{"environments":[{"name":"x","tenants":[{"name":"a","orcaUrl":"https://a.example"}]}]}`), "test")
	if err != nil || cfg.BackupDir != "" {
		t.Fatalf("without backupDir: %v, %q", err, cfg.BackupDir)
	}
	abs := filepath.Join(t.TempDir(), "backups") + string(filepath.Separator)
	raw, _ := json.Marshal(map[string]any{"backupDir": abs, "environments": []any{map[string]any{"name": "x", "tenants": []any{map[string]any{"name": "a", "orcaUrl": "https://a.example"}}}}})
	if cfg, err = Parse(raw, "test"); err != nil || cfg.BackupDir != filepath.Clean(abs) {
		t.Errorf("absolute backupDir: %v, %q", err, cfg.BackupDir)
	}
	if _, err := Parse([]byte(`{"backupDir":"backups","environments":[{"name":"x","tenants":[{"name":"a","orcaUrl":"https://a.example"}]}]}`), "test"); err == nil || !strings.Contains(err.Error(), "absolute path") {
		t.Errorf("relative backupDir: err = %v", err)
	}
}
