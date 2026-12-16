# o3a

A terminal application for browsing and repairing ORCA data in FHIR stores on Azure Health Data Services. It works like k9s: lists you move through with the keyboard, `<enter>` to open, `<esc>` to go back.

With o3a you can:

- list the ServiceRequests (ORCA enrollments) with their Tasks, Patients, CarePlans and Questionnaires;
- see a patient's CarePlans in the platform store, and which of them reference a Task;
- browse every resource of a store, with its version history and audit trail;
- repair data with guarded, confirmed changes (Task and CarePlan status, event-basedOn references) and deletes.

![The related resources of a ServiceRequest](doc/images/related.svg)

## Prerequisites

| What | Needed for | Notes |
|---|---|---|
| [Go](https://go.dev/dl/) 1.27.4 or newer | building o3a | Go 1.21 or newer downloads the right version by itself |
| [Azure CLI](https://learn.microsoft.com/cli/azure/install-azure-cli) (`az`) | using o3a | o3a gets its access tokens from `az`; it has no login of its own |
| Access to the FHIR stores | using o3a | A FHIR data role on each store you open, plus network access such as a VPN |
| A terminal of about 150 columns or wider | using o3a | Linux, macOS, Windows, WSL and the VS Code terminal all work |

For developing o3a you only need Go. The tests use fake stores and need no Azure access, network or configuration.

## Quick start: using o3a

```bash
go install .            # from this directory; installs o3a into ~/go/bin (add that to your PATH)
o3a --init-config       # writes ~/.o3a/config.json: fill in your environments and store URLs
az login                # with the account that has access to the FHIR stores
o3a                     # pick an environment and tenant, and go
```

[Getting started](doc/getting-started.md) explains each step and what to do when one fails.

## Quick start: working on o3a

```bash
go test ./...           # all tests; about 6 seconds, no Azure access needed
go build -o o3a . && ./o3a
```

Read [Development](doc/development.md) next. It covers the setup, how the code is organised, debugging, and running against real stores safely.

## Documentation

- [User documentation](doc/README.md): every feature, with screenshots.
- [Development](doc/development.md): for developers new to o3a.
- [CLAUDE.md](CLAUDE.md): the detailed reference for the code (layout, hard rules, conventions), written for coding agents and useful to anyone changing o3a.
