package backup

import (
	"fmt"
	"slices"
	"strconv"

	pbBackup "github.com/cloudogu/ces-control-api/generated/backup"
	v1 "github.com/cloudogu/k8s-backup-lib/api/v1"
)

// system is the cluster state a backup is checked against.
type system struct {
	blueprintID string
	dogus       map[string]string // simple name → installed version
	components  map[string]string // name → installed version
	fqdn        string
	domain      string
}

// unitFinding is one reason why a unit is incompatible.
type unitFinding struct {
	unitType pbBackup.UnitType
	dogu     string // only for UNIT_TYPE_DOGU
	reason   string
}

type compatibility struct {
	level         pbBackup.Compatibility
	backupReasons []string // backup-wide reasons, for example legacyBackup incompatibility
	unitFindings  []unitFinding
}

// checkCompatibility checks which backups can be restored without changing the system.
func checkCompatibility(backup *v1.Backup, sys system) compatibility {
	if isLegacy(backup) {
		reason := blueprintIDReason(backupBlueprintID(backup), sys.blueprintID)
		if reason == "" {
			return compatibility{level: pbBackup.Compatibility_COMPATIBILITY_COMPATIBLE}
		}
		return compatibility{level: pbBackup.Compatibility_COMPATIBILITY_INCOMPATIBLE, backupReasons: []string{reason}}
	}

	status := &backup.Status
	var unitFindings []unitFinding
	allUnitCount, incompatibleUnitCount := 0, 0
	addUnit := func(unitType pbBackup.UnitType, dogu string, reasons []string) {
		allUnitCount++
		for _, reason := range reasons {
			unitFindings = append(unitFindings, unitFinding{unitType: unitType, dogu: dogu, reason: reason})
		}
		if len(reasons) > 0 {
			incompatibleUnitCount++
		}
	}
	if status.GlobalConfig != nil {
		addUnit(pbBackup.UnitType_UNIT_TYPE_GLOBAL_CONFIG, "", globalConfigReasons(status.GlobalConfig, sys))
	}
	if status.V2Dogus != nil {
		addUnit(pbBackup.UnitType_UNIT_TYPE_DOGU_V2, "", doguReasons(status.V2Dogus.Dogus, sys.dogus))
	}
	for _, dogu := range status.Dogus {
		addUnit(pbBackup.UnitType_UNIT_TYPE_DOGU, dogu.Name, doguReasons([]v1.DoguVersion{dogu.DoguVersion}, sys.dogus))
	}
	if status.Components != nil {
		addUnit(pbBackup.UnitType_UNIT_TYPE_COMPONENTS, "", componentReasons(status.Components.Components, sys.components))
	}

	level := pbBackup.Compatibility_COMPATIBILITY_PARTIALLY_COMPATIBLE
	switch incompatibleUnitCount {
	case 0:
		level = pbBackup.Compatibility_COMPATIBILITY_COMPATIBLE
	case allUnitCount:
		level = pbBackup.Compatibility_COMPATIBILITY_INCOMPATIBLE
	}
	return compatibility{level: level, unitFindings: unitFindings}
}

func (c compatibility) reasons() []string {
	allUnitReasons := c.filterReasons(func(unitFinding) bool { return true }) // no filter
	return append(slices.Clone(c.backupReasons), allUnitReasons...)
}

// selectedReasons returns the unitFindings of the picked units; a nil selection picks the whole backup.
func (c compatibility) selectedReasons(selection *pbBackup.UnitSelection) []string {
	if selection == nil {
		return c.reasons()
	}

	isCurrentTypeSelectedFunc := func(f unitFinding) bool {
		isGlobalConfigAndSelected := f.unitType == pbBackup.UnitType_UNIT_TYPE_GLOBAL_CONFIG && selection.GlobalConfig
		isDoguV2AndSelected := f.unitType == pbBackup.UnitType_UNIT_TYPE_DOGU_V2 && selection.V2Dogus
		isDoguAndSelected := f.unitType == pbBackup.UnitType_UNIT_TYPE_DOGU && slices.Contains(selection.Dogus, f.dogu)
		isComponentsAndSelected := f.unitType == pbBackup.UnitType_UNIT_TYPE_COMPONENTS && len(selection.Components) > 0

		return isGlobalConfigAndSelected || isDoguV2AndSelected || isDoguAndSelected || isComponentsAndSelected
	}

	return c.filterReasons(isCurrentTypeSelectedFunc)
}

// unitReasons returns the unitFindings of one unit; dogu is the simple name for UNIT_TYPE_DOGU, else empty.
func (c compatibility) unitReasons(unitType pbBackup.UnitType, dogu string) []string {
	isUnitMatchingFunc := func(f unitFinding) bool { return f.unitType == unitType && f.dogu == dogu }
	return c.filterReasons(isUnitMatchingFunc)
}

func (c compatibility) filterReasons(pick func(unitFinding) bool) []string {
	var reasons []string
	for _, f := range c.unitFindings {
		if pick(f) {
			reasons = append(reasons, f.reason)
		}
	}
	return reasons
}

func blueprintIDReason(backupID, systemID string) string {
	// both nil/empty is fine, backups without blueprints are allowed
	if backupID == systemID {
		return ""
	}
	return fmt.Sprintf("blueprint ID differs: backup %s, system %s", quotedOrNone(backupID), quotedOrNone(systemID))
}

func quotedOrNone(blueprintID string) string {
	if blueprintID == "" {
		return "none"
	}
	return strconv.Quote(blueprintID)
}

func globalConfigReasons(globalConfig *v1.GlobalConfigStatus, sys system) []string {
	var reasons []string
	if globalConfig.FQDN != sys.fqdn {
		reasons = append(reasons, fmt.Sprintf("global config: fqdn %q, backup %q", sys.fqdn, globalConfig.FQDN))
	}
	if globalConfig.Domain != sys.domain {
		reasons = append(reasons, fmt.Sprintf("global config: domain %q, backup %q", sys.domain, globalConfig.Domain))
	}
	return reasons
}

func doguReasons(backupDogus []v1.DoguVersion, installed map[string]string) []string {
	var reasons []string
	for _, dogu := range backupDogus {
		if reason := versionReason("dogu", dogu.Name, dogu.Version, installed); reason != "" {
			reasons = append(reasons, reason)
		}
	}
	return reasons
}

func componentReasons(backupComponents []v1.ComponentVersion, installed map[string]string) []string {
	var reasons []string
	for _, component := range backupComponents {
		if reason := versionReason("component", component.Name, component.Version, installed); reason != "" {
			reasons = append(reasons, reason)
		}
	}
	return reasons
}

func versionReason(kind, name, backupVersion string, installed map[string]string) string {
	installedVersion, ok := installed[name]
	if !ok {
		return fmt.Sprintf("%s %s: not installed, backup %s", kind, name, backupVersion)
	}
	if installedVersion != backupVersion {
		return fmt.Sprintf("%s %s: installed %s, backup %s", kind, name, installedVersion, backupVersion)
	}
	return ""
}
