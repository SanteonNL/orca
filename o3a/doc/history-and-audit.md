# History and audit trail

Two questions come up when data looks wrong: what changed, and who changed it. `<h>` answers the first and `<a>` the second.

Both keys work on a row of the related list, on the patient and task pages, on a details page, and in the resource browser.

## History

`<h>` lists every version of the resource, newest first: the version number, what kind of change it was, and when.

![The versions of a Task](images/history.svg)

`<enter>` on a version lists the elements that changed compared with the version before it, with their old and new values. `meta.versionId` and `meta.lastUpdated` change with every version and are left out. For the first version, everything counts as added.

![What changed in a version](images/history-diff.svg)

`<d>` shows the whole version as JSON.

| Key | What it does |
|---|---|
| `<enter>` | What changed in this version |
| `<d>` | JSON of this version |
| `<r>` | Reload |

## Audit trail

`<a>` lists the AuditEvents that mention the resource (`AuditEvent?entity=Type/id`): when, what action, and who. `<enter>` shows an AuditEvent as JSON.

![The audit trail of a Task](images/audit-trail.svg)

A resource that no AuditEvent mentions shows an empty list with a message saying so.
