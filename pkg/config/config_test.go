package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPostLoadProcess(t *testing.T) {
	assert := assert.New(t)

	gonovateConfig := &GonovateConfig{
		Managers: []*Manager{
			{
				Id:   "Manager A",
				Type: MANAGER_TYPE_REGEX,
				ManagerConfig: &ManagerConfig{
					FilePatterns: []string{"pattern"},
				},
				DependencyConfig: &DependencyConfig{
					DependencyName: "depName",
					Versioning:     "1.0.0",
				},
			},
		},
	}

	// Test without pre-process
	assert.NotNil(gonovateConfig.Managers[0].ManagerConfig)
	assert.NotNil(gonovateConfig.Managers[0].DependencyConfig)
	assert.Len(gonovateConfig.Rules, 0)

	// Pre-process
	gonovateConfig.PostLoadProcess()

	// Test after pre-process
	assert.Nil(gonovateConfig.Managers[0].ManagerConfig)
	assert.Nil(gonovateConfig.Managers[0].DependencyConfig)
	assert.Len(gonovateConfig.Rules, 1)

	// Check rule
	checkRule := gonovateConfig.Rules[0]
	assert.ElementsMatch(checkRule.Matches.Managers, []string{"Manager A"})
	assert.NotNil(checkRule.ManagerConfig)
	assert.ElementsMatch(checkRule.ManagerConfig.FilePatterns, []string{"pattern"})
	assert.NotNil(checkRule.DependencyConfig)
	assert.Equal(checkRule.DependencyConfig.DependencyName, "depName")
	assert.Equal(checkRule.DependencyConfig.Versioning, "1.0.0")
}
