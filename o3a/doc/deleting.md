# Deleting data

o3a deletes only from the **ORCA store**. It cannot delete anything from the platform store.

Deleting follows the same safety rules as every other change: typed confirmation, read-only protected environments, and JSON saved first. See [Changing data](changing-data.md#how-o3a-protects-your-data). In a protected environment started with `--allow-protected-writes`, the phrase to type becomes `delete prd`.

## Deleting a ServiceRequest

`<ctrl-d>` on a ServiceRequest page opens a delete plan for the ServiceRequest and its related resources.

![The delete plan of a ServiceRequest](images/delete-servicerequest.svg)

The plan lists every related resource, what will happen to it, and why:

- **DELETE**: it will be deleted.
- **keep**: it stays.
- **(fixed)**: you cannot change it.
- **SHARED**: a note that the resource is also used elsewhere, for example a Patient that is the subject of other ServiceRequests.

Everything that may be deleted is selected by default, including the Patient and shared resources. `<space>` toggles a row between delete and keep. Then press `<enter>`, type `delete`, and press `<enter>` again.

### What may be deleted

The rule is strict. A related resource may only be deleted when it **contains a reference to the ServiceRequest or to one of its Tasks**. Everything that is only referenced *by* the ServiceRequest or its Tasks is kept and cannot be selected. Questionnaires are a typical example.

There are two exceptions:

- **The Patient** that the ServiceRequest or its Tasks point at may be deleted.
- **A QuestionnaireResponse** referenced by a Task is deleted together with that Task. It cannot be selected on its own: it goes exactly when the Task goes.

o3a deletes in a safe order, starting with the resources that point at others, and checks the rule again just before it deletes.

### Hard delete

By default a delete is a normal (soft) delete: the store keeps the history of the resource, so o3a keeps no copy of its own. `<h>` in the plan switches to a **hard delete** (`?hardDelete=true`), which also removes the history so the resources cannot be restored. The phrase to type becomes `hard delete`.

A hard delete leaves the store without any copy, so it is the one kind of delete that can keep a backup:

- With `backupDir` set in the [configuration](configuration.md#what-o3a-writes), o3a first writes the JSON of everything it will delete into a new directory there, and the result names it.
- Without `backupDir`, nothing is kept. The plan says so, and the phrase becomes `hard delete without backup`.

Hard delete is off every time you open a plan.

![A hard delete](images/delete-hard.svg)

After the delete, `<esc>` returns to the ServiceRequest list, reloaded.

## Deleting one Task

`<ctrl-t>` on a Task in the related list deletes just that Task, together with:

- every Task that is `partOf` it, and their subtasks;
- the QuestionnaireResponses those Tasks reference.

o3a reads these fresh from the store when it builds the plan. Nothing can be deselected: a Task without its subtasks would leave them dangling. Hard delete works the same as above.

![Deleting a Task with its subtasks](images/delete-task.svg)

Only ORCA Tasks can be deleted. o3a never deletes a platform Task.

## Purging soft-deleted Patients

A soft-deleted Patient is gone from searches but still exists in the store's history. In a test environment those pile up and get in the way. `<x>` on the ServiceRequest list opens **Deleted patients**: the soft-deleted Patients of the ORCA store, found by walking `Patient/_history`.

![Soft-deleted Patients](images/purge.svg)

| Key | What it does |
|---|---|
| `<space>` | Select or deselect a Patient |
| `<enter>` | Purge the selected Patients (type `purge`) |
| `<d>` | The last version of the Patient as JSON |
| `<r>` | Scan again |

Purging hard deletes the selected Patients, which removes their history. With `backupDir` set in the [configuration](configuration.md#what-o3a-writes), their last versions are saved there first. Without it nothing is kept, and the phrase becomes `purge without backup`.

Purging is limited:

- It only works in environments with `"allowPurge": true` in the configuration. Elsewhere `<x>` is not shown. Normally only the test environment has it.
- In a protected environment it also needs `--allow-protected-writes`, like every other change.
- It only purges Patients, only in the ORCA store, and only the ones you select.
