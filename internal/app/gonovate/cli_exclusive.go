package gonovate

import (
	"fmt"
	"strings"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
)

// Parses the value of the exclusive flag into rules: One that disables everything and one that enables the desired managers or dependencies.
// Returns no rules if the value does not contain any valid criteria.
func parseExclusiveFlag(exclusive string) ([]*config.Rule, error) {
	matches := &config.RuleMatch{}
	hasManagerExclusive := false
	hasDependencyExclusive := false
	// Check the given values and assign them to the appropriate match
	for pair := range strings.SplitSeq(exclusive, "|") {
		key, value, _ := strings.Cut(pair, "=")
		value = strings.TrimSpace(value)
		if value == "" {
			// Skip empty values
			continue
		}
		switch strings.ToLower(key) {
		case "dependency":
			hasDependencyExclusive = true
			matches.DependencyNames = []string{value}
		case "datasource":
			hasDependencyExclusive = true
			matches.Datasources = []config.DatasourceType{config.DatasourceType(value)}
		case "file":
			hasDependencyExclusive = true
			matches.Files = []string{value}
		case "manager":
			hasManagerExclusive = true
			matches.Managers = []string{value}
		case "managertype":
			hasManagerExclusive = true
			matches.ManagerTypes = []config.ManagerType{config.ManagerType(value)}
		}
	}
	if err := matches.Validate(); err != nil {
		return nil, fmt.Errorf("invalid exclusive flag: %w", err)
	}
	if !hasManagerExclusive && !hasDependencyExclusive {
		return nil, nil
	}

	// Rule that disables all managers and/or skips all dependencies
	exclusiveRule := &config.Rule{
		ManagerConfig:    &config.ManagerConfig{},
		DependencyConfig: &config.DependencyConfig{},
	}
	if hasManagerExclusive {
		exclusiveRule.ManagerConfig.Disabled = common.TruePtr
	}
	if hasDependencyExclusive {
		exclusiveRule.DependencyConfig.Skip = common.TruePtr
		exclusiveRule.DependencyConfig.SkipReason = "Exclusive"
	}
	// Rule that enables the desired manager or dependency
	inclusiveRule := &config.Rule{
		Matches:          matches,
		ManagerConfig:    &config.ManagerConfig{Disabled: common.FalsePtr},
		DependencyConfig: &config.DependencyConfig{Skip: common.FalsePtr},
	}
	return []*config.Rule{exclusiveRule, inclusiveRule}, nil
}
