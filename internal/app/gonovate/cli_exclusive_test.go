package gonovate

import (
	"testing"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseExclusiveFlag(t *testing.T) {
	for value, tt := range map[string]struct {
		matches          config.RuleMatch
		disablesManagers bool
		skipsOthers      bool
	}{
		"dependency=foo":       {config.RuleMatch{DependencyNames: []string{"foo"}}, false, true},
		"datasource=npm":       {config.RuleMatch{Datasources: []config.DatasourceType{config.DATASOURCE_TYPE_NPM}}, false, true},
		"file=a/**":            {config.RuleMatch{Files: []string{"a/**"}}, false, true},
		"manager=m":            {config.RuleMatch{Managers: []string{"m"}}, true, false},
		"managerType=regex":    {config.RuleMatch{ManagerTypes: []config.ManagerType{config.MANAGER_TYPE_REGEX}}, true, false},
		"MANAGER= m |file=a=b": {config.RuleMatch{Managers: []string{"m"}, Files: []string{"a=b"}}, true, true},
		"wrong=x|manager=m":    {config.RuleMatch{Managers: []string{"m"}}, true, false},
	} {
		t.Run(value, func(t *testing.T) {
			rules, err := parseExclusiveFlag(value)
			require.NoError(t, err)
			require.Len(t, rules, 2)

			assert.Nil(t, rules[0].Matches)
			assert.Equal(t, tt.disablesManagers, rules[0].ManagerConfig.Disabled != nil)
			assert.Equal(t, tt.skipsOthers, rules[0].DependencyConfig.Skip != nil)

			assert.Equal(t, &tt.matches, rules[1].Matches)
			assert.Equal(t, common.FalsePtr, rules[1].ManagerConfig.Disabled)
			assert.Equal(t, common.FalsePtr, rules[1].DependencyConfig.Skip)
		})
	}

	for _, value := range []string{"", "foo", "manager", "manager= ", "wrong=x"} {
		t.Run("incompatible "+value, func(t *testing.T) {
			rules, err := parseExclusiveFlag(value)
			assert.NoError(t, err)
			assert.Empty(t, rules)
		})
	}
}
