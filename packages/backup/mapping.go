package backup

import (
	pbBackup "github.com/cloudogu/ces-control-api/generated/backup"
	v1 "github.com/cloudogu/k8s-backup-lib/api/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func mapBackup(backup *v1.Backup, incompatibilityReasons []string) *pbBackup.BackupResponse {
	compatible := len(incompatibilityReasons) == 0
	outcome := backupOutcome(backup)
	backupResponse := &pbBackup.BackupResponse{
		Id:                     backup.Name,
		StartTime:              backup.Status.StartTimestamp.String(),
		EndTime:                backup.Status.CompletionTimestamp.String(),
		Status:                 statusFromOutcome(outcome),
		CurrentVersion:         true,
		Restorable:             compatible && outcome == pbBackup.Outcome_OUTCOME_SUCCEEDED, //nolint:staticcheck // deprecated, still read by the old Admin-Dogu
		BlueprintId:            backupBlueprintID(backup),
		Outcome:                outcome,
		Coverage:               backupCoverage(backup.Status.BackupCoverage),
		Units:                  mapBackupUnits(&backup.Status),
		Compatible:             compatible,
		IncompatibilityReasons: incompatibilityReasons,
	}
	if isLegacy(backup) {
		applyLegacyFields(backupResponse)
	}
	return backupResponse
}

// mapRestore takes the restore's backup, or nil if it is gone.
func mapRestore(restore *v1.Restore, backup *v1.Backup) *pbBackup.RestoreResponse {
	blueprintId := ""
	if backup != nil {
		blueprintId = backupBlueprintID(backup)
	}
	return &pbBackup.RestoreResponse{
		BackupId:    restore.Spec.BackupName,
		StartTime:   restore.CreationTimestamp.String(),
		Success:     meta.IsStatusConditionTrue(restore.Status.Conditions, v1.ConditionSucceeded), //nolint:staticcheck // deprecated, still read by the old Admin-Dogu
		BlueprintId: blueprintId,
		Id:          restore.Name,
		Outcome:     outcomeFromUnits(restore.Status.Conditions, restore.Status.Units),
		Units:       mapRestoreUnits(restore.Status.Units),
		Coverage:    restoreCoverage(&restore.Spec),
		EndTime:     restoreEndTime(&restore.Status),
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
	response.Coverage = pbBackup.Coverage_COVERAGE_FULL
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

func backupCoverage(coverage v1.BackupCoverage) pbBackup.Coverage {
	switch coverage {
	case v1.BackupCoverageFull:
		return pbBackup.Coverage_COVERAGE_FULL
	case v1.BackupCoveragePartial:
		return pbBackup.Coverage_COVERAGE_PARTIAL
	default:
		return pbBackup.Coverage_COVERAGE_UNSPECIFIED
	}
}

// mapBackupUnits maps the units in order of the status and adds missing information like the versions.
func mapBackupUnits(status *v1.BackupStatus) []*pbBackup.BackupUnit {
	var units []*pbBackup.BackupUnit
	if status.GlobalConfig != nil {
		units = append(units, newBackupUnit(pbBackup.UnitType_UNIT_TYPE_GLOBAL_CONFIG, status.GlobalConfig.UnitStatus))
	}
	if status.V2Dogus != nil {
		unit := newBackupUnit(pbBackup.UnitType_UNIT_TYPE_DOGU_V2, status.V2Dogus.UnitStatus)
		for _, dogu := range status.V2Dogus.Dogus {
			unit.V2Dogus = append(unit.V2Dogus, &pbBackup.DoguVersion{Name: dogu.Name, Version: dogu.Version})
		}
		units = append(units, unit)
	}
	for _, dogu := range status.Dogus {
		unit := newBackupUnit(pbBackup.UnitType_UNIT_TYPE_DOGU, dogu.UnitStatus)
		unit.DoguName = dogu.Name
		unit.DoguVersion = dogu.Version
		units = append(units, unit)
	}
	if status.Components != nil {
		unit := newBackupUnit(pbBackup.UnitType_UNIT_TYPE_COMPONENTS, status.Components.UnitStatus)
		for _, component := range status.Components.Components {
			unit.Components = append(unit.Components, &pbBackup.ComponentVersion{Name: component.Name, Version: component.Version})
		}
		units = append(units, unit)
	}
	return units
}

func mapRestoreUnits(units []v1.IdentifiedUnitStatus) []*pbBackup.RestoreUnit {
	var restoreUnits []*pbBackup.RestoreUnit
	for _, unit := range units {
		restoreUnits = append(restoreUnits, &pbBackup.RestoreUnit{
			Type:     unitType(unit.Type),
			DoguName: unit.Name,
			State:    unitState(unit.State),
			Reason:   unit.Reason,
			Message:  unit.Message,
		})
	}
	return restoreUnits
}

func restoreCoverage(spec *v1.RestoreSpec) pbBackup.Coverage {
	ignoreOptionSet := spec.Options != nil && (spec.Options.IgnoreGlobalConfig || spec.Options.IgnoreV2Dogus)
	if len(spec.ExcludedDogus) > 0 || len(spec.ExcludedComponents) > 0 || ignoreOptionSet {
		return pbBackup.Coverage_COVERAGE_PARTIAL
	}
	return pbBackup.Coverage_COVERAGE_FULL
}

func restoreEndTime(status *v1.RestoreStatus) string {
	succeeded := meta.FindStatusCondition(status.Conditions, v1.ConditionSucceeded)
	if succeeded == nil || succeeded.Status == metav1.ConditionUnknown {
		return ""
	}
	return succeeded.LastTransitionTime.String()
}

func unitType(unitType v1.UnitType) pbBackup.UnitType {
	switch unitType {
	case v1.UnitTypeGlobalConfig:
		return pbBackup.UnitType_UNIT_TYPE_GLOBAL_CONFIG
	case v1.UnitTypeDogu:
		return pbBackup.UnitType_UNIT_TYPE_DOGU
	case v1.UnitTypeDoguV2:
		return pbBackup.UnitType_UNIT_TYPE_DOGU_V2
	case v1.UnitTypeComponents:
		return pbBackup.UnitType_UNIT_TYPE_COMPONENTS
	default:
		return pbBackup.UnitType_UNIT_TYPE_UNSPECIFIED
	}
}

func newBackupUnit(unitType pbBackup.UnitType, status v1.UnitStatus) *pbBackup.BackupUnit {
	return &pbBackup.BackupUnit{Type: unitType, State: unitState(status.State), Reason: status.Reason, Message: status.Message}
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
