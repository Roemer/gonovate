package config

import (
	"cmp"
	"maps"
	"slices"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/samber/lo"
)

func (configA *GonovateConfig) MergeWithAsCopy(configB *GonovateConfig) *GonovateConfig {
	merged := &GonovateConfig{}
	merged.MergeWith(configA)
	merged.MergeWith(configB)
	return merged
}

func (configA *GonovateConfig) MergeWith(configB *GonovateConfig) {
	if configB == nil {
		return
	}
	// Platform
	if configA.Platform == nil {
		configA.Platform = &PlatformConfig{}
	}
	configA.Platform.MergeWith(configB.Platform)
	// MatchStringPresets
	if configA.MatchStringPresets == nil {
		configA.MatchStringPresets = map[string]*MatchStringPreset{}
	}
	for key, value := range configB.MatchStringPresets {
		configA.MatchStringPresets[key] = &MatchStringPreset{
			MatchString:       value.MatchString,
			ParameterDefaults: make([]string, len(value.ParameterDefaults)),
		}
		copy(configA.MatchStringPresets[key].ParameterDefaults, value.ParameterDefaults)
	}
	// VersioningPresets
	if configA.VersioningPresets == nil {
		configA.VersioningPresets = map[string]string{}
	}
	maps.Copy(configA.VersioningPresets, configB.VersioningPresets)
	// Extends
	configA.Extends = lo.Union(configA.Extends, configB.Extends)
	// IgnorePatterns
	configA.IgnorePatterns = lo.Union(configA.IgnorePatterns, configB.IgnorePatterns)
	// Managers
	if configA.Managers == nil {
		configA.Managers = []*Manager{}
	}
	for _, managerB := range configB.Managers {
		// Search for an existing manager with the same id
		managerAIndex := slices.IndexFunc(configA.Managers, func(m *Manager) bool { return m.Id == managerB.Id })
		if managerAIndex >= 0 {
			// Found one so merge it
			configA.Managers[managerAIndex].MergeWith(managerB)
		} else {
			// Not found, so add it
			newManager := &Manager{}
			newManager.MergeWith(managerB)
			configA.Managers = append(configA.Managers, newManager)
		}
	}
	// Rules
	configA.Rules = append(configA.Rules, configB.Rules...)
	// Host Rules
	configA.HostRules = append(configA.HostRules, configB.HostRules...)
}

func (platformConfigA *PlatformConfig) MergeWith(platformConfigB *PlatformConfig) {
	if platformConfigB == nil {
		return
	}
	// Platform
	platformConfigA.Type = cmp.Or(platformConfigB.Type, platformConfigA.Type)
	// Token
	platformConfigA.Token = cmp.Or(platformConfigB.Token, platformConfigA.Token)
	// GitAuthor
	platformConfigA.GitAuthor = cmp.Or(platformConfigB.GitAuthor, platformConfigA.GitAuthor)
	// Endpoint
	platformConfigA.Endpoint = cmp.Or(platformConfigB.Endpoint, platformConfigA.Endpoint)
	// Direct
	platformConfigA.Inplace = cmp.Or(platformConfigB.Inplace, platformConfigA.Inplace)
	// Projects
	platformConfigA.Projects = lo.Union(platformConfigA.Projects, platformConfigB.Projects)
	platformConfigA.BaseBranch = cmp.Or(platformConfigB.BaseBranch, platformConfigA.BaseBranch)
	// BranchPrefix
	platformConfigA.BranchPrefix = cmp.Or(platformConfigB.BranchPrefix, platformConfigA.BranchPrefix)
	// CommitMessagePrefix
	platformConfigA.CommitMessagePrefix = cmp.Or(platformConfigB.CommitMessagePrefix, platformConfigA.CommitMessagePrefix)
}

func (managerA *Manager) MergeWith(managerB *Manager) {
	if managerB == nil {
		return
	}
	// Id
	managerA.Id = managerB.Id
	// Type
	managerA.Type = managerB.Type
	// Manager Settings
	if managerA.ManagerConfig == nil {
		managerA.ManagerConfig = &ManagerConfig{}
	}
	managerA.ManagerConfig.MergeWith(managerB.ManagerConfig)

	// Dependency Settings
	if managerA.DependencyConfig == nil {
		managerA.DependencyConfig = &DependencyConfig{}
	}
	managerA.DependencyConfig.MergeWith(managerB.DependencyConfig)
}

func (ManagerConfigA *ManagerConfig) MergeWith(ManagerConfigB *ManagerConfig) {
	if ManagerConfigB == nil {
		return
	}
	// Disabled
	ManagerConfigA.Disabled = cmp.Or(ManagerConfigB.Disabled, ManagerConfigA.Disabled)
	// ClearFilePatterns
	ManagerConfigA.ClearFilePatterns = cmp.Or(ManagerConfigB.ClearFilePatterns, ManagerConfigA.ClearFilePatterns)
	// FilePatterns
	if ManagerConfigB.ClearFilePatterns != nil && *ManagerConfigB.ClearFilePatterns {
		ManagerConfigA.FilePatterns = append([]string{}, ManagerConfigB.FilePatterns...)
	} else {
		ManagerConfigA.FilePatterns = lo.Union(ManagerConfigA.FilePatterns, ManagerConfigB.FilePatterns)
	}
	// MatchStrings
	ManagerConfigA.MatchStrings = lo.Union(ManagerConfigA.MatchStrings, ManagerConfigB.MatchStrings)
	// DevcontainerConfig
	if len(ManagerConfigB.DevcontainerConfig) > 0 {
		// Make sure the settings object exists in A
		if ManagerConfigA.DevcontainerConfig == nil {
			ManagerConfigA.DevcontainerConfig = map[string][]*DevcontainerFeatureDependency{}
		}

		// Loop thru the features
		for featureName, featureDependencies := range ManagerConfigB.DevcontainerConfig {
			// Make sure the feature exists in A
			if _, ok := ManagerConfigA.DevcontainerConfig[featureName]; !ok {
				ManagerConfigA.DevcontainerConfig[featureName] = []*DevcontainerFeatureDependency{}
			}
			// Merge the individual feature dependencies
			for _, featureDependency := range featureDependencies {
				// Search for an existing featureDependency in A with the same property
				idx := slices.IndexFunc(ManagerConfigA.DevcontainerConfig[featureName], func(m *DevcontainerFeatureDependency) bool {
					return m.Property == featureDependency.Property
				})
				if idx >= 0 {
					// Found one so merge it
					ManagerConfigA.DevcontainerConfig[featureName][idx].MergeWith(featureDependency)
				} else {
					// Not found, so add it
					newFeature := &DevcontainerFeatureDependency{}
					newFeature.MergeWith(featureDependency)
					ManagerConfigA.DevcontainerConfig[featureName] = append(ManagerConfigA.DevcontainerConfig[featureName], newFeature)
				}
			}
		}
	}
}

func (DependencyConfigA *DependencyConfig) MergeWith(DependencyConfigB *DependencyConfig) {
	// Convert the deprecated MaxUpdateType to UpdateTypes
	// Can be removed once MaxUpdateType is removed
	if DependencyConfigA != nil {
		if len(DependencyConfigA.UpdateTypes) == 0 && DependencyConfigA.MaxUpdateType != "" {
			DependencyConfigA.UpdateTypes = []common.UpdateType{DependencyConfigA.MaxUpdateType}
			DependencyConfigA.MaxUpdateType = ""
		}
	}
	if DependencyConfigB != nil {
		if len(DependencyConfigB.UpdateTypes) == 0 && DependencyConfigB.MaxUpdateType != "" {
			DependencyConfigB.UpdateTypes = []common.UpdateType{DependencyConfigB.MaxUpdateType}
			DependencyConfigB.MaxUpdateType = ""
		}
	}

	if DependencyConfigB == nil {
		return
	}
	// Skip
	DependencyConfigA.Skip = cmp.Or(DependencyConfigB.Skip, DependencyConfigA.Skip)
	// SkipReason
	DependencyConfigA.SkipReason = cmp.Or(DependencyConfigB.SkipReason, DependencyConfigA.SkipReason)
	// UpdateTypes (overwrite)
	if DependencyConfigB.UpdateTypes != nil {
		DependencyConfigA.UpdateTypes = slices.Clone(DependencyConfigB.UpdateTypes)
	}
	// AllowUnstable
	DependencyConfigA.AllowUnstable = cmp.Or(DependencyConfigB.AllowUnstable, DependencyConfigA.AllowUnstable)
	// RegistryUrls (merge)
	DependencyConfigA.RegistryUrls = lo.Union(DependencyConfigA.RegistryUrls, DependencyConfigB.RegistryUrls)
	// Versioning
	DependencyConfigA.Versioning = cmp.Or(DependencyConfigB.Versioning, DependencyConfigA.Versioning)
	// ExtractVersion
	DependencyConfigA.ExtractVersion = cmp.Or(DependencyConfigB.ExtractVersion, DependencyConfigA.ExtractVersion)
	// IgnoreNonMatching
	DependencyConfigA.IgnoreNonMatching = cmp.Or(DependencyConfigB.IgnoreNonMatching, DependencyConfigA.IgnoreNonMatching)
	// DependencyName
	DependencyConfigA.DependencyName = cmp.Or(DependencyConfigB.DependencyName, DependencyConfigA.DependencyName)
	// Datasource
	DependencyConfigA.Datasource = cmp.Or(DependencyConfigB.Datasource, DependencyConfigA.Datasource)
	// PostUpgradeReplacements (merge)
	DependencyConfigA.PostUpgradeReplacements = lo.Union(DependencyConfigA.PostUpgradeReplacements, DependencyConfigB.PostUpgradeReplacements)
	// GroupName
	DependencyConfigA.GroupName = cmp.Or(DependencyConfigB.GroupName, DependencyConfigA.GroupName)
	// Labels (overwrite)
	if DependencyConfigB.Labels != nil {
		DependencyConfigA.Labels = slices.Clone(DependencyConfigB.Labels)
	}
	// Reviewers (overwrite)
	if DependencyConfigB.Reviewers != nil {
		DependencyConfigA.Reviewers = slices.Clone(DependencyConfigB.Reviewers)
	}
	// TitleTemplate
	DependencyConfigA.TitleTemplate = cmp.Or(DependencyConfigB.TitleTemplate, DependencyConfigA.TitleTemplate)
	// BranchNameTemplate
	DependencyConfigA.BranchNameTemplate = cmp.Or(DependencyConfigB.BranchNameTemplate, DependencyConfigA.BranchNameTemplate)
}

func (objA *DevcontainerFeatureDependency) MergeWith(objB *DevcontainerFeatureDependency) {
	if objB == nil {
		return
	}
	objA.Property = cmp.Or(objB.Property, objA.Property)
	objA.Datasource = cmp.Or(objB.Datasource, objA.Datasource)
	objA.DependencyName = cmp.Or(objB.DependencyName, objA.DependencyName)
}
