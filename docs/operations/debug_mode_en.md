# Debug mode

The debug mode is controlled via the custom resource `DebugMode` named `debug-mode`.
`k8s-ces-control` creates or updates this resource on activation and sets the deactivation timestamp to "now" on
deactivation. Switching the log levels is done by the debug mode operator.

* Enable: `spec.deactivateTimestamp` is set to "now + timer". If the resource is created, `spec.targetLogLevel` is
  `DEBUG`.
* Disable: `spec.deactivateTimestamp` is set to "now".
* Status: The debug mode is considered active as long as `status.phase` is not `Completed`. An error message is read
  from the condition `Failed`.

> **Note:** The former registry in the config map `debug-mode-registry` is no longer used and can be deleted.
