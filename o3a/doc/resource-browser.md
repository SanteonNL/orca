# Resource browser

The ServiceRequest list shows the ORCA enrollments. The resource browser is the other way in: it walks the **whole store** from the top down, without starting from a ServiceRequest. Open it with `<b>` on the ServiceRequest list. It is read-only.

## Top-level types

The first page lists the resource types that do not hang under anything else, with how many of each the store holds. The counts are fetched in the background.

![Top-level resource types](images/browse-roots.svg)

| Key | What it does |
|---|---|
| `<enter>` | List the resources of the selected type |
| `<tab>` | Switch between the ORCA store and the platform store |
| `<r>` | Count again |
| `<esc>` | Back to the ServiceRequest list |

## Switching between the ORCA and the platform store

`<tab>` on the first page switches between:

- the **ORCA store** of the open tenant, for example `ORCA act/fxc`;
- the **platform store** of the open environment, for example `platform act`.

The title and status line say which store you are in, and the counts are fetched again. Every page you open from there stays in that store: lists, resources, JSON, history and audit trail. If the environment has no platform store in the configuration, the status line says so and you stay in the ORCA store.

![The platform store in the resource browser](images/browse-platform.svg)

## A list of resources

A list shows the resources of one type, or the resources found under another resource, newest first. The title shows the path you followed, for example `Patient › Patient/p2 › CarePlan[2]`.

![A list of resources](images/browse-list.svg)

| Key | What it does |
|---|---|
| `<enter>` | Open the resource |
| `<d>` | JSON |
| `</>` | Filter the loaded rows |
| `<m>` | Load more, when the list stopped at its limit |
| `<r>` | Reload |
| `<h>` / `<a>` | History / audit trail |

A list loads up to 1000 resources at a time. If the store has more, the status line says so and `<m>` loads the next 1000.

## One resource

A resource page shows the resource's details and two kinds of rows:

- **↳ under it**: the resources that point at this one, found by a search such as `CarePlan.subject`, with how many there are. `<enter>` lists them.
- **→ points at**: the resources this one references. `<enter>` opens that resource.

![One resource with what hangs under it](images/browse-resource.svg)

| Key | What it does |
|---|---|
| `<enter>` | Follow the selected row |
| `<d>` | JSON of this resource |
| `<h>` / `<a>` | History / audit trail of this resource |

## The hierarchy

The tree o3a follows comes from `internal/orca/hierarchy.go`:

- `RootTypes` lists the top-level types: Patient, Organization, Practitioner, PlanDefinition, Questionnaire, AuditEvent and SearchParameter.
- `childLinks` says which types hang under which, through which search parameter. For example, CarePlans, Tasks and ServiceRequests hang under a Patient.

To add a type to the tree, add an entry there. The same hierarchy is used for both stores.
