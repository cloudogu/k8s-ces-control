package backup

import (
	"testing"

	"github.com/cloudogu/ces-control-api/generated/backup"
	backupV1 "github.com/cloudogu/k8s-backup-lib/api/v1"
	"github.com/stretchr/testify/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var (
	selectionCas        = backupV1.DoguVersion{Name: "cas", Version: "7.0.0-1"}
	selectionLdap       = backupV1.DoguVersion{Name: "ldap", Version: "2.6.0-1"}
	selectionRedmine    = backupV1.DoguVersion{Name: "redmine", Version: "5.1.0-1"}
	selectionComponents = []backupV1.ComponentVersion{{Name: "k8s-loki", Version: "3.3.2-1"}, {Name: "k8s-prometheus", Version: "75.3.5-1"}}
)

// testBackupStatus has every unit type; without global config and V2 dogus if withOptionalUnits is false.
func testBackupStatus(withOptionalUnits bool) backupV1.BackupStatus {
	succeeded := unitStatus(backupV1.UnitStateSucceeded)
	backupStatus := backupV1.BackupStatus{
		Conditions: []metav1.Condition{condition(backupV1.ConditionSucceeded, metav1.ConditionTrue)},
		Dogus:      []backupV1.DoguUnitStatus{{DoguVersion: selectionCas, UnitStatus: succeeded}, {DoguVersion: selectionLdap, UnitStatus: succeeded}},
		Components: &backupV1.ComponentsUnitStatus{UnitStatus: succeeded, Components: selectionComponents},
	}
	if withOptionalUnits {
		backupStatus.GlobalConfig = &backupV1.GlobalConfigStatus{UnitStatus: succeeded}
		backupStatus.V2Dogus = &backupV1.V2DogusUnitStatus{UnitStatus: succeeded, Dogus: []backupV1.DoguVersion{selectionRedmine}}
	}
	return backupStatus
}

func Test_restoreSpec(t *testing.T) {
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
			backupStatus := testBackupStatus(tt.withOptionalUnits)

			got := restoreSpec("backup-20261213-1030", tt.selection, backupAvailableUnits(&backupStatus))

			assert.Equal(t, tt.want, got)
		})
	}
}

func Test_checkForInvalidSelections(t *testing.T) {
	legacy := backupV1.BackupStatus{Conditions: []metav1.Condition{condition(backupV1.ConditionSucceeded, metav1.ConditionTrue)}}
	tests := []struct {
		name         string
		backupStatus backupV1.BackupStatus
		selection    *backup.UnitSelection
		want         []string
	}{
		{
			name:         "no selection",
			backupStatus: testBackupStatus(true),
		},
		{
			name:         "valid selection",
			backupStatus: testBackupStatus(true),
			selection:    &backup.UnitSelection{Dogus: []string{"ldap"}, Components: []string{"k8s-prometheus"}, GlobalConfig: true, V2Dogus: true},
		},
		{
			name:         "empty selection",
			backupStatus: testBackupStatus(true),
			selection:    &backup.UnitSelection{},
			want:         []string{"selection is empty"},
		},
		{
			name:         "unknown dogu and component are all listed",
			backupStatus: testBackupStatus(true),
			selection:    &backup.UnitSelection{Dogus: []string{"cas", "redmine"}, Components: []string{"k8s-loki", "k8s-velero"}},
			want:         []string{"dogu redmine: not in the backup", "component k8s-velero: not in the backup"},
		},
		{
			name:         "global config and V2 dogus selected, but not in backup",
			backupStatus: testBackupStatus(false),
			selection:    &backup.UnitSelection{GlobalConfig: true, V2Dogus: true},
			want:         []string{"global config: not in the backup", "V2 dogus: not in the backup"},
		},
		{
			name:         "legacy backup",
			backupStatus: legacy,
			selection:    &backup.UnitSelection{Dogus: []string{"cas"}, GlobalConfig: true},
			want:         []string{"dogu cas: not in the backup", "global config: not in the backup"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := checkForInvalidSelections(tt.selection, backupAvailableUnits(&tt.backupStatus))

			assert.Equal(t, tt.want, got)
		})
	}
}
