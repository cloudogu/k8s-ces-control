# Debug-Mode

Der Debug-Mode wird über die Custom Resource `DebugMode` mit dem Namen `debug-mode` gesteuert.
`k8s-ces-control` legt diese Ressource beim Aktivieren an bzw. aktualisiert sie und setzt beim Deaktivieren
den Deaktivierungszeitpunkt auf „jetzt“. Das eigentliche Umschalten der Log-Level übernimmt der
Debug-Mode-Operator.

* Aktivieren: `spec.deactivateTimestamp` wird auf „jetzt + Timer“ gesetzt. Wird die Ressource neu angelegt, ist
  `spec.targetLogLevel` `DEBUG`.
* Deaktivieren: `spec.deactivateTimestamp` wird auf „jetzt“ gesetzt.
* Status: Der Debug-Mode gilt als aktiv, solange `status.phase` nicht `Completed` ist. Eine Fehlermeldung wird aus
  der Condition `Failed` gelesen.

> **Hinweis:** Die frühere Registry in der ConfigMap `debug-mode-registry` wird nicht mehr verwendet und kann gelöscht
> werden.
