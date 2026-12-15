package backup

import (
	"context"
	"testing"
	"time"

	"github.com/cloudogu/ces-control-api/generated/backup"
	backupV1 "github.com/cloudogu/k8s-backup-lib/api/v1"
	v3 "github.com/cloudogu/k8s-blueprint-lib/v3/api/v3"
	componentV1 "github.com/cloudogu/k8s-component-lib/api/v1"
	doguV2 "github.com/cloudogu/k8s-dogu-lib/v2/api/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	corev1 "k8s.io/api/core/v1"
	k8sErrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func Test_getAllBackups(t *testing.T) {
	backupAnnotations := make(map[string]string)
	backupAnnotations["backup.cloudogu.com/dogus"] = "[{\"name\": \"hallowelt/bluespice\", \"version\": \"4.5.5-3\"},{\"name\": \"official\", \"version\": \"7.2.6-3\"}]"
	backupAnnotations["backup.cloudogu.com/blueprintId"] = "all-dogus-sample"

	t.Run("should return all backups", func(t *testing.T) {
		// given
		testCtx := t.Context()
		backupClientMock := newMockBackupInterface(t)
		backupOne := backupV1.Backup{
			Name:        "backup_one",
			Annotations: backupAnnotations,
		}

		backupTwo := backupV1.Backup{
			Name:        "backup_two",
			Annotations: backupAnnotations,
		}

		backupThree := backupV1.Backup{
			Name:        "backup_three",
			Annotations: backupAnnotations,
		}

		backups := make([]backupV1.Backup, 0)
		backups = append(backups, backupOne, backupTwo, backupThree)

		backupClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&backupV1.BackupList{
			TypeMeta: metav1.TypeMeta{},
			ListMeta: metav1.ListMeta{},
			Items:    backups,
		}, nil)

		bps := v3.BlueprintList{
			TypeMeta: metav1.TypeMeta{},
			ListMeta: metav1.ListMeta{},
			Items: []v3.Blueprint{{
				TypeMeta:   metav1.TypeMeta{},
				ObjectMeta: metav1.ObjectMeta{},
			}},
		}

		lister := newMockBlueprintLister(t)
		lister.EXPECT().List(testCtx, mock.Anything).Return(&bps, nil)
		doguListerMock := newMockDoguLister(t)
		doguListerMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(installedDogus(), nil)

		sut := DefaultBackupService{
			backupClient:    backupClientMock,
			blueprintLister: lister,
			doguLister:      doguListerMock,
			restoreClient:   nil,
		}

		// when
		allBackups, err := sut.AllBackups(testCtx, &backup.GetAllBackupsRequest{})
		// then
		require.NoError(t, err)
		assert.Equal(t, 3, len(allBackups.Backups))
	})

	t.Run("should return no backups when there are none", func(t *testing.T) {
		// given
		testCtx := t.Context()
		backupClientMock := newMockBackupInterface(t)

		backupClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&backupV1.BackupList{
			TypeMeta: metav1.TypeMeta{},
			ListMeta: metav1.ListMeta{},
			Items:    []backupV1.Backup{},
		}, nil)

		bps := v3.BlueprintList{
			TypeMeta: metav1.TypeMeta{},
			ListMeta: metav1.ListMeta{},
			Items: []v3.Blueprint{{
				TypeMeta:   metav1.TypeMeta{},
				ObjectMeta: metav1.ObjectMeta{},
			}},
		}

		lister := newMockBlueprintLister(t)
		lister.EXPECT().List(testCtx, mock.Anything).Return(&bps, nil)
		doguListerMock := newMockDoguLister(t)
		doguListerMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(installedDogus(), nil)

		sut := DefaultBackupService{
			backupClient:    backupClientMock,
			restoreClient:   nil,
			blueprintLister: lister,
			doguLister:      doguListerMock,
		}

		// when
		allBackups, err := sut.AllBackups(testCtx, &backup.GetAllBackupsRequest{})
		// then
		require.NoError(t, err)
		assert.Equal(t, 0, len(allBackups.Backups))
	})

	t.Run("should error when blueprintclient is not available", func(t *testing.T) {
		// given
		testCtx := t.Context()
		backupClientMock := newMockBackupInterface(t)
		backupOne := backupV1.Backup{
			Name:        "backup_one",
			Annotations: backupAnnotations,
		}

		backups := make([]backupV1.Backup, 0)
		backups = append(backups, backupOne)

		backupClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&backupV1.BackupList{
			TypeMeta: metav1.TypeMeta{},
			ListMeta: metav1.ListMeta{},
			Items:    backups,
		}, nil)

		lister := newMockBlueprintLister(t)
		lister.EXPECT().List(testCtx, mock.Anything).Return(nil, assert.AnError)

		sut := DefaultBackupService{
			backupClient:    backupClientMock,
			blueprintLister: lister,
			restoreClient:   nil,
		}

		// when
		_, err := sut.AllBackups(testCtx, &backup.GetAllBackupsRequest{})
		// then
		assert.ErrorIs(t, err, assert.AnError)
	})
}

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
				{Type: backup.UnitType_UNIT_TYPE_DOGU, DoguName: "cas", DoguVersion: "7.0.0-1", State: backup.UnitState_UNIT_STATE_SUCCEEDED},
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
					BackupCoverage: backupV1.BackupCoverageFull,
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
				BackupCoverage: backupV1.BackupCoveragePartial,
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
				{Type: backup.UnitType_UNIT_TYPE_DOGU, DoguName: "cas", DoguVersion: "7.0.0-1", State: backup.UnitState_UNIT_STATE_FAILED, Reason: "Error", Message: "volume lost"},
				{Type: backup.UnitType_UNIT_TYPE_DOGU, DoguName: "ldap", DoguVersion: "2.6.0-1", State: backup.UnitState_UNIT_STATE_UNSPECIFIED},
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
			assert.Equal(t, tt.want, backupView{b.Status, b.Outcome, b.Coverage, b.Legacy, b.BlueprintId, b.Units})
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

type compatibilityView struct {
	compatible bool
	reasons    []string
}

func systemBlueprints(blueprintID string) *v3.BlueprintList {
	if blueprintID == "" {
		return &v3.BlueprintList{}
	}
	return &v3.BlueprintList{Items: []v3.Blueprint{{Spec: v3.BlueprintSpec{DisplayName: blueprintID}}}}
}

func installedDogus(dogus ...backupV1.DoguVersion) *doguV2.DoguList {
	list := &doguV2.DoguList{}
	for _, dogu := range dogus {
		list.Items = append(list.Items, doguV2.Dogu{
			Name:   dogu.Name,
			Status: doguV2.DoguStatus{InstalledVersion: dogu.Version},
		})
	}
	return list
}

func Test_AllBackups_compatibility(t *testing.T) {
	succeeded := condition(backupV1.ConditionSucceeded, metav1.ConditionTrue)
	failed := condition(backupV1.ConditionSucceeded, metav1.ConditionFalse)
	cas := backupV1.DoguVersion{Name: "cas", Version: "7.0.0-1"}
	ldap := backupV1.DoguVersion{Name: "ldap", Version: "2.6.0-1"}
	redmine := backupV1.DoguVersion{Name: "redmine", Version: "5.1.0-1"}

	tests := []struct {
		name            string
		backup          backupV1.Backup
		systemBlueprint string
		installed       *doguV2.DoguList
		want            compatibilityView
	}{
		{
			name:            "same blueprint ID",
			backup:          backupV1.Backup{Status: backupV1.BackupStatus{BlueprintID: "bp"}},
			systemBlueprint: "bp",
			want:            compatibilityView{compatible: true},
		},
		{
			name:            "other blueprint ID",
			backup:          backupV1.Backup{Status: backupV1.BackupStatus{BlueprintID: "bp"}},
			systemBlueprint: "other",
			want:            compatibilityView{reasons: []string{`blueprint ID differs: backup "bp", system "other"`}},
		},
		{
			name:            "backup without blueprint ID, system with",
			backup:          backupV1.Backup{},
			systemBlueprint: "bp",
			want:            compatibilityView{reasons: []string{`blueprint ID differs: backup none, system "bp"`}},
		},
		{
			name:   "backup with blueprint ID from annotation, system without",
			backup: backupV1.Backup{ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{blueprintIdAnnotation: "bp"}}},
			want:   compatibilityView{reasons: []string{`blueprint ID differs: backup "bp", system none`}},
		},
		{
			name:   "neither backup nor system with blueprint ID",
			backup: backupV1.Backup{},
			want:   compatibilityView{compatible: true},
		},
		{
			name: "every dogu installed in the backup's version, extra installed dogus ignored",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions: []metav1.Condition{succeeded},
				Dogus:      []backupV1.DoguUnitStatus{{DoguVersion: cas, UnitStatus: unitStatus(backupV1.UnitStateSucceeded)}},
			}},
			installed: installedDogus(cas, ldap),
			want:      compatibilityView{compatible: true},
		},
		{
			name: "dogu not installed",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions: []metav1.Condition{succeeded},
				Dogus:      []backupV1.DoguUnitStatus{{DoguVersion: cas, UnitStatus: unitStatus(backupV1.UnitStateSucceeded)}},
			}},
			installed: installedDogus(ldap),
			want:      compatibilityView{reasons: []string{"dogu cas: not installed, backup 7.0.0-1"}},
		},
		{
			name: "dogu installed in another version",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions: []metav1.Condition{succeeded},
				Dogus:      []backupV1.DoguUnitStatus{{DoguVersion: cas, UnitStatus: unitStatus(backupV1.UnitStateSucceeded)}},
			}},
			installed: installedDogus(backupV1.DoguVersion{Name: "cas", Version: "7.1.0-1"}),
			want:      compatibilityView{reasons: []string{"dogu cas: installed 7.1.0-1, backup 7.0.0-1"}},
		},
		{
			name: "V2 dogus are checked",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions: []metav1.Condition{succeeded},
				V2Dogus:    &backupV1.V2DogusUnitStatus{UnitStatus: unitStatus(backupV1.UnitStateSucceeded), Dogus: []backupV1.DoguVersion{redmine, ldap}},
			}},
			installed: installedDogus(backupV1.DoguVersion{Name: "redmine", Version: "5.0.0-1"}),
			want: compatibilityView{reasons: []string{
				"dogu redmine: installed 5.0.0-1, backup 5.1.0-1",
				"dogu ldap: not installed, backup 2.6.0-1",
			}},
		},
		{
			name: "dogu of a failed unit is checked as well",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions: []metav1.Condition{failed},
				Dogus: []backupV1.DoguUnitStatus{
					{DoguVersion: cas, UnitStatus: unitStatus(backupV1.UnitStateSucceeded)},
					{DoguVersion: ldap, UnitStatus: unitStatus(backupV1.UnitStateFailed)},
				},
			}},
			installed: installedDogus(cas),
			want:      compatibilityView{reasons: []string{"dogu ldap: not installed, backup 2.6.0-1"}},
		},
		{
			name: "blueprint ID and dogu findings are all listed",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions:  []metav1.Condition{succeeded},
				BlueprintID: "bp",
				V2Dogus:     &backupV1.V2DogusUnitStatus{UnitStatus: unitStatus(backupV1.UnitStateSucceeded), Dogus: []backupV1.DoguVersion{redmine}},
				Dogus:       []backupV1.DoguUnitStatus{{DoguVersion: cas, UnitStatus: unitStatus(backupV1.UnitStateSucceeded)}},
			}},
			systemBlueprint: "other",
			want: compatibilityView{reasons: []string{
				`blueprint ID differs: backup "bp", system "other"`,
				"dogu redmine: not installed, backup 5.1.0-1",
				"dogu cas: not installed, backup 7.0.0-1",
			}},
		},
		{
			name: "legacy backup checks the blueprint ID only, not the dogus annotation",
			backup: backupV1.Backup{
				ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{
					blueprintIdAnnotation:       "bp",
					"backup.cloudogu.com/dogus": `[{"name": "official/cas", "version": "7.0.0-1"}]`,
				}},
				Status: backupV1.BackupStatus{Conditions: []metav1.Condition{succeeded}},
			},
			systemBlueprint: "bp",
			want:            compatibilityView{compatible: true},
		},
		{
			name: "legacy backup with other blueprint ID",
			backup: backupV1.Backup{
				ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{blueprintIdAnnotation: "bp"}},
				Status:     backupV1.BackupStatus{Conditions: []metav1.Condition{succeeded}},
			},
			systemBlueprint: "other",
			want:            compatibilityView{reasons: []string{`blueprint ID differs: backup "bp", system "other"`}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testCtx := t.Context()
			tt.backup.Name = "backup-20261213-1030"
			installed := tt.installed
			if installed == nil {
				installed = installedDogus()
			}
			backupClientMock := newMockBackupInterface(t)
			backupClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&backupV1.BackupList{Items: []backupV1.Backup{tt.backup}}, nil)
			lister := newMockBlueprintLister(t)
			lister.EXPECT().List(testCtx, mock.Anything).Return(systemBlueprints(tt.systemBlueprint), nil)
			doguListerMock := newMockDoguLister(t)
			doguListerMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(installed, nil)
			sut := DefaultBackupService{backupClient: backupClientMock, blueprintLister: lister, doguLister: doguListerMock}

			got, err := sut.AllBackups(testCtx, &backup.GetAllBackupsRequest{})

			require.NoError(t, err)
			require.Len(t, got.Backups, 1)
			assert.Equal(t, tt.want, compatibilityView{got.Backups[0].Compatible, got.Backups[0].IncompatibilityReasons})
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

var blueprintAbsentCases = []struct {
	name   string
	result *v3.BlueprintList
	err    error
}{
	{name: "no blueprint", result: &v3.BlueprintList{}},
	{name: "Blueprint CRD missing (NotFound)", err: k8sErrors.NewNotFound(schema.GroupResource{Group: "k8s.cloudogu.com", Resource: "blueprints"}, "")},
	{name: "Blueprint CRD missing (no kind match)", err: &meta.NoKindMatchError{GroupKind: schema.GroupKind{Group: "k8s.cloudogu.com", Kind: "Blueprint"}}},
}

func Test_AllBackups_withoutBlueprint(t *testing.T) {
	for _, tt := range blueprintAbsentCases {
		t.Run(tt.name, func(t *testing.T) {
			testCtx := t.Context()
			backupClientMock := newMockBackupInterface(t)
			backupClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&backupV1.BackupList{Items: []backupV1.Backup{{Name: "backup-20261213-1030"}}}, nil)
			lister := newMockBlueprintLister(t)
			lister.EXPECT().List(testCtx, mock.Anything).Return(tt.result, tt.err)
			doguListerMock := newMockDoguLister(t)
			doguListerMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(installedDogus(), nil)
			sut := DefaultBackupService{backupClient: backupClientMock, blueprintLister: lister, doguLister: doguListerMock}

			got, err := sut.AllBackups(testCtx, &backup.GetAllBackupsRequest{})

			require.NoError(t, err)
			assert.Len(t, got.Backups, 1)
		})
	}
}

func Test_CreateRestore_withoutBlueprint(t *testing.T) {
	for _, tt := range blueprintAbsentCases {
		t.Run(tt.name, func(t *testing.T) {
			testCtx := t.Context()
			backupClientMock := newMockBackupInterface(t)
			backupClientMock.EXPECT().Get(testCtx, "backup-20261213-1030", metav1.GetOptions{}).Return(&backupV1.Backup{
				Name: "backup-20261213-1030",
			}, nil)
			lister := newMockBlueprintLister(t)
			lister.EXPECT().List(testCtx, mock.Anything).Return(tt.result, tt.err)
			doguListerMock := newMockDoguLister(t)
			doguListerMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(installedDogus(), nil)
			restoreClientMock := newMockRestoreInterface(t)
			restoreClientMock.EXPECT().Create(testCtx, mock.Anything, metav1.CreateOptions{}).Return(&backupV1.Restore{}, nil)
			sut := DefaultBackupService{backupClient: backupClientMock, restoreClient: restoreClientMock, blueprintLister: lister, doguLister: doguListerMock}

			_, err := sut.CreateRestore(testCtx, &backup.CreateRestoreRequest{BackupId: "backup-20261213-1030"})

			require.NoError(t, err)
		})
	}
	t.Run("other blueprint list error fails", func(t *testing.T) {
		testCtx := t.Context()
		backupClientMock := newMockBackupInterface(t)
		backupClientMock.EXPECT().Get(testCtx, "backup-20261213-1030", metav1.GetOptions{}).Return(&backupV1.Backup{}, nil)
		lister := newMockBlueprintLister(t)
		lister.EXPECT().List(testCtx, mock.Anything).Return(nil, assert.AnError)
		sut := DefaultBackupService{backupClient: backupClientMock, blueprintLister: lister}

		_, err := sut.CreateRestore(testCtx, &backup.CreateRestoreRequest{BackupId: "backup-20261213-1030"})

		require.ErrorIs(t, err, assert.AnError)
	})
}

var (
	selectionCas     = backupV1.DoguVersion{Name: "cas", Version: "7.0.0-1"}
	selectionLdap    = backupV1.DoguVersion{Name: "ldap", Version: "2.6.0-1"}
	selectionRedmine = backupV1.DoguVersion{Name: "redmine", Version: "5.1.0-1"}
)

// testBackupStatus has every unit type; without global config and V2 dogus if withOptionalUnits is false.
func testBackupStatus(withOptionalUnits bool) backupV1.BackupStatus {
	succeeded := unitStatus(backupV1.UnitStateSucceeded)
	backupStatus := backupV1.BackupStatus{
		Conditions: []metav1.Condition{condition(backupV1.ConditionSucceeded, metav1.ConditionTrue)},
		Dogus:      []backupV1.DoguUnitStatus{{DoguVersion: selectionCas, UnitStatus: succeeded}, {DoguVersion: selectionLdap, UnitStatus: succeeded}},
		Components: &backupV1.ComponentsUnitStatus{UnitStatus: succeeded, Components: []backupV1.ComponentVersion{
			{Name: "k8s-loki", Version: "3.3.2-1"}, {Name: "k8s-prometheus", Version: "75.3.5-1"},
		}},
	}
	if withOptionalUnits {
		backupStatus.GlobalConfig = &backupV1.GlobalConfigStatus{UnitStatus: succeeded}
		backupStatus.V2Dogus = &backupV1.V2DogusUnitStatus{UnitStatus: succeeded, Dogus: []backupV1.DoguVersion{selectionRedmine}}
	}
	return backupStatus
}

func Test_CreateRestore_selection(t *testing.T) {
	tests := []struct {
		name              string
		withOptionalUnits bool
		selection         *backup.UnitSelection
		want              backupV1.RestoreSpec
	}{
		{
			name:              "no selection restores the whole backup",
			withOptionalUnits: true,
			want:              backupV1.RestoreSpec{BackupName: "backup-20261213-1030"},
		},
		{
			name:              "units not picked are excluded in status order",
			withOptionalUnits: true,
			selection:         &backup.UnitSelection{Dogus: []string{"ldap"}, Components: []string{"k8s-prometheus"}, GlobalConfig: true},
			want: backupV1.RestoreSpec{
				BackupName: "backup-20261213-1030", ExcludedDogus: []string{"cas"}, ExcludedComponents: []string{"k8s-loki"},
				Options: &backupV1.UnitOptions{IgnoreV2Dogus: true},
			},
		},
		{
			name:              "only V2 dogus picked",
			withOptionalUnits: true,
			selection:         &backup.UnitSelection{V2Dogus: true},
			want: backupV1.RestoreSpec{
				BackupName: "backup-20261213-1030", ExcludedDogus: []string{"cas", "ldap"}, ExcludedComponents: []string{"k8s-loki", "k8s-prometheus"},
				Options: &backupV1.UnitOptions{IgnoreGlobalConfig: true},
			},
		},
		{
			name:              "everything picked excludes nothing",
			withOptionalUnits: true,
			selection: &backup.UnitSelection{
				Dogus: []string{"cas", "ldap"}, Components: []string{"k8s-loki", "k8s-prometheus"}, GlobalConfig: true, V2Dogus: true,
			},
			want: backupV1.RestoreSpec{BackupName: "backup-20261213-1030"},
		},
		{
			name:      "units absent from the backup get no ignore option",
			selection: &backup.UnitSelection{Dogus: []string{"cas"}, Components: []string{"k8s-loki", "k8s-prometheus"}},
			want: backupV1.RestoreSpec{
				BackupName: "backup-20261213-1030", ExcludedDogus: []string{"ldap"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testCtx := t.Context()
			backupStatus := testBackupStatus(tt.withOptionalUnits)
			backupStatus.BlueprintID = "bp"
			backupClientMock := newMockBackupInterface(t)
			backupClientMock.EXPECT().Get(testCtx, "backup-20261213-1030", metav1.GetOptions{}).Return(&backupV1.Backup{
				Name: "backup-20261213-1030", Status: backupStatus,
			}, nil)
			lister := newMockBlueprintLister(t)
			lister.EXPECT().List(testCtx, mock.Anything).Return(systemBlueprints("bp"), nil)
			doguListerMock := newMockDoguLister(t)
			doguListerMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(installedDogus(selectionCas, selectionLdap, selectionRedmine), nil)
			var created *backupV1.Restore
			restoreClientMock := newMockRestoreInterface(t)
			restoreClientMock.EXPECT().Create(testCtx, mock.Anything, metav1.CreateOptions{}).
				RunAndReturn(func(_ context.Context, restore *backupV1.Restore, _ metav1.CreateOptions) (*backupV1.Restore, error) {
					created = restore
					return restore, nil
				})
			sut := DefaultBackupService{backupClient: backupClientMock, restoreClient: restoreClientMock, blueprintLister: lister, doguLister: doguListerMock}

			_, err := sut.CreateRestore(testCtx, &backup.CreateRestoreRequest{BackupId: "backup-20261213-1030", Selection: tt.selection})

			require.NoError(t, err)
			require.NotNil(t, created)
			assert.Equal(t, tt.want, created.Spec)
		})
	}
}

func Test_CreateRestore_rejectsInvalidSelection(t *testing.T) {
	legacy := backupV1.BackupStatus{Conditions: []metav1.Condition{condition(backupV1.ConditionSucceeded, metav1.ConditionTrue)}}
	tests := []struct {
		name         string
		backupStatus backupV1.BackupStatus
		selection    *backup.UnitSelection
		wantMessage  string
	}{
		{
			name:         "empty selection",
			backupStatus: testBackupStatus(true),
			selection:    &backup.UnitSelection{},
			wantMessage:  "invalid selection for backup backup-20261213-1030: selection is empty",
		},
		{
			name:         "unknown dogu and component are all listed",
			backupStatus: testBackupStatus(true),
			selection:    &backup.UnitSelection{Dogus: []string{"cas", "redmine"}, Components: []string{"k8s-loki", "k8s-velero"}},
			wantMessage:  "invalid selection for backup backup-20261213-1030: dogu redmine: not in the backup; component k8s-velero: not in the backup",
		},
		{
			name:         "global config and V2 dogus selected, but not in backup",
			backupStatus: testBackupStatus(false),
			selection:    &backup.UnitSelection{GlobalConfig: true, V2Dogus: true},
			wantMessage:  "invalid selection for backup backup-20261213-1030: global config: not in the backup; V2 dogus: not in the backup",
		},
		{
			name:         "legacy backup",
			backupStatus: legacy,
			selection:    &backup.UnitSelection{Dogus: []string{"cas"}, GlobalConfig: true},
			wantMessage:  "invalid selection for backup backup-20261213-1030: dogu cas: not in the backup; global config: not in the backup",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testCtx := t.Context()
			backupClientMock := newMockBackupInterface(t)
			backupClientMock.EXPECT().Get(testCtx, "backup-20261213-1030", metav1.GetOptions{}).Return(&backupV1.Backup{
				Name: "backup-20261213-1030", Status: tt.backupStatus,
			}, nil)
			// mocks without expectations: no compatibility check and no restore on an invalid selection
			sut := DefaultBackupService{
				backupClient: backupClientMock, restoreClient: newMockRestoreInterface(t),
				blueprintLister: newMockBlueprintLister(t), doguLister: newMockDoguLister(t),
			}

			_, err := sut.CreateRestore(testCtx, &backup.CreateRestoreRequest{BackupId: "backup-20261213-1030", Selection: tt.selection})

			require.Error(t, err)
			assert.Equal(t, codes.InvalidArgument, status.Code(err))
			assert.Equal(t, tt.wantMessage, status.Convert(err).Message())
		})
	}
}

func Test_CreateRestore_rejectsIncompatibleBackup(t *testing.T) {
	testCtx := t.Context()
	backupClientMock := newMockBackupInterface(t)
	backupClientMock.EXPECT().Get(testCtx, "backup-20261213-1030", metav1.GetOptions{}).Return(&backupV1.Backup{
		Name: "backup-20261213-1030",
		Status: backupV1.BackupStatus{
			BlueprintID: "bp",
			Dogus:       []backupV1.DoguUnitStatus{{Name: "cas", Version: "7.0.0-1"}},
		},
	}, nil)
	lister := newMockBlueprintLister(t)
	lister.EXPECT().List(testCtx, mock.Anything).Return(systemBlueprints("other"), nil)
	doguListerMock := newMockDoguLister(t)
	doguListerMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(installedDogus(), nil)
	// no Create expectation: the restore client fails the test if a restore is created
	sut := DefaultBackupService{backupClient: backupClientMock, restoreClient: newMockRestoreInterface(t), blueprintLister: lister, doguLister: doguListerMock}

	_, err := sut.CreateRestore(testCtx, &backup.CreateRestoreRequest{BackupId: "backup-20261213-1030"})

	require.Error(t, err)
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))
	assert.Contains(t, err.Error(), `blueprint ID differs: backup "bp", system "other"`)
	assert.Contains(t, err.Error(), "dogu cas: not installed, backup 7.0.0-1")
}

func Test_doguListErrorFails(t *testing.T) {
	t.Run("AllBackups", func(t *testing.T) {
		testCtx := t.Context()
		backupClientMock := newMockBackupInterface(t)
		backupClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&backupV1.BackupList{}, nil)
		lister := newMockBlueprintLister(t)
		lister.EXPECT().List(testCtx, mock.Anything).Return(&v3.BlueprintList{}, nil)
		doguListerMock := newMockDoguLister(t)
		doguListerMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(nil, assert.AnError)
		sut := DefaultBackupService{backupClient: backupClientMock, blueprintLister: lister, doguLister: doguListerMock}

		_, err := sut.AllBackups(testCtx, &backup.GetAllBackupsRequest{})

		require.ErrorIs(t, err, assert.AnError)
	})
	t.Run("CreateRestore", func(t *testing.T) {
		testCtx := t.Context()
		backupClientMock := newMockBackupInterface(t)
		backupClientMock.EXPECT().Get(testCtx, "backup-20261213-1030", metav1.GetOptions{}).Return(&backupV1.Backup{}, nil)
		lister := newMockBlueprintLister(t)
		lister.EXPECT().List(testCtx, mock.Anything).Return(&v3.BlueprintList{}, nil)
		doguListerMock := newMockDoguLister(t)
		doguListerMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(nil, assert.AnError)
		sut := DefaultBackupService{backupClient: backupClientMock, restoreClient: newMockRestoreInterface(t), blueprintLister: lister, doguLister: doguListerMock}

		_, err := sut.CreateRestore(testCtx, &backup.CreateRestoreRequest{BackupId: "backup-20261213-1030"})

		require.ErrorIs(t, err, assert.AnError)
	})
}

type restoreView struct {
	success     bool
	outcome     backup.Outcome
	coverage    backup.Coverage
	endTime     string
	blueprintId string
	units       []*backup.RestoreUnit
}

func Test_AllRestores_mapping(t *testing.T) {
	succeeded := condition(backupV1.ConditionSucceeded, metav1.ConditionTrue)
	failed := condition(backupV1.ConditionSucceeded, metav1.ConditionFalse)
	legacyBackup := &backupV1.Backup{
		Annotations: map[string]string{blueprintIdAnnotation: "legacy-blueprint"},
		Status:      backupV1.BackupStatus{Conditions: []metav1.Condition{succeeded}}, // no units
	}
	unitBackup := &backupV1.Backup{Status: backupV1.BackupStatus{
		Conditions:   []metav1.Condition{succeeded},
		BlueprintID:  "unit-blueprint",
		GlobalConfig: &backupV1.GlobalConfigStatus{UnitStatus: unitStatus(backupV1.UnitStateSucceeded)},
	}}
	ignoreV2Dogus := &backupV1.UnitOptions{IgnoreV2Dogus: true}

	tests := []struct {
		name    string
		restore backupV1.Restore
		backup  *backupV1.Backup
		want    restoreView
	}{
		{
			name:    "Succeeded missing is in progress",
			restore: backupV1.Restore{},
			backup:  legacyBackup,
			want:    restoreView{outcome: backup.Outcome_OUTCOME_IN_PROGRESS, coverage: backup.Coverage_COVERAGE_FULL, blueprintId: "legacy-blueprint"},
		},
		{
			name: "Succeeded Unknown is in progress",
			restore: backupV1.Restore{Status: backupV1.RestoreStatus{Conditions: []metav1.Condition{
				condition(backupV1.ConditionSucceeded, metav1.ConditionUnknown),
			}}},
			backup: legacyBackup,
			want:   restoreView{outcome: backup.Outcome_OUTCOME_IN_PROGRESS, coverage: backup.Coverage_COVERAGE_FULL, blueprintId: "legacy-blueprint"},
		},
		{
			name:    "no units and Succeeded=True is succeeded",
			restore: backupV1.Restore{Status: backupV1.RestoreStatus{Conditions: []metav1.Condition{succeeded}}},
			backup:  legacyBackup,
			want: restoreView{success: true, outcome: backup.Outcome_OUTCOME_SUCCEEDED, coverage: backup.Coverage_COVERAGE_FULL,
				endTime: transitionTime.String(), blueprintId: "legacy-blueprint"},
		},
		{
			name:    "rejected before planning has no units and is failed",
			restore: backupV1.Restore{Status: backupV1.RestoreStatus{Conditions: []metav1.Condition{failed}}},
			backup:  unitBackup,
			want: restoreView{outcome: backup.Outcome_OUTCOME_FAILED, coverage: backup.Coverage_COVERAGE_FULL,
				endTime: transitionTime.String(), blueprintId: "unit-blueprint"},
		},
		{
			name: "Succeeded=False with a succeeded unit is partially succeeded",
			restore: backupV1.Restore{Status: backupV1.RestoreStatus{
				Conditions: []metav1.Condition{failed},
				Units: []backupV1.IdentifiedUnitStatus{
					{Type: backupV1.UnitTypeGlobalConfig, UnitStatus: unitStatus(backupV1.UnitStateSucceeded)},
					{Type: backupV1.UnitTypeDogu, Name: "cas",
						State: backupV1.UnitStateFailed, Reason: "Error", Message: "restore failed"},
				},
			}},
			backup: unitBackup,
			want: restoreView{outcome: backup.Outcome_OUTCOME_PARTIALLY_SUCCEEDED, coverage: backup.Coverage_COVERAGE_FULL,
				endTime: transitionTime.String(), blueprintId: "unit-blueprint", units: []*backup.RestoreUnit{
					{Type: backup.UnitType_UNIT_TYPE_GLOBAL_CONFIG, State: backup.UnitState_UNIT_STATE_SUCCEEDED},
					{Type: backup.UnitType_UNIT_TYPE_DOGU, DoguName: "cas", State: backup.UnitState_UNIT_STATE_FAILED, Reason: "Error", Message: "restore failed"},
				}},
		},
		{
			name: "units of all four types are mapped in status order",
			restore: backupV1.Restore{Status: backupV1.RestoreStatus{
				Conditions: []metav1.Condition{failed},
				Units: []backupV1.IdentifiedUnitStatus{
					{Type: backupV1.UnitTypeComponents, UnitStatus: unitStatus(backupV1.UnitStateMissing)},
					{Type: backupV1.UnitTypeDoguV2, UnitStatus: unitStatus(backupV1.UnitStateInconsistent)},
					{Type: backupV1.UnitTypeDogu, Name: "ldap"},
					{Type: backupV1.UnitTypeGlobalConfig, UnitStatus: unitStatus(backupV1.UnitStateFailed)},
				},
			}},
			backup: unitBackup,
			want: restoreView{outcome: backup.Outcome_OUTCOME_FAILED, coverage: backup.Coverage_COVERAGE_FULL,
				endTime: transitionTime.String(), blueprintId: "unit-blueprint", units: []*backup.RestoreUnit{
					{Type: backup.UnitType_UNIT_TYPE_COMPONENTS, State: backup.UnitState_UNIT_STATE_MISSING},
					{Type: backup.UnitType_UNIT_TYPE_DOGU_V2, State: backup.UnitState_UNIT_STATE_INCONSISTENT},
					{Type: backup.UnitType_UNIT_TYPE_DOGU, DoguName: "ldap", State: backup.UnitState_UNIT_STATE_UNSPECIFIED},
					{Type: backup.UnitType_UNIT_TYPE_GLOBAL_CONFIG, State: backup.UnitState_UNIT_STATE_FAILED},
				}},
		},
		{
			name:    "excluded dogu is partial",
			restore: backupV1.Restore{Spec: backupV1.RestoreSpec{ExcludedDogus: []string{"cas"}}},
			backup:  unitBackup,
			want:    restoreView{outcome: backup.Outcome_OUTCOME_IN_PROGRESS, coverage: backup.Coverage_COVERAGE_PARTIAL, blueprintId: "unit-blueprint"},
		},
		{
			name:    "excluded component is partial",
			restore: backupV1.Restore{Spec: backupV1.RestoreSpec{ExcludedComponents: []string{"k8s-loki"}}},
			backup:  unitBackup,
			want:    restoreView{outcome: backup.Outcome_OUTCOME_IN_PROGRESS, coverage: backup.Coverage_COVERAGE_PARTIAL, blueprintId: "unit-blueprint"},
		},
		{
			name:    "option ignoreV2Dogus is partial",
			restore: backupV1.Restore{Spec: backupV1.RestoreSpec{Options: ignoreV2Dogus}},
			backup:  unitBackup,
			want:    restoreView{outcome: backup.Outcome_OUTCOME_IN_PROGRESS, coverage: backup.Coverage_COVERAGE_PARTIAL, blueprintId: "unit-blueprint"},
		},
		{
			name:    "option ignoreGlobalConfig is partial",
			restore: backupV1.Restore{Spec: backupV1.RestoreSpec{Options: &backupV1.UnitOptions{IgnoreGlobalConfig: true}}},
			backup:  unitBackup,
			want:    restoreView{outcome: backup.Outcome_OUTCOME_IN_PROGRESS, coverage: backup.Coverage_COVERAGE_PARTIAL, blueprintId: "unit-blueprint"},
		},
		{
			name:    "options without a set flag and empty exclusions are full",
			restore: backupV1.Restore{Spec: backupV1.RestoreSpec{Options: &backupV1.UnitOptions{}, ExcludedDogus: []string{}}},
			backup:  unitBackup,
			want:    restoreView{outcome: backup.Outcome_OUTCOME_IN_PROGRESS, coverage: backup.Coverage_COVERAGE_FULL, blueprintId: "unit-blueprint"},
		},
		{
			name:    "referenced backup gone has empty blueprint ID",
			restore: backupV1.Restore{Status: backupV1.RestoreStatus{Conditions: []metav1.Condition{succeeded}}},
			want: restoreView{success: true, outcome: backup.Outcome_OUTCOME_SUCCEEDED, coverage: backup.Coverage_COVERAGE_FULL,
				endTime: transitionTime.String()},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testCtx := t.Context()
			tt.restore.Name = "restore-20261213-1030"
			tt.restore.Spec.BackupName = "backup-20261213-1000"
			restoreClientMock := newMockRestoreInterface(t)
			restoreClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&backupV1.RestoreList{Items: []backupV1.Restore{tt.restore}}, nil)
			backupClientMock := newMockBackupInterface(t)
			if tt.backup != nil {
				backupClientMock.EXPECT().Get(testCtx, "backup-20261213-1000", metav1.GetOptions{}).Return(tt.backup, nil)
			} else {
				backupClientMock.EXPECT().Get(testCtx, "backup-20261213-1000", metav1.GetOptions{}).Return(nil, k8sErrors.NewNotFound(schema.GroupResource{}, "backup-20261213-1000"))
			}
			sut := DefaultBackupService{backupClient: backupClientMock, restoreClient: restoreClientMock}

			got, err := sut.AllRestores(testCtx, &backup.GetAllRestoresRequest{})

			require.NoError(t, err)
			require.Len(t, got.Restores, 1)
			r := got.Restores[0]
			assert.Equal(t, "backup-20261213-1000", r.BackupId)
			assert.Equal(t, "restore-20261213-1030", r.Id)
			assert.Equal(t, tt.want, restoreView{r.Success, r.Outcome, r.Coverage, r.EndTime, r.BlueprintId, r.Units})
		})
	}
}

func Test_getAllRestores(t *testing.T) {
	backupAnnotations := make(map[string]string)
	backupAnnotations["backup.cloudogu.com/dogus"] = "[{\"name\": \"hallowelt/bluespice\", \"version\": \"4.5.5-3\"},{\"name\": \"official\", \"version\": \"7.2.6-3\"}]"
	backupAnnotations["backup.cloudogu.com/blueprintId"] = "all-dogus-sample"

	t.Run("should return all restores", func(t *testing.T) {
		// given
		testCtx := t.Context()
		restoreClientMock := newMockRestoreInterface(t)
		backupClientMock := newMockBackupInterface(t)

		backupOne := backupV1.Backup{
			Name:        "backup_one",
			Annotations: backupAnnotations,
		}

		backupTwo := backupV1.Backup{
			Name:        "backup_two",
			Annotations: backupAnnotations,
		}

		backupThree := backupV1.Backup{
			Name:        "backup_three",
			Annotations: backupAnnotations,
		}

		restoreOne := backupV1.Restore{
			Name: "restore_one",
			Spec: backupV1.RestoreSpec{
				BackupName: "backup_one",
			},
		}

		restoreTwo := backupV1.Restore{
			Name: "restore_two",
			Spec: backupV1.RestoreSpec{
				BackupName: "backup_two",
			},
		}

		restoreThree := backupV1.Restore{
			Name: "restore_three",
			Spec: backupV1.RestoreSpec{
				BackupName: "backup_three",
			},
		}

		restores := make([]backupV1.Restore, 0)
		restores = append(restores, restoreOne, restoreTwo, restoreThree)

		restoreClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&backupV1.RestoreList{
			TypeMeta: metav1.TypeMeta{},
			ListMeta: metav1.ListMeta{},
			Items:    restores,
		}, nil)

		backupClientMock.EXPECT().Get(testCtx, "backup_one", metav1.GetOptions{}).Return(&backupOne, nil)
		backupClientMock.EXPECT().Get(testCtx, "backup_two", metav1.GetOptions{}).Return(&backupTwo, nil)
		backupClientMock.EXPECT().Get(testCtx, "backup_three", metav1.GetOptions{}).Return(&backupThree, nil)

		sut := DefaultBackupService{
			backupClient:  backupClientMock,
			restoreClient: restoreClientMock,
		}

		// when
		allRestores, err := sut.AllRestores(testCtx, &backup.GetAllRestoresRequest{})
		// then
		require.NoError(t, err)
		assert.Equal(t, 3, len(allRestores.Restores))
	})

	t.Run("should return no restores when there are none", func(t *testing.T) {
		// given
		testCtx := t.Context()
		restoreClientMock := newMockRestoreInterface(t)
		restoreOne := backupV1.Restore{
			Name: "restore_one",
		}

		restoreTwo := backupV1.Restore{
			Name: "restore_two",
		}

		restoreThree := backupV1.Restore{
			Name: "restore_three",
		}

		restores := make([]backupV1.Restore, 3)
		restores = append(restores, restoreOne, restoreTwo, restoreThree)

		restoreClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&backupV1.RestoreList{
			TypeMeta: metav1.TypeMeta{},
			ListMeta: metav1.ListMeta{},
			Items:    []backupV1.Restore{},
		}, nil)

		sut := DefaultBackupService{
			backupClient:  nil,
			restoreClient: restoreClientMock,
		}

		// when
		allRestores, err := sut.AllRestores(testCtx, &backup.GetAllRestoresRequest{})
		// then
		require.NoError(t, err)
		assert.Equal(t, 0, len(allRestores.Restores))
	})

	t.Run("should not return error when backup for restore cannot befound", func(t *testing.T) {
		// given
		testCtx := t.Context()
		restoreClientMock := newMockRestoreInterface(t)
		restoreOne := backupV1.Restore{
			Name: "restore_one",
			Spec: backupV1.RestoreSpec{
				BackupName: "backup_one",
			},
		}

		restoreClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&backupV1.RestoreList{
			TypeMeta: metav1.TypeMeta{},
			ListMeta: metav1.ListMeta{},
			Items:    []backupV1.Restore{restoreOne},
		}, nil)

		backupClientMock := newMockBackupInterface(t)
		backupClientMock.EXPECT().Get(testCtx, "backup_one", metav1.GetOptions{}).Return(nil, k8sErrors.NewNotFound(schema.GroupResource{}, "not found"))

		sut := DefaultBackupService{
			backupClient:  backupClientMock,
			restoreClient: restoreClientMock,
		}

		// when
		allRestores, err := sut.AllRestores(testCtx, &backup.GetAllRestoresRequest{})
		// then
		require.NoError(t, err)
		assert.Equal(t, 1, len(allRestores.Restores))
	})
}

func TestDefaultBackupService_GetSchedule(t *testing.T) {
	testCtx := context.Background()
	schedule := &backupV1.BackupSchedule{Spec: backupV1.BackupScheduleSpec{Schedule: "1 2 * 4 *"}}

	t.Run("should get schedule", func(t *testing.T) {
		mBackupScheduleClient := newMockBackupScheduleClient(t)
		mBackupScheduleClient.EXPECT().Get(testCtx, "ces-schedule", metav1.GetOptions{}).Return(schedule, nil)

		svc := &DefaultBackupService{
			backupScheduleClient: mBackupScheduleClient,
		}

		response, err := svc.GetSchedule(testCtx, nil)

		require.NoError(t, err)
		assert.Equal(t, "1 2 * 4 *", response.Schedule)
	})

	t.Run("should fail to get empty schedule with error", func(t *testing.T) {
		mBackupScheduleClient := newMockBackupScheduleClient(t)
		mBackupScheduleClient.EXPECT().Get(testCtx, "ces-schedule", metav1.GetOptions{}).Return(nil, assert.AnError)

		svc := &DefaultBackupService{
			backupScheduleClient: mBackupScheduleClient,
		}

		_, err := svc.GetSchedule(testCtx, nil)

		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "failed to get backup schedule:")
	})
}

func TestDefaultBackupService_SetSchedule(t *testing.T) {
	testCtx := context.Background()

	t.Run("should set schedule", func(t *testing.T) {
		expectedSchedule := &backupV1.BackupSchedule{
			Name: "ces-schedule",
			Spec: backupV1.BackupScheduleSpec{Schedule: "* 2 3 * *"},
		}

		mBackupScheduleClient := newMockBackupScheduleClient(t)
		mBackupScheduleClient.EXPECT().Get(testCtx, "ces-schedule", metav1.GetOptions{}).Return(nil, k8sErrors.NewNotFound(schema.GroupResource{}, "not found"))
		mBackupScheduleClient.EXPECT().Create(testCtx, expectedSchedule, metav1.CreateOptions{}).Return(expectedSchedule, nil)

		svc := &DefaultBackupService{
			backupScheduleClient: mBackupScheduleClient,
		}

		response, err := svc.SetSchedule(testCtx, &backup.SetBackupScheduleRequest{Schedule: "* 2 3 * *"})

		require.NoError(t, err)
		assert.Equal(t, &backup.SetBackupScheduleResponse{}, response)
	})

	t.Run("should fail to set schedule", func(t *testing.T) {
		mBackupScheduleClient := newMockBackupScheduleClient(t)
		mBackupScheduleClient.EXPECT().Get(testCtx, "ces-schedule", metav1.GetOptions{}).Return(nil, assert.AnError)

		svc := &DefaultBackupService{
			backupScheduleClient: mBackupScheduleClient,
		}

		_, err := svc.SetSchedule(testCtx, &backup.SetBackupScheduleRequest{Schedule: "* 2 3 * *"})

		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "failed to get existing backup schedule:")
	})
}

func TestDefaultBackupService_GetTimeout(t *testing.T) {
	testCtx := context.Background()

	t.Run("should get timeout", func(t *testing.T) {
		mConfigmapClient := newMockConfigmapClient(t)
		cm := &corev1.ConfigMap{Data: map[string]string{retryTimeLimitKey: "10"}}
		mConfigmapClient.EXPECT().Get(testCtx, configMapName, metav1.GetOptions{}).Return(cm, nil)

		svc := &DefaultBackupService{
			configmapClient: mConfigmapClient,
		}

		response, err := svc.GetTimeout(testCtx, nil)

		require.NoError(t, err)
		assert.Equal(t, "10", response.Timeout)
	})

	t.Run("should fail to get config map with error", func(t *testing.T) {
		mConfigmapClient := newMockConfigmapClient(t)
		mConfigmapClient.EXPECT().Get(testCtx, configMapName, metav1.GetOptions{}).Return(nil, assert.AnError)

		svc := &DefaultBackupService{
			configmapClient: mConfigmapClient,
		}

		_, err := svc.GetTimeout(testCtx, nil)

		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "ailed to get backup timeout:")
	})
}

func TestDefaultBackupService_SetTimeout(t *testing.T) {
	testCtx := context.Background()

	t.Run("should set schedule", func(t *testing.T) {
		mConfigmapClient := newMockConfigmapClient(t)
		cm := &corev1.ConfigMap{Data: map[string]string{retryTimeLimitKey: "10"}}
		mConfigmapClient.EXPECT().Get(testCtx, configMapName, metav1.GetOptions{}).Return(cm, nil)
		cm2 := &corev1.ConfigMap{Data: map[string]string{retryTimeLimitKey: "20"}}
		mConfigmapClient.EXPECT().Update(testCtx, cm2, metav1.UpdateOptions{}).Return(cm2, nil)

		svc := &DefaultBackupService{
			configmapClient: mConfigmapClient,
		}

		response, err := svc.SetTimeout(testCtx, &backup.SetBackupTimeoutRequest{Timeout: "20"})

		require.NoError(t, err)
		assert.Equal(t, &backup.SetBackupTimeoutResponse{}, response)
	})

	t.Run("should fail to set timeout", func(t *testing.T) {
		mConfigmapClient := newMockConfigmapClient(t)
		mConfigmapClient.EXPECT().Get(testCtx, configMapName, metav1.GetOptions{}).Return(nil, assert.AnError)

		svc := &DefaultBackupService{
			configmapClient: mConfigmapClient,
		}

		_, err := svc.SetTimeout(testCtx, &backup.SetBackupTimeoutRequest{Timeout: "10"})

		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "failed to set backup timeout:")
	})
	t.Run("should fail to convert timeout", func(t *testing.T) {

		svc := &DefaultBackupService{}

		_, err := svc.SetTimeout(testCtx, &backup.SetBackupTimeoutRequest{Timeout: "invalid"})

		require.Error(t, err)
		assert.ErrorContains(t, err, "failed to convert [invalid]: strconv.Atoi:")
	})
}

func TestDefaultBackupService_GetRetentionPolicy(t *testing.T) {
	testCtx := context.Background()

	t.Run("should get default policy", func(t *testing.T) {
		mCronJobClient := newMockCronJobClient(t)
		mComponentClient := newMockComponentClient(t)
		mComponentClient.EXPECT().Get(testCtx, "k8s-backup-operator", metav1.GetOptions{}).Return(&componentV1.Component{
			Spec: componentV1.ComponentSpec{},
		}, nil)

		svc := &DefaultBackupService{
			componentClient: mComponentClient,
			cronJobClient:   mCronJobClient,
		}

		mCronJobClient.EXPECT().Get(testCtx, backupGarbageCollectorCronJobName, metav1.GetOptions{}).Return(nil, assert.AnError)

		response, err := svc.GetRetentionPolicy(testCtx, nil)

		require.NoError(t, err)
		assert.Equal(t, backup.RetentionPolicy_RETENTION_POLICY_UNSPECIFIED, response.Policy)
	})

	t.Run("should get policy", func(t *testing.T) {
		mComponentClient := newMockComponentClient(t)
		mComponentClient.EXPECT().Get(testCtx, "k8s-backup-operator", metav1.GetOptions{}).Return(&componentV1.Component{
			Spec: componentV1.ComponentSpec{
				ValuesYamlOverwrite: `
cleanup:
  exclude: foo
retention:
  strategy: "removeAllButKeepLatest"
  garbageCollectionCron: "0 * * * *"
`,
			},
		}, nil)

		svc := &DefaultBackupService{
			componentClient: mComponentClient,
		}

		response, err := svc.GetRetentionPolicy(testCtx, nil)

		require.NoError(t, err)
		assert.Equal(t, backup.RetentionPolicy_RETENTION_POLICY_REMOVE_ALL_BUT_KEEP_LATEST, response.Policy)
	})

	t.Run("should get policy keepAll", func(t *testing.T) {
		mComponentClient := newMockComponentClient(t)
		mComponentClient.EXPECT().Get(testCtx, "k8s-backup-operator", metav1.GetOptions{}).Return(&componentV1.Component{
			Spec: componentV1.ComponentSpec{
				ValuesYamlOverwrite: `
cleanup:
  exclude: foo
retention:
  strategy: "keepAll"
  garbageCollectionCron: "0 * * * *"
`,
			},
		}, nil)

		svc := &DefaultBackupService{
			componentClient: mComponentClient,
		}

		response, err := svc.GetRetentionPolicy(testCtx, nil)

		require.NoError(t, err)
		assert.Equal(t, backup.RetentionPolicy_RETENTION_POLICY_KEEP_ALL, response.Policy)
	})

	t.Run("should get policy keepLastSevenDays", func(t *testing.T) {
		mComponentClient := newMockComponentClient(t)
		mComponentClient.EXPECT().Get(testCtx, "k8s-backup-operator", metav1.GetOptions{}).Return(&componentV1.Component{
			Spec: componentV1.ComponentSpec{
				ValuesYamlOverwrite: `
cleanup:
  exclude: foo
retention:
  strategy: "keepLastSevenDays"
  garbageCollectionCron: "0 * * * *"
`,
			},
		}, nil)

		svc := &DefaultBackupService{
			componentClient: mComponentClient,
		}

		response, err := svc.GetRetentionPolicy(testCtx, nil)

		require.NoError(t, err)
		assert.Equal(t, backup.RetentionPolicy_RETENTION_POLICY_KEEP_LAST_SEVEN_DAYS, response.Policy)
	})

	t.Run("should get policy keep7Days1Month1Quarter1Year", func(t *testing.T) {
		mComponentClient := newMockComponentClient(t)
		mComponentClient.EXPECT().Get(testCtx, "k8s-backup-operator", metav1.GetOptions{}).Return(&componentV1.Component{
			Spec: componentV1.ComponentSpec{
				ValuesYamlOverwrite: `
cleanup:
  exclude: foo
retention:
  strategy: "keep7Days1Month1Quarter1Year"
  garbageCollectionCron: "0 * * * *"
`,
			},
		}, nil)

		svc := &DefaultBackupService{
			componentClient: mComponentClient,
		}

		response, err := svc.GetRetentionPolicy(testCtx, nil)

		require.NoError(t, err)
		assert.Equal(t, backup.RetentionPolicy_RETENTION_POLICY_KEEP_LAST_7_DAYS_OLDEST_OF_1_MONTH_1_QUARTER_1_HALF_YEAR_1_YEAR, response.Policy)
	})

	t.Run("should fail to get empty policy with error", func(t *testing.T) {
		mComponentClient := newMockComponentClient(t)
		mComponentClient.EXPECT().Get(testCtx, "k8s-backup-operator", metav1.GetOptions{}).Return(nil, assert.AnError)

		svc := &DefaultBackupService{
			componentClient: mComponentClient,
		}

		_, err := svc.GetRetentionPolicy(testCtx, nil)

		require.Error(t, err)
		assert.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, "failed to get backup-operator component:")
	})
}

func Test_createBackups(t *testing.T) {
	t.Run("should create backup", func(t *testing.T) {
		// given
		testCtx := t.Context()
		backupClientMock := newMockBackupInterface(t)
		backupOne := backupV1.Backup{
			Name: "backup_one",
		}

		backupClientMock.EXPECT().Create(testCtx, mock.Anything, metav1.CreateOptions{}).Return(&backupOne, nil)

		sut := DefaultBackupService{
			backupClient:  backupClientMock,
			restoreClient: nil,
		}

		// when
		_, err := sut.CreateBackup(testCtx, &backup.CreateBackupRequest{})
		// then
		require.NoError(t, err)
	})
	t.Run("should error on creating backup", func(t *testing.T) {
		// given
		testCtx := t.Context()
		backupClientMock := newMockBackupInterface(t)

		backupClientMock.EXPECT().Create(testCtx, mock.Anything, metav1.CreateOptions{}).Return(nil, assert.AnError)

		sut := DefaultBackupService{
			backupClient:  backupClientMock,
			restoreClient: nil,
		}

		// when
		_, err := sut.CreateBackup(testCtx, &backup.CreateBackupRequest{})
		// then
		require.ErrorIs(t, err, assert.AnError)
	})
}

func Test_deleteBackups(t *testing.T) {
	t.Run("should delete backup", func(t *testing.T) {
		// given
		testCtx := t.Context()
		backupClientMock := newMockBackupInterface(t)

		backupClientMock.EXPECT().Delete(testCtx, mock.Anything, metav1.DeleteOptions{}).Return(nil)

		sut := DefaultBackupService{
			backupClient:  backupClientMock,
			restoreClient: nil,
		}

		// when
		_, err := sut.DeleteBackup(testCtx, &backup.DeleteBackupRequest{Name: "backup_one"})
		// then
		require.NoError(t, err)
	})
	t.Run("should error on creating backup", func(t *testing.T) {
		// given
		testCtx := t.Context()
		backupClientMock := newMockBackupInterface(t)

		backupClientMock.EXPECT().Delete(testCtx, mock.Anything, metav1.DeleteOptions{}).Return(assert.AnError)

		sut := DefaultBackupService{
			backupClient:  backupClientMock,
			restoreClient: nil,
		}

		// when
		_, err := sut.DeleteBackup(testCtx, &backup.DeleteBackupRequest{Name: "backup_one"})
		// then
		require.ErrorIs(t, err, assert.AnError)
	})
}
