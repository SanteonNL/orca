# Getting started

## What you need

| What | Details |
|---|---|
| **Go 1.27.4 or newer** | To build o3a. Install it from [go.dev/dl](https://go.dev/dl/). With Go 1.21 or newer installed, `go` downloads the version o3a needs by itself. |
| **The Azure CLI (`az`)** | Install it with the [Microsoft instructions](https://learn.microsoft.com/cli/azure/install-azure-cli). o3a gets its access tokens from `az account get-access-token`, so it has no login of its own. Under WSL, install `az` inside WSL, not only in Windows. |
| **An account with access to the FHIR stores** | Every store you open (the ORCA store of each tenant, and the platform store of each environment) needs a FHIR data role for your account. *FHIR Data Reader* is enough for browsing. Changes need *FHIR Data Writer*. Hard deletes and purging need *FHIR Data Contributor*. Ask whoever manages the Azure subscription. |
| **Network access** to the stores | For example over the VPN, if your organisation requires one. |
| **The store URLs** | The FHIR base URL of each store. You need them for the configuration below; ask a colleague for a working `config.json`. |
| **A terminal** | About 150 columns wide or more. o3a runs on Linux, macOS and Windows, including WSL and the VS Code terminal. |

### Check your setup

Before starting o3a, you can check access with `az` alone:

```bash
az account show                                                     # are you logged in, with the right account?
az account get-access-token --resource <store URL> --query expiresOn  # can you get a token for this store?
```

If the second command prints a date, o3a can get tokens for that store. Whether your account may actually read the data shows when o3a loads it.

## Build and install

From the `o3a` directory:

```bash
go build -o o3a . && ./o3a      # build and run in place
go install .                    # or install it as ~/go/bin/o3a (Windows: %USERPROFILE%\go\bin\o3a.exe)
```

With `~/go/bin` on your `PATH`, `o3a` then runs from any directory.

## Create the configuration

o3a has no environments built in. It reads them from `~/.o3a/config.json` and does not start without that file. To get a template to fill in:

```bash
o3a --init-config
```

Fill in an entry per environment, with its platform store and the ORCA store of each tenant. [Configuration and files](configuration.md) describes every field.

## Start

```bash
o3a                          # reopens the environment and tenant of the last session
o3a --pick                   # asks for the environment and tenant
o3a --env act --tenant fxc   # opens act/fxc straight away
```

The first time, or with `--pick`, o3a asks for the environment and then for the tenant. Protected environments are shown in red.

![Choosing the environment](images/picker-environment.svg)

![Choosing the tenant](images/picker-tenant.svg)

Choose with the arrow keys and `<enter>`, or press the number in front of an entry. `<esc>` in the tenant list goes back to the environments.

o3a remembers what you opened in `~/.o3a/last.json` and reopens it next time. To switch later, press `<c>` on the ServiceRequest list. The pickers start on what is open now.

## Command-line options

| Option | What it does |
|---|---|
| `--env <name>` | Environment to open. Asked for when left out. |
| `--tenant <name>` | Tenant of that environment. Asked for when left out. |
| `--pick` | Ask for the environment and tenant instead of reopening the last ones. |
| `--config <file>` | Use another configuration file. `$O3A_CONFIG` does the same. |
| `--init-config` | Write a configuration template to `~/.o3a/config.json` and exit. |
| `--allow-protected-writes` | Allow changes and deletes in protected environments (production). The old name `--allow-prd-writes` still works. |

## The header

The header at the top shows where you are:

| Line | Meaning |
|---|---|
| Env | The environment. |
| Tenant | The tenant. |
| Store | The address of the ORCA store. |
| Mode | `read-write`, or `read-only` in a protected environment started without `--allow-protected-writes`. |
| Config | The configuration file in use. |

To its right are the keys of the page you are on. They only list what works on that page right now. `<?>` lists all of them ([Navigation](navigation.md#help)).

## When something goes wrong

| What you see | What to do |
|---|---|
| `no configuration found: create ~/.o3a/config.json` | Run `o3a --init-config` and fill in the file, or start with `--config <file>`. |
| `config …: environment "…": orcaUrl: "…" must use https` (or a similar message about the file) | Fix that entry in the configuration. The message names the environment, tenant and field. |
| `az account get-access-token failed: Please run 'az login'…` | Run `az login`. If you have several Azure tenants, use `az login --tenant <tenant id>`. |
| `az account get-access-token failed: executable file not found` | Install the Azure CLI, in WSL itself when you use WSL. |
| `401 Unauthorized` or `403 Forbidden` in the status line | Your account has no FHIR data role on that store, or one that does not allow this action. See *An account with access* above. |
| Nothing loads, and after a minute a timeout error appears | There is no network route to the store. Check the VPN. `<esc>` cancels the request without waiting. |
| The screen looks cut off or garbled | Make the terminal wider (about 150 columns). |
| The mouse selects nothing, or text can't be selected | o3a uses the mouse. Hold `shift` while dragging to select text. |

Next: [Navigation](navigation.md).
