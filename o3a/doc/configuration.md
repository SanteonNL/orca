# Configuration and files

## The configuration file

o3a reads its environments from `~/.o3a/config.json`, and only from that file name. On Windows that is `%USERPROFILE%\.o3a\config.json`. Nothing is built into the program: without the file, o3a does not start.

To use another file for one run, pass `--config <file>` or set `$O3A_CONFIG`. The header shows which file is in use. `o3a --init-config` writes a template to fill in.

```json
{
  "backupDir": "",
  "environments": [
    {
      "name": "tst",
      "protected": false,
      "allowPurge": true,
      "platformUrl": "https://<platform-store>.fhir.azurehealthcareapis.com",
      "backofficeUrl": "https://<backoffice host>",
      "tenants": [
        { "name": "tenant1", "orcaUrl": "https://<orca-store>.fhir.azurehealthcareapis.com" }
      ]
    },
    {
      "name": "prd",
      "protected": true,
      "platformUrl": "https://<platform-store>.fhir.azurehealthcareapis.com",
      "tenants": [
        { "name": "tenant1", "orcaUrl": "https://<orca-store>.fhir.azurehealthcareapis.com" }
      ]
    }
  ]
}
```

Environments and tenants appear in the pickers in the order of the file.

| Field | Per | Meaning |
|---|---|---|
| `backupDir` | top level | Optional. An absolute path where a [hard delete or purge](deleting.md#hard-delete) keeps a copy of what it removes. Leave it empty to keep no copies. |
| `name` | environment | The name shown and used with `--env`, such as `tst` |
| `protected` | environment | `true` makes the environment read-only unless o3a is started with `--allow-protected-writes`. Set it for production. |
| `allowPurge` | environment | `true` enables [purging soft-deleted Patients](deleting.md#purging-soft-deleted-patients). Leave it off outside test environments. |
| `platformUrl` | environment | The FHIR base URL of the platform store. Needed for the patient and task pages, the event-basedOn repairs, and the platform store in the resource browser. |
| `backofficeUrl` | environment | The root of the Backoffice web application. `<o>` opens `<backofficeUrl>/careplans/<id>`. |
| `name` | tenant | The name shown and used with `--tenant` |
| `orcaUrl` | tenant | The FHIR base URL of the tenant's ORCA store |

o3a gets an access token for each store with `az account get-access-token --resource <url>`, so your `az login` account needs access to every store you open.

## What o3a writes

o3a keeps no local copy of patient data, because local files can end up in synced or replicated profiles. Changes and normal (soft) deletes rely on the store's own history, which keeps every earlier version.

| What | Where | Patient data? |
|---|---|---|
| The configuration | `~/.o3a/config.json` | No |
| The last environment and tenant | `~/.o3a/last.json` | No |
| The backup of a hard delete or purge | `<backupDir>/<timestamp>_<env>_<tenant>_o3a-delete_<id>/` or `…_o3a-purge-patients/`, only when `backupDir` is set | Yes |

A hard delete and a purge remove the history too, so a backup in `backupDir` is the only copy that remains. Set `backupDir` only to a folder that is not synced or replicated, for example on an encrypted local disk, and delete backups when you no longer need them. Without `backupDir` these actions keep nothing, and their typed confirmation ends in `without backup`.
