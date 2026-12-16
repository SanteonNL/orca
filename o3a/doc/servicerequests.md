# ServiceRequests and related resources

## The ServiceRequest list

After connecting, o3a lists every ServiceRequest in the ORCA store, newest first. Each ServiceRequest is an ORCA enrollment.

![The ServiceRequest list](images/servicerequests.svg)

| Column | Shows |
|---|---|
| ID | The ServiceRequest id |
| STATUS, INTENT | The status and intent |
| CODE | What is requested, for example Telemonitoring |
| SUBJECT | The patient: the BSN when the reference carries it, otherwise the reference |
| REQUESTER, PERFORMER | Who requested it and who performs it |
| REASON | The reason (display text) |
| ENCOUNTER / WORKFLOW | `enc:` with the encounter, or `wf:` with the identifier whose system ends in `/workflow/workflow-id` |
| UPDATED | When it last changed |

A ServiceRequest with neither an encounter nor a workflow id shows a red warning in the ENCOUNTER / WORKFLOW column and in its details panel. The status line counts how many there are.

| Key | What it does |
|---|---|
| `<enter>` | Open the related resources of the ServiceRequest |
| `<d>` | JSON |
| `</>` | Filter |
| `<r>` | Reload |
| `<c>` | Switch environment / tenant |
| `<b>` | [Resource browser](resource-browser.md) |
| `<x>` | [Deleted patients](deleting.md#purging-soft-deleted-patients), only where the configuration allows it |
| `<q>` | Quit |

## Related resources

`<enter>` on a ServiceRequest opens its details and everything related to it:

- the Tasks whose `focus` is the ServiceRequest;
- the subtasks of those Tasks (their `partOf`);
- everything these resources reference one step further: the Patient, the CarePlan, Questionnaires, QuestionnaireResponses, and so on.

![The related resources of a ServiceRequest](images/related.svg)

The list is a tree:

- Subtasks are drawn under the Task they are part of.
- Questionnaires and QuestionnaireResponses are drawn under every Task that references them. A Questionnaire shared by several Tasks is therefore listed more than once.

The RELATION column says how each resource is related, for example `Task.focus → this ServiceRequest`, `part of Task/t-main` or `referenced by Task.input`.

The colour of a row follows its status:

| Colour | Statuses |
|---|---|
| Light blue | active, in-progress, accepted |
| Orange | draft, on-hold, unknown, requested, received, ready |
| Grey | completed |
| Red | cancelled, rejected, failed, revoked, entered-in-error, and `(not found)`: referenced, but not in the store |

| Key | What it does |
|---|---|
| `<enter>` | Open the selected resource (see below) |
| `<d>` | JSON |
| `<r>` | Reload |
| `<h>` / `<a>` | [History / audit trail](history-and-audit.md) of the selected resource |
| `<s>` | [Change the status](changing-data.md#changing-the-status-of-an-orca-task) of the selected ORCA Task |
| `<ctrl-t>` | [Delete the selected Task](deleting.md#deleting-one-task) with its subtasks |
| `<ctrl-d>` | [Delete the ServiceRequest](deleting.md#deleting-a-servicerequest) and its related resources |

The keys that change data are only shown where changes are allowed.

What `<enter>` opens depends on the type of the resource:

| Resource | Opens |
|---|---|
| Patient | The [patient page](#the-patient-page) |
| Task | The [task page](#the-task-page) |
| CarePlan | Its [details and activities](#careplan-details) |
| Questionnaire, QuestionnaireResponse | Its [questions and answers](#questionnaires-and-responses) |
| Anything else | Its JSON |

## The patient page

The patient page shows the ORCA Patient and, below it, **that patient's CarePlans in the platform store**. To find them, o3a looks up the platform Patient by BSN, using a `POST Patient/_search` so the BSN is not in a URL. It then lists that Patient's CarePlans, with the Condition each one addresses.

![The patient page](images/patient.svg)

| Key | What it does |
|---|---|
| `<enter>` | Details of the selected platform CarePlan |
| `<d>` | JSON of the selected platform CarePlan |
| `<o>` | Open the CarePlan in the Backoffice (when the configuration has `backofficeUrl`) |
| `<m>` | [Move its event-basedOn reference](changing-data.md#moving-an-event-basedon-reference) to another CarePlan of the patient |
| `<s>` | [Change the status](changing-data.md#changing-the-status-of-a-platform-careplan) of the selected platform CarePlan |
| `<h>` / `<a>` | History / audit trail of the Patient |
| `<r>` | Reload |

## The task page

The task page shows the ORCA Task and, below it, **the platform CarePlans that reference this Task** in their `event-basedOn` extension.

That extension cannot be searched on. o3a therefore resolves the Task's patient by BSN (again with a `POST`), reads all of that patient's platform CarePlans, and keeps the ones that reference this Task. The status line says how many of the patient's CarePlans that is.

![The task page](images/task.svg)

| Key | What it does |
|---|---|
| `<enter>` | Details of the selected platform CarePlan |
| `<d>` | JSON of the selected platform CarePlan |
| `<o>` | Open the CarePlan in the Backoffice |
| `<m>` | [Move the event-basedOn reference](changing-data.md#moving-an-event-basedon-reference) to another CarePlan of the patient |
| `<t>` | [Retarget](changing-data.md#retargeting-a-platform-careplan-to-this-task) one of the patient's platform CarePlans to this Task |
| `<s>` | [Change the status](changing-data.md#changing-the-status-of-an-orca-task) of this ORCA Task |
| `<h>` / `<a>` | History / audit trail of the Task |
| `<r>` | Reload |

On the task page, `<s>` is about the ORCA Task, not about a platform CarePlan.

## CarePlan details

`<enter>` on a CarePlan shows its details and its activities as a table. It works on an ORCA CarePlan in the related list and on a platform CarePlan on the patient or task page. For a platform CarePlan, the patient or task panel stays visible above it.

![An ORCA CarePlan](images/careplan-orca.svg)

![A platform CarePlan below its patient](images/careplan-platform.svg)

`<d>` shows the JSON. For a platform CarePlan, `<o>` opens it in the Backoffice.

### Opening a CarePlan in the Backoffice

`<o>` on a platform CarePlan opens `<backofficeUrl>/careplans/<id>` in your browser. `backofficeUrl` is set per environment in the [configuration](configuration.md). Without it, the status line says it is missing.

## Questionnaires and responses

`<enter>` on a Questionnaire shows its questions as a table. On a QuestionnaireResponse it shows the questions with their answers.

![A Questionnaire](images/questionnaire.svg)

![A QuestionnaireResponse](images/questionnaireresponse.svg)
