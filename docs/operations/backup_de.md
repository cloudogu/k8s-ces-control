# Backups und Restores

k8s-ces-control bildet die Backup- und Restore-Ressourcen des
[k8s-backup-operator](https://github.com/cloudogu/k8s-backup-operator) auf die Backup-API aus
[ces-control-api](https://github.com/cloudogu/ces-control-api) ab.

## Backups auflisten (`AllBackups`)

Backups, die gerade gelöscht werden (`Deleting=True` oder `metadata.deletionTimestamp` gesetzt), werden nicht gelistet.

`outcome` (erste passende Zeile) und `status`, den ältere Clients lesen:

| Backup                                    | `outcome`                     | `status`     |
|-------------------------------------------|-------------------------------|--------------|
| `Canceled=True`                           | `OUTCOME_CANCELED`            | `failed`     |
| `Succeeded` fehlt oder `Unknown`          | `OUTCOME_IN_PROGRESS`         | `inProgress` |
| `Succeeded=True`                          | `OUTCOME_SUCCEEDED`           | `completed`  |
| `Succeeded=False`, eine Unit erfolgreich  | `OUTCOME_PARTIALLY_SUCCEEDED` | `failed`     |
| `Succeeded=False`, keine Unit erfolgreich | `OUTCOME_FAILED`              | `failed`     |

- `legacy`: keine Units und `Succeeded=True`, also erstellt, bevor der Operator Units erfasst hat. Immer
  `COVERAGE_FULL`.
- `backup_coverage`: `status.backupCoverage`; `COVERAGE_UNSPECIFIED`, bis der Operator ihn setzt.
- `blueprint_id`: `status.blueprintId`, sonst die Annotation `backup.cloudogu.com/blueprintId`.
- `units`: in der Reihenfolge globale Konfiguration, V2-Dogus, Dogus, Komponenten.

### Kompatibilitätsprüfung

`compatible` heißt: Das Wiederherstellen des Backups ändert nur Daten, keine Versionen. Geprüft wird das ganze Backup,
unabhängig von seinem Ergebnis und von der Auswahl eines Restores:

- Blueprint-ID: die des Backups entspricht der des Systems (Anzeigename des ersten Blueprints; keine ohne Blueprint
  oder Blueprint-CRD). Zwei fehlende IDs passen zusammen.
- Dogus (nicht bei Legacy-Backups): jedes Dogu des Backups, auch aus der V2-Dogu-Unit, ist in der gesicherten Version
  installiert. Weitere installierte Dogus spielen keine Rolle.

`incompatibility_reasons` nennt jeden Befund, z. B. `dogu cas: installed 7.1.0-1, backup 7.0.0-1`. Direkt im Cluster
angelegte Restore-Ressourcen werden nicht geprüft.

Clients bieten einen Restore an, wenn das Backup `compatible` und `OUTCOME_SUCCEEDED` oder
`OUTCOME_PARTIALLY_SUCCEEDED` ist; wiederherstellbar sind die Units mit `UNIT_STATE_SUCCEEDED`. `restorable`
(veraltet) ist `compatible` und `OUTCOME_SUCCEEDED`.

## Letztes erfolgreiches Backup (`LastSuccessful`)

Das neueste Backup nach `status.completionTimestamp`, das nicht gerade gelöscht wird, `OUTCOME_SUCCEEDED` ist und
`COVERAGE_FULL` oder Legacy, abgebildet wie in `AllBackups`. `NOT_FOUND`, wenn es keins gibt.

## Restores anlegen (`CreateRestore`)

Ohne `selection` wird das ganze Backup wiederhergestellt, mit ihr nur die ausgewählten `dogus`, `components`,
`global_config` und `v2_dogus`. Legacy-Backups haben keine Units und lassen sich nur als Ganzes wiederherstellen.

1. Leere Auswahl oder eine ausgewählte Unit, die das Backup nicht enthält: `INVALID_ARGUMENT`.
2. Inkompatibles Backup: `FAILED_PRECONDITION`.
3. Sonst wird ein Restore `restore-YYYYMMDD-HHMMSS` angelegt. Nicht ausgewählte Dogus und Komponenten landen in
   `spec.excludedDogus` / `spec.excludedComponents`, nicht ausgewählte globale Konfiguration und V2-Dogus in
   `spec.options.ignoreGlobalConfig` / `ignoreV2Dogus`.

Fehler nennen alle Befunde, und es wird kein Restore angelegt. Das Ergebnis des Backups wird hier nicht geprüft; der
Operator lehnt Restores unbrauchbarer Backups oder Units ab.

## Restores auflisten (`AllRestores`)

Abgebildet wie Backups, ohne `OUTCOME_CANCELED`. Restores, die der Operator vor der Planung ablehnt, haben keine Units
und enden als `OUTCOME_FAILED`. Unterschiede:

- `restore_coverage`: `status.restoreCoverage`, die eigene Auswahl des Restores; `COVERAGE_UNSPECIFIED`, bis der
  Operator ihn setzt.
- `backup_coverage`: `status.backupCoverage`, die Coverage des wiederhergestellten Backups; `COVERAGE_FULL` für
  Legacy-Backups, `COVERAGE_UNSPECIFIED`, bis der Operator ihn setzt.
- `blueprint_id`: `status.blueprintId` des Restores.
- `start_time`: Erstellungszeit; `end_time`: letzte Änderung von `Succeeded`, sobald sie `True` oder `False` ist.
