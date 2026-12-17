package backup

import (
	"testing"
	"time"

	"github.com/cloudogu/ces-control-api/generated/backup"
	backupV1 "github.com/cloudogu/k8s-backup-lib/api/v1"
	v3 "github.com/cloudogu/k8s-blueprint-lib/v3/api/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func condition(conditionType string, status metav1.ConditionStatus) metav1.Condition {
	return metav1.Condition{Type: conditionType, Status: status, LastTransitionTime: transitionTime}
}

var transitionTime = metav1.NewTime(time.Date(2026, 12, 13, 10, 30, 0, 0, time.UTC))

func unitStatus(state backupV1.UnitState) backupV1.UnitStatus {
	return backupV1.UnitStatus{State: state}
}

type backupView struct {
	status      string
	outcome     backup.Outcome
	coverage    backup.Coverage
	legacy      bool
	blueprintId string
	units       []*backup.BackupUnit
}

func Test_AllBackups_mapping(t *testing.T) {
	legacyAnnotations := map[string]string{blueprintIdAnnotation: "legacy-blueprint"}
	succeeded := condition(backupV1.ConditionSucceeded, metav1.ConditionTrue)
	failed := condition(backupV1.ConditionSucceeded, metav1.ConditionFalse)

	tests := []struct {
		name   string
		backup backupV1.Backup
		want   backupView
	}{
		{
			name:   "Succeeded missing is in progress",
			backup: backupV1.Backup{},
			want:   backupView{status: "inProgress", outcome: backup.Outcome_OUTCOME_IN_PROGRESS},
		},
		{
			name: "Succeeded Unknown is in progress",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{Conditions: []metav1.Condition{
				condition(backupV1.ConditionSucceeded, metav1.ConditionUnknown),
			}}},
			want: backupView{status: "inProgress", outcome: backup.Outcome_OUTCOME_IN_PROGRESS},
		},
		{
			name: "canceled with succeeded units is canceled",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions: []metav1.Condition{succeeded, condition(backupV1.ConditionCanceled, metav1.ConditionTrue)},
				Dogus:      []backupV1.DoguUnitStatus{{Name: "cas", Version: "7.0.0-1", UnitStatus: unitStatus(backupV1.UnitStateSucceeded)}},
			}},
			want: backupView{status: "failed", outcome: backup.Outcome_OUTCOME_CANCELED, units: []*backup.BackupUnit{
				{Type: backup.UnitType_UNIT_TYPE_DOGU, Dogu: &backup.DoguVersion{Name: "cas", Version: "7.0.0-1"}, State: backup.UnitState_UNIT_STATE_SUCCEEDED},
			}},
		},
		{
			name: "no units and Succeeded=True is legacy with blueprint ID from annotation",
			backup: backupV1.Backup{
				ObjectMeta: metav1.ObjectMeta{Annotations: legacyAnnotations},
				Status:     backupV1.BackupStatus{Conditions: []metav1.Condition{succeeded}},
			},
			want: backupView{status: "completed", outcome: backup.Outcome_OUTCOME_SUCCEEDED, coverage: backup.Coverage_COVERAGE_FULL, legacy: true, blueprintId: "legacy-blueprint"},
		},
		{
			name: "no units and Succeeded=False is failed and not legacy, blueprint ID falls back to annotation",
			backup: backupV1.Backup{
				ObjectMeta: metav1.ObjectMeta{Annotations: legacyAnnotations},
				Status:     backupV1.BackupStatus{Conditions: []metav1.Condition{failed}},
			},
			want: backupView{status: "failed", outcome: backup.Outcome_OUTCOME_FAILED, blueprintId: "legacy-blueprint"},
		},
		{
			name: "every unit succeeded is succeeded with coverage and blueprint ID from status",
			backup: backupV1.Backup{
				ObjectMeta: metav1.ObjectMeta{Annotations: legacyAnnotations},
				Status: backupV1.BackupStatus{
					Conditions:     []metav1.Condition{succeeded},
					BackupCoverage: backupV1.CoverageFull,
					BlueprintID:    "unit-blueprint",
					GlobalConfig:   &backupV1.GlobalConfigStatus{UnitStatus: unitStatus(backupV1.UnitStateSucceeded), FQDN: "ces.local", Domain: "local"},
				},
			},
			want: backupView{status: "completed", outcome: backup.Outcome_OUTCOME_SUCCEEDED, coverage: backup.Coverage_COVERAGE_FULL, blueprintId: "unit-blueprint", units: []*backup.BackupUnit{
				{Type: backup.UnitType_UNIT_TYPE_GLOBAL_CONFIG, State: backup.UnitState_UNIT_STATE_SUCCEEDED},
			}},
		},
		{
			name: "Succeeded=False with a succeeded unit is partially succeeded",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions:     []metav1.Condition{failed},
				BackupCoverage: backupV1.CoveragePartial,
				GlobalConfig:   &backupV1.GlobalConfigStatus{UnitStatus: unitStatus(backupV1.UnitStateSucceeded)},
				Components:     &backupV1.ComponentsUnitStatus{UnitStatus: unitStatus(backupV1.UnitStateFailed)},
			}},
			want: backupView{status: "failed", outcome: backup.Outcome_OUTCOME_PARTIALLY_SUCCEEDED, coverage: backup.Coverage_COVERAGE_PARTIAL, units: []*backup.BackupUnit{
				{Type: backup.UnitType_UNIT_TYPE_GLOBAL_CONFIG, State: backup.UnitState_UNIT_STATE_SUCCEEDED},
				{Type: backup.UnitType_UNIT_TYPE_COMPONENTS, State: backup.UnitState_UNIT_STATE_FAILED},
			}},
		},
		{
			name: "no unit succeeded is failed",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions:   []metav1.Condition{failed},
				GlobalConfig: &backupV1.GlobalConfigStatus{UnitStatus: unitStatus(backupV1.UnitStateMissing)},
			}},
			want: backupView{status: "failed", outcome: backup.Outcome_OUTCOME_FAILED, units: []*backup.BackupUnit{
				{Type: backup.UnitType_UNIT_TYPE_GLOBAL_CONFIG, State: backup.UnitState_UNIT_STATE_MISSING},
			}},
		},
		{
			name: "units of all four types are mapped in status order",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions:   []metav1.Condition{failed},
				GlobalConfig: &backupV1.GlobalConfigStatus{UnitStatus: unitStatus(backupV1.UnitStateSucceeded), FQDN: "ces.local", Domain: "local"},
				V2Dogus: &backupV1.V2DogusUnitStatus{
					State: backupV1.UnitStateInconsistent, Reason: "Timeout", Message: "provider timed out",
					Dogus: []backupV1.DoguVersion{{Name: "redmine", Version: "5.1.0-1"}, {Name: "scm", Version: "3.0.0-1"}},
				},
				Dogus: []backupV1.DoguUnitStatus{
					{Name: "cas", Version: "7.0.0-1", State: backupV1.UnitStateFailed, Reason: "Error", Message: "volume lost"},
					{Name: "ldap", Version: "2.6.0-1"},
				},
				Components: &backupV1.ComponentsUnitStatus{
					UnitStatus: unitStatus(backupV1.UnitStateSucceeded),
					Components: []backupV1.ComponentVersion{{Name: "k8s-loki", Version: "3.0.0-1"}},
				},
			}},
			want: backupView{status: "failed", outcome: backup.Outcome_OUTCOME_PARTIALLY_SUCCEEDED, units: []*backup.BackupUnit{
				{Type: backup.UnitType_UNIT_TYPE_GLOBAL_CONFIG, State: backup.UnitState_UNIT_STATE_SUCCEEDED},
				{
					Type: backup.UnitType_UNIT_TYPE_DOGU_V2, State: backup.UnitState_UNIT_STATE_INCONSISTENT, Reason: "Timeout", Message: "provider timed out",
					V2Dogus: []*backup.DoguVersion{{Name: "redmine", Version: "5.1.0-1"}, {Name: "scm", Version: "3.0.0-1"}},
				},
				{Type: backup.UnitType_UNIT_TYPE_DOGU, Dogu: &backup.DoguVersion{Name: "cas", Version: "7.0.0-1"}, State: backup.UnitState_UNIT_STATE_FAILED, Reason: "Error", Message: "volume lost"},
				{Type: backup.UnitType_UNIT_TYPE_DOGU, Dogu: &backup.DoguVersion{Name: "ldap", Version: "2.6.0-1"}, State: backup.UnitState_UNIT_STATE_UNSPECIFIED},
				{
					Type: backup.UnitType_UNIT_TYPE_COMPONENTS, State: backup.UnitState_UNIT_STATE_SUCCEEDED,
					Components: []*backup.ComponentVersion{{Name: "k8s-loki", Version: "3.0.0-1"}},
				},
			}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testCtx := t.Context()
			tt.backup.Name = "backup-20261213-1030"
			backupClientMock := newMockBackupInterface(t)
			backupClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&backupV1.BackupList{Items: []backupV1.Backup{tt.backup}}, nil)
			lister := newMockBlueprintLister(t)
			lister.EXPECT().List(testCtx, mock.Anything).Return(&v3.BlueprintList{}, nil)
			doguListerMock := newMockDoguLister(t)
			doguListerMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(installedDogus(), nil)
			sut := DefaultBackupService{backupClient: backupClientMock, blueprintLister: lister, doguLister: doguListerMock}

			got, err := sut.AllBackups(testCtx, &backup.GetAllBackupsRequest{})

			require.NoError(t, err)
			require.Len(t, got.Backups, 1)
			b := got.Backups[0]
			assert.Equal(t, tt.want, backupView{b.Status, b.Outcome, b.BackupCoverage, b.Legacy, b.BlueprintId, b.Units})
		})
	}
}

func Test_AllBackups_restorableOnlyIfCompatibleAndSucceeded(t *testing.T) {
	succeeded := condition(backupV1.ConditionSucceeded, metav1.ConditionTrue)
	tests := []struct {
		name            string
		status          backupV1.BackupStatus
		systemBlueprint string
		want            bool
	}{
		{name: "compatible succeeded legacy backup", status: backupV1.BackupStatus{Conditions: []metav1.Condition{succeeded}}, systemBlueprint: "bp", want: true},
		{name: "incompatible succeeded legacy backup", status: backupV1.BackupStatus{Conditions: []metav1.Condition{succeeded}}, systemBlueprint: "other", want: false},
		{name: "compatible partially succeeded backup", status: backupV1.BackupStatus{
			Conditions:   []metav1.Condition{condition(backupV1.ConditionSucceeded, metav1.ConditionFalse)},
			GlobalConfig: &backupV1.GlobalConfigStatus{UnitStatus: unitStatus(backupV1.UnitStateSucceeded)},
			Components:   &backupV1.ComponentsUnitStatus{UnitStatus: unitStatus(backupV1.UnitStateFailed)},
		}, systemBlueprint: "bp", want: false},
		{name: "compatible in progress backup", status: backupV1.BackupStatus{}, systemBlueprint: "bp", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testCtx := t.Context()
			backupCR := backupV1.Backup{Name: "backup-20261213-1030", Annotations: map[string]string{blueprintIdAnnotation: "bp"}, Status: tt.status}
			backupClientMock := newMockBackupInterface(t)
			backupClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&backupV1.BackupList{Items: []backupV1.Backup{backupCR}}, nil)
			lister := newMockBlueprintLister(t)
			lister.EXPECT().List(testCtx, mock.Anything).Return(systemBlueprints(tt.systemBlueprint), nil)
			doguListerMock := newMockDoguLister(t)
			doguListerMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(installedDogus(), nil)
			sut := DefaultBackupService{backupClient: backupClientMock, blueprintLister: lister, doguLister: doguListerMock}

			got, err := sut.AllBackups(testCtx, &backup.GetAllBackupsRequest{})

			require.NoError(t, err)
			require.Len(t, got.Backups, 1)
			assert.Equal(t, tt.want, got.Backups[0].Restorable)
		})
	}
}

func Test_AllBackups_skipsDeletingBackups(t *testing.T) {
	testCtx := t.Context()
	now := metav1.Now()
	backups := []backupV1.Backup{
		{Name: "deleting-condition", Status: backupV1.BackupStatus{Conditions: []metav1.Condition{condition(backupV1.ConditionDeleting, metav1.ConditionTrue)}}},
		{Name: "deletion-timestamp", DeletionTimestamp: &now},
		{Name: "kept", Status: backupV1.BackupStatus{Conditions: []metav1.Condition{condition(backupV1.ConditionDeleting, metav1.ConditionFalse)}}},
	}
	backupClientMock := newMockBackupInterface(t)
	backupClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&backupV1.BackupList{Items: backups}, nil)
	lister := newMockBlueprintLister(t)
	lister.EXPECT().List(testCtx, mock.Anything).Return(&v3.BlueprintList{}, nil)
	doguListerMock := newMockDoguLister(t)
	doguListerMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(installedDogus(), nil)
	sut := DefaultBackupService{backupClient: backupClientMock, blueprintLister: lister, doguLister: doguListerMock}

	got, err := sut.AllBackups(testCtx, &backup.GetAllBackupsRequest{})

	require.NoError(t, err)
	require.Len(t, got.Backups, 1)
	assert.Equal(t, "kept", got.Backups[0].Id)
}

type restoreView struct {
	success         bool
	outcome         backup.Outcome
	restoreCoverage backup.Coverage
	backupCoverage  backup.Coverage
	endTime         string
	blueprintId     string
	units           []*backup.RestoreUnit
}

func Test_AllRestores_mapping(t *testing.T) {
	succeeded := condition(backupV1.ConditionSucceeded, metav1.ConditionTrue)
	failed := condition(backupV1.ConditionSucceeded, metav1.ConditionFalse)

	tests := []struct {
		name    string
		restore backupV1.Restore
		want    restoreView
	}{
		{
			name:    "Succeeded missing is in progress",
			restore: backupV1.Restore{},
			want:    restoreView{outcome: backup.Outcome_OUTCOME_IN_PROGRESS},
		},
		{
			name: "Succeeded Unknown is in progress",
			restore: backupV1.Restore{Status: backupV1.RestoreStatus{Conditions: []metav1.Condition{
				condition(backupV1.ConditionSucceeded, metav1.ConditionUnknown),
			}}},
			want: restoreView{outcome: backup.Outcome_OUTCOME_IN_PROGRESS},
		},
		{
			name:    "no units and Succeeded=True is succeeded",
			restore: backupV1.Restore{Status: backupV1.RestoreStatus{Conditions: []metav1.Condition{succeeded}}},
			want:    restoreView{success: true, outcome: backup.Outcome_OUTCOME_SUCCEEDED, endTime: transitionTime.String()},
		},
		{
			name:    "rejected before planning has no units and is failed",
			restore: backupV1.Restore{Status: backupV1.RestoreStatus{Conditions: []metav1.Condition{failed}}},
			want:    restoreView{outcome: backup.Outcome_OUTCOME_FAILED, endTime: transitionTime.String()},
		},
		{
			name: "coverages and blueprint ID from status",
			restore: backupV1.Restore{Status: backupV1.RestoreStatus{
				RestoreCoverage: backupV1.CoveragePartial,
				BackupCoverage:  backupV1.CoverageFull,
				BlueprintID:     "unit-blueprint",
			}},
			want: restoreView{outcome: backup.Outcome_OUTCOME_IN_PROGRESS, restoreCoverage: backup.Coverage_COVERAGE_PARTIAL,
				backupCoverage: backup.Coverage_COVERAGE_FULL, blueprintId: "unit-blueprint"},
		},
		{
			name: "Succeeded=False with a succeeded unit is partially succeeded",
			restore: backupV1.Restore{Status: backupV1.RestoreStatus{
				Conditions:      []metav1.Condition{failed},
				RestoreCoverage: backupV1.CoverageFull,
				UnitsStatus: backupV1.UnitsStatus{
					GlobalConfig: &backupV1.GlobalConfigStatus{UnitStatus: unitStatus(backupV1.UnitStateSucceeded)},
					Dogus: []backupV1.DoguUnitStatus{{Name: "cas", Version: "7.0.0-1",
						State: backupV1.UnitStateFailed, Reason: "Error", Message: "restore failed"}},
				},
			}},
			want: restoreView{outcome: backup.Outcome_OUTCOME_PARTIALLY_SUCCEEDED, restoreCoverage: backup.Coverage_COVERAGE_FULL,
				endTime: transitionTime.String(), units: []*backup.RestoreUnit{
					{Type: backup.UnitType_UNIT_TYPE_GLOBAL_CONFIG, State: backup.UnitState_UNIT_STATE_SUCCEEDED},
					{Type: backup.UnitType_UNIT_TYPE_DOGU, Dogu: &backup.DoguVersion{Name: "cas", Version: "7.0.0-1"}, State: backup.UnitState_UNIT_STATE_FAILED, Reason: "Error", Message: "restore failed"},
				}},
		},
		{
			name: "units of all four types are mapped in status order with versions",
			restore: backupV1.Restore{Status: backupV1.RestoreStatus{
				Conditions: []metav1.Condition{failed},
				UnitsStatus: backupV1.UnitsStatus{
					GlobalConfig: &backupV1.GlobalConfigStatus{UnitStatus: unitStatus(backupV1.UnitStateFailed)},
					V2Dogus: &backupV1.V2DogusUnitStatus{
						UnitStatus: unitStatus(backupV1.UnitStateMissing),
						Dogus:      []backupV1.DoguVersion{{Name: "redmine", Version: "5.1.0-1"}},
					},
					Dogus: []backupV1.DoguUnitStatus{{Name: "ldap", Version: "2.6.0-1"}},
					Components: &backupV1.ComponentsUnitStatus{
						UnitStatus: unitStatus(backupV1.UnitStateFailed),
						Components: []backupV1.ComponentVersion{{Name: "k8s-loki", Version: "3.0.0-1"}},
					},
				},
			}},
			want: restoreView{outcome: backup.Outcome_OUTCOME_FAILED, endTime: transitionTime.String(), units: []*backup.RestoreUnit{
				{Type: backup.UnitType_UNIT_TYPE_GLOBAL_CONFIG, State: backup.UnitState_UNIT_STATE_FAILED},
				{
					Type: backup.UnitType_UNIT_TYPE_DOGU_V2, State: backup.UnitState_UNIT_STATE_MISSING,
					V2Dogus: []*backup.DoguVersion{{Name: "redmine", Version: "5.1.0-1"}},
				},
				{Type: backup.UnitType_UNIT_TYPE_DOGU, Dogu: &backup.DoguVersion{Name: "ldap", Version: "2.6.0-1"}, State: backup.UnitState_UNIT_STATE_UNSPECIFIED},
				{
					Type: backup.UnitType_UNIT_TYPE_COMPONENTS, State: backup.UnitState_UNIT_STATE_FAILED,
					Components: []*backup.ComponentVersion{{Name: "k8s-loki", Version: "3.0.0-1"}},
				},
			}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testCtx := t.Context()
			tt.restore.Name = "restore-20261213-1030"
			tt.restore.Spec.BackupName = "backup-20261213-1000"
			restoreClientMock := newMockRestoreInterface(t)
			restoreClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&backupV1.RestoreList{Items: []backupV1.Restore{tt.restore}}, nil)
			sut := DefaultBackupService{restoreClient: restoreClientMock}

			got, err := sut.AllRestores(testCtx, &backup.GetAllRestoresRequest{})

			require.NoError(t, err)
			require.Len(t, got.Restores, 1)
			r := got.Restores[0]
			assert.Equal(t, "backup-20261213-1000", r.BackupId)
			assert.Equal(t, "restore-20261213-1030", r.Id)
			assert.Equal(t, tt.want, restoreView{r.Success, r.Outcome, r.RestoreCoverage, r.BackupCoverage, r.EndTime, r.BlueprintId, r.Units})
		})
	}
}
