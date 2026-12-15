package backup

import (
	"context"
	"testing"

	"github.com/cloudogu/ces-control-api/generated/backup"
	backupV1 "github.com/cloudogu/k8s-backup-lib/api/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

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
