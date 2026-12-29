package config

import (
	"slices"

	"github.com/roemer/goext"
	"github.com/samber/lo"
)

// This method processes the gonovate config object. This should be called on any config object just after loading.
func (c *GonovateConfig) PostLoadProcess() {
	// Convert managerConfigs/dependencyConfigs to rules and add them to keep the priority order
	for _, managerConfig := range c.Managers {
		if managerConfig.ManagerConfig != nil || managerConfig.DependencyConfig != nil {
			newRule := &Rule{
				Matches: &RuleMatch{
					Managers: []string{managerConfig.Id},
				},
			}
			if managerConfig.ManagerConfig != nil {
				newRule.ManagerConfig = &ManagerConfig{}
				newRule.ManagerConfig.MergeWith(managerConfig.ManagerConfig)
				managerConfig.ManagerConfig = nil
			}
			if managerConfig.DependencyConfig != nil {
				newRule.DependencyConfig = &DependencyConfig{}
				newRule.DependencyConfig.MergeWith(managerConfig.DependencyConfig)
				managerConfig.DependencyConfig = nil
			}
			c.Rules = goext.SlicePrepend(c.Rules, newRule)
		}
	}
}

func (config *GonovateConfig) GetMergedManagerConfig(managerId string, managerType ManagerType) *ManagerConfig {
	mergedManagerConfig := &ManagerConfig{}
	for _, rule := range config.Rules {
		if rule.Matches != nil {
			// ManagerId
			if len(rule.Matches.Managers) > 0 && !slices.Contains(rule.Matches.Managers, managerId) {
				continue
			}
			// ManagerTypes
			if len(rule.Matches.ManagerTypes) > 0 && !slices.Contains(rule.Matches.ManagerTypes, managerType) {
				continue
			}
		}
		mergedManagerConfig.MergeWith(rule.ManagerConfig)
	}
	return mergedManagerConfig
}

func (config *GonovateConfig) GetManagerConfigById(managerId string) *Manager {
	manager, _ := lo.Find(config.Managers, func(manager *Manager) bool { return manager.Id == managerId })
	return manager
}
