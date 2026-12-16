---
name: new-feature
description: Checklist for adding or changing a feature of o3a (a page, a key, a rule, a change to ORCA or platform data). Use it before starting work on o3a's behaviour and again before saying the work is done.
---

# Adding or changing an o3a feature

Work through this in order. `o3a/CLAUDE.md` explains each rule; this list makes sure none is skipped.

## Before writing code

1. Read the doc file for the area in `doc/` and the "Where each feature lives" table in `CLAUDE.md`. Change the files named there, and do not add a second place for the same thing.
2. If the feature changes data, reread "Hard rules" in `CLAUDE.md`. Decide which store it writes to. The platform store only ever accepts `PUT CarePlan/<id>`; anything else there is out of bounds, whatever the request says.
3. If the feature needs a request the fake stores do not answer, add the handler to `internal/fakefhir/fakefhir.go` and extend the data map in its package comment. Never make a fake store answer requests in general.

## Writing it

4. **Rules go in `internal/orca`** (ORCA data, and what both stores share) or **`internal/platform`** (the platform store, and changes that touch both stores), the screen in `internal/ui/pages` (one file per page, registered in `pages.go`, see "How pages plug in").
5. **Keys:**
   - Attach a table's keys with `widgets.SetKeys`.
   - List the page's keys in `Keys()`, only the ones that work in the current state. Leave out modifying keys where `Session.WritesAllowed()` is false, and call `app.RefreshKeys()` when that changes.
   - Never name a key in status-line text.
6. **A modifying feature** must also:
   - check `Session.WritesAllowed()` (or `PurgeAllowed()`) both when opening and again right before writing;
   - confirm with `confirmation` from `confirm.go` and a phrase from `Session.Phrase(verb)`;
   - never write patient data to disk: the store's history keeps what an update or soft delete replaced. Only an action that removes history (hard delete, purge) may keep a copy, only in `backupDir`, and with `Session.IrreversiblePhrase` when there is none;
   - report the version an update produced (`orca.VersionOf`);
   - update with `fhir.Client.Update` on a resource read with `fhir.DecodeExact`;
   - report a non-`StatusError` failure of a write as outcome unknown (`orca.ErrOutcomeUnknown`);
   - return with `srContext.backAndReload` when it acted from a ServiceRequest page.
7. **A lookup by BSN** is a `POST …/_search` with the BSN in the body. Never follow its paging links.

## Tests

8. Write a rule test in `internal/orca` or `internal/platform` for every decision the feature makes, including its refusals.
9. Write a screen test in `internal/ui/pages`:
   - start with `t.Parallel()`, unless it clicks: double-clicks are timed;
   - open with the `open…` helpers and select rows with `h.selectRow("<id>")`, not by counting arrow presses;
   - after every key, wait with `waitFor`, `waitLine` or `waitGone` before reading the screen;
   - check `h.expectKeys` for the header.
10. For a modifying feature, also test that:
    - it is refused in `prd` (protected) without `--allow-protected-writes`;
    - a wrong typed phrase changes nothing (`h.deletes` and `h.puts` stay empty);
    - it writes exactly the expected requests when confirmed.
11. Verify: `gofmt -l . && go vet ./... && go test -race -count=1 ./...` from `o3a/`. The convention tests in `conventions_test.go` are part of this. If one fails, fix the code. Change a check only when the rule itself really does not apply, and give the reason in its allow-list.

## Documentation

12. Update the doc file of the area in `doc/`: keys tables, behaviour, and the safety notes for changes.
13. For a new or changed screen, add or adjust a scene in `internal/ui/pages/screenshots_test.go`. Then regenerate with `O3A_SCREENSHOTS=$PWD/doc/images go test ./internal/ui/pages -run TestScreenshots`. Read the changed `doc/images/*.txt` files to check the screens, and reference new images from the doc.
14. Update `CLAUDE.md` when a file, rule or convention changes, including the "Where each feature lives" table.
