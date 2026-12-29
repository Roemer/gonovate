package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMergeMatchStringPresets(t *testing.T) {
	assert := assert.New(t)

	configA := &GonovateConfig{
		MatchStringPresets: map[string]*MatchStringPreset{
			"a_key":         {MatchString: "a_value", ParameterDefaults: []string{}},
			"overwrite_key": {MatchString: "overwrite_value_a", ParameterDefaults: []string{"a_pd"}},
		},
	}
	configB := &GonovateConfig{
		MatchStringPresets: map[string]*MatchStringPreset{
			"b_key":         {MatchString: "b_value", ParameterDefaults: []string{}},
			"overwrite_key": {MatchString: "overwrite_value_b", ParameterDefaults: []string{"b_pd"}},
		},
	}
	merged := configA.MergeWithAsCopy(configB)

	assert.Len(merged.MatchStringPresets, 3)
	assert.Contains(merged.MatchStringPresets, "a_key")
	assert.Contains(merged.MatchStringPresets, "b_key")
	assert.Contains(merged.MatchStringPresets, "overwrite_key")
	assert.Equal("a_value", merged.MatchStringPresets["a_key"].MatchString)
	assert.Equal("b_value", merged.MatchStringPresets["b_key"].MatchString)
	assert.Equal("overwrite_value_b", merged.MatchStringPresets["overwrite_key"].MatchString)
	assert.ElementsMatch(merged.MatchStringPresets["overwrite_key"].ParameterDefaults, []string{"b_pd"})
}

func TestMergeVersioningPresets(t *testing.T) {
	assert := assert.New(t)

	configA := &GonovateConfig{
		VersioningPresets: map[string]string{
			"a_key":         "a_value",
			"overwrite_key": "overwrite_value_a",
		},
	}
	configB := &GonovateConfig{
		VersioningPresets: map[string]string{
			"b_key":         "b_value",
			"overwrite_key": "overwrite_value_b",
		},
	}
	merged := configA.MergeWithAsCopy(configB)

	assert.Len(merged.VersioningPresets, 3)
	assert.Contains(merged.VersioningPresets, "a_key")
	assert.Contains(merged.VersioningPresets, "b_key")
	assert.Contains(merged.VersioningPresets, "overwrite_key")
	assert.Equal("a_value", merged.VersioningPresets["a_key"])
	assert.Equal("b_value", merged.VersioningPresets["b_key"])
	assert.Equal("overwrite_value_b", merged.VersioningPresets["overwrite_key"])
}

func TestMergeExtends(t *testing.T) {
	assert := assert.New(t)

	configA := &GonovateConfig{
		Extends: []string{"extend_a", "extend_both"},
	}
	configB := &GonovateConfig{
		Extends: []string{"extend_b", "extend_both"},
	}
	merged := configA.MergeWithAsCopy(configB)

	assert.Len(merged.Extends, 3)
	assert.Equal([]string{"extend_a", "extend_both", "extend_b"}, merged.Extends)
}

func TestMergeIgnorePatterns(t *testing.T) {
	assert := assert.New(t)

	configA := &GonovateConfig{
		IgnorePatterns: []string{"ignore_a", "ignore_both"},
	}
	configB := &GonovateConfig{
		IgnorePatterns: []string{"ignore_b", "ignore_both"},
	}
	merged := configA.MergeWithAsCopy(configB)

	assert.Len(merged.IgnorePatterns, 3)
	assert.Equal([]string{"ignore_a", "ignore_both", "ignore_b"}, merged.IgnorePatterns)
}

func TestClearFilePatterns(t *testing.T) {
	assert := assert.New(t)

	configA := &GonovateConfig{
		Managers: []*Manager{
			{
				Id: "manager",
				ManagerConfig: &ManagerConfig{
					FilePatterns: []string{"pattern_a", "pattern_both"},
				},
			},
		},
	}
	configB := &GonovateConfig{
		Managers: []*Manager{
			{
				Id: "manager",
				ManagerConfig: &ManagerConfig{
					FilePatterns: []string{"pattern_b", "pattern_both"},
				},
			},
		},
	}
	configC := &GonovateConfig{
		Managers: []*Manager{
			{
				Id: "manager",
				ManagerConfig: &ManagerConfig{
					FilePatterns: []string{"pattern_c", "pattern_both"},
				},
			},
		},
	}

	// Check with normal merging
	{
		merged := configA.MergeWithAsCopy(configB)
		settingsToCheck := merged.Managers[0].ManagerConfig.FilePatterns
		assert.Len(settingsToCheck, 3)
		assert.Contains(settingsToCheck, "pattern_a")
		assert.Contains(settingsToCheck, "pattern_b")
		assert.Contains(settingsToCheck, "pattern_both")
	}

	// Check if the outer (A) has the flag set
	{
		configA.Managers[0].ManagerConfig.ClearFilePatterns = new(true)
		merged := configA.MergeWithAsCopy(configB)
		settingsToCheck := merged.Managers[0].ManagerConfig.FilePatterns
		assert.Len(settingsToCheck, 3)
		assert.Contains(settingsToCheck, "pattern_a")
		assert.Contains(settingsToCheck, "pattern_b")
		assert.Contains(settingsToCheck, "pattern_both")
	}

	// Check if the inner (B) has the flag set
	{
		configB.Managers[0].ManagerConfig.ClearFilePatterns = new(true)
		merged := configA.MergeWithAsCopy(configB)
		settingsToCheck := merged.Managers[0].ManagerConfig.FilePatterns
		assert.Len(settingsToCheck, 2)
		assert.Contains(settingsToCheck, "pattern_b")
		assert.Contains(settingsToCheck, "pattern_both")
	}

	// Check if the inner (B) has the flag set but an even more inner (C) has the flag not set
	{
		configB.Managers[0].ManagerConfig.ClearFilePatterns = new(true)
		merged := configA.MergeWithAsCopy(configB)
		merged = merged.MergeWithAsCopy(configC)
		settingsToCheck := merged.Managers[0].ManagerConfig.FilePatterns
		assert.Len(settingsToCheck, 3)
		assert.Contains(settingsToCheck, "pattern_b")
		assert.Contains(settingsToCheck, "pattern_c")
		assert.Contains(settingsToCheck, "pattern_both")
	}
}

func TestMergePlatformConfig(t *testing.T) {
	assert := assert.New(t)

	configA := &GonovateConfig{
		Platform: &PlatformConfig{
			Token: "token_a",
		},
	}
	configB := &GonovateConfig{
		Platform: &PlatformConfig{
			Token: "token_b",
		},
	}
	merged := configA.MergeWithAsCopy(configB)

	assert.Equal("token_b", merged.Platform.Token)
}

func TestMergeDevcontainerConfig(t *testing.T) {
	assert := assert.New(t)

	configA := &GonovateConfig{
		Managers: []*Manager{
			{
				Id: "manager",
				ManagerConfig: &ManagerConfig{
					DevcontainerConfig: map[string][]*DevcontainerFeatureDependency{
						"feature1": {
							&DevcontainerFeatureDependency{
								Property:       "prop1-1",
								Datasource:     DATASOURCE_TYPE_DOCKER,
								DependencyName: "dep1-1",
							},
						},
						"feature2": {
							{
								Property:       "prop2-1",
								Datasource:     DATASOURCE_TYPE_DOCKER,
								DependencyName: "dep2-1",
							},
						},
					},
				},
			},
		},
	}
	configB := &GonovateConfig{
		Managers: []*Manager{
			{
				Id: "manager",
				ManagerConfig: &ManagerConfig{
					DevcontainerConfig: map[string][]*DevcontainerFeatureDependency{
						"feature2": {
							&DevcontainerFeatureDependency{
								Property:       "prop2-2",
								Datasource:     DATASOURCE_TYPE_DOCKER,
								DependencyName: "dep2-2",
							},
							&DevcontainerFeatureDependency{
								Property:       "prop2-1",
								Datasource:     DATASOURCE_TYPE_MAVEN,
								DependencyName: "dep2-1-new",
							},
						},
						"feature3": {
							{
								Property:       "prop3-1",
								Datasource:     DATASOURCE_TYPE_DOCKER,
								DependencyName: "dep3-1",
							},
						},
					},
				},
			},
		},
	}

	merged := configA.MergeWithAsCopy(configB)

	settingsToCheck := merged.Managers[0].ManagerConfig.DevcontainerConfig
	assert.Len(settingsToCheck, 3)
	assert.Contains(settingsToCheck, "feature1")
	assert.Contains(settingsToCheck, "feature2")
	assert.Contains(settingsToCheck, "feature3")

	{
		feat1 := settingsToCheck["feature1"]
		assert.Len(feat1, 1)
		assert.Equal(feat1[0].Property, "prop1-1")
		assert.Equal(feat1[0].Datasource, DATASOURCE_TYPE_DOCKER)
		assert.Equal(feat1[0].DependencyName, "dep1-1")
	}

	{
		feat2 := settingsToCheck["feature2"]
		assert.Len(feat2, 2)
		assert.Equal(feat2[0].Property, "prop2-1")
		assert.Equal(feat2[0].Datasource, DATASOURCE_TYPE_MAVEN)
		assert.Equal(feat2[0].DependencyName, "dep2-1-new")
		assert.Equal(feat2[1].Property, "prop2-2")
		assert.Equal(feat2[1].Datasource, DATASOURCE_TYPE_DOCKER)
		assert.Equal(feat2[1].DependencyName, "dep2-2")
	}

	{
		feat3 := settingsToCheck["feature3"]
		assert.Len(feat3, 1)
		assert.Equal(feat3[0].Property, "prop3-1")
		assert.Equal(feat3[0].Datasource, DATASOURCE_TYPE_DOCKER)
		assert.Equal(feat3[0].DependencyName, "dep3-1")
	}
}

// Returns a config where every field that can be merged is set, using the suffix to make the values unique.
func newFullDependencyConfig(suffix string, flag bool) *DependencyConfig {
	return &DependencyConfig{
		Skip:                    &flag,
		SkipReason:              "reason_" + suffix,
		UpdateTypes:             []UpdateType{UpdateType("type_" + suffix)},
		AllowUnstable:           &flag,
		RegistryUrls:            []string{"url_" + suffix},
		Versioning:              "versioning_" + suffix,
		ExtractVersion:          "extract_" + suffix,
		IgnoreNonMatching:       &flag,
		DependencyName:          "name_" + suffix,
		Datasource:              DatasourceType("datasource_" + suffix),
		PostUpgradeReplacements: []string{"replacement_" + suffix},
		GroupName:               "group_" + suffix,
		Labels:                  []string{"label_" + suffix},
		Reviewers:               []string{"reviewer_" + suffix},
		TitleTemplate:           "title_" + suffix,
		BranchNameTemplate:      "branch_" + suffix,
	}
}

func TestMergeDependencyConfig(t *testing.T) {
	assert := assert.New(t)

	// Values from B win (including an explicit false), registry urls and replacements are merged
	merged := newFullDependencyConfig("a", true)
	merged.MergeWith(newFullDependencyConfig("b", false))
	expected := newFullDependencyConfig("b", false)
	expected.RegistryUrls = []string{"url_a", "url_b"}
	expected.PostUpgradeReplacements = []string{"replacement_a", "replacement_b"}
	assert.Equal(expected, merged)

	// Unset values in B keep the values from A
	merged = newFullDependencyConfig("a", true)
	merged.MergeWith(&DependencyConfig{})
	assert.Equal(newFullDependencyConfig("a", true), merged)

	// Explicit empty lists in B clear the values from A
	merged = newFullDependencyConfig("a", true)
	merged.MergeWith(&DependencyConfig{UpdateTypes: []UpdateType{}, Labels: []string{}, Reviewers: []string{}})
	assert.Empty(merged.UpdateTypes)
	assert.Empty(merged.Labels)
	assert.Empty(merged.Reviewers)
}

func TestMergePlatformConfigAllFields(t *testing.T) {
	assert := assert.New(t)

	newConfig := func(suffix string, flag bool) *PlatformConfig {
		return &PlatformConfig{
			Type:                PlatformType("type_" + suffix),
			Token:               "token_" + suffix,
			GitAuthor:           "author_" + suffix,
			Endpoint:            "endpoint_" + suffix,
			Inplace:             &flag,
			Projects:            []string{"project_" + suffix},
			BaseBranch:          "base_" + suffix,
			BranchPrefix:        "prefix_" + suffix,
			CommitMessagePrefix: "commit_" + suffix,
		}
	}

	// Values from B win (including an explicit false), projects are merged
	merged := newConfig("a", true)
	merged.MergeWith(newConfig("b", false))
	expected := newConfig("b", false)
	expected.Projects = []string{"project_a", "project_b"}
	assert.Equal(expected, merged)

	// Unset values in B keep the values from A
	merged = newConfig("a", true)
	merged.MergeWith(&PlatformConfig{})
	assert.Equal(newConfig("a", true), merged)
}

func TestMergeManagerType(t *testing.T) {
	assert := assert.New(t)

	configA := &GonovateConfig{Managers: []*Manager{{Id: "manager", Type: MANAGER_TYPE_DOCKERFILE}}}

	// Overriding a manager by id only keeps the type
	merged := configA.MergeWithAsCopy(&GonovateConfig{Managers: []*Manager{{Id: "manager"}}})
	assert.Len(merged.Managers, 1)
	assert.Equal(MANAGER_TYPE_DOCKERFILE, merged.Managers[0].Type)

	// An explicit type still wins
	merged = configA.MergeWithAsCopy(&GonovateConfig{Managers: []*Manager{{Id: "manager", Type: MANAGER_TYPE_REGEX}}})
	assert.Len(merged.Managers, 1)
	assert.Equal(MANAGER_TYPE_REGEX, merged.Managers[0].Type)
}

func TestMergeMaxUpdateType(t *testing.T) {
	assert := assert.New(t)

	// The deprecated value is converted and the merged config is not modified
	source := &DependencyConfig{MaxUpdateType: UPDATE_TYPE_MINOR}
	merged := &DependencyConfig{UpdateTypes: []UpdateType{UPDATE_TYPE_MAJOR}}
	merged.MergeWith(source)
	assert.Equal([]UpdateType{UPDATE_TYPE_MINOR}, merged.UpdateTypes)
	assert.Empty(merged.MaxUpdateType)
	assert.Equal(&DependencyConfig{MaxUpdateType: UPDATE_TYPE_MINOR}, source)

	// The new value wins over the deprecated one
	merged = &DependencyConfig{}
	merged.MergeWith(&DependencyConfig{MaxUpdateType: UPDATE_TYPE_MINOR, UpdateTypes: []UpdateType{UPDATE_TYPE_PATCH}})
	assert.Equal([]UpdateType{UPDATE_TYPE_PATCH}, merged.UpdateTypes)
}
