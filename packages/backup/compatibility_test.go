package backup

import (
	"maps"
	"testing"

	pbBackup "github.com/cloudogu/ces-control-api/generated/backup"
	backupV1 "github.com/cloudogu/k8s-backup-lib/api/v1"
	"github.com/stretchr/testify/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func Test_checkCompatibility(t *testing.T) {
	succeeded := condition(backupV1.ConditionSucceeded, metav1.ConditionTrue)
	failed := condition(backupV1.ConditionSucceeded, metav1.ConditionFalse)
	ok := unitStatus(backupV1.UnitStateSucceeded)
	cas := backupV1.DoguUnitStatus{Name: "cas", Version: "7.0.0-1", UnitStatus: ok}
	ldap := backupV1.DoguUnitStatus{Name: "ldap", Version: "2.6.0-1", UnitStatus: ok}
	redmineV2 := backupV1.DoguVersion{Name: "redmine", Version: "5.1.0-1"}
	jenkinsV2 := backupV1.DoguVersion{Name: "jenkins", Version: "2.4.0-1"}
	loki := backupV1.ComponentVersion{Name: "k8s-loki", Version: "3.0.0"}
	velero := backupV1.ComponentVersion{Name: "k8s-velero", Version: "1.2.0"}
	globalConfig := &backupV1.GlobalConfigStatus{UnitStatus: ok, FQDN: "ces.example", Domain: "example"}
	current := system{
		blueprintID: "bp",
		dogus:       map[string]string{"cas": "7.0.0-1", "ldap": "2.6.0-1", "redmine": "5.1.0-1", "jenkins": "2.4.0-1", "nginx": "1.0.0-1"},
		components:  map[string]string{"k8s-loki": "3.0.0", "k8s-velero": "1.2.0", "k8s-longhorn": "1.0.0"},
		fqdn:        "ces.example",
		domain:      "example",
	}
	legacy := func(blueprintID string) backupV1.Backup {
		return backupV1.Backup{
			Annotations: map[string]string{blueprintIdAnnotation: blueprintID},
			Status:      backupV1.BackupStatus{Conditions: []metav1.Condition{succeeded}},
		}
	}
	with := func(change func(*system)) system {
		s := current
		s.dogus = maps.Clone(current.dogus)
		s.components = maps.Clone(current.components)
		change(&s)
		return s
	}

	tests := []struct {
		name        string
		backup      backupV1.Backup
		system      system
		wantLevel   pbBackup.Compatibility
		wantReasons []string
	}{
		{
			name: "every unit unchanged, extra installed dogus and components ignored, blueprint ID not checked",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions: []metav1.Condition{succeeded}, BlueprintID: "other",
				UnitsStatus: backupV1.UnitsStatus{
					GlobalConfig: globalConfig,
					V2Dogus:      &backupV1.V2DogusUnitStatus{UnitStatus: ok, Dogus: []backupV1.DoguVersion{redmineV2}},
					Dogus:        []backupV1.DoguUnitStatus{cas},
					Components:   &backupV1.ComponentsUnitStatus{UnitStatus: ok, Components: []backupV1.ComponentVersion{loki}},
				},
			}},
			system:    current,
			wantLevel: pbBackup.Compatibility_COMPATIBILITY_COMPATIBLE,
		},
		{
			name: "dogu installed in another version",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions:  []metav1.Condition{succeeded},
				UnitsStatus: backupV1.UnitsStatus{Dogus: []backupV1.DoguUnitStatus{cas, ldap}},
			}},
			system:      with(func(s *system) { s.dogus["cas"] = "7.1.0-1" }),
			wantLevel:   pbBackup.Compatibility_COMPATIBILITY_PARTIALLY_COMPATIBLE,
			wantReasons: []string{"dogu cas: installed 7.1.0-1, backup 7.0.0-1"},
		},
		{
			name: "dogu not installed, of a failed unit as well",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions: []metav1.Condition{failed},
				UnitsStatus: backupV1.UnitsStatus{Dogus: []backupV1.DoguUnitStatus{
					{DoguVersion: cas.DoguVersion, UnitStatus: unitStatus(backupV1.UnitStateFailed)},
				}},
			}},
			system:      with(func(s *system) { delete(s.dogus, "cas") }),
			wantLevel:   pbBackup.Compatibility_COMPATIBILITY_INCOMPATIBLE,
			wantReasons: []string{"dogu cas: not installed, backup 7.0.0-1"},
		},
		{
			name: "one changed V2 dogu makes the V2 unit incompatible",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions: []metav1.Condition{succeeded},
				UnitsStatus: backupV1.UnitsStatus{
					V2Dogus: &backupV1.V2DogusUnitStatus{UnitStatus: ok, Dogus: []backupV1.DoguVersion{redmineV2, jenkinsV2}},
					Dogus:   []backupV1.DoguUnitStatus{cas},
				},
			}},
			system:      with(func(s *system) { s.dogus["redmine"] = "5.0.0-1" }),
			wantLevel:   pbBackup.Compatibility_COMPATIBILITY_PARTIALLY_COMPATIBLE,
			wantReasons: []string{"dogu redmine: installed 5.0.0-1, backup 5.1.0-1"},
		},
		{
			name: "one changed component makes the components unit incompatible",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions: []metav1.Condition{succeeded},
				UnitsStatus: backupV1.UnitsStatus{
					Dogus:      []backupV1.DoguUnitStatus{cas},
					Components: &backupV1.ComponentsUnitStatus{UnitStatus: ok, Components: []backupV1.ComponentVersion{loki, velero}},
				},
			}},
			system:      with(func(s *system) { s.components["k8s-loki"] = "3.1.0" }),
			wantLevel:   pbBackup.Compatibility_COMPATIBILITY_PARTIALLY_COMPATIBLE,
			wantReasons: []string{"component k8s-loki: installed 3.1.0, backup 3.0.0"},
		},
		{
			name: "changed FQDN and domain make the global config incompatible",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions: []metav1.Condition{succeeded},
				UnitsStatus: backupV1.UnitsStatus{
					GlobalConfig: globalConfig,
					Dogus:        []backupV1.DoguUnitStatus{cas},
				},
			}},
			system: with(func(s *system) {
				s.fqdn = "new.example"
				s.domain = "new"
			}),
			wantLevel: pbBackup.Compatibility_COMPATIBILITY_PARTIALLY_COMPATIBLE,
			wantReasons: []string{
				`global config: fqdn "new.example", backup "ces.example"`,
				`global config: domain "new", backup "example"`,
			},
		},
		{
			name: "every unit incompatible",
			backup: backupV1.Backup{Status: backupV1.BackupStatus{
				Conditions: []metav1.Condition{succeeded},
				UnitsStatus: backupV1.UnitsStatus{
					GlobalConfig: globalConfig,
					Dogus:        []backupV1.DoguUnitStatus{cas},
				},
			}},
			system: with(func(s *system) {
				s.fqdn = "new.example"
				delete(s.dogus, "cas")
			}),
			wantLevel: pbBackup.Compatibility_COMPATIBILITY_INCOMPATIBLE,
			wantReasons: []string{
				`global config: fqdn "new.example", backup "ces.example"`,
				"dogu cas: not installed, backup 7.0.0-1",
			},
		},
		{
			name:      "backup without units is compatible",
			backup:    backupV1.Backup{Status: backupV1.BackupStatus{Conditions: []metav1.Condition{failed}, BlueprintID: "other"}},
			system:    current,
			wantLevel: pbBackup.Compatibility_COMPATIBILITY_COMPATIBLE,
		},
		{
			name:      "legacy backup with same blueprint ID",
			backup:    legacy("bp"),
			system:    current,
			wantLevel: pbBackup.Compatibility_COMPATIBILITY_COMPATIBLE,
		},
		{
			name:        "legacy backup with other blueprint ID",
			backup:      legacy("bp"),
			system:      with(func(s *system) { s.blueprintID = "other" }),
			wantLevel:   pbBackup.Compatibility_COMPATIBILITY_INCOMPATIBLE,
			wantReasons: []string{`blueprint ID differs: backup "bp", system "other"`},
		},
		{
			name:        "legacy backup without blueprint ID, system with",
			backup:      legacy(""),
			system:      current,
			wantLevel:   pbBackup.Compatibility_COMPATIBILITY_INCOMPATIBLE,
			wantReasons: []string{`blueprint ID differs: backup none, system "bp"`},
		},
		{
			name:        "legacy backup with blueprint ID, system without",
			backup:      legacy("bp"),
			system:      with(func(s *system) { s.blueprintID = "" }),
			wantLevel:   pbBackup.Compatibility_COMPATIBILITY_INCOMPATIBLE,
			wantReasons: []string{`blueprint ID differs: backup "bp", system none`},
		},
		{
			name:      "legacy backup, neither with blueprint ID",
			backup:    legacy(""),
			system:    with(func(s *system) { s.blueprintID = "" }),
			wantLevel: pbBackup.Compatibility_COMPATIBILITY_COMPATIBLE,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := checkCompatibility(&tt.backup, tt.system)

			assert.Equal(t, tt.wantLevel, got.level)
			assert.Equal(t, tt.wantReasons, got.reasons())
		})
	}
}
