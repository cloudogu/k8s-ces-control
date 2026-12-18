# Backups and restores

k8s-ces-control maps the Backup and Restore resources of the
[k8s-backup-operator](https://github.com/cloudogu/k8s-backup-operator) to the backup API of
[ces-control-api](https://github.com/cloudogu/ces-control-api).

## Listing backups (`AllBackups`)

Backups being deleted (`Deleting=True` or `metadata.deletionTimestamp` set) are left out.

`outcome` (first matching row) and `status`, which older clients read:

| Backup                                    | `outcome`                     | `status`     |
|-------------------------------------------|-------------------------------|--------------|
| `Canceled=True`                           | `OUTCOME_CANCELED`            | `failed`     |
| `Succeeded` missing or `Unknown`          | `OUTCOME_IN_PROGRESS`         | `inProgress` |
| `Succeeded=True`                          | `OUTCOME_SUCCEEDED`           | `completed`  |
| `Succeeded=False`, a unit succeeded       | `OUTCOME_PARTIALLY_SUCCEEDED` | `failed`     |
| `Succeeded=False`, no unit succeeded      | `OUTCOME_FAILED`              | `failed`     |

- `legacy`: no units and `Succeeded=True`, i.e. created before the operator recorded units. Always `COVERAGE_FULL`.
- `backup_coverage`: `status.backupCoverage`; `COVERAGE_UNSPECIFIED` until the operator sets it.
- `blueprint_id`: `status.blueprintId`, else the annotation `backup.cloudogu.com/blueprintId`.
- `units`: in the order global config, V2 dogus, dogus, components.

### Compatibility check

`compatible` means restoring the backup changes data only, no versions. The check covers the whole backup, regardless
of its outcome or a restore's selection:

- Blueprint ID: the backup's equals the system's (display name of the first Blueprint; none without Blueprint or
  Blueprint CRD). Two missing IDs match.
- Dogus (not for legacy backups): every dogu of the backup, including the V2 dogus unit, is installed in the backed-up
  version. Further installed dogus don't matter.

`incompatibility_reasons` lists every finding, e.g. `dogu cas: installed 7.1.0-1, backup 7.0.0-1`. Restore resources
created directly in the cluster are not checked.

Clients offer a restore if the backup is `compatible` and `OUTCOME_SUCCEEDED` or `OUTCOME_PARTIALLY_SUCCEEDED`; units
in `UNIT_STATE_SUCCEEDED` can be restored. `restorable` (deprecated) is `compatible` and `OUTCOME_SUCCEEDED`.

## Last successful backup (`LastSuccessful`)

The newest backup by `status.completionTimestamp` that is not being deleted, `OUTCOME_SUCCEEDED` and `COVERAGE_FULL`
or legacy, mapped as in `AllBackups`. `NOT_FOUND` if there is none.

## Creating restores (`CreateRestore`)

Without `selection` the whole backup is restored, with it only the picked `dogus`, `components`, `global_config` and
`v2_dogus`. Legacy backups have no units and can only be restored whole.

1. Empty selection or a picked unit missing in the backup: `INVALID_ARGUMENT`.
2. Incompatible backup: `FAILED_PRECONDITION`.
3. Otherwise a Restore `restore-YYYYMMDD-HHMMSS` is created. Unpicked dogus and components go to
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
