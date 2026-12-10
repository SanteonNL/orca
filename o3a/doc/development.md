# Development

This page gets a developer from a fresh checkout to making a change safely. [CLAUDE.md](../CLAUDE.md) is the detailed reference for the code, with the layout, hard rules and conventions. Read it before your first change.

## Prerequisites

| Tool | Why | Install |
|---|---|---|
| Go 1.27.4 or newer | build and test | [go.dev/dl](https://go.dev/dl/). With Go 1.21 or newer already installed, `go` downloads 1.27.4 by itself when it reads `go.mod`. Some Linux packages turn that off (`GOTOOLCHAIN=local`). Then install 1.27.4 yourself. |
| git | the source | |
| VS Code with the [Go extension](https://marketplace.visualstudio.com/items?itemName=golang.go) | optional: editing and debugging | The extension offers to install `gopls` and Delve (`dlv`). |
| Delve | optional: debugging outside VS Code | `go install github.com/go-delve/delve/cmd/dlv@latest` |
| Azure CLI (`az`) and access to the stores | only to run o3a against real stores | See [Getting started](getting-started.md#what-you-need). |

You don't need Azure access to build, test or change o3a. Everything runs against in-memory fake stores.

## First run: no access needed

From the `o3a` directory:

```bash
go test ./...                  # every test, about 6 seconds
go vet ./...
go build -o o3a . && ./o3a     # without ~/.o3a/config.json it stops and tells you how to create one
```

To see the screens without access to any store, look at the documentation. Every screenshot in [doc/images](images/) also has a plain-text copy (`.txt`), and the [user documentation](README.md) shows them in context.

## How the code is organised

o3a is one Go module. Its packages under `internal/` depend on each other in one direction only: `ui` → `platform` → `orca` → `fhir`.

| Package | What it holds |
|---|---|
| `fhir` | Talking to a FHIR store: tokens from `az`, requests, paging, and the write guard that refuses changes unless they are allowed |
| `orca` | Knowledge of ORCA data and the rules: how resources relate, what may be deleted, how a Task's status changes. ORCA is the main target, so what both stores share lives here too. |
| `platform` | Knowledge of the platform store: a patient's CarePlans, the event-basedOn link to ORCA Tasks, and the changes that touch both stores (move, retarget, a CarePlan's status) |
| `ui` | The frame around the pages: header, status line, page stack, environment/tenant pickers, help |
| `ui/pages` | One file per screen, plus the screen tests |
| `config` | Loading `~/.o3a/config.json` |
| `fakefhir` | The fake ORCA and platform stores the tests run against |

The "Where each feature lives" table in [CLAUDE.md](../CLAUDE.md#where-each-feature-lives) says which files to open for each feature.

## Running against real stores

1. Create your configuration with `./o3a --init-config` and fill in the store URLs. See [Configuration](configuration.md).
2. Run `az login` with an account that has access to those stores.
3. Start in a test environment: `./o3a --env tst --tenant <tenant>`.

Things to know before you do:

- **Changes are real.** In every environment that is not protected, o3a changes and deletes data after a typed confirmation. When trying out a change, use a test environment and data you created yourself.
- **Protected environments are read-only** unless o3a is started with `--allow-protected-writes`. Don't use that flag while developing.
- **o3a keeps no local copy of patient data**, with one exception: a hard delete or purge writes a backup into `backupDir`, when the configuration sets one. Never point `backupDir` at a synced or replicated folder, and delete backups when you no longer need them.
- **Never use real data in tests, screenshots or examples.** The fake stores hold made-up data (the hospital is "Faux Care"). Extend them when you need more. [CLAUDE.md](../CLAUDE.md#hard-rules) has the full list of what may never appear in the code.

## Debugging

The VS Code launch configurations in `.vscode/` work when you open the `o3a` directory itself as the workspace:

| Configuration | What it does |
|---|---|
| o3a | Runs o3a under the debugger in VS Code's integrated terminal |
| o3a (tst/fxc, skip prompts) | The same, starting straight in `tst`/`fxc`. Change the arguments to your own environment and tenant. |
| o3a (new window) | WSL with Windows Terminal only: starts o3a under Delve in its own window, and VS Code attaches to it. This gives the app a full-size terminal. |

o3a is a full-screen terminal application, so it can't run in VS Code's Debug Console.

Without VS Code, you can debug in another terminal and attach to it:

```bash
dlv debug --headless --listen=127.0.0.1:2345 --api-version=2 . -- --env tst --tenant <tenant>
```

For screen problems, the tests are often quicker than a debugger. Run one test with `-v` and it prints every screen it waited for:

```bash
go test ./internal/ui/pages -run TestRetarget -v
```

## Making a change

1. Read the doc page of the area you are changing, and its row in the feature table of [CLAUDE.md](../CLAUDE.md#where-each-feature-lives).
2. Follow the checklist in [.claude/skills/new-feature/SKILL.md](../.claude/skills/new-feature/SKILL.md). It is written for coding agents, but it is the same checklist for people: rules, tests, safety, docs and screenshots, in order.
3. Before you are done, run:

   ```bash
   gofmt -l . && go vet ./... && go test -race -count=1 ./...
   ```

   `gofmt -l` must print nothing. The tests include convention checks (`conventions_test.go`) that fail when a rule from CLAUDE.md is broken, and say what to do instead.

4. When a screen changed, regenerate the screenshots and check the diff:

   ```bash
   O3A_SCREENSHOTS=$PWD/doc/images go test ./internal/ui/pages -run TestScreenshots
   ```

## Working with a coding agent

o3a is set up for coding agents such as Claude Code:

- [CLAUDE.md](../CLAUDE.md) gives the agent the layout, rules and commands.
- The `new-feature` skill gives it the checklist.
- The `.txt` screenshots let it read every screen.
- The convention checks catch rules it might miss.

Start the agent in the `o3a` directory so it picks all of this up.
