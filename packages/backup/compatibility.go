package backup

import (
	"fmt"
	"strconv"

	v1 "github.com/cloudogu/k8s-backup-lib/api/v1"
)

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
