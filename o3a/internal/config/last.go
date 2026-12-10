package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Last is the environment and tenant that were open most recently.
type Last struct {
	Env    string `json:"env"`
	Tenant string `json:"tenant"`
}

func lastPath() string { return filepath.Join(Dir(), "last.json") }

// LoadLast returns what SaveLast stored, or the zero value when there is nothing (usable).
func LoadLast() Last {
	var last Last
	if data, err := os.ReadFile(lastPath()); err == nil {
		_ = json.Unmarshal(data, &last)
	}
	return last
}

// SaveLast remembers the environment and tenant in ~/.o3a/last.json, so the next start can
// open them straight away.
func SaveLast(env, tenant string) error {
	data, err := json.Marshal(Last{Env: env, Tenant: tenant})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return err
	}
	return os.WriteFile(lastPath(), data, 0o600)
}

// Valid reports whether last names an environment and tenant of this configuration.
func (c *Config) Valid(last Last) bool {
	e := c.Env(last.Env)
	return e != nil && e.Tenant(last.Tenant) != nil
}
