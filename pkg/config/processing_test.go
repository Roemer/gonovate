package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetMergedManagerConfigMatching(t *testing.T) {
	tests := map[string]struct {
		matches *RuleMatch
		applies bool
	}{
		"no matches":             {nil, true},
		"empty matches":          {&RuleMatch{}, true},
		"same id":                {&RuleMatch{Managers: []string{"other", "docker-main"}}, true},
		"other id":               {&RuleMatch{Managers: []string{"other"}}, false},
		"id is not a prefix":     {&RuleMatch{Managers: []string{"docker"}}, false},
		"regex id":               {&RuleMatch{Managers: []string{"re:^docker-"}}, true},
		"other regex id":         {&RuleMatch{Managers: []string{"re:^helm-"}}, false},
		"same type":              {&RuleMatch{ManagerTypes: []ManagerType{MANAGER_TYPE_DOCKERFILE}}, true},
		"other type":             {&RuleMatch{ManagerTypes: []ManagerType{MANAGER_TYPE_HELM}}, false},
		"same id but other type": {&RuleMatch{Managers: []string{"docker-main"}, ManagerTypes: []ManagerType{MANAGER_TYPE_HELM}}, false},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			cfg := &GonovateConfig{Rules: []*Rule{{
				Matches:       test.matches,
				ManagerConfig: &ManagerConfig{Disabled: new(true)},
			}}}
			merged := cfg.GetMergedManagerConfig("docker-main", MANAGER_TYPE_DOCKERFILE)
			assert.Equal(t, test.applies, merged.Disabled != nil)
		})
	}
}
