// o3a is a k9s-style terminal browser for ORCA FHIR data.
//
// Environments, tenants and their FHIR endpoints come from the configuration file in the user's
// home directory, ~/.o3a/config.json (see internal/config); nothing is built in. Modifying features (deleting) are disabled in environments marked
// "protected" unless o3a is started with --allow-protected-writes.
package main

import (
	"flag"
	"fmt"
	"o3a/internal/config"
	"o3a/internal/ui"
	"o3a/internal/ui/pages"
	"os"
	"strings"
)

func main() {
	configPath := flag.String("config", "", "configuration file to use instead of ~/.o3a/config.json (also: $O3A_CONFIG)")
	initCfg := flag.Bool("init-config", false, "write a configuration template to ~/.o3a/config.json to fill in, then exit")
	env := flag.String("env", "", "environment from the configuration; prompted when omitted")
	tenant := flag.String("tenant", "", "tenant of that environment; prompted when omitted")
	pick := flag.Bool("pick", false, "ask for the environment and tenant instead of reopening the last ones")
	var allowWrites bool
	flag.BoolVar(&allowWrites, "allow-protected-writes", false,
		"enable deleting/modifying data in environments the configuration marks as protected")
	flag.BoolVar(&allowWrites, "allow-prd-writes", false, "alias for --allow-protected-writes")
	flag.Parse()

	if *initCfg {
		path, err := config.Init()
		if err != nil {
			fatal("%v", err)
		}
		fmt.Println("Wrote", path)
		return
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		fatal("%v", err)
	}

	var e *config.Environment
	if *env != "" {
		if e = cfg.Env(*env); e == nil {
			fatal("unknown environment %q (config %s has %s)", *env, cfg.Source, strings.Join(cfg.EnvNames(), "|"))
		}
	}
	if *tenant != "" && e == nil {
		fatal("--tenant requires --env")
	}
	if *tenant != "" && e.Tenant(*tenant) == nil {
		fatal("tenant %q is not available in %s (config %s has %s)", *tenant, *env, cfg.Source, strings.Join(e.TenantNames(), "|"))
	}

	app := ui.New(cfg)
	app.Session.AllowProtectedWrites = allowWrites
	pages.Install(app)
	// Remember what gets opened, and without --env start where the last session was: the picker
	// is one key (<c>) away.
	app.OnConnect = func(env, tenant string) { _ = config.SaveLast(env, tenant) }
	last := config.LoadLast()
	switch {
	case *tenant != "":
		app.Connect(*env, *tenant)
	case *env != "":
		app.PickTenant(*env)
	case !*pick && cfg.Valid(last):
		app.Connect(last.Env, last.Tenant)
	default:
		app.PickEnv()
	}
	if err := app.Run(); err != nil {
		fatal("%v", err)
	}
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "o3a: "+format+"\n", args...)
	os.Exit(1)
}
