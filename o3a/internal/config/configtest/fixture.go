// Package configtest holds the configuration the tests run against.
//
// Tests must not depend on the built-in configuration (config.default.json): that file is
// meant to be edited when environments or tenants come and go, and such an edit should not
// break a test. This fixture is the stable stand-in. It deliberately does not import the config
// package, so that package's own tests can use it without an import cycle.
package configtest

import "testing"

// UseHome makes dir the user's home directory for the rest of the test, on every system:
// o3a keeps its configuration and output in ~/.o3a, and tests must never touch the real one.
//
// Go looks the home directory up differently per system (HOME on Linux and macOS,
// USERPROFILE on Windows, home on Plan 9), so setting HOME alone only works on Unix.
func UseHome(t testing.TB, dir string) {
	t.Helper()
	for _, name := range []string{"HOME", "USERPROFILE", "home"} {
		t.Setenv(name, dir)
	}
}

// JSON is a configuration with the shape tests rely on:
//
//   - four environments in this order: dev, tst, act, prd;
//   - prd is the only protected one, tst the only one with purging enabled;
//   - act has the tenants fxc, mck, dmo (in that order); every environment has fxc.
//     All three are made-up hospitals: Faux Care, Mock Clinic and Demo Hospital;
//   - every environment has a platform store; only act has a Backoffice.
//
// None of the URLs exist; tests that talk to a store inject fake clients.
const JSON = `{
  "environments": [
    {
      "name": "dev",
      "platformUrl": "https://platform.dev.example",
      "tenants": [
        {"name": "fxc", "orcaUrl": "https://fxc.orca.dev.example"}
      ]
    },
    {
      "name": "tst",
      "allowPurge": true,
      "platformUrl": "https://platform.tst.example",
      "tenants": [
        {"name": "fxc", "orcaUrl": "https://fxc.orca.tst.example"}
      ]
    },
    {
      "name": "act",
      "platformUrl": "https://platform.act.example",
      "backofficeUrl": "https://backoffice.act.example/",
      "tenants": [
        {"name": "fxc", "orcaUrl": "https://fxc.orca.act.example"},
        {"name": "mck", "orcaUrl": "https://mck.orca.act.example"},
        {"name": "dmo", "orcaUrl": "https://dmo.orca.act.example"}
      ]
    },
    {
      "name": "prd",
      "protected": true,
      "platformUrl": "https://platform.prd.example",
      "tenants": [
        {"name": "fxc", "orcaUrl": "https://fxc.orca.prd.example"}
      ]
    }
  ]
}`
