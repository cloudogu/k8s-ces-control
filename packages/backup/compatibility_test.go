package backup

import (
	"testing"

	"github.com/cloudogu/ces-control-api/generated/backup"
	backupV1 "github.com/cloudogu/k8s-backup-lib/api/v1"
	doguV3 "github.com/cloudogu/k8s-dogu-lib/v3/api/v3beta1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type compatibilityView struct {
	compatible bool
	reasons    []string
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
		installed       *doguV3.DoguList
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
