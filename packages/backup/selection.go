package backup

import (
	"fmt"
	"slices"

	pbBackup "github.com/cloudogu/ces-control-api/generated/backup"
	v1 "github.com/cloudogu/k8s-backup-lib/api/v1"
)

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
