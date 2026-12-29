package engine

import (
	"log/slog"
	"testing"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/stretchr/testify/assert"
)

func TestApplyToDependency(t *testing.T) {
	assert := assert.New(t)

	cfg := &config.GonovateConfig{
		Managers: []*config.Manager{
			{
				Id: "manager",
				ManagerConfig: &config.ManagerConfig{
					FilePatterns: []string{"file.txt"},
				},
			},
		},
		Rules: []*config.Rule{
			{
				Matches: &config.RuleMatch{DependencyNames: []string{"dependency"}},
				DependencyConfig: &config.DependencyConfig{
					Datasource: config.DATASOURCE_TYPE_GOMOD,
				},
			},
			{
				Matches: &config.RuleMatch{Datasources: []config.DatasourceType{config.DATASOURCE_TYPE_GOMOD}},
				DependencyConfig: &config.DependencyConfig{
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

	err := ApplyToDependency(cfg, dependency)
	assert.NoError(err)
	assert.Equal(config.DATASOURCE_TYPE_GOMOD, dependency.Datasource)
	assert.Equal("gomod", dependency.GroupName)
}

// In this thest, the datasource of a rule should not override an already set datasource of the dependency
func TestApplyToDependencyWithExistingDatasource(t *testing.T) {
	assert := assert.New(t)

	cfg := &config.GonovateConfig{
		Managers: []*config.Manager{
			{
				Id: "manager",
				ManagerConfig: &config.ManagerConfig{
					FilePatterns: []string{"file.txt"},
				},
			},
		},
		Rules: []*config.Rule{
			{
				Matches: &config.RuleMatch{DependencyNames: []string{"dependency"}},
				DependencyConfig: &config.DependencyConfig{
					Datasource: config.DATASOURCE_TYPE_GOMOD,
				},
			},
			{
				Matches: &config.RuleMatch{Datasources: []config.DatasourceType{config.DATASOURCE_TYPE_GOMOD}},
				DependencyConfig: &config.DependencyConfig{
					GroupName: "gomod",
				},
			},
		},
	}

	dependency := &common.Dependency{
		Name:       "dependency",
		Version:    "1.0.0",
		FilePath:   "file.txt",
		Datasource: config.DATASOURCE_TYPE_ARTIFACTORY,
	}

	err := ApplyToDependency(cfg, dependency)
	assert.NoError(err)
	assert.Equal(config.DATASOURCE_TYPE_ARTIFACTORY, dependency.Datasource)
	assert.Equal("", dependency.GroupName)
}

// Values already set on the dependency have priority, unset values are filled from the rules.
func TestApplyToDependencyPriority(t *testing.T) {
	assert := assert.New(t)

	cfg := &config.GonovateConfig{Rules: []*config.Rule{{DependencyConfig: newFullDependencyConfig("rule", true)}}}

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
	assert.NoError(ApplyToDependency(cfg, dependency))
	assert.Equal(newDependency("rule", true), dependency)

	// The dependency values win (including an explicit false), registry urls and replacements are merged
	dependency = newDependency("dep", false)
	assert.NoError(ApplyToDependency(cfg, dependency))
	expected := newDependency("dep", false)
	expected.RegistryUrls = []string{"url_dep", "url_rule"}
	expected.PostUpgradeReplacements = []string{"replacement_dep", "replacement_rule"}
	assert.Equal(expected, dependency)
}

// Returns a config where every field that can be merged is set, using the suffix to make the values unique.
func newFullDependencyConfig(suffix string, flag bool) *config.DependencyConfig {
	return &config.DependencyConfig{
		Skip:                    &flag,
		SkipReason:              "reason_" + suffix,
		UpdateTypes:             []config.UpdateType{config.UpdateType("type_" + suffix)},
		AllowUnstable:           &flag,
		RegistryUrls:            []string{"url_" + suffix},
		Versioning:              "versioning_" + suffix,
		ExtractVersion:          "extract_" + suffix,
		IgnoreNonMatching:       &flag,
		DependencyName:          "name_" + suffix,
		Datasource:              config.DatasourceType("datasource_" + suffix),
		PostUpgradeReplacements: []string{"replacement_" + suffix},
		GroupName:               "group_" + suffix,
		Labels:                  []string{"label_" + suffix},
		Reviewers:               []string{"reviewer_" + suffix},
		TitleTemplate:           "title_" + suffix,
		BranchNameTemplate:      "branch_" + suffix,
	}
}

// The settings from the config must reach the created manager.
func TestGetManagerSettings(t *testing.T) {
	cfg := &config.GonovateConfig{
		MatchStringPresets: map[string]*config.MatchStringPreset{"key": {MatchString: "value"}},
		Rules: []*config.Rule{{
			Matches: &config.RuleMatch{Managers: []string{"id"}},
			ManagerConfig: &config.ManagerConfig{
				FilePatterns: []string{"pattern"},
				DevcontainerConfig: map[string][]*config.DevcontainerFeatureDependency{
					"feature": {{Property: "version", Datasource: config.DATASOURCE_TYPE_DOCKER, DependencyName: "dep"}},
				},
			},
		}},
	}
	manager, err := GetManager(cfg, "id", config.MANAGER_TYPE_DEVCONTAINER, slog.Default())
	if !assert.NoError(t, err) {
		return
	}
	settings := manager.Settings()
	assert.Equal(t, []string{"pattern"}, settings.FilePatterns)
	assert.Equal(t, cfg.MatchStringPresets, settings.RegexManagerSettings.MatchStringPresets)
	assert.Equal(t, cfg.Rules[0].ManagerConfig.DevcontainerConfig, settings.DevcontainerManagerSettings.FeatureDependencies)
}

func TestApplyToDependencyMatching(t *testing.T) {
	tests := map[string]struct {
		matches            *config.RuleMatch
		applies            bool
		appliesWithoutInfo bool // If the dependency is not from a manager, manager matches are ignored
	}{
		"same manager":     {&config.RuleMatch{Managers: []string{"docker-main"}}, true, true},
		"regex manager":    {&config.RuleMatch{Managers: []string{"re:^docker-"}}, true, true},
		"other manager":    {&config.RuleMatch{Managers: []string{"other"}}, false, true},
		"same type":        {&config.RuleMatch{ManagerTypes: []config.ManagerType{config.MANAGER_TYPE_DOCKERFILE}}, true, true},
		"other type":       {&config.RuleMatch{ManagerTypes: []config.ManagerType{config.MANAGER_TYPE_HELM}}, false, true},
		"same name":        {&config.RuleMatch{DependencyNames: []string{"other", "library/nginx"}}, true, true},
		"regex name":       {&config.RuleMatch{DependencyNames: []string{"re:^library/"}}, true, true},
		"other name":       {&config.RuleMatch{DependencyNames: []string{"nginx"}}, false, false},
		"other regex name": {&config.RuleMatch{DependencyNames: []string{"re:^nginx"}}, false, false},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			cfg := &config.GonovateConfig{
				Managers: []*config.Manager{{Id: "docker-main", Type: config.MANAGER_TYPE_DOCKERFILE}},
				Rules:    []*config.Rule{{Matches: test.matches, DependencyConfig: &config.DependencyConfig{GroupName: "group"}}},
			}
			dependency := &common.Dependency{Name: "library/nginx", ManagerInfo: &common.ManagerInfo{ManagerId: "docker-main"}}
			assert.NoError(t, ApplyToDependency(cfg, dependency))
			assert.Equal(t, test.applies, dependency.GroupName == "group")

			dependency = &common.Dependency{Name: "library/nginx"}
			assert.NoError(t, ApplyToDependency(cfg, dependency))
			assert.Equal(t, test.appliesWithoutInfo, dependency.GroupName == "group")
		})
	}
}
