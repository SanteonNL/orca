# o3a

o3a is a terminal application for browsing and repairing ORCA data. It works in the style of k9s: you move through lists with the keyboard, open what you select, and go back with `<esc>`.

It connects to two kinds of FHIR store (Azure Health Data Services):

- **The ORCA store** of one tenant in one environment, such as `act/fxc`. This is where the ServiceRequests (the ORCA enrollments), their Tasks, Patients, CarePlans and Questionnaires live.
- **The platform store** of that environment. o3a reads the platform CarePlans of a patient from it, and can make a few specific changes to those CarePlans.

![The related resources of a ServiceRequest](images/related.svg)

## What you can do with it

| Area | What | Read |
|---|---|---|
| Starting | Install, configure, choose an environment and tenant | [Getting started](getting-started.md) |
| Moving around | Keys, mouse, help, filtering, the JSON viewer | [Navigation](navigation.md) |
| Enrollments | ServiceRequests, their related resources, patients, tasks and platform CarePlans | [ServiceRequests and related resources](servicerequests.md) |
| Whole store | Browse every resource of the ORCA or platform store by hierarchy | [Resource browser](resource-browser.md) |
| Past changes | Version history of a resource and its audit trail | [History and audit trail](history-and-audit.md) |
| Repairs | Change a Task or CarePlan status, move or retarget an event-basedOn reference | [Changing data](changing-data.md) |
| Clean-up | Delete a ServiceRequest or a Task, purge soft-deleted Patients | [Deleting data](deleting.md) |
| Reference | The configuration file and what o3a writes to disk | [Configuration and files](configuration.md) |
| Development | Setting up, testing, debugging and changing o3a | [Development](development.md) |

## Safety first

o3a can change and delete data, so it is careful by default:

- Every change asks you to type a word (`delete`, `move`, `set`, ...) before it does anything.
- Protected environments (production) are read-only unless you start o3a with `--allow-protected-writes`.
- o3a keeps no local copy of patient data. Changes and normal deletes rely on the store's own history, which keeps every earlier version. Only a hard delete or purge can keep a backup, and only in a directory you configure for it.
- In the platform store, o3a can only update a CarePlan. It cannot delete, create, or change any other resource there.
- A BSN never appears in a URL. Searches by BSN are sent as `POST` requests with the BSN in the body.

[Changing data](changing-data.md#how-o3a-protects-your-data) has the complete list.

## About the screenshots

The screenshots in this documentation are made with test data from the fake stores o3a's tests use (`internal/fakefhir`), never with real data. To regenerate them after changing the screens, run this from the `o3a` directory:

```bash
O3A_SCREENSHOTS=$PWD/doc/images go test ./internal/ui/pages -run TestScreenshots
```
