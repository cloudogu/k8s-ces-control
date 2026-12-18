package backup

import (
	"testing"

	backupV1 "github.com/cloudogu/k8s-backup-lib/api/v1"
	"github.com/stretchr/testify/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func Test_checkForIncompatibilities(t *testing.T) {
	succeeded := condition(backupV1.ConditionSucceeded, metav1.ConditionTrue)
	failed := condition(backupV1.ConditionSucceeded, metav1.ConditionFalse)
	cas := backupV1.DoguVersion{Name: "cas", Version: "7.0.0-1"}
	ldap := backupV1.DoguVersion{Name: "ldap", Version: "2.6.0-1"}
	redmine := backupV1.DoguVersion{Name: "redmine", Version: "5.1.0-1"}

	tests := []struct {
		name            string
		backup          backupV1.Backup
		systemBlueprint string
		installed       map[string]string
		want            []string
	}{
		{
			name:            "same blueprint ID",
			backup:          backupV1.Backup{Status: backupV1.BackupStatus{BlueprintID: "bp"}},
			systemBlueprint: "bp",
		},
		{
			name:            "other blueprint ID",
			backup:          backupV1.Backup{Status: backupV1.BackupStatus{BlueprintID: "bp"}},
			systemBlueprint: "other",
			want:            []string{`blueprint ID differs: backup "bp", system "other"`},
		},
		{
			name:            "backup without blueprint ID, system with",
			backup:          backupV1.Backup{},
			systemBlueprint: "bp",
			want:            []string{`blueprint ID differs: backup none, system "bp"`},
		},
		{
			name:   "backup with blueprint ID from annotation, system without",
			backup: backupV1.Backup{ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{blueprintIdAnnotation: "bp"}}},
			want:   []string{`blueprint ID differs: backup "bp", system none`},
		},
		{
			name:   "neither backup nor system with blueprint ID",
			backup: backupV1.Backup{},
		},
		{
			name: "every dogu installed in the backup's version, extra installed dogus ignored",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions: []metav1.Condition{succeeded},
				Dogus:      []backupV1.DoguUnitStatus{{DoguVersion: cas, UnitStatus: unitStatus(backupV1.UnitStateSucceeded)}},
			}},
			installed: map[string]string{"cas": "7.0.0-1", "ldap": "2.6.0-1"},
		},
		{
			name: "dogu not installed",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions: []metav1.Condition{succeeded},
				Dogus:      []backupV1.DoguUnitStatus{{DoguVersion: cas, UnitStatus: unitStatus(backupV1.UnitStateSucceeded)}},
			}},
			installed: map[string]string{"ldap": "2.6.0-1"},
			want:      []string{"dogu cas: not installed, backup 7.0.0-1"},
		},
		{
			name: "dogu installed in another version",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions: []metav1.Condition{succeeded},
				Dogus:      []backupV1.DoguUnitStatus{{DoguVersion: cas, UnitStatus: unitStatus(backupV1.UnitStateSucceeded)}},
			}},
			installed: map[string]string{"cas": "7.1.0-1"},
			want:      []string{"dogu cas: installed 7.1.0-1, backup 7.0.0-1"},
		},
		{
			name: "V2 dogus are checked",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions: []metav1.Condition{succeeded},
				V2Dogus:    &backupV1.V2DogusUnitStatus{UnitStatus: unitStatus(backupV1.UnitStateSucceeded), Dogus: []backupV1.DoguVersion{redmine, ldap}},
			}},
			installed: map[string]string{"redmine": "5.0.0-1"},
			want: []string{
				"dogu redmine: installed 5.0.0-1, backup 5.1.0-1",
				"dogu ldap: not installed, backup 2.6.0-1",
			},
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
			installed: map[string]string{"cas": "7.0.0-1"},
			want:      []string{"dogu ldap: not installed, backup 2.6.0-1"},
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
			want: []string{
				`blueprint ID differs: backup "bp", system "other"`,
				"dogu redmine: not installed, backup 5.1.0-1",
				"dogu cas: not installed, backup 7.0.0-1",
			},
		},
		{
			name: "legacy backup with same blueprint ID",
			backup: backupV1.Backup{
				ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{blueprintIdAnnotation: "bp"}},
				Status:     backupV1.BackupStatus{Conditions: []metav1.Condition{succeeded}},
			},
			systemBlueprint: "bp",
		},
		{
			name: "legacy backup with other blueprint ID",
			backup: backupV1.Backup{
				ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{blueprintIdAnnotation: "bp"}},
				Status:     backupV1.BackupStatus{Conditions: []metav1.Condition{succeeded}},
			},
			systemBlueprint: "other",
			want:            []string{`blueprint ID differs: backup "bp", system "other"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := checkForIncompatibilities(&tt.backup, tt.systemBlueprint, tt.installed)

			assert.Equal(t, tt.want, got)
		})
	}
}
