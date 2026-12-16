# Changing data

o3a can make four kinds of repair:

| Repair | Where | Changes |
|---|---|---|
| [Change a Task's status](#changing-the-status-of-an-orca-task) | `<s>` on a Task in the related list, or on the task page | One ORCA Task |
| [Change a CarePlan's status](#changing-the-status-of-a-platform-careplan) | `<s>` on the patient page | One platform CarePlan |
| [Move an event-basedOn reference](#moving-an-event-basedon-reference) | `<m>` on the task page or the patient page | Two platform CarePlans, then one ORCA Task |
| [Retarget a CarePlan to a Task](#retargeting-a-platform-careplan-to-this-task) | `<t>` on the task page | One platform CarePlan, then one or two ORCA Tasks |

Deleting is described separately in [Deleting data](deleting.md).

## How o3a protects your data

These rules apply to every change, including deletes.

- **Typed confirmation.** Nothing changes until you type the word the page asks for (`set`, `move`, `retarget`, `delete`, `purge`) and press `<enter>`. In a protected environment the environment name is added, for example `set prd`. Typing anything else changes nothing.
- **Protected environments.** Environments marked `"protected": true` in the configuration (production) are read-only. The header shows `read-only`, and the keys that change data are hidden. To change data there, start o3a with `--allow-protected-writes`. An environment that is missing from the configuration counts as protected.
- **The platform store is restricted.** Whatever the settings, the only change o3a can send to the platform store is an update of a CarePlan (`PUT CarePlan/<id>`). It cannot delete anything there, create anything, or update another type of resource, such as a platform Task.
- **No lost updates.** Every update is sent with `If-Match` on the version o3a read. If someone else changed the resource in the meantime, the store refuses the update and nothing is overwritten.
- **Untouched content stays as it is.** An update only changes the element it is about. Everything else in the resource is sent back exactly as it was read.
- **The store keeps the old version.** o3a writes nothing to your disk. Every update becomes a new version of the resource, and the version before it stays in the store's history, where `<h>` shows it. The result screen names the version each resource has now.
- **Honest results.** If the store says no, o3a reports what it refused. If the answer never arrives (a network error or a timeout), the outcome is reported as **unknown**, never as "nothing changed": the change may or may not have been made. Check with `<r>` or `<h>`.

## Changing the status of an ORCA Task

`<s>` on a Task, in the related list or on the task page, opens the status page. Pick the new status, then type `set`.

![Changing a Task's status](images/task-status.svg)

- The list holds every FHIR R4 Task status. The current one is marked.
- Choosing the status the Task already has does nothing.
- For a Task in a status that is normally final, such as completed or cancelled, the page shows a warning. You can still change it.
- Only ORCA Tasks can be changed this way. o3a never changes a platform Task.

After the change, `<esc>` returns to the ServiceRequest page, reloaded.

## Changing the status of a platform CarePlan

`<s>` on the patient page changes the status of the selected **platform** CarePlan in the same way: pick the status, type `set`.

![Changing a platform CarePlan's status](images/careplan-status.svg)

The list holds every FHIR R4 CarePlan status. For a CarePlan that is completed, revoked or entered-in-error, the page shows a warning. After the change, `<esc>` returns to the patient page, reloaded.

## Moving an event-basedOn reference

A platform CarePlan points at its ORCA Task with an `event-basedOn` extension. Sometimes the wrong CarePlan of a patient holds that reference. `<m>` moves it to the right CarePlan of the same platform patient.

- **On the task page**, `<m>` moves the reference to this Task out of the selected CarePlan.
- **On the patient page**, `<m>` moves a reference out of the selected CarePlan. If that CarePlan references several Tasks, o3a first asks which one.

Pick the CarePlan that should get the reference from the list of the patient's other CarePlans. The panel shows the whole plan, then type `move`.

![Moving an event-basedOn reference](images/move.svg)

o3a then does three things in order, and reports each one:

1. adds the reference to the chosen CarePlan;
2. removes it from the CarePlan it was on;
3. sets the ORCA Task to `in-progress`.

![The result of a move](images/move-done.svg)

If a step fails, the steps after it are not done, and the result says which steps were applied. This screen has no rules about CarePlan statuses, and it does not change the status of the CarePlan the reference came from.

## Retargeting a platform CarePlan to this Task

`<t>` on the task page makes one of the patient's platform CarePlans reference **this** Task. This also works when the CarePlan references another Task now, and when no CarePlan references this Task yet.

Pick the CarePlan from the patient's platform CarePlans. The panel shows what will change, then type `retarget`.

![Retargeting a CarePlan to a Task](images/retarget.svg)

o3a then:

1. sets the CarePlan's event-basedOn reference to this Task;
2. sets this Task to `in-progress`;
3. sets the Task the CarePlan referenced before to `cancelled`, if that Task exists in this ORCA store.

A CarePlan with more than one event-basedOn reference is refused, because it is not clear which one to change. The new reference is written as a full address (`https://<host>/orca/cps/<tenant>/Task/<id>`), in the same form as the references already in the platform store.
