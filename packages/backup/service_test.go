package backup

import (
	"context"
	"testing"
	"time"

	"github.com/cloudogu/ces-control-api/generated/backup"
	backupV1 "github.com/cloudogu/k8s-backup-lib/api/v1"
	v3 "github.com/cloudogu/k8s-blueprint-lib/v3/api/v3"
	componentV1 "github.com/cloudogu/k8s-component-lib/api/v1"
	doguV3 "github.com/cloudogu/k8s-dogu-lib/v3/api/v3beta1"
	"github.com/cloudogu/k8s-registry-lib/config"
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
	backupAnnotations := map[string]string{blueprintIdAnnotation: "all-dogus-sample"}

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
			backupClient:       backupClientMock,
			blueprintLister:    lister,
			doguLister:         doguListerMock,
			componentClient:    installedComponents(t, testCtx),
			globalConfigGetter: currentGlobalConfig(t, testCtx, "", ""),
			restoreClient:      nil,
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
			backupClient:       backupClientMock,
			restoreClient:      nil,
			blueprintLister:    lister,
			doguLister:         doguListerMock,
			componentClient:    installedComponents(t, testCtx),
			globalConfigGetter: currentGlobalConfig(t, testCtx, "", ""),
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

func systemBlueprints(blueprintID string) *v3.BlueprintList {
	if blueprintID == "" {
		return &v3.BlueprintList{}
	}
	return &v3.BlueprintList{Items: []v3.Blueprint{{Spec: v3.BlueprintSpec{DisplayName: blueprintID}}}}
}

func installedDogus(dogus ...backupV1.DoguVersion) *doguV3.DoguList {
	list := &doguV3.DoguList{}
	for _, dogu := range dogus {
		list.Items = append(list.Items, doguV3.Dogu{
			Name:   dogu.Name,
			Status: doguV3.DoguStatus{InstalledVersion: dogu.Version},
		})
	}
	return list
}

func installedComponents(t *testing.T, ctx context.Context, components ...backupV1.ComponentVersion) *mockComponentClient {
	list := &componentV1.ComponentList{}
	for _, component := range components {
		list.Items = append(list.Items, componentV1.Component{
			Name:   component.Name,
			Status: componentV1.ComponentStatus{InstalledVersion: component.Version},
		})
	}
	componentClientMock := newMockComponentClient(t)
	componentClientMock.EXPECT().List(ctx, metav1.ListOptions{}).Return(list, nil)
	return componentClientMock
}

func currentGlobalConfig(t *testing.T, ctx context.Context, fqdn, domain string) *mockGlobalConfigGetter {
	globalConfigMock := newMockGlobalConfigGetter(t)
	globalConfigMock.EXPECT().Get(ctx).Return(config.CreateGlobalConfig(config.Entries{"fqdn": config.Value(fqdn), "domain": config.Value(domain)}), nil)
	return globalConfigMock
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
			sut := DefaultBackupService{backupClient: backupClientMock, blueprintLister: lister, doguLister: doguListerMock, componentClient: installedComponents(t, testCtx), globalConfigGetter: currentGlobalConfig(t, testCtx, "", "")}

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
				Name:   "backup-20261213-1030",
				Status: backupV1.BackupStatus{Conditions: []metav1.Condition{condition(backupV1.ConditionSucceeded, metav1.ConditionTrue)}},
			}, nil)
			lister := newMockBlueprintLister(t)
			lister.EXPECT().List(testCtx, mock.Anything).Return(tt.result, tt.err)
			doguListerMock := newMockDoguLister(t)
			doguListerMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(installedDogus(), nil)
			restoreClientMock := newMockRestoreInterface(t)
			restoreClientMock.EXPECT().Create(testCtx, mock.Anything, metav1.CreateOptions{}).Return(&backupV1.Restore{}, nil)
			sut := DefaultBackupService{backupClient: backupClientMock, restoreClient: restoreClientMock, blueprintLister: lister, doguLister: doguListerMock, componentClient: installedComponents(t, testCtx), globalConfigGetter: currentGlobalConfig(t, testCtx, "", "")}

			_, err := sut.CreateRestore(testCtx, &backup.CreateRestoreRequest{BackupId: "backup-20261213-1030"})

			require.NoError(t, err)
		})
	}
}

func Test_CreateRestore_unknownBackupIsNotFound(t *testing.T) {
	testCtx := t.Context()
	backupClientMock := newMockBackupInterface(t)
	backupClientMock.EXPECT().Get(testCtx, "backup-20261213-1030", metav1.GetOptions{}).
		Return(nil, k8sErrors.NewNotFound(schema.GroupResource{Group: "k8s.cloudogu.com", Resource: "backups"}, "backup-20261213-1030"))
	// mocks without expectations: no compatibility check and no restore for an unknown backup
	sut := DefaultBackupService{
		backupClient: backupClientMock, restoreClient: newMockRestoreInterface(t),
		blueprintLister: newMockBlueprintLister(t), doguLister: newMockDoguLister(t),
	}

	_, err := sut.CreateRestore(testCtx, &backup.CreateRestoreRequest{BackupId: "backup-20261213-1030"})

	assert.Equal(t, codes.NotFound, status.Code(err))
	assert.Equal(t, "backup backup-20261213-1030 not found", status.Convert(err).Message())
}

func Test_CreateRestore_rejectsDeletingOrRunningBackup(t *testing.T) {
	now := metav1.Now()
	succeeded := testBackupStatus(true)
	tests := []struct {
		name        string
		backup      *backupV1.Backup
		wantMessage string
	}{
		{
			name:        "deletion timestamp",
			backup:      &backupV1.Backup{Name: "backup-20261213-1030", DeletionTimestamp: &now, Status: succeeded},
			wantMessage: "backup backup-20261213-1030 is being deleted",
		},
		{
			name: "deleting condition",
			backup: &backupV1.Backup{Name: "backup-20261213-1030", Status: backupV1.BackupStatus{
				Conditions: append(succeeded.Conditions, condition(backupV1.ConditionDeleting, metav1.ConditionTrue)),
			}},
			wantMessage: "backup backup-20261213-1030 is being deleted",
		},
		{
			name: "in progress",
			backup: &backupV1.Backup{Name: "backup-20261213-1030", Status: backupV1.BackupStatus{
				Conditions: []metav1.Condition{condition(backupV1.ConditionSucceeded, metav1.ConditionUnknown)},
			}},
			wantMessage: "backup backup-20261213-1030 is still in progress",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testCtx := t.Context()
			backupClientMock := newMockBackupInterface(t)
			backupClientMock.EXPECT().Get(testCtx, "backup-20261213-1030", metav1.GetOptions{}).Return(tt.backup, nil)
			// mocks without expectations: no compatibility check and no restore
			sut := DefaultBackupService{
				backupClient: backupClientMock, restoreClient: newMockRestoreInterface(t),
				blueprintLister: newMockBlueprintLister(t), doguLister: newMockDoguLister(t),
			}

			_, err := sut.CreateRestore(testCtx, &backup.CreateRestoreRequest{BackupId: "backup-20261213-1030"})

			assert.Equal(t, codes.FailedPrecondition, status.Code(err))
			assert.Equal(t, tt.wantMessage, status.Convert(err).Message())
		})
	}
}

func Test_CreateRestore_partiallyCompatibleBackup(t *testing.T) {
	// cas, redmine (V2), k8s-loki and the global config changed; ldap and k8s-prometheus did not
	changedCas := backupV1.DoguVersion{Name: "cas", Version: "7.1.0-1"}
	changedRedmine := backupV1.DoguVersion{Name: "redmine", Version: "5.2.0-1"}
	changedComponents := []backupV1.ComponentVersion{{Name: "k8s-loki", Version: "3.4.0-1"}, selectionComponents[1]}
	tests := []struct {
		name        string
		selection   *backup.UnitSelection
		wantCreated bool
		wantMessage string
	}{
		{
			name: "whole backup is rejected",
			wantMessage: `backup backup-20261213-1030 is incompatible with the system: global config: fqdn "new.example", backup ""; ` +
				"dogu redmine: installed 5.2.0-1, backup 5.1.0-1; dogu cas: installed 7.1.0-1, backup 7.0.0-1; " +
				"component k8s-loki: installed 3.4.0-1, backup 3.3.2-1",
		},
		{
			name:        "picked incompatible V2 dogus are rejected",
			selection:   &backup.UnitSelection{Dogus: []string{"ldap"}, V2Dogus: true},
			wantMessage: "backup backup-20261213-1030 is incompatible with the system: dogu redmine: installed 5.2.0-1, backup 5.1.0-1",
		},
		{
			name:        "picked incompatible dogu is rejected",
			selection:   &backup.UnitSelection{Dogus: []string{"cas", "ldap"}},
			wantMessage: "backup backup-20261213-1030 is incompatible with the system: dogu cas: installed 7.1.0-1, backup 7.0.0-1",
		},
		{
			name:        "picked unchanged component of an incompatible components unit is rejected",
			selection:   &backup.UnitSelection{Components: []string{"k8s-prometheus"}},
			wantMessage: "backup backup-20261213-1030 is incompatible with the system: component k8s-loki: installed 3.4.0-1, backup 3.3.2-1",
		},
		{
			name:        "picked incompatible global config is rejected",
			selection:   &backup.UnitSelection{GlobalConfig: true},
			wantMessage: `backup backup-20261213-1030 is incompatible with the system: global config: fqdn "new.example", backup ""`,
		},
		{
			name:        "picked compatible units are restored",
			selection:   &backup.UnitSelection{Dogus: []string{"ldap"}},
			wantCreated: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testCtx := t.Context()
			backupClientMock := newMockBackupInterface(t)
			backupClientMock.EXPECT().Get(testCtx, "backup-20261213-1030", metav1.GetOptions{}).Return(&backupV1.Backup{
				Name: "backup-20261213-1030", Status: testBackupStatus(true),
			}, nil)
			lister := newMockBlueprintLister(t)
			lister.EXPECT().List(testCtx, mock.Anything).Return(systemBlueprints("bp"), nil)
			doguListerMock := newMockDoguLister(t)
			doguListerMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(installedDogus(changedCas, selectionLdap, changedRedmine), nil)
			// without Create expectation the restore client fails the test if a restore is created
			restoreClientMock := newMockRestoreInterface(t)
			if tt.wantCreated {
				restoreClientMock.EXPECT().Create(testCtx, mock.Anything, metav1.CreateOptions{}).Return(&backupV1.Restore{}, nil)
			}
			sut := DefaultBackupService{
				backupClient: backupClientMock, restoreClient: restoreClientMock, blueprintLister: lister, doguLister: doguListerMock,
				componentClient: installedComponents(t, testCtx, changedComponents...), globalConfigGetter: currentGlobalConfig(t, testCtx, "new.example", ""),
			}

			_, err := sut.CreateRestore(testCtx, &backup.CreateRestoreRequest{BackupId: "backup-20261213-1030", Selection: tt.selection})

			if tt.wantCreated {
				require.NoError(t, err)
				return
			}
			assert.Equal(t, codes.FailedPrecondition, status.Code(err))
			assert.Equal(t, tt.wantMessage, status.Convert(err).Message())
		})
	}
}

func Test_CreateRestore_rejectsInvalidSelection(t *testing.T) {
	testCtx := t.Context()
	backupClientMock := newMockBackupInterface(t)
	backupClientMock.EXPECT().Get(testCtx, "backup-20261213-1030", metav1.GetOptions{}).Return(&backupV1.Backup{
		Name: "backup-20261213-1030", Status: testBackupStatus(true),
	}, nil)
	// mocks without expectations: no compatibility check and no restore on an invalid selection
	sut := DefaultBackupService{
		backupClient: backupClientMock, restoreClient: newMockRestoreInterface(t),
		blueprintLister: newMockBlueprintLister(t), doguLister: newMockDoguLister(t),
	}

	_, err := sut.CreateRestore(testCtx, &backup.CreateRestoreRequest{
		BackupId: "backup-20261213-1030", Selection: &backup.UnitSelection{Dogus: []string{"cas", "redmine"}, Components: []string{"k8s-loki", "k8s-velero"}},
	})

	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Equal(t, "invalid selection for backup backup-20261213-1030: dogu redmine: not in the backup; component k8s-velero: not in the backup", status.Convert(err).Message())
}

func Test_CreateRestore_restoresSelectedUnits(t *testing.T) {
	testCtx := t.Context()
	backupClientMock := newMockBackupInterface(t)
	backupClientMock.EXPECT().Get(testCtx, "backup-20261213-1030", metav1.GetOptions{}).Return(&backupV1.Backup{
		Name: "backup-20261213-1030", Status: testBackupStatus(true),
	}, nil)
	lister := newMockBlueprintLister(t)
	lister.EXPECT().List(testCtx, mock.Anything).Return(&v3.BlueprintList{}, nil)
	doguListerMock := newMockDoguLister(t)
	doguListerMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(installedDogus(selectionCas, selectionLdap, selectionRedmine), nil)
	var created *backupV1.Restore
	restoreClientMock := newMockRestoreInterface(t)
	restoreClientMock.EXPECT().Create(testCtx, mock.Anything, metav1.CreateOptions{}).
		RunAndReturn(func(_ context.Context, restore *backupV1.Restore, _ metav1.CreateOptions) (*backupV1.Restore, error) {
			created = restore
			return restore, nil
		})
	sut := DefaultBackupService{
		backupClient: backupClientMock, restoreClient: restoreClientMock, blueprintLister: lister, doguLister: doguListerMock,
		componentClient: installedComponents(t, testCtx, selectionComponents...), globalConfigGetter: currentGlobalConfig(t, testCtx, "", ""),
	}

	_, err := sut.CreateRestore(testCtx, &backup.CreateRestoreRequest{
		BackupId: "backup-20261213-1030", Selection: &backup.UnitSelection{Dogus: []string{"ldap"}, Components: []string{"k8s-prometheus"}, GlobalConfig: true},
	})

	require.NoError(t, err)
	require.NotNil(t, created)
	assert.Equal(t, backupV1.RestoreSpec{
		BackupName: "backup-20261213-1030", ExcludedDogus: []string{"cas"}, ExcludedComponents: []string{"k8s-loki"},
		Options: &backupV1.UnitOptions{IgnoreV2Dogus: true},
	}, created.Spec)
}

func Test_AllBackups_reportsCompatibility(t *testing.T) {
	testCtx := t.Context()
	backupClientMock := newMockBackupInterface(t)
	backupClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&backupV1.BackupList{Items: []backupV1.Backup{{
		Name:   "backup-20261213-1030",
		Status: backupV1.BackupStatus{BlueprintID: "bp", Dogus: []backupV1.DoguUnitStatus{{Name: "cas", Version: "7.0.0-1"}}},
	}}}, nil)
	lister := newMockBlueprintLister(t)
	lister.EXPECT().List(testCtx, mock.Anything).Return(systemBlueprints("other"), nil)
	doguListerMock := newMockDoguLister(t)
	doguListerMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(installedDogus(backupV1.DoguVersion{Name: "cas", Version: "7.1.0-1"}), nil)
	sut := DefaultBackupService{backupClient: backupClientMock, blueprintLister: lister, doguLister: doguListerMock, componentClient: installedComponents(t, testCtx), globalConfigGetter: currentGlobalConfig(t, testCtx, "", "")}

	got, err := sut.AllBackups(testCtx, &backup.GetAllBackupsRequest{})

	require.NoError(t, err)
	require.Len(t, got.Backups, 1)
	assert.Equal(t, backup.Compatibility_COMPATIBILITY_INCOMPATIBLE, got.Backups[0].Compatibility)
	assert.Equal(t, []string{"dogu cas: installed 7.1.0-1, backup 7.0.0-1"}, got.Backups[0].IncompatibilityReasons)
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
	sut := DefaultBackupService{backupClient: backupClientMock, blueprintLister: lister, doguLister: doguListerMock, componentClient: installedComponents(t, testCtx), globalConfigGetter: currentGlobalConfig(t, testCtx, "", "")}

	got, err := sut.AllBackups(testCtx, &backup.GetAllBackupsRequest{})

	require.NoError(t, err)
	require.Len(t, got.Backups, 1)
	assert.Equal(t, "kept", got.Backups[0].Id)
}

func Test_CreateRestore_failsIfSystemStateIsUnreadable(t *testing.T) {
	sources := []struct {
		name string
		set  func(t *testing.T, ctx context.Context, sut *DefaultBackupService, err error)
	}{
		{name: "blueprint", set: func(t *testing.T, ctx context.Context, sut *DefaultBackupService, err error) {
			lister := newMockBlueprintLister(t)
			lister.EXPECT().List(ctx, mock.Anything).Return(&v3.BlueprintList{}, err)
			sut.blueprintLister = lister
		}},
		{name: "dogus", set: func(t *testing.T, ctx context.Context, sut *DefaultBackupService, err error) {
			doguListerMock := newMockDoguLister(t)
			doguListerMock.EXPECT().List(ctx, metav1.ListOptions{}).Return(installedDogus(), err)
			sut.doguLister = doguListerMock
		}},
		{name: "components", set: func(t *testing.T, ctx context.Context, sut *DefaultBackupService, err error) {
			componentClientMock := newMockComponentClient(t)
			componentClientMock.EXPECT().List(ctx, metav1.ListOptions{}).Return(&componentV1.ComponentList{}, err)
			sut.componentClient = componentClientMock
		}},
		{name: "global config", set: func(t *testing.T, ctx context.Context, sut *DefaultBackupService, err error) {
			globalConfigMock := newMockGlobalConfigGetter(t)
			globalConfigMock.EXPECT().Get(ctx).Return(config.GlobalConfig{}, err)
			sut.globalConfigGetter = globalConfigMock
		}},
	}
	for i, failing := range sources {
		t.Run(failing.name, func(t *testing.T) {
			testCtx := t.Context()
			backupClientMock := newMockBackupInterface(t)
			backupClientMock.EXPECT().Get(testCtx, "backup-20261213-1030", metav1.GetOptions{}).Return(&backupV1.Backup{
				Status: backupV1.BackupStatus{Conditions: []metav1.Condition{condition(backupV1.ConditionSucceeded, metav1.ConditionTrue)}},
			}, nil)
			// restore client without expectations: nothing is created
			sut := DefaultBackupService{backupClient: backupClientMock, restoreClient: newMockRestoreInterface(t)}
			for _, readable := range sources[:i] {
				readable.set(t, testCtx, &sut, nil)
			}
			failing.set(t, testCtx, &sut, assert.AnError)

			_, err := sut.CreateRestore(testCtx, &backup.CreateRestoreRequest{BackupId: "backup-20261213-1030"})

			require.ErrorIs(t, err, assert.AnError)
		})
	}
}

func Test_getAllRestores(t *testing.T) {
	t.Run("should return all restores", func(t *testing.T) {
		// given
		testCtx := t.Context()
		restoreClientMock := newMockRestoreInterface(t)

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

		sut := DefaultBackupService{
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
	t.Run("should return NotFound for an unknown backup", func(t *testing.T) {
		testCtx := t.Context()
		backupClientMock := newMockBackupInterface(t)
		backupClientMock.EXPECT().Delete(testCtx, "backup_one", metav1.DeleteOptions{}).
			Return(k8sErrors.NewNotFound(schema.GroupResource{Group: "k8s.cloudogu.com", Resource: "backups"}, "backup_one"))
		sut := DefaultBackupService{backupClient: backupClientMock}

		_, err := sut.DeleteBackup(testCtx, &backup.DeleteBackupRequest{Name: "backup_one"})

		assert.Equal(t, codes.NotFound, status.Code(err))
		assert.Equal(t, "backup backup_one not found", status.Convert(err).Message())
	})
}

func completedAt(hour int) metav1.Time {
	return metav1.NewTime(time.Date(2026, 12, 13, hour, 0, 0, 0, time.UTC))
}

func fullBackup(name string, hour int) backupV1.Backup {
	return backupV1.Backup{Name: name, Status: backupV1.BackupStatus{
		Conditions:          []metav1.Condition{condition(backupV1.ConditionSucceeded, metav1.ConditionTrue)},
		BackupCoverage:      backupV1.CoverageFull,
		GlobalConfig:        &backupV1.GlobalConfigStatus{UnitStatus: unitStatus(backupV1.UnitStateSucceeded)},
		CompletionTimestamp: completedAt(hour),
	}}
}

func Test_LastSuccessful(t *testing.T) {
	now := metav1.Now()
	partiallySucceeded := fullBackup("partially-succeeded", 12)
	partiallySucceeded.Status.Conditions = []metav1.Condition{condition(backupV1.ConditionSucceeded, metav1.ConditionFalse)}
	partiallySucceeded.Status.Components = &backupV1.ComponentsUnitStatus{UnitStatus: unitStatus(backupV1.UnitStateFailed)}
	canceled := fullBackup("canceled", 12)
	canceled.Status.Conditions = append(canceled.Status.Conditions, condition(backupV1.ConditionCanceled, metav1.ConditionTrue))
	selective := fullBackup("selective", 12)
	selective.Status.BackupCoverage = backupV1.CoveragePartial
	inProgress := fullBackup("in-progress", 12)
	inProgress.Status.Conditions = nil
	deletingCondition := fullBackup("deleting-condition", 12)
	deletingCondition.Status.Conditions = append(deletingCondition.Status.Conditions, condition(backupV1.ConditionDeleting, metav1.ConditionTrue))
	deletionTimestamp := fullBackup("deletion-timestamp", 12)
	deletionTimestamp.DeletionTimestamp = &now
	legacy := backupV1.Backup{Name: "legacy", Status: backupV1.BackupStatus{
		Conditions:          []metav1.Condition{condition(backupV1.ConditionSucceeded, metav1.ConditionTrue)},
		CompletionTimestamp: completedAt(12),
	}}

	tests := []struct {
		name       string
		backups    []backupV1.Backup
		wantId     string
		wantLegacy bool
	}{
		{name: "newest of several full backups", backups: []backupV1.Backup{fullBackup("nine", 9), fullBackup("eleven", 11), fullBackup("ten", 10)}, wantId: "eleven"},
		{name: "newer partially succeeded backup is ignored", backups: []backupV1.Backup{fullBackup("nine", 9), partiallySucceeded}, wantId: "nine"},
		{name: "newer canceled backup is ignored", backups: []backupV1.Backup{fullBackup("nine", 9), canceled}, wantId: "nine"},
		{name: "newer selective backup is ignored", backups: []backupV1.Backup{fullBackup("nine", 9), selective}, wantId: "nine"},
		{name: "newer in progress backup is ignored", backups: []backupV1.Backup{fullBackup("nine", 9), inProgress}, wantId: "nine"},
		{name: "newer backup with Deleting condition is ignored", backups: []backupV1.Backup{fullBackup("nine", 9), deletingCondition}, wantId: "nine"},
		{name: "newer backup with deletion timestamp is ignored", backups: []backupV1.Backup{fullBackup("nine", 9), deletionTimestamp}, wantId: "nine"},
		{name: "newer legacy backup counts", backups: []backupV1.Backup{fullBackup("nine", 9), legacy}, wantId: "legacy", wantLegacy: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testCtx := t.Context()
			backupClientMock := newMockBackupInterface(t)
			backupClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&backupV1.BackupList{Items: tt.backups}, nil)
			lister := newMockBlueprintLister(t)
			lister.EXPECT().List(testCtx, mock.Anything).Return(&v3.BlueprintList{}, nil)
			doguListerMock := newMockDoguLister(t)
			doguListerMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(installedDogus(), nil)
			sut := DefaultBackupService{backupClient: backupClientMock, blueprintLister: lister, doguLister: doguListerMock, componentClient: installedComponents(t, testCtx), globalConfigGetter: currentGlobalConfig(t, testCtx, "", "")}

			got, err := sut.LastSuccessful(testCtx, &backup.LastSuccessfulBackupRequest{})

			require.NoError(t, err)
			want := completeBackupView{tt.wantId, "completed", backup.Outcome_OUTCOME_SUCCEEDED, backup.Coverage_COVERAGE_FULL, tt.wantLegacy}
			assert.Equal(t, want, completeBackupView{got.Id, got.Status, got.Outcome, got.BackupCoverage, got.Legacy})
		})
	}
}

type completeBackupView struct {
	id       string
	status   string
	outcome  backup.Outcome
	coverage backup.Coverage
	legacy   bool
}

func Test_LastSuccessful_notFound(t *testing.T) {
	selective := fullBackup("selective", 12)
	selective.Status.BackupCoverage = backupV1.CoveragePartial
	inProgress := fullBackup("in-progress", 12)
	inProgress.Status.Conditions = nil

	tests := []struct {
		name    string
		backups []backupV1.Backup
	}{
		{name: "no backups"},
		{name: "no backup qualifies", backups: []backupV1.Backup{selective, inProgress}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testCtx := t.Context()
			backupClientMock := newMockBackupInterface(t)
			backupClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&backupV1.BackupList{Items: tt.backups}, nil)
			sut := DefaultBackupService{backupClient: backupClientMock, blueprintLister: newMockBlueprintLister(t), doguLister: newMockDoguLister(t)}

			_, err := sut.LastSuccessful(testCtx, &backup.LastSuccessfulBackupRequest{})

			assert.Equal(t, codes.NotFound, status.Code(err))
		})
	}
}

func Test_LastSuccessful_reportsCompatibility(t *testing.T) {
	testCtx := t.Context()
	incompatible := fullBackup("incompatible", 12)
	incompatible.Status.BlueprintID = "old-blueprint"
	incompatible.Status.Dogus = []backupV1.DoguUnitStatus{{Name: "cas", Version: "7.0.0-1", UnitStatus: unitStatus(backupV1.UnitStateSucceeded)}}
	backupClientMock := newMockBackupInterface(t)
	backupClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(&backupV1.BackupList{Items: []backupV1.Backup{incompatible}}, nil)
	lister := newMockBlueprintLister(t)
	lister.EXPECT().List(testCtx, mock.Anything).Return(systemBlueprints("bp"), nil)
	doguListerMock := newMockDoguLister(t)
	doguListerMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(installedDogus(backupV1.DoguVersion{Name: "cas", Version: "7.1.0-1"}), nil)
	sut := DefaultBackupService{backupClient: backupClientMock, blueprintLister: lister, doguLister: doguListerMock, componentClient: installedComponents(t, testCtx), globalConfigGetter: currentGlobalConfig(t, testCtx, "", "")}

	got, err := sut.LastSuccessful(testCtx, &backup.LastSuccessfulBackupRequest{})

	require.NoError(t, err)
	assert.Equal(t, backup.Compatibility_COMPATIBILITY_PARTIALLY_COMPATIBLE, got.Compatibility)
	assert.Equal(t, []string{"dogu cas: installed 7.1.0-1, backup 7.0.0-1"}, got.IncompatibilityReasons)
}

func Test_LastSuccessful_listError(t *testing.T) {
	testCtx := t.Context()
	backupClientMock := newMockBackupInterface(t)
	backupClientMock.EXPECT().List(testCtx, metav1.ListOptions{}).Return(nil, assert.AnError)
	sut := DefaultBackupService{backupClient: backupClientMock}

	_, err := sut.LastSuccessful(testCtx, &backup.LastSuccessfulBackupRequest{})

	require.ErrorIs(t, err, assert.AnError)
}

func Test_timestampedName(t *testing.T) {
	assert.Equal(t, "restore-20261213-103059", timestampedName("restore", time.Date(2026, 12, 13, 10, 30, 59, 0, time.UTC)))
}
