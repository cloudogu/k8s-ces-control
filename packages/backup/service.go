package backup

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	pbBackup "github.com/cloudogu/ces-control-api/generated/backup"
	v1 "github.com/cloudogu/k8s-backup-lib/api/v1"
	v3 "github.com/cloudogu/k8s-blueprint-lib/v3/api/v3"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	k8sErrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	backupStatusInProgress = "inProgress"
	backupStatusCompleted  = "completed"
	backupStatusFailed     = "failed"
)

const blueprintIdAnnotation = "backup.cloudogu.com/blueprintId"

type DefaultBackupService struct {
	pbBackup.UnimplementedBackupManagementServer
	backupClient         backupInterface
	restoreClient        restoreInterface
	backupScheduleClient backupScheduleClient
	componentClient      componentClient
	blueprintLister      blueprintLister
	doguLister           doguLister
	cronJobClient        cronJobClient
	configmapClient      configmapClient
}

// NewBackupService returns an instance of defaultBackupService.
func NewBackupService(backupClient backupInterface, restoreClient restoreInterface, backupScheduleClient backupScheduleClient, componentClient componentClient, blueprintLister blueprintLister, doguLister doguLister, cronJobClient cronJobClient, configmapClient configmapClient) *DefaultBackupService {
	return &DefaultBackupService{
		backupClient:         backupClient,
		restoreClient:        restoreClient,
		backupScheduleClient: backupScheduleClient,
		componentClient:      componentClient,
		blueprintLister:      blueprintLister,
		doguLister:           doguLister,
		cronJobClient:        cronJobClient,
		configmapClient:      configmapClient,
	}
}

func (s *DefaultBackupService) DeleteBackup(ctx context.Context, req *pbBackup.DeleteBackupRequest) (*pbBackup.DeleteBackupResponse, error) {
	err := s.backupClient.Delete(ctx, req.Name, metav1.DeleteOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to delete backup: %w", err)
	}
	return &pbBackup.DeleteBackupResponse{}, nil
}

func (s *DefaultBackupService) CreateBackup(ctx context.Context, _ *pbBackup.CreateBackupRequest) (*pbBackup.CreateBackupResponse, error) {
	timestamp := time.Now().Format("20060102-1504")
	backupName := fmt.Sprintf("backup-%s", timestamp)
	backup := &v1.Backup{
		Name: backupName,
		Spec: v1.BackupSpec{
			SyncedFromProvider: false,
		},
	}
	_, err := s.backupClient.Create(ctx, backup, metav1.CreateOptions{})
	if err != nil {
		return nil, err
	}

	return &pbBackup.CreateBackupResponse{}, nil
}

func (s *DefaultBackupService) AllBackups(ctx context.Context, _ *pbBackup.GetAllBackupsRequest) (*pbBackup.GetAllBackupsResponse, error) {
	list, err := s.backupClient.List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list backups: %w", err)
	}

	blueprint, err := s.systemBlueprint(ctx)
	if err != nil {
		return nil, err
	}

	installedDogus, err := s.installedDoguVersions(ctx)
	if err != nil {
		return nil, err
	}

	backups := make([]*pbBackup.BackupResponse, 0, len(list.Items))
	for i := range list.Items {
		backup := &list.Items[i]
		if isDeleting(backup) {
			continue
		}
		reasons := checkForIncompatibilities(backup, blueprint.Spec.DisplayName, installedDogus)
		backups = append(backups, mapBackup(backup, reasons))
	}
	return &pbBackup.GetAllBackupsResponse{Backups: backups}, nil
}

// LastSuccessful returns the newest succeeded full or legacy backup, or NotFound if there is none.
func (s *DefaultBackupService) LastSuccessful(ctx context.Context, _ *pbBackup.LastSuccessfulBackupRequest) (*pbBackup.BackupResponse, error) {
	list, err := s.backupClient.List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list backups: %w", err)
	}

	backup := newestSuccessfulFullBackup(list.Items)
	if backup == nil {
		return nil, status.Error(codes.NotFound, "no successful full backup found")
	}

	blueprint, err := s.systemBlueprint(ctx)
	if err != nil {
		return nil, err
	}

	installedDogus, err := s.installedDoguVersions(ctx)
	if err != nil {
		return nil, err
	}

	return mapBackup(backup, checkForIncompatibilities(backup, blueprint.Spec.DisplayName, installedDogus)), nil
}

func newestSuccessfulFullBackup(backups []v1.Backup) *v1.Backup {
	var newest *v1.Backup
	for i := range backups {
		backup := &backups[i]
		if isDeleting(backup) || backupOutcome(backup) != pbBackup.Outcome_OUTCOME_SUCCEEDED {
			continue
		}
		if backup.Status.BackupCoverage != v1.BackupCoverageFull && !isLegacy(backup) {
			continue
		}
		if newest == nil || backup.Status.CompletionTimestamp.After(newest.Status.CompletionTimestamp.Time) {
			newest = backup
		}
	}
	return newest
}

func (s *DefaultBackupService) installedDoguVersions(ctx context.Context) (map[string]string, error) {
	list, err := s.doguLister.List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list dogus: %w", err)
	}
	versions := make(map[string]string, len(list.Items))
	for _, dogu := range list.Items {
		versions[dogu.Name] = dogu.Status.InstalledVersion
	}
	return versions, nil
}

// systemBlueprint returns the first Blueprint, or an empty one if there is none or the Blueprint CRD is missing.
func (s *DefaultBackupService) systemBlueprint(ctx context.Context) (*v3.Blueprint, error) {
	list, err := s.blueprintLister.List(ctx, metav1.ListOptions{})
	if k8sErrors.IsNotFound(err) || meta.IsNoMatchError(err) {
		return &v3.Blueprint{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get blueprint: %w", err)
	}
	if len(list.Items) == 0 {
		return &v3.Blueprint{}, nil
	}
	return &list.Items[0], nil
}

// CreateRestore creates a restore of the selected units, or of the whole backup without selection.
// The restore is only created if the selection is valid and the backup is compatible with the system.
func (s *DefaultBackupService) CreateRestore(ctx context.Context, request *pbBackup.CreateRestoreRequest) (*pbBackup.CreateRestoreResponse, error) {
	backup, err := s.backupClient.Get(ctx, request.BackupId, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get backup: %w", err)
	}

	available := backupAvailableUnits(&backup.Status)
	invalidSelections := checkForInvalidSelections(request.Selection, available)
	if len(invalidSelections) > 0 {
		return nil, status.Errorf(codes.InvalidArgument, "invalid selection for backup %s: %s", request.BackupId, strings.Join(invalidSelections, "; "))
	}

	blueprint, err := s.systemBlueprint(ctx)
	if err != nil {
		return nil, err
	}

	installedDogus, err := s.installedDoguVersions(ctx)
	if err != nil {
		return nil, err
	}

	incompatibilities := checkForIncompatibilities(backup, blueprint.Spec.DisplayName, installedDogus)
	if len(incompatibilities) > 0 {
		return nil, status.Errorf(codes.FailedPrecondition, "backup %s is incompatible with the system: %s", request.BackupId, strings.Join(incompatibilities, "; "))
	}

	excludedDogus, excludedComponents, options := invertSelection(request.Selection, available)
	timestamp := time.Now().Format("20060102-1504")
	restoreName := fmt.Sprintf("restore-%s", timestamp)
	restore := &v1.Restore{
		TypeMeta: metav1.TypeMeta{},
		Name:     restoreName,
		Spec: v1.RestoreSpec{
			BackupName:         request.BackupId,
			ExcludedDogus:      excludedDogus,
			ExcludedComponents: excludedComponents,
			Options:            options,
		},
		Status: v1.RestoreStatus{},
	}
	_, err = s.restoreClient.Create(ctx, restore, metav1.CreateOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to create restore: %w", err)
	}

	return &pbBackup.CreateRestoreResponse{}, nil
}

func (s *DefaultBackupService) AllRestores(ctx context.Context, _ *pbBackup.GetAllRestoresRequest) (*pbBackup.GetAllRestoresResponse, error) {
	list, err := s.restoreClient.List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list restores: %w", err)
	}

	restores := make([]*pbBackup.RestoreResponse, 0, len(list.Items))
	for i := range list.Items {
		restore := &list.Items[i]
		backup, err := s.backupClient.Get(ctx, restore.Spec.BackupName, metav1.GetOptions{})
		if k8sErrors.IsNotFound(err) {
			slog.Warn(fmt.Sprintf("could not find backup for restore: %v", err))
			backup = nil
		} else if err != nil {
			return nil, fmt.Errorf("failed to get backup for restore %s: %w", restore.Name, err)
		}
		restores = append(restores, mapRestore(restore, backup))
	}

	return &pbBackup.GetAllRestoresResponse{Restores: restores}, nil
}

func (s *DefaultBackupService) GetSchedule(ctx context.Context, _ *pbBackup.GetBackupScheduleRequest) (*pbBackup.GetBackupScheduleResponse, error) {
	schedule, err := getBackupSchedule(ctx, s.backupScheduleClient)
	if err != nil {
		return nil, fmt.Errorf("failed to get backup schedule: %w", err)
	}

	return &pbBackup.GetBackupScheduleResponse{Schedule: schedule}, nil
}

func (s *DefaultBackupService) SetSchedule(ctx context.Context, req *pbBackup.SetBackupScheduleRequest) (*pbBackup.SetBackupScheduleResponse, error) {
	err := setBackupSchedule(ctx, s.backupScheduleClient, req.Schedule)
	if err != nil {
		return nil, fmt.Errorf("failed to set backup schedule: %w", err)
	}

	return &pbBackup.SetBackupScheduleResponse{}, nil
}

func (s *DefaultBackupService) GetTimeout(ctx context.Context, _ *pbBackup.GetBackupTimeoutRequest) (*pbBackup.GetBackupTimeoutResponse, error) {
	timeout, err := getBackupTimeout(ctx, s.configmapClient)
	if err != nil {
		return nil, fmt.Errorf("failed to get backup timeout: %w", err)
	}

	return &pbBackup.GetBackupTimeoutResponse{Timeout: fmt.Sprintf("%d", timeout)}, nil
}

func (s *DefaultBackupService) SetTimeout(ctx context.Context, req *pbBackup.SetBackupTimeoutRequest) (*pbBackup.SetBackupTimeoutResponse, error) {
	retryLimit, err := strconv.Atoi(req.Timeout)
	if err != nil {
		return nil, fmt.Errorf("failed to convert [%s]: %w", req.Timeout, err)
	}

	err = setBackupTimeout(ctx, s.configmapClient, retryLimit)
	if err != nil {
		return nil, fmt.Errorf("failed to set backup timeout: %w", err)
	}

	return &pbBackup.SetBackupTimeoutResponse{}, nil
}

func (s *DefaultBackupService) GetRetentionPolicy(ctx context.Context, _ *pbBackup.GetRetentionPolicyRequest) (*pbBackup.GetRetentionPolicyResponse, error) {
	policy, err := getRetentionPolicy(ctx, s.componentClient, s.cronJobClient)
	if err != nil {
		return nil, fmt.Errorf("failed to get retention policy: %w", err)
	}

	// map policy to protobuf enum
	var retentionPolicy pbBackup.RetentionPolicy
	switch policy {
	case string(keepAllPolicy):
		retentionPolicy = pbBackup.RetentionPolicy_RETENTION_POLICY_KEEP_ALL
	case string(removeAllButKeepLatestPolicy):
		retentionPolicy = pbBackup.RetentionPolicy_RETENTION_POLICY_REMOVE_ALL_BUT_KEEP_LATEST
	case string(keepLastSevenDaysPolicy):
		retentionPolicy = pbBackup.RetentionPolicy_RETENTION_POLICY_KEEP_LAST_SEVEN_DAYS
	case string(keepLast7DaysOldestOf1Month1Quarter1HalfYear1YearPolicy):
		retentionPolicy = pbBackup.RetentionPolicy_RETENTION_POLICY_KEEP_LAST_7_DAYS_OLDEST_OF_1_MONTH_1_QUARTER_1_HALF_YEAR_1_YEAR
	default:
		retentionPolicy = pbBackup.RetentionPolicy_RETENTION_POLICY_UNSPECIFIED
	}

	return &pbBackup.GetRetentionPolicyResponse{Policy: retentionPolicy}, nil
}
