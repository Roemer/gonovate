package config

import (
	"testing"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/stretchr/testify/assert"
)

func TestApplyToDependency(t *testing.T) {
	assert := assert.New(t)

	cfg := &GonovateConfig{
		Managers: []*Manager{
			{
				Id: "manager",
				ManagerConfig: &ManagerConfig{
					FilePatterns: []string{"file.txt"},
				},
			},
		},
		Rules: []*Rule{
			{
				Matches: &RuleMatch{DependencyNames: []string{"dependency"}},
				DependencyConfig: &DependencyConfig{
					Datasource: common.DATASOURCE_TYPE_GOMOD,
				},
			},
			{
				Matches: &RuleMatch{Datasources: []common.DatasourceType{common.DATASOURCE_TYPE_GOMOD}},
				DependencyConfig: &DependencyConfig{
					GroupName: "gomod",
				},
			},
		},
	}

	dependency := &common.Dependency{
		Name:     "dependency",
		Version:  "1.0.0",
		FilePath: "file.txt",
	}

	err := cfg.ApplyToDependency(dependency)
	assert.NoError(err)
	assert.Equal(common.DATASOURCE_TYPE_GOMOD, dependency.Datasource)
	assert.Equal("gomod", dependency.GroupName)
}

// In this thest, the datasource of a rule should not override an already set datasource of the dependency
func TestApplyToDependencyWithExistingDatasource(t *testing.T) {
	assert := assert.New(t)

	cfg := &GonovateConfig{
		Managers: []*Manager{
			{
				Id: "manager",
				ManagerConfig: &ManagerConfig{
					FilePatterns: []string{"file.txt"},
				},
			},
		},
		Rules: []*Rule{
			{
				Matches: &RuleMatch{DependencyNames: []string{"dependency"}},
				DependencyConfig: &DependencyConfig{
					Datasource: common.DATASOURCE_TYPE_GOMOD,
				},
			},
			{
				Matches: &RuleMatch{Datasources: []common.DatasourceType{common.DATASOURCE_TYPE_GOMOD}},
				DependencyConfig: &DependencyConfig{
					GroupName: "gomod",
				},
			},
		},
	}

	dependency := &common.Dependency{
		Name:       "dependency",
		Version:    "1.0.0",
		FilePath:   "file.txt",
		Datasource: common.DATASOURCE_TYPE_ARTIFACTORY,
	}

	err := cfg.ApplyToDependency(dependency)
	assert.NoError(err)
	assert.Equal(common.DATASOURCE_TYPE_ARTIFACTORY, dependency.Datasource)
	assert.Equal("", dependency.GroupName)
}

// Values already set on the dependency have priority, unset values are filled from the rules.
func TestApplyToDependencyPriority(t *testing.T) {
	assert := assert.New(t)

	cfg := &GonovateConfig{Rules: []*Rule{{DependencyConfig: newFullDependencyConfig("rule", true)}}}

	newDependency := func(suffix string, flag bool) *common.Dependency {
		c := newFullDependencyConfig(suffix, flag)
		return &common.Dependency{
			Name:                    c.DependencyName,
			Datasource:              c.Datasource,
			Skip:                    c.Skip,
			SkipReason:              c.SkipReason,
			UpdateTypes:             c.UpdateTypes,
			AllowUnstable:           c.AllowUnstable,
			RegistryUrls:            c.RegistryUrls,
			Versioning:              c.Versioning,
			ExtractVersion:          c.ExtractVersion,
			IgnoreNonMatching:       c.IgnoreNonMatching,
			PostUpgradeReplacements: c.PostUpgradeReplacements,
			GroupName:               c.GroupName,
			Labels:                  c.Labels,
			Reviewers:               c.Reviewers,
			TitleTemplate:           c.TitleTemplate,
			BranchNameTemplate:      c.BranchNameTemplate,
		}
	}

	// Everything is filled from the rule
	dependency := &common.Dependency{}
	assert.NoError(cfg.ApplyToDependency(dependency))
	assert.Equal(newDependency("rule", true), dependency)

	// The dependency values win (including an explicit false), registry urls and replacements are merged
	dependency = newDependency("dep", false)
	assert.NoError(cfg.ApplyToDependency(dependency))
	expected := newDependency("dep", false)
	expected.RegistryUrls = []string{"url_dep", "url_rule"}
	expected.PostUpgradeReplacements = []string{"replacement_dep", "replacement_rule"}
	assert.Equal(expected, dependency)
}
