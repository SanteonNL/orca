# CLAUDE.md — o3a

Guidance for agents working on the o3a code. This directory is self-contained: everything needed to build, test and change o3a is in it, and nothing here depends on files outside it.

## What o3a is

o3a is a k9s-style terminal UI (Go + [tview](https://github.com/rivo/tview)) for browsing and repairing ORCA data in FHIR stores on Azure Health Data Services. It connects to:

- the **ORCA store** of one tenant in one environment, where ServiceRequests (ORCA enrollments), Tasks, Patients, CarePlans and Questionnaires live;
- the **platform store** of that environment, which it reads for a patient's platform CarePlans and where it may update a CarePlan.

User documentation, one file per feature area, is in [doc/](doc/README.md). **Read the relevant doc file before changing a feature, and update it in the same change.**

## Commands

Run these from this directory.

```bash
go build -o o3a . && ./o3a               # build + run (needs ~/.o3a/config.json and `az login`)
./o3a --env act --tenant fxc             # skip the pickers; --pick forces them, --init-config writes a template
go install .                             # install as ~/go/bin/o3a

# Verify a change: all of these must be clean / pass before you are done
gofmt -l . && go vet ./... && go test -race -count=1 ./...

go test ./internal/ui/pages -run TestRetarget -v   # one test; -v prints every screen it waited for
go test ./internal/orca ./internal/platform        # the rules, without the UI (fast)
go test -run . .                                   # only the convention checks (conventions_test.go)

# Regenerate the documentation screenshots (doc/images/*.svg + *.txt) after a screen changed
O3A_SCREENSHOTS=$PWD/doc/images go test ./internal/ui/pages -run TestScreenshots
```

The whole suite takes about 6 seconds, or about 12 with `-race`. Tests need neither network nor `az`. They run against in-memory fake stores and a fixture configuration.

**To see a screen without running the TUI**, read `doc/images/<scene>.txt`. Each one is a documentation screenshot as plain text; `TestScreenshots` lists the scenes. For a screen that has no scene, run its test with `-v`: `waitFor` logs every screen it waited for.

**Changing a feature?** Follow the checklist in the `new-feature` skill (`.claude/skills/new-feature/SKILL.md`).

Debugging in VS Code: `.vscode/` here has launch configurations for when this directory is opened as the workspace. They are "o3a" (integrated terminal), "o3a (tst/fxc, skip prompts)" and "o3a (new window)". The last one is WSL-only: `debug-window.sh` starts o3a under a headless Delve in a new Windows Terminal window and VS Code attaches to it. A full-screen TUI cannot run in the Debug Console.

## Layout

A Go module (`module o3a`) with packages under `internal/`. Dependencies point one way: `ui` → `platform` → `orca` → `fhir`. ORCA is the main target and knows nothing about the platform; the platform builds on ORCA, because its CarePlans point at ORCA Tasks.

| Package | Role |
|---|---|
| `main.go` | Parses flags, loads the config, builds the shell, calls `pages.Install`, connects. Nothing else. |
| `internal/config` | Loads `~/.o3a/config.json` (`config.Load`). Holds environments in file order, each with `protected`, `allowPurge`, `platformUrl`, `backofficeUrl` and tenants with `orcaUrl`. Also `last.json` (`LoadLast`/`SaveLast`). `config.Template` is only the placeholder `--init-config` writes. |
| `internal/config/configtest` | The fixture configuration all tests use: dev, tst (allowPurge), act (backofficeUrl, tenants fxc/mck/dmo), prd (protected). Every environment has tenant `fxc`. |
| `internal/fhir` | Transport only: `az`-based tokens, `Client` with the write guard, bundle paging, `HistoryPage`, JSON helpers (`Dig`, `DigStr`, `DecodeExact`/`EncodeExact`). Knows nothing about ORCA. |
| `internal/orca` | What o3a knows about ORCA data, and what both stores share: models, related-resource lookup, delete plans, Task status, purge, history/diff, the browse hierarchy (used for both stores), how each resource is shown (`present.go`), and the helpers every modifying feature uses (`write.go`: `UpdateStatus`, `WriteJSON`, `ErrOutcomeUnknown`). Rules live here and are tested here. |
| `internal/platform` | What o3a knows about the platform store: a patient's CarePlans by BSN (`careplans.go`), the event-basedOn extension that links a platform CarePlan to an ORCA Task (`eventbasedon.go`), the changes that touch both stores (`move.go`, `retarget.go`), a CarePlan's status (`careplanstatus.go`) and the platform CarePlan panel (`present.go`). Tested in `platform_test.go`. |
| `internal/ui` | The shell. `App` holds the header, status line and context panels. `nav.go` has the page stack (`Push`/`Pop`/`PopTo`) and the `Page` interfaces. `Session` holds the clients and the write gate. `Loader` loads with esc to cancel. `picker.go` has the env/tenant pickers and `help.go` the help page. The shell knows no individual page. |
| `internal/ui/widgets` | Stateless building blocks: tables, detail panels, filter, confirm input, modal, status colours. |
| `internal/ui/pages` | One file per screen, each implementing `ui.Page` and owning its state. Screen-driven tests (`*_test.go`) live here too. |
| `internal/fakefhir` | In-memory ORCA and platform stores for the tests. |
| `internal/browser` | Opens a URL in the default browser (Backoffice link). |

### Where each feature lives

| Feature (key) | Page | Rules / data |
|---|---|---|
| ServiceRequest list, filter (root page) | `pages/servicerequests.go` | `orca/servicerequest.go` |
| Related resources of a ServiceRequest (`<enter>`) | `pages/related.go` | `orca/related.go` |
| Patient page / task page with platform CarePlans | `pages/patient.go`, `pages/task.go`, shared `pages/careplans.go` | `platform/careplans.go` |
| CarePlan details, Questionnaire tables | `pages/careplan.go`, `pages/questionnaire.go`, `pages/detailtable.go` | `orca/present.go` |
| JSON viewer with find (`<d>`) | `pages/json.go` | |
| Resource browser (`<b>`), ORCA/platform toggle (`<tab>`) | `pages/browse.go` | `orca/hierarchy.go` (`RootTypes`, `childLinks`) |
| History (`<h>`), audit trail (`<a>`) | `pages/history.go` | `orca/history.go` |
| Delete ServiceRequest (`<ctrl-d>`), delete Task (`<ctrl-t>`) | `pages/delete.go` | `orca/deleteplan.go`, `orca/taskdelete.go` |
| Move event-basedOn (`<m>`) | `pages/move.go` | `platform/move.go` |
| Retarget a platform CarePlan to a Task (`<t>`) | `pages/retarget.go` | `platform/retarget.go` |
| Task status / platform CarePlan status (`<s>`) | `pages/taskstatus.go` | `orca/taskstatus.go`, `platform/careplanstatus.go` |
| Purge soft-deleted Patients (`<x>`) | `pages/purge.go` | `orca/purge.go` |
| Typed confirmation shared by all modifying pages | `pages/confirm.go` | |
| Help (`<?>`), header key hints | `ui/help.go`, `ui/nav.go` (`RefreshKeys`) | |

### How pages plug in

Pages never reference each other. `pages/pages.go` connects them:

- `openers` maps a resource type to its page via `register(...)` in an `init()`. That is how `<enter>` on a row finds the right page.
- `listKeys` maps a key on the ServiceRequest list to another top-level page (`b` browse, `x` purge).
- Action variables (`deleteAction`, `taskDeleteAction`, `moveAction`, `retargetAction`, `taskStatusAction`, `carePlanStatusAction`) let a modifying page plug into the page it acts on.
- `srContext.backAndReload` returns to the ServiceRequest page from any depth and reloads it, after a change.

A new page is a new file plus a registration, not an edit to an existing page.

## Hard rules

These are deliberate decisions by the owner. Do not weaken them; tests enforce most of them.

**Write gate.** `fhir.Client.AllowWrites` defaults to false. Without it the client refuses anything but GET and `POST …/_search`. `ui.Session` is the only place that sets it. In environments marked `protected` it does so only when o3a was started with `--allow-protected-writes` (`Session.WritesAllowedIn`). An environment missing from the config counts as protected. Every new modifying feature goes through this gate, asks for a typed phrase (`Session.Phrase(verb)`, which adds the environment name when protected) via `confirmation` in `confirm.go`, and is hidden from the header where writes are off.

**The platform store is restricted in the client itself.** `Session.Platform()` sets `ForbidDelete` (every DELETE is refused) and `UpdateOnly = ["CarePlan"]`, an allow-list for every write. The only modifying request that client can send is `PUT CarePlan/<id>`. Creates, patches, transactions, conditional updates and updates of any other type (for example a platform Task) are refused, whatever the write gate says. Deletes and Task status changes only ever use `Session.Orca`. The only things written to the platform store are a CarePlan's event-basedOn extension (move, retarget) and a CarePlan's status. **Never delete or modify a platform Task.**

**Updates.** Go through `fhir.Client.Update`, which is PUT + `If-Match` and refuses without a versionId. Use it on resources decoded with `fhir.DecodeExact`, so untouched content round-trips byte for byte. Report the version the update produced (`orca.VersionOf`); the previous version stays in the store's history.

**No patient data on local disk.** Local files can end up in synced or replicated profiles. Updates and soft deletes write nothing locally: the store's own history keeps every earlier version. Only a hard delete or a purge, which remove that history, may keep a copy, and only in `backupDir` from the configuration (`Session.BackupRoot`, "" when not set). Without `backupDir` their phrase ends in " without backup" (`Session.IrreversiblePhrase`) and nothing is written. `~/.o3a` holds only `config.json` and `last.json`. A convention check limits writing files to the places that implement this.

**Unknown outcomes.** A non-2xx answer is a `*fhir.StatusError`: the store said no. Any other request error means the answer is unknown. A write that fails that way must be reported as "outcome unknown" (`orca.ErrOutcomeUnknown`), never as "nothing changed".

**Delete rule.** A related resource may only be deleted when it contains a reference to the ServiceRequest or to one of its Tasks. `orca.DeleteItem.Allowed` is set in `BuildDeletePlan` and checked again in `DeleteOrder`. Questionnaires and anything only referenced *by* the ServiceRequest or its Tasks are locked. There are two deliberate exceptions:
- The Patient the ServiceRequest or its Tasks point at is deletable.
- A QuestionnaireResponse a Task references is deleted together with that Task (`DeleteItem.FollowsTasks`, kept in line by `SyncFollowers`). It cannot be selected on its own.

Everything deletable is selected by default, also when flagged SHARED. Hard delete (`?hardDelete=true`) is opt-in per plan and off every time a plan opens. A Task delete takes all its `partOf` descendants and their QuestionnaireResponses, and nothing can be deselected.

**Purge** (hard delete of soft-deleted Patients) works only on the ORCA store, only on Patients, only where `allowPurge` is set, and only through the write gate.

**BSN never in a URL.** The platform Patient lookup is a `POST Patient/_search` with the identifier in the form body. Its paging link is not followed, because the server may echo the BSN into it. The fake platform store fails the test when a BSN reaches a request URL. Keep that for every new BSN-based lookup.

**Configuration.** Only `~/.o3a/config.json` (or `--config` / `$O3A_CONFIG`). Nothing is built into the binary, and no environment or tenant name, URL or organisation name appears in the Go code. **This code is public:** never add real endpoints, tenant or organisation names, people's names, BSNs or patient data to code, tests, docs or screenshots.

## UI conventions

- **Always attach a table's key handler with `widgets.SetKeys`, never `SetInputCapture`.** tview's Table spins forever (100% CPU, frozen app) on a navigation key when it has no selectable row. `SetKeys` keeps those keys away from an empty table and adds the mouse behaviour: double-click = `<enter>`, only when both clicks were on the same row.
- Display-only primitives and confirmation inputs use `widgets.IgnoreMouse`, so a click cannot move the keyboard focus off the page's table. Overlays (pickers, help) use `widgets.Modal`/`ModalMouse` so clicks cannot reach the page underneath. Mouse handlers must return `tview.MouseConsumed` or tview does not redraw.
- **Keys are shown in the header and the `<?>` help only, never in status-line text.** The status line carries state: counts, progress, results, errors. Transient guidance while loading, such as "<esc> to cancel", is the exception. A page implements `ui.KeyHinter.Keys()` and lists only the keys that work on it in its current state. It leaves out modifying keys where writes are off, and calls `app.RefreshKeys()` when that changes.
- A full-screen page (`ui.FullScreen`) hides the main frame, otherwise keys go to the frame below.
- Loading goes through `ui.Loader`: `<esc>` cancels a request in flight and stays on the page, and a new load supersedes the old one. Pages check that they are still open (`closed`) before touching widgets from a background result.
- Colours by status come from `widgets.StatusColor`. Pickers use explicit colours, because terminal defaults made the selection unreadable in Windows Terminal.
- Never write tview's global settings (`tview.Styles`, …) per App: tests build many Apps at the same time. `ui.New` sets its styles once (`sync.Once`).

**Convention checks.** `conventions_test.go` (module root) parses the source and fails, with file, line and what to do instead, when:
- a page gives a widget keys with `SetInputCapture`, except an allow-listed non-table;
- the write gate (`AllowWrites`, `ForbidDelete`, `UpdateOnly`) is set outside `ui/session.go`;
- delete or purge code reaches the platform client;
- a package imports against the direction `ui` → `platform` → `orca` → `fhir`;
- code outside the allow-listed backup and config files writes to disk;
- status-line text names a key;
- the code names an environment or tenant.

Fix the code. Change a check only when the rule itself does not apply, and give the reason in its allow-list.

## Tests

- Tests never depend on the user's configuration or on any network. They use `configtest` and `fakefhir`.
- **Rules** are tested in `internal/orca` (plans, diffs, hierarchy) and `internal/platform` (moves, retargets) against `fakefhir` servers.
- **Screens** are tested in `internal/ui/pages` by driving the real UI on a `tcell.SimulationScreen` of 150×26. The harness is in `harness_test.go`:
  - start: `startUI`, `openList`, `openRelatedOfSR2`, `openPatientPage`, `openTaskPage`, `openSubTaskPage`;
  - selecting: `selectRow("<id>")` selects the row of the focused table with that id (or other cell text). Use it instead of counting arrow presses, unless the test is about arrow keys;
  - input: `key`, `ctrl`, `typeText`, `click`, `doubleClick`;
  - waiting and checking: `waitFor` (polls the screen for strings and logs it), `waitLine` (polls until a line shows a value, for counts that load later), `waitGone`, `waitSelected`, `expectKeys`;
  - reading: `h.text()` / `h.contents()` read the screen inside the event loop. Never read `h.screen` directly: that races with drawing;
  - finish: `quit` (stops the app).
  - `h.deletes` logs the DELETEs and PUTs the fake ORCA store received, and `h.puts` the platform PUTs. Assert on them to prove what was, or was not, written.
- **Screen tests run in parallel** (`t.Parallel()` first thing), except the ones that click: tview times double-clicks, and tests running alongside skew that. Run with `-race` before finishing.
- Always wait on the screen after sending keys. Never read it right after `key`, because the event loop runs in another goroutine. Wait for the state that proves loading is done, not for text that is there before too. For example, a list title shows `[0]` before its rows have loaded. Lists longer than the test screen scroll, so do not expect every row to be visible.
- The fake stores are **strict**. The platform store fails the test on an unexpected request, and on the test BSN `999990002` in any URL. When a feature makes a new request, add a handler for it in `fakefhir.go`. Do not loosen the strictness.
- **The fake data** (every id, how the resources relate, the order of the related list) is mapped in the package comment of `internal/fakefhir/fakefhir.go`; `go doc ./internal/fakefhir` prints it.
- Every user-visible feature needs a screen test, plus a rule test in `orca` when it has rules. Every modifying feature also needs tests that it is refused in a protected environment and that it writes nothing when the typed phrase is wrong.

## Documentation

- `doc/` is the user documentation: index `README.md`, then getting started, navigation, ServiceRequests, resource browser, history/audit, changing data, deleting, configuration, and `development.md` for developers new to o3a. `README.md` in this directory is the landing page with prerequisites and quick starts. Keep all of these accurate with every change to keys, screens, rules, prerequisites or configuration.
- Screenshots in `doc/images/*.svg`, with a `.txt` copy of each, are generated by `TestScreenshots` (`internal/ui/pages/screenshots_test.go`) from the fake stores only. Add a scene there for a new screen and regenerate. Never make screenshots from a real store. Regenerating twice gives identical files: a diff in `doc/images` means a screen really changed.
