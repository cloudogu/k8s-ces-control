package backup

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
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

	backups := s.mapBackups(list, blueprint.Spec.DisplayName, installedDogus)
	return &pbBackup.GetAllBackupsResponse{Backups: backups}, nil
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

// availableUnits are the units a selection can pick from.
type availableUnits struct {
	dogus        []string
	components   []string
	globalConfig bool
	v2Dogus      bool
}

func backupAvailableUnits(status *v1.BackupStatus) availableUnits {
	available := availableUnits{globalConfig: status.GlobalConfig != nil, v2Dogus: status.V2Dogus != nil}
	for _, dogu := range status.Dogus {
		available.dogus = append(available.dogus, dogu.Name)
	}
	if status.Components != nil {
		for _, component := range status.Components.Components {
			available.components = append(available.components, component.Name)
		}
	}
	return available
}

// checkForInvalidSelections lists why the selection cannot be applied; empty means valid or no selection.
func checkForInvalidSelections(selection *pbBackup.UnitSelection, available availableUnits) []string {
	if selection == nil {
		return nil
	}
	if len(selection.Dogus) == 0 && len(selection.Components) == 0 && !selection.GlobalConfig && !selection.V2Dogus {
		return []string{"selection is empty"}
	}

	var findings []string
	for _, dogu := range selection.Dogus {
		if !slices.Contains(available.dogus, dogu) {
			findings = append(findings, fmt.Sprintf("dogu %s: not in the backup", dogu))
		}
	}
	for _, component := range selection.Components {
		if !slices.Contains(available.components, component) {
			findings = append(findings, fmt.Sprintf("component %s: not in the backup", component))
		}
	}
	if selection.GlobalConfig && !available.globalConfig {
		findings = append(findings, "global config: not in the backup")
	}
	if selection.V2Dogus && !available.v2Dogus {
		findings = append(findings, "V2 dogus: not in the backup")
	}
	return findings
}

// invertSelection turns the picked units into exclusions.
func invertSelection(selection *pbBackup.UnitSelection, available availableUnits) (excludedDogus, excludedComponents []string, options *v1.UnitOptions) {
	// nil selection == full
	if selection == nil {
		return nil, nil, nil
	}
	for _, dogu := range available.dogus {
		if !slices.Contains(selection.Dogus, dogu) {
			excludedDogus = append(excludedDogus, dogu)
		}
	}
	for _, component := range available.components {
		if !slices.Contains(selection.Components, component) {
			excludedComponents = append(excludedComponents, component)
		}
	}
	ignoreGlobalConfig := available.globalConfig && !selection.GlobalConfig
	ignoreV2Dogus := available.v2Dogus && !selection.V2Dogus
	if ignoreGlobalConfig || ignoreV2Dogus {
		options = &v1.UnitOptions{IgnoreGlobalConfig: ignoreGlobalConfig, IgnoreV2Dogus: ignoreV2Dogus}
	}
	return excludedDogus, excludedComponents, options
}

func (s *DefaultBackupService) AllRestores(ctx context.Context, _ *pbBackup.GetAllRestoresRequest) (*pbBackup.GetAllRestoresResponse, error) {
	list, err := s.restoreClient.List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list restores: %w", err)
	}

	restores, err := s.mapRestores(ctx, list)
	if err != nil {
		return nil, fmt.Errorf("failed to map restores to dto: %w", err)
	}

	return &pbBackup.GetAllRestoresResponse{Restores: restores}, nil
}

func (s *DefaultBackupService) mapBackups(backupList *v1.BackupList, systemBlueprintID string, installedDogus map[string]string) []*pbBackup.BackupResponse {
	backupResponseList := make([]*pbBackup.BackupResponse, 0, 5)
	for i := range backupList.Items {
		backup := &backupList.Items[i]
		if isDeleting(backup) {
			continue
		}
		reasons := checkForIncompatibilities(backup, systemBlueprintID, installedDogus)
		compatible := len(reasons) == 0
		outcome := backupOutcome(backup)
		backupResponse := pbBackup.BackupResponse{
			Id:                     backup.Name,
			StartTime:              backup.Status.StartTimestamp.String(),
			EndTime:                backup.Status.CompletionTimestamp.String(),
			Status:                 statusFromOutcome(outcome),
			CurrentVersion:         true,
			Restorable:             compatible && outcome == pbBackup.Outcome_OUTCOME_SUCCEEDED, //nolint:staticcheck // deprecated, still read by the old Admin-Dogu
			BlueprintId:            backupBlueprintID(backup),
			Outcome:                outcome,
			Coverage:               backupCoverage(backup.Status.BackupCoverage),
			Units:                  mapBackupUnits(&backup.Status),
			Compatible:             compatible,
			IncompatibilityReasons: reasons,
		}
		if isLegacy(backup) {
			applyLegacyFields(&backupResponse)
		}
		backupResponseList = append(backupResponseList, &backupResponse)
	}

	return backupResponseList
}

func (s *DefaultBackupService) mapRestores(ctx context.Context, restoreList *v1.RestoreList) ([]*pbBackup.RestoreResponse, error) {
	restoreResponseList := make([]*pbBackup.RestoreResponse, 0, 5)
	for i := range restoreList.Items {
		restore := &restoreList.Items[i]
		blueprintId := ""
		backup, err := s.backupClient.Get(ctx, restore.Spec.BackupName, metav1.GetOptions{})
		if err != nil {
			if k8sErrors.IsNotFound(err) {
				slog.Warn(fmt.Sprintf("could not find backup for restore: %v", err))
			} else {
				return nil, fmt.Errorf("failed to get backup for restore %s: %w", restore.Name, err)
			}
		} else {
			blueprintId = backupBlueprintID(backup)
		}

		restoreResponse := pbBackup.RestoreResponse{
			BackupId:    restore.Spec.BackupName,
			StartTime:   restore.CreationTimestamp.String(),
			Success:     meta.IsStatusConditionTrue(restore.Status.Conditions, v1.ConditionSucceeded), //nolint:staticcheck // deprecated, still read by the old Admin-Dogu
			BlueprintId: blueprintId,
			Id:          restore.Name,
			Outcome:     outcomeFromUnits(restore.Status.Conditions, restore.Status.Units),
			Units:       mapRestoreUnits(restore.Status.Units),
			Coverage:    restoreCoverage(&restore.Spec),
			EndTime:     restoreEndTime(&restore.Status),
		}
		restoreResponseList = append(restoreResponseList, &restoreResponse)
	}

	return restoreResponseList, nil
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

// checkForIncompatibilities lists why restoring the backup would roll back versions; empty means compatible.
func checkForIncompatibilities(backup *v1.Backup, systemBlueprintID string, installedDogus map[string]string) []string {
	reasons := blueprintIDReasons(backupBlueprintID(backup), systemBlueprintID)
	// dogu check would always fail for absent dogus on legacy backups, so we only check blueprint
	if isLegacy(backup) {
		return reasons
	}
	return append(reasons, doguReasons(&backup.Status, installedDogus)...)
}

func blueprintIDReasons(backupID, systemID string) []string {
	// both nil/empty is fine, backups without blueprints are allowed
	if backupID == systemID {
		return nil
	}
	return []string{fmt.Sprintf("blueprint ID differs: backup %s, system %s", quotedOrNone(backupID), quotedOrNone(systemID))}
}

func quotedOrNone(blueprintID string) string {
	if blueprintID == "" {
		return "none"
	}
	return strconv.Quote(blueprintID)
}

// doguReasons checks every dogu of the backup regardless of its unit state.
func doguReasons(status *v1.BackupStatus, installedDogus map[string]string) []string {
	var backupDogus []v1.DoguVersion
	if status.V2Dogus != nil {
		backupDogus = append(backupDogus, status.V2Dogus.Dogus...)
	}
	for _, dogu := range status.Dogus {
		backupDogus = append(backupDogus, dogu.DoguVersion)
	}

	var reasons []string
	for _, backupDogu := range backupDogus {
		installedVersion, ok := installedDogus[backupDogu.Name]
		if !ok {
			reasons = append(reasons, fmt.Sprintf("dogu %s: not installed, backup %s", backupDogu.Name, backupDogu.Version))
		} else if installedVersion != backupDogu.Version {
			reasons = append(reasons, fmt.Sprintf("dogu %s: installed %s, backup %s", backupDogu.Name, installedVersion, backupDogu.Version))
		}
	}
	return reasons
}

func isDeleting(backup *v1.Backup) bool {
	return backup.DeletionTimestamp != nil || meta.IsStatusConditionTrue(backup.Status.Conditions, v1.ConditionDeleting)
}

func isLegacy(backup *v1.Backup) bool {
	return len(backup.Status.Units()) == 0 && meta.IsStatusConditionTrue(backup.Status.Conditions, v1.ConditionSucceeded)
}

func applyLegacyFields(response *pbBackup.BackupResponse) {
	response.Legacy = true
	response.Coverage = pbBackup.Coverage_COVERAGE_FULL
}

// backupBlueprintID falls back to the annotation for backups of the old operator, which have no status.blueprintId.
func backupBlueprintID(backup *v1.Backup) string {
	if backup.Status.BlueprintID != "" {
		return backup.Status.BlueprintID
	}
	return backup.GetAnnotations()[blueprintIdAnnotation]
}

func backupOutcome(backup *v1.Backup) pbBackup.Outcome {
	if meta.IsStatusConditionTrue(backup.Status.Conditions, v1.ConditionCanceled) {
		return pbBackup.Outcome_OUTCOME_CANCELED
	}
	return outcomeFromUnits(backup.Status.Conditions, backup.Status.Units())
}

func outcomeFromUnits(conditions []metav1.Condition, units []v1.IdentifiedUnitStatus) pbBackup.Outcome {
	succeeded := meta.FindStatusCondition(conditions, v1.ConditionSucceeded)
	if succeeded == nil || succeeded.Status == metav1.ConditionUnknown {
		return pbBackup.Outcome_OUTCOME_IN_PROGRESS
	}
	if succeeded.Status == metav1.ConditionTrue {
		return pbBackup.Outcome_OUTCOME_SUCCEEDED
	}
	for _, unit := range units {
		if unit.State == v1.UnitStateSucceeded {
			return pbBackup.Outcome_OUTCOME_PARTIALLY_SUCCEEDED
		}
	}
	return pbBackup.Outcome_OUTCOME_FAILED
}

func statusFromOutcome(outcome pbBackup.Outcome) string {
	switch outcome {
	case pbBackup.Outcome_OUTCOME_IN_PROGRESS:
		return backupStatusInProgress
	case pbBackup.Outcome_OUTCOME_SUCCEEDED:
		return backupStatusCompleted
	default:
		return backupStatusFailed
	}
}

func backupCoverage(coverage v1.BackupCoverage) pbBackup.Coverage {
	switch coverage {
	case v1.BackupCoverageFull:
		return pbBackup.Coverage_COVERAGE_FULL
	case v1.BackupCoveragePartial:
		return pbBackup.Coverage_COVERAGE_PARTIAL
	default:
		return pbBackup.Coverage_COVERAGE_UNSPECIFIED
	}
}

// mapBackupUnits maps the units in order of the status and adds missing information like the versions.
func mapBackupUnits(status *v1.BackupStatus) []*pbBackup.BackupUnit {
	var units []*pbBackup.BackupUnit
	if status.GlobalConfig != nil {
		units = append(units, newBackupUnit(pbBackup.UnitType_UNIT_TYPE_GLOBAL_CONFIG, status.GlobalConfig.UnitStatus))
	}
	if status.V2Dogus != nil {
		unit := newBackupUnit(pbBackup.UnitType_UNIT_TYPE_DOGU_V2, status.V2Dogus.UnitStatus)
		for _, dogu := range status.V2Dogus.Dogus {
			unit.V2Dogus = append(unit.V2Dogus, &pbBackup.DoguVersion{Name: dogu.Name, Version: dogu.Version})
		}
		units = append(units, unit)
	}
	for _, dogu := range status.Dogus {
		unit := newBackupUnit(pbBackup.UnitType_UNIT_TYPE_DOGU, dogu.UnitStatus)
		unit.DoguName = dogu.Name
		unit.DoguVersion = dogu.Version
		units = append(units, unit)
	}
	if status.Components != nil {
		unit := newBackupUnit(pbBackup.UnitType_UNIT_TYPE_COMPONENTS, status.Components.UnitStatus)
		for _, component := range status.Components.Components {
			unit.Components = append(unit.Components, &pbBackup.ComponentVersion{Name: component.Name, Version: component.Version})
		}
		units = append(units, unit)
	}
	return units
}

func mapRestoreUnits(units []v1.IdentifiedUnitStatus) []*pbBackup.RestoreUnit {
	var restoreUnits []*pbBackup.RestoreUnit
	for _, unit := range units {
		restoreUnits = append(restoreUnits, &pbBackup.RestoreUnit{
			Type:     unitType(unit.Type),
			DoguName: unit.Name,
			State:    unitState(unit.State),
			Reason:   unit.Reason,
			Message:  unit.Message,
		})
	}
	return restoreUnits
}

func restoreCoverage(spec *v1.RestoreSpec) pbBackup.Coverage {
	ignoreOptionSet := spec.Options != nil && (spec.Options.IgnoreGlobalConfig || spec.Options.IgnoreV2Dogus)
	if len(spec.ExcludedDogus) > 0 || len(spec.ExcludedComponents) > 0 || ignoreOptionSet {
		return pbBackup.Coverage_COVERAGE_PARTIAL
	}
	return pbBackup.Coverage_COVERAGE_FULL
}

func restoreEndTime(status *v1.RestoreStatus) string {
	succeeded := meta.FindStatusCondition(status.Conditions, v1.ConditionSucceeded)
	if succeeded == nil || succeeded.Status == metav1.ConditionUnknown {
		return ""
	}
	return succeeded.LastTransitionTime.String()
}

func unitType(unitType v1.UnitType) pbBackup.UnitType {
	switch unitType {
	case v1.UnitTypeGlobalConfig:
		return pbBackup.UnitType_UNIT_TYPE_GLOBAL_CONFIG
	case v1.UnitTypeDogu:
		return pbBackup.UnitType_UNIT_TYPE_DOGU
	case v1.UnitTypeDoguV2:
		return pbBackup.UnitType_UNIT_TYPE_DOGU_V2
	case v1.UnitTypeComponents:
		return pbBackup.UnitType_UNIT_TYPE_COMPONENTS
	default:
		return pbBackup.UnitType_UNIT_TYPE_UNSPECIFIED
	}
}

func newBackupUnit(unitType pbBackup.UnitType, status v1.UnitStatus) *pbBackup.BackupUnit {
	return &pbBackup.BackupUnit{Type: unitType, State: unitState(status.State), Reason: status.Reason, Message: status.Message}
}

func unitState(state v1.UnitState) pbBackup.UnitState {
	switch state {
	case v1.UnitStateSucceeded:
		return pbBackup.UnitState_UNIT_STATE_SUCCEEDED
	case v1.UnitStateFailed:
		return pbBackup.UnitState_UNIT_STATE_FAILED
	case v1.UnitStateMissing:
		return pbBackup.UnitState_UNIT_STATE_MISSING
	case v1.UnitStateInconsistent:
		return pbBackup.UnitState_UNIT_STATE_INCONSISTENT
	default:
		return pbBackup.UnitState_UNIT_STATE_UNSPECIFIED
	}
}
