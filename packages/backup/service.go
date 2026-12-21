package backup

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	pbBackup "github.com/cloudogu/ces-control-api/generated/backup"
	v1 "github.com/cloudogu/k8s-backup-lib/api/v1"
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
	globalConfigGetter   globalConfigGetter
}

// NewBackupService returns an instance of defaultBackupService.
func NewBackupService(
	backupClient backupInterface,
	restoreClient restoreInterface,
	backupScheduleClient backupScheduleClient,
	componentClient componentClient,
	blueprintLister blueprintLister,
	doguLister doguLister,
	cronJobClient cronJobClient,
	configmapClient configmapClient,
	globalConfigGetter globalConfigGetter,
) *DefaultBackupService {
	return &DefaultBackupService{
		backupClient:         backupClient,
		restoreClient:        restoreClient,
		backupScheduleClient: backupScheduleClient,
		componentClient:      componentClient,
		blueprintLister:      blueprintLister,
		doguLister:           doguLister,
		cronJobClient:        cronJobClient,
		configmapClient:      configmapClient,
		globalConfigGetter:   globalConfigGetter,
	}
}

func (s *DefaultBackupService) DeleteBackup(ctx context.Context, req *pbBackup.DeleteBackupRequest) (*pbBackup.DeleteBackupResponse, error) {
	err := s.backupClient.Delete(ctx, req.Name, metav1.DeleteOptions{})
	if k8sErrors.IsNotFound(err) {
		return nil, status.Errorf(codes.NotFound, "backup %s not found", req.Name)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to delete backup: %w", err)
	}
	return &pbBackup.DeleteBackupResponse{}, nil
}

func (s *DefaultBackupService) CreateBackup(ctx context.Context, _ *pbBackup.CreateBackupRequest) (*pbBackup.CreateBackupResponse, error) {
	backup := &v1.Backup{
		Name: timestampedName("backup", time.Now()),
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

	sys, err := s.currentSystem(ctx)
	if err != nil {
		return nil, err
	}

	backups := make([]*pbBackup.BackupResponse, 0, len(list.Items))
	for i := range list.Items {
		backup := &list.Items[i]
		if isDeleting(backup) {
			continue
		}
		backups = append(backups, mapBackup(backup, checkCompatibility(backup, sys)))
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

	sys, err := s.currentSystem(ctx)
	if err != nil {
		return nil, err
	}

	return mapBackup(backup, checkCompatibility(backup, sys)), nil
}

func newestSuccessfulFullBackup(backups []v1.Backup) *v1.Backup {
	var newest *v1.Backup
	for i := range backups {
		backup := &backups[i]
		if isDeleting(backup) || backupOutcome(backup) != pbBackup.Outcome_OUTCOME_SUCCEEDED {
			continue
		}
		if backup.Status.BackupCoverage != v1.CoverageFull && !isLegacy(backup) {
			continue
		}
		if newest == nil || backup.Status.CompletionTimestamp.After(newest.Status.CompletionTimestamp.Time) {
			newest = backup
		}
	}
	return newest
}

func (s *DefaultBackupService) currentSystem(ctx context.Context) (system, error) {
	blueprintID, err := s.systemBlueprintID(ctx)
	if err != nil {
		return system{}, err
	}
	dogus, err := s.installedDoguVersions(ctx)
	if err != nil {
		return system{}, err
	}
	components, err := s.installedComponentVersions(ctx)
	if err != nil {
		return system{}, err
	}
	globalConfig, err := s.globalConfigGetter.Get(ctx)
	if err != nil {
		return system{}, fmt.Errorf("failed to get global config: %w", err)
	}
	fqdn, _ := globalConfig.Get("fqdn")
	domain, _ := globalConfig.Get("domain")
	return system{blueprintID: blueprintID, dogus: dogus, components: components, fqdn: string(fqdn), domain: string(domain)}, nil
}

func (s *DefaultBackupService) installedComponentVersions(ctx context.Context) (map[string]string, error) {
	list, err := s.componentClient.List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list components: %w", err)
	}
	versions := make(map[string]string, len(list.Items))
	for _, component := range list.Items {
		versions[component.Name] = component.Status.InstalledVersion
	}
	return versions, nil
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

// systemBlueprintID returns the first Blueprint's display name, or "" if there is none or the Blueprint CRD is missing.
func (s *DefaultBackupService) systemBlueprintID(ctx context.Context) (string, error) {
	list, err := s.blueprintLister.List(ctx, metav1.ListOptions{})
	if k8sErrors.IsNotFound(err) || meta.IsNoMatchError(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("failed to get blueprint: %w", err)
	}
	if len(list.Items) == 0 {
		return "", nil
	}
	return list.Items[0].Spec.DisplayName, nil
}

// CreateRestore creates a restore of the selected units (all without selection) if the selection is valid and the backup compatible.
func (s *DefaultBackupService) CreateRestore(ctx context.Context, request *pbBackup.CreateRestoreRequest) (*pbBackup.CreateRestoreResponse, error) {
	backup, err := s.backupClient.Get(ctx, request.BackupId, metav1.GetOptions{})
	if k8sErrors.IsNotFound(err) {
		return nil, status.Errorf(codes.NotFound, "backup %s not found", request.BackupId)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get backup: %w", err)
	}
	if isDeleting(backup) {
		return nil, status.Errorf(codes.FailedPrecondition, "backup %s is being deleted", request.BackupId)
	}
	if backupOutcome(backup) == pbBackup.Outcome_OUTCOME_IN_PROGRESS {
		return nil, status.Errorf(codes.FailedPrecondition, "backup %s is still in progress", request.BackupId)
	}

	available := backupAvailableUnits(&backup.Status)
	invalidSelections := checkForInvalidSelections(request.Selection, available)
	if len(invalidSelections) > 0 {
		return nil, status.Errorf(codes.InvalidArgument, "invalid selection for backup %s: %s", request.BackupId, strings.Join(invalidSelections, "; "))
	}

	sys, err := s.currentSystem(ctx)
	if err != nil {
		return nil, err
	}

	incompatibilities := checkCompatibility(backup, sys).selectedReasons(request.Selection)
	if len(incompatibilities) > 0 {
		return nil, status.Errorf(codes.FailedPrecondition, "backup %s is incompatible with the system: %s", request.BackupId, strings.Join(incompatibilities, "; "))
	}

	restore := &v1.Restore{
		Name: timestampedName("restore", time.Now()),
		Spec: restoreSpec(request.BackupId, request.Selection, available),
	}
	_, err = s.restoreClient.Create(ctx, restore, metav1.CreateOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to create restore: %w", err)
	}

	return &pbBackup.CreateRestoreResponse{}, nil
}

func timestampedName(prefix string, now time.Time) string {
	return fmt.Sprintf("%s-%s", prefix, now.Format("20060102-150405"))
}

func (s *DefaultBackupService) AllRestores(ctx context.Context, _ *pbBackup.GetAllRestoresRequest) (*pbBackup.GetAllRestoresResponse, error) {
	list, err := s.restoreClient.List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list restores: %w", err)
	}

	restores := make([]*pbBackup.RestoreResponse, 0, len(list.Items))
	for i := range list.Items {
		restores = append(restores, mapRestore(&list.Items[i]))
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
