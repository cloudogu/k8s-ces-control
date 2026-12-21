package backup

import (
	pbBackup "github.com/cloudogu/ces-control-api/generated/backup"
	v1 "github.com/cloudogu/k8s-backup-lib/api/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func mapBackup(backup *v1.Backup, compat compatibility) *pbBackup.BackupResponse {
	fullyCompatible := compat.level == pbBackup.Compatibility_COMPATIBILITY_COMPATIBLE
	outcome := backupOutcome(backup)
	backupResponse := &pbBackup.BackupResponse{
		Id:                     backup.Name,
		StartTime:              backup.Status.StartTimestamp.String(),
		EndTime:                backup.Status.CompletionTimestamp.String(),
		Status:                 statusFromOutcome(outcome),
		CurrentVersion:         true,
		Restorable:             fullyCompatible && outcome == pbBackup.Outcome_OUTCOME_SUCCEEDED, //nolint:staticcheck // deprecated, still read by the old Admin-Dogu
		BlueprintId:            backupBlueprintID(backup),
		Outcome:                outcome,
		BackupCoverage:         mapCoverage(backup.Status.BackupCoverage),
		Units:                  mapBackupUnits(&backup.Status.UnitsStatus, compat),
		Compatibility:          compat.level,
		IncompatibilityReasons: compat.reasons(),
	}
	if isLegacy(backup) {
		applyLegacyFields(backupResponse)
	}
	return backupResponse
}

func mapRestore(restore *v1.Restore) *pbBackup.RestoreResponse {
	return &pbBackup.RestoreResponse{
		BackupId:        restore.Spec.BackupName,
		StartTime:       restore.CreationTimestamp.String(),
		Success:         meta.IsStatusConditionTrue(restore.Status.Conditions, v1.ConditionSucceeded), //nolint:staticcheck // deprecated, still read by the old Admin-Dogu
		BlueprintId:     restore.Status.BlueprintID,
		Id:              restore.Name,
		Outcome:         outcomeFromUnits(restore.Status.Conditions, restore.Status.Units()),
		Units:           mapRestoreUnits(&restore.Status.UnitsStatus),
		RestoreCoverage: mapCoverage(restore.Status.RestoreCoverage),
		BackupCoverage:  mapCoverage(restore.Status.BackupCoverage),
		EndTime:         restoreEndTime(&restore.Status),
	}
}

func isDeleting(backup *v1.Backup) bool {
	return backup.DeletionTimestamp != nil || meta.IsStatusConditionTrue(backup.Status.Conditions, v1.ConditionDeleting)
}

func isLegacy(backup *v1.Backup) bool {
	return len(backup.Status.Units()) == 0 && meta.IsStatusConditionTrue(backup.Status.Conditions, v1.ConditionSucceeded)
}

func applyLegacyFields(response *pbBackup.BackupResponse) {
	response.Legacy = true
	response.BackupCoverage = pbBackup.Coverage_COVERAGE_FULL
}

// backupBlueprintID falls back to the annotation for backups of the old operator, which have no status.blueprintId.
func backupBlueprintID(backup *v1.Backup) string {
	if backup.Status.BlueprintID != "" {
		return backup.Status.BlueprintID
	}
	return backup.GetAnnotations()[blueprintIdAnnotation]
}

func backupOutcome(backup *v1.Backup) pbBackup.Outcome {
	if meta.IsStatusConditionTrue(backup.Status.Conditions, v1.ConditionCanceled) {
		return pbBackup.Outcome_OUTCOME_CANCELED
	}
	return outcomeFromUnits(backup.Status.Conditions, backup.Status.Units())
}

func outcomeFromUnits(conditions []metav1.Condition, units []v1.IdentifiedUnitStatus) pbBackup.Outcome {
	succeeded := meta.FindStatusCondition(conditions, v1.ConditionSucceeded)
	if succeeded == nil || succeeded.Status == metav1.ConditionUnknown {
		return pbBackup.Outcome_OUTCOME_IN_PROGRESS
	}
	if succeeded.Status == metav1.ConditionTrue {
		return pbBackup.Outcome_OUTCOME_SUCCEEDED
	}
	for _, unit := range units {
		if unit.State == v1.UnitStateSucceeded {
			return pbBackup.Outcome_OUTCOME_PARTIALLY_SUCCEEDED
		}
	}
	return pbBackup.Outcome_OUTCOME_FAILED
}

func statusFromOutcome(outcome pbBackup.Outcome) string {
	switch outcome {
	case pbBackup.Outcome_OUTCOME_IN_PROGRESS:
		return backupStatusInProgress
	case pbBackup.Outcome_OUTCOME_SUCCEEDED:
		return backupStatusCompleted
	default:
		return backupStatusFailed
	}
}

func mapCoverage(coverage v1.Coverage) pbBackup.Coverage {
	switch coverage {
	case v1.CoverageFull:
		return pbBackup.Coverage_COVERAGE_FULL
	case v1.CoveragePartial:
		return pbBackup.Coverage_COVERAGE_PARTIAL
	default:
		return pbBackup.Coverage_COVERAGE_UNSPECIFIED
	}
}

// unit holds the fields shared by BackupUnit and RestoreUnit.
type unit struct {
	unitType   pbBackup.UnitType
	dogu       *pbBackup.DoguVersion
	state      pbBackup.UnitState
	reason     string
	message    string
	v2Dogus    []*pbBackup.DoguVersion
	components []*pbBackup.ComponentVersion
}

// mapUnits maps the units of a backup or restore in the order of UnitsStatus.Units.
func mapUnits(status *v1.UnitsStatus) []unit {
	var units []unit
	if status.GlobalConfig != nil {
		units = append(units, newUnit(pbBackup.UnitType_UNIT_TYPE_GLOBAL_CONFIG, status.GlobalConfig.UnitStatus))
	}
	if status.V2Dogus != nil {
		u := newUnit(pbBackup.UnitType_UNIT_TYPE_DOGU_V2, status.V2Dogus.UnitStatus)
		for _, dogu := range status.V2Dogus.Dogus {
			u.v2Dogus = append(u.v2Dogus, mapDoguVersion(dogu))
		}
		units = append(units, u)
	}
	for _, dogu := range status.Dogus {
		u := newUnit(pbBackup.UnitType_UNIT_TYPE_DOGU, dogu.UnitStatus)
		u.dogu = mapDoguVersion(dogu.DoguVersion)
		units = append(units, u)
	}
	if status.Components != nil {
		u := newUnit(pbBackup.UnitType_UNIT_TYPE_COMPONENTS, status.Components.UnitStatus)
		for _, component := range status.Components.Components {
			u.components = append(u.components, &pbBackup.ComponentVersion{Name: component.Name, Version: component.Version})
		}
		units = append(units, u)
	}
	return units
}

func mapDoguVersion(dogu v1.DoguVersion) *pbBackup.DoguVersion {
	return &pbBackup.DoguVersion{Name: dogu.Name, Version: dogu.Version}
}

func mapBackupUnits(status *v1.UnitsStatus, compat compatibility) []*pbBackup.BackupUnit {
	var backupUnits []*pbBackup.BackupUnit
	for _, u := range mapUnits(status) {
		reasons := compat.unitReasons(u.unitType, u.dogu.GetName())
		backupUnits = append(backupUnits, &pbBackup.BackupUnit{
			Type:                   u.unitType,
			Dogu:                   u.dogu,
			State:                  u.state,
			Reason:                 u.reason,
			Message:                u.message,
			V2Dogus:                u.v2Dogus,
			Components:             u.components,
			Compatible:             len(reasons) == 0,
			IncompatibilityReasons: reasons,
		})
	}
	return backupUnits
}

func mapRestoreUnits(status *v1.UnitsStatus) []*pbBackup.RestoreUnit {
	var restoreUnits []*pbBackup.RestoreUnit
	for _, u := range mapUnits(status) {
		restoreUnits = append(restoreUnits, &pbBackup.RestoreUnit{
			Type:       u.unitType,
			Dogu:       u.dogu,
			State:      u.state,
			Reason:     u.reason,
			Message:    u.message,
			V2Dogus:    u.v2Dogus,
			Components: u.components,
		})
	}
	return restoreUnits
}

func restoreEndTime(status *v1.RestoreStatus) string {
	succeeded := meta.FindStatusCondition(status.Conditions, v1.ConditionSucceeded)
	if succeeded == nil || succeeded.Status == metav1.ConditionUnknown {
		return ""
	}
	return succeeded.LastTransitionTime.String()
}

func newUnit(unitType pbBackup.UnitType, status v1.UnitStatus) unit {
	return unit{unitType: unitType, state: unitState(status.State), reason: status.Reason, message: status.Message}
}

func unitState(state v1.UnitState) pbBackup.UnitState {
	switch state {
	case v1.UnitStateSucceeded:
		return pbBackup.UnitState_UNIT_STATE_SUCCEEDED
	case v1.UnitStateFailed:
		return pbBackup.UnitState_UNIT_STATE_FAILED
	case v1.UnitStateMissing:
		return pbBackup.UnitState_UNIT_STATE_MISSING
	case v1.UnitStateInconsistent:
		return pbBackup.UnitState_UNIT_STATE_INCONSISTENT
	default:
		return pbBackup.UnitState_UNIT_STATE_UNSPECIFIED
	}
}
