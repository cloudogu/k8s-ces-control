# Backups and restores

k8s-ces-control maps the Backup and Restore resources of the
[k8s-backup-operator](https://github.com/cloudogu/k8s-backup-operator) to the backup API of
[ces-control-api](https://github.com/cloudogu/ces-control-api).

## Listing backups (`AllBackups`)

Backups being deleted (`Deleting=True` or `metadata.deletionTimestamp` set) are left out.

`outcome` (first matching row) and `status`, which older clients read:

| Backup                               | `outcome`                     | `status`     |
|--------------------------------------|-------------------------------|--------------|
| `Canceled=True`                      | `OUTCOME_CANCELED`            | `failed`     |
| `Succeeded` missing or `Unknown`     | `OUTCOME_IN_PROGRESS`         | `inProgress` |
| `Succeeded=True`                     | `OUTCOME_SUCCEEDED`           | `completed`  |
| `Succeeded=False`, a unit succeeded  | `OUTCOME_PARTIALLY_SUCCEEDED` | `failed`     |
| `Succeeded=False`, no unit succeeded | `OUTCOME_FAILED`              | `failed`     |

- `legacy`: no units and `Succeeded=True`, i.e. created before the operator recorded units. Always `COVERAGE_FULL`.
- `backup_coverage`: `status.backupCoverage`; `COVERAGE_UNSPECIFIED` until the operator sets it.
- `blueprint_id`: `status.blueprintId`, else the annotation `backup.cloudogu.com/blueprintId`.
- `units`: in the order global config, V2 dogus, dogus, components.

### Compatibility check

A compatible unit can be restored without changing the system: no versions, no FQDN or domain. Each unit is checked
regardless of its state:

- Dogu: installed in the backed-up version.
- V2 dogus: every V2 dogu is installed in the backed-up version; one changed V2 dogu makes the whole unit incompatible.
- Components: every component is installed (Component resource) in the backed-up version; one changed component makes
  the whole unit incompatible, so none of its components can be picked.
- Global config: the system's `fqdn` and `domain` equal the backed-up ones.

Further installed dogus and components don't matter. Unit backups ignore the blueprint ID.

Legacy backups have no units and are checked as a whole by blueprint ID only: the backup's equals the system's. Two
missing IDs match.

## Last successful backup (`LastSuccessful`)

The newest backup by `status.completionTimestamp` that is not being deleted, `OUTCOME_SUCCEEDED` and `COVERAGE_FULL`
or legacy, mapped as in `AllBackups`. `NOT_FOUND` if there is none.

## Creating restores (`CreateRestore`)

Without `selection` the whole backup is restored, with it only the picked `dogus`, `components`, `global_config` and
`v2_dogus`. Legacy backups have no units and can only be restored whole.

1. A backup that is being deleted or still in progress: `FAILED_PRECONDITION`.
2. Empty selection or a picked unit missing in the backup: `INVALID_ARGUMENT`.
3. Without selection a backup that is not `COMPATIBILITY_COMPATIBLE`, with selection a picked incompatible unit:
   `FAILED_PRECONDITION`.
4. Otherwise a Restore `restore-YYYYMMDD-HHMMSS` is created. Unpicked dogus and components go to
   `spec.excludedDogus` / `spec.excludedComponents`, unpicked global config and V2 dogus to
   `spec.options.ignoreGlobalConfig` / `ignoreV2Dogus`.

Errors list all findings, and no Restore is created. The backup's outcome is not checked here; the operator rejects
restores of unusable backups or units.

## Listing restores (`AllRestores`)

Mapped like backups, without `OUTCOME_CANCELED`. Restores the operator rejects before planning have no units and end
as `OUTCOME_FAILED`. Differences:

- `restore_coverage`: `status.restoreCoverage`, the restore's own selection; `COVERAGE_UNSPECIFIED` until the operator
  sets it.
- `backup_coverage`: `status.backupCoverage`, the coverage of the restored backup; `COVERAGE_FULL` for legacy backups,
  `COVERAGE_UNSPECIFIED` until the operator sets it.
- `blueprint_id`: `status.blueprintId` of the Restore.
- `start_time`: creation time; `end_time`: last change of `Succeeded` once it is `True` or `False`.
