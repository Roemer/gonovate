// Package engine loads configurations and applies them to managers, datasources, platforms and dependencies.
package engine

import (
	"cmp"
	"log/slog"
	"regexp"
	"slices"
	"strings"

	"github.com/roemer/gonovate/pkg/cache"
	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/roemer/gonovate/pkg/datasources"
	"github.com/roemer/gonovate/pkg/managers"
	"github.com/roemer/gonovate/pkg/presets"
	"github.com/samber/lo"
)

// Creates a manager out of the config with the given id and manager type.
func GetManager(cfg *config.GonovateConfig, managerId string, managerType config.ManagerType, logger *slog.Logger) (common.IManager, error) {
	mergedManagerConfig := cfg.GetMergedManagerConfig(managerId, managerType)

	managerSettings := &common.ManagerSettings{
		Logger:       logger,
		Disabled:     mergedManagerConfig.Disabled,
		FilePatterns: mergedManagerConfig.FilePatterns,
		RegexManagerSettings: &common.RegexManagerSettings{
			MatchStringPresets: cfg.MatchStringPresets,
			MatchStrings:       mergedManagerConfig.MatchStrings,
		},
		DevcontainerManagerSettings: &common.DevcontainerManagerSettings{
			FeatureDependencies: mergedManagerConfig.DevcontainerConfig,
		},
	}

	return managers.GetManager(managerId, managerType, managerSettings)
}

// Creates a datasource out of the config of the given datasource type.
func GetDatasource(cfg *config.GonovateConfig, datasourceType config.DatasourceType, logger *slog.Logger, cache cache.Cache[[]*common.ReleaseInfo]) (common.IDatasource, error) {
	datasourceSettings := &common.DatasourceSettings{
		Logger:    logger,
		HostRules: cfg.HostRules,
		Cache:     cache,
	}
	return datasources.GetDatasource(datasourceType, datasourceSettings)
}

// Creates the platform settings out of the config.
func GetPlatformSettings(cfg *config.GonovateConfig, logger *slog.Logger) *common.PlatformSettings {
	return &common.PlatformSettings{
		Logger:     logger,
		Platform:   cfg.Platform.Type,
		Token:      cfg.Platform.Token,
		Endpoint:   cfg.Platform.Endpoint,
		GitAuthor:  cfg.Platform.GitAuthor,
		BaseBranch: cfg.Platform.BaseBranch,
	}
}

// Applies rules and presets to the dependency
func ApplyToDependency(cfg *config.GonovateConfig, dependency *common.Dependency) error {
	// Apply the rules to the dependency
	applyRulesToDependency(cfg, dependency)

	// Resolve the versioning
	resolvedVersioning, err := presets.ResolveVersioning(dependency.Versioning, cfg.VersioningPresets)
	if err != nil {
		return err
	}
	dependency.Versioning = resolvedVersioning

	return nil
}

func applyRulesToDependency(cfg *config.GonovateConfig, dependency *common.Dependency) {
	// Get the config of the manager for this dependency
	var managerConfig *config.Manager
	if dependency.ManagerInfo != nil && dependency.ManagerInfo.ManagerId != "" {
		managerConfig = cfg.GetManagerConfigById(dependency.ManagerInfo.ManagerId)
	}

	// Prepare the merged settings
	mergedDependencyConfig := &config.DependencyConfig{}

	// Search for matching rules and merge them
	for _, rule := range cfg.Rules {
		if rule.Matches != nil {
			// Manager related matches
			if managerConfig != nil {
				// ManagerIds
				if len(rule.Matches.Managers) > 0 && slices.IndexFunc(rule.Matches.Managers, func(matchId string) bool {
					return matchStringMatches(managerConfig.Id, matchId)
				}) < 0 {
					continue
				}
				// ManagerTypes
				if len(rule.Matches.ManagerTypes) > 0 && !slices.Contains(rule.Matches.ManagerTypes, managerConfig.Type) {
					continue
				}
			}
			// Files
			ok, _ := common.FilePathMatchesPattern(dependency.FilePath, rule.Matches.Files...)
			if len(rule.Matches.Files) > 0 && !ok {
				continue
			}
			// DependencyNames
			if len(rule.Matches.DependencyNames) > 0 && slices.IndexFunc(rule.Matches.DependencyNames, func(matchName string) bool {
				return matchStringMatches(dependency.Name, matchName)
			}) < 0 {
				continue
			}
			// Datasources
			datasource := cmp.Or(dependency.Datasource, mergedDependencyConfig.Datasource)
			if len(rule.Matches.Datasources) > 0 && slices.IndexFunc(rule.Matches.Datasources, func(ds config.DatasourceType) bool { return ds == datasource }) < 0 {
				continue
			}
		}
		mergedDependencyConfig.MergeWith(rule.DependencyConfig)
	}

	// Apply the rule settings where the dependency has no value yet (the plain dependency settings have priority)
	dependency.Name = cmp.Or(dependency.Name, mergedDependencyConfig.DependencyName)
	dependency.Datasource = cmp.Or(dependency.Datasource, mergedDependencyConfig.Datasource)
	dependency.Skip = cmp.Or(dependency.Skip, mergedDependencyConfig.Skip)
	dependency.SkipReason = cmp.Or(dependency.SkipReason, mergedDependencyConfig.SkipReason)
	if len(dependency.UpdateTypes) == 0 {
		dependency.UpdateTypes = slices.Clone(mergedDependencyConfig.UpdateTypes)
	}
	dependency.AllowUnstable = cmp.Or(dependency.AllowUnstable, mergedDependencyConfig.AllowUnstable)
	dependency.RegistryUrls = lo.Union(dependency.RegistryUrls, mergedDependencyConfig.RegistryUrls)
	dependency.Versioning = cmp.Or(dependency.Versioning, mergedDependencyConfig.Versioning)
	dependency.ExtractVersion = cmp.Or(dependency.ExtractVersion, mergedDependencyConfig.ExtractVersion)
	dependency.IgnoreNonMatching = cmp.Or(dependency.IgnoreNonMatching, mergedDependencyConfig.IgnoreNonMatching)
	dependency.PostUpgradeReplacements = lo.Union(dependency.PostUpgradeReplacements, mergedDependencyConfig.PostUpgradeReplacements)
	dependency.GroupName = cmp.Or(dependency.GroupName, mergedDependencyConfig.GroupName)
	if len(dependency.Labels) == 0 {
		dependency.Labels = slices.Clone(mergedDependencyConfig.Labels)
	}
	if len(dependency.Reviewers) == 0 {
		dependency.Reviewers = slices.Clone(mergedDependencyConfig.Reviewers)
	}
	dependency.TitleTemplate = cmp.Or(dependency.TitleTemplate, mergedDependencyConfig.TitleTemplate)
	dependency.BranchNameTemplate = cmp.Or(dependency.BranchNameTemplate, mergedDependencyConfig.BranchNameTemplate)
}

func matchStringMatches(input string, matchString string) bool {
	if strings.HasPrefix(matchString, "re:") {
		re := regexp.MustCompile(matchString[3:])
		return re.MatchString(input)
	}
	return input == matchString
}
