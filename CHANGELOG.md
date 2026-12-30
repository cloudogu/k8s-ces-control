# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]
### Added
- [#117] Backups and restores are handled unit-based: outcome (incl. partially succeeded), backup coverage, legacy
  marker, units with their states, restore id, restore coverage, backup coverage of the restored backup and restore
  end time added; see `docs/operations/backup_en.md`
- [#117] Restores can be limited to a selection of units
- [#117] `LastSuccessful` returns the newest succeeded full or legacy backup, `NotFound` if there is none
- [#119] Support for V3 Dogus in the dogu administration (list, start/stop/restart, Log Level via `mainLogLevel`)
- [#124] The dogu list returns the installed app version of V3 Dogus; it is empty for V2 Dogus

### Changed
- [#117] Backup `status` and restore `success` are derived from conditions and unit states instead of `status.status`
- [#117] Listing backups and creating restores work without a Blueprint and without the Blueprint CRD
- [#117] Backup compatibility is checked per unit, so they can be partially compatible; legacy backups are checked against blueprint ID only; `restorable` means fully compatible and succeeded
- [#117] Update k8s-backup-lib to unreleased b7f405b, k8s-component-lib to v1.15.0, ces-control-api, k8s libs, makefiles and Go to 1.27.5
- [#119] Switch to k8s-dogu-lib v3; requires a Dogu CRD with `v3beta1` and the Dogu operator's conversion webhook

### Removed
- [#119] Legacy ConfigMap based debug mode (`debug-mode-registry`) including its watcher; the debug mode is
  controlled exclusively via the `DebugMode` resource
- [#119] Unused bulk actions for all dogus (stop/start all, set log level for all) and the dogu log level backup/restore
- [#119] RBAC rules only needed by the removed code (configmap create/delete, dogu watch)

### Security
- [#122] Update Go to 1.27.5 to fix CVE-2026-111943

## [v1.13.0] - 2026-09-21
### Added
 - [#114] Add Category as part of the Dogu-Response

## [v1.12.0] - 2026-09-15
### Added
- [#112] pass debug-mode errormessage to client

## [v1.11.2] - 2026-07-16
### Fixed
- [#110] Avoid updating the debug mode with an invalid resource version if the debug mode resource was not found when activating it.

## [v1.11.1] - 2026-06-05
### Fixed
- [#106] Remove hardcoded cluster domain for loki-gateway url

## [v1.11.0] - 2026-05-29
### Added
- [#104] Implement timeout functions for backup api

## [v1.10.4] - 2026-04-23
- [#100] Read default retention policy from garbage collector cronjob

## [v1.10.3] - 2026-03-25
### Security
- [#98] Update `google.golang.org/grpc` to fix CVE-2026-33186

## [v1.10.2] - 2026-03-06
### Security
- [#94] Replace legacy grpc health probe binary with builtin kubernetes grpc health probes to avoid CVE-2025-68121

## [v1.10.1] - 2026-03-05
### Removed
- [#96] remove monitoring stack from ces-control

## [v1.10.0] - 2026-02-27
### Removed
- [#92] Adapter to trigger the maintenance mode
  - This functionality was not used anymore and therefore unnecessary.

## [v1.9.0] - 2025-12-18
### Changed
- [#90] extend support-archive GRPC-API to allow asynchronous handling of support archives

## [v1.8.1] - 2025-12-09
### Changed
- [#88] use ces-build-lib 5.0.0 with ecosystem-core

## [v1.8.0] - 2025-11-07
### Added 
- [#68] Get backups and restores from cluster
- [#76] get & set backup-schedule
- [#76] get retention-policy
- [#77] Create backups in ui
- [#80] Create restores in ui

### Changed
- [#80] Update blueprint-lib to v3.0.1

## [v1.7.3] - 2025-10-13
### Changed
- [#73] Update blueprint-lib to v2.0.0
- [#73] Use Blueprint-Displayname to display the blueprint name in the UI

## [v1.7.2] - 2025-09-17
### Fixed
- [#71] remove unused maintenance mode code.

## [v1.7.1] - 2025-08-29
### Fixed
- [#70] use UnixMilli instead of Unix Time for DebugMode Status request

## [v1.7.0] - 2025-08-14
### Added
- [#66] Create debugMode-CRs 

## [v1.6.0] - 2025-08-08
### Added
- [#64] Create supportArchive-CRs and download the corresponding support archive when created

## [v1.5.0] - 2025-07-16
### Added
- [#62] add metadata mapping for logLevel

## [v1.4.0] - 2025-04-23
### Changed
- [#60] Set sensible resource requests and limits

## [v1.3.1] - 2025-03-06
### Fixed
- [#45] Fixed sporadically failing test
- [#57] Fix missing RBAC role to list blueprints

## [v1.3.0] - 2025-01-31
### Changed
- [#55] Use Dogu-CR & DoguRestart-CR to administer dogus instead of deployments
- [#55] Update go version to 1.23.2

## [v1.2.1] - 2024-12-19
### Fixed
- [#53] Fix critical CVEs by updating grpc_health_probe to 0.4.36

## [v1.2.0] - 2024-12-10
### Added
- [#51] NetworkPolicy to block all ingress traffic
  - Dependent Dogus and Components must bring their own NetworkPolicy to access k8s-ces-control
- [#51] Ingress Network Policy for Loki-gateway so that k8s-ces-control can access it

## [v1.1.0] - 2024-11-25
### Fixed
- [#48] Fix not applying development values to helm values

### Changed
- [#47] drastically reduce RBAC permissions

## [v1.0.0] - 2024-10-30
### Changed
- [#43] Make imagePullSecrets configurable via helm values and use `ces-container-registries` as default.
- [#41] Use dogu v2 api
- [#41] Update go version to 1.23.2

## [v0.11.1] - 2024-10-07
### Fixed
- [#39] Fix helm dependency version constraint for loki and allow loki versions >=2.9.1-0 and <4.0.0-0

## [v0.11.0] - 2024-09-20
### Changed
- [#35] - Use k8s-registry-lib to read and write log level

## [v0.10.0] - 2024-09-18
### Changed
- [#37] - Relicense to AGPL-3.0-only

## [v0.9.0] - 2024-07-15

### Changed
- [#33] - Use configmap based dogu registry instead of etcd to retrieve dogu.jsons

## [v0.8.1] - 2024-05-24
### Fixed
- [#31] After setting a new log level for a dogu, the dogu restarts even when it is stopped - dogu should stay stopped

## [v0.8.0] - 2024-05-23
### Changed
- Update Makefiles to 9.0.5

### Added
- [#27] API GetDoguList reports current LogLevel
- [#25] API to set log level for a dogu
  - when the provided log level differs from the log level set in the config, a dogu restart is triggered to apply the change

### Fixed
- A bug where the healthcheck never returned the correct container state (#29) 

## [v0.7.0] - 2024-05-02
### Added
- [#23] Add new query API for Dogu-Logs
  - The GRPC-API-definition is now located at https://github.com/cloudogu/ces-control-api


## [v0.6.0] - 2024-03-27
### Added
- GetBlueprintId endpoint added (#21)
    - retrieves the blueprint id of the currently installed blueprint, if applicable.

## [v0.5.0] - 2023-12-11
### Added
- [#17] Provide logs from loki
- [#18] Patch-templates for mirroring into airgapped environments
### Changed
- [#18] Extract yaml wallpaper into helm templates folder

## [v0.4.0] - 2023-11-14
### Added
- [#15] Add first version of debug mode for dogus without data collection and log rotation.

## [v0.3.0] - 2023-09-15
### Changed
- [#13] Move component-dependencies to helm-annotations

## [v0.2.0] - 2023-09-05
### Added
- [#9] Add API-endpoints for start, stop & restart dogus
- [#11] Add API-endpoints for dogu-health

## [v0.1.1] - 2023-08-31
### Added
- [#7] Add "k8s-etcd" as a dependency to the helm-chart

## [v0.1.0] - 2023-08-14
### Added
- [#5] Initialize a first version for the `k8s-ces-control`. In contrast to the prior poc status k8s-ces-control does not use TLS or service account verification, because the current Admin-Dogu does not support this.
- [#5] Add Helm chart release process to project
