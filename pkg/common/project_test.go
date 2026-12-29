package common

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestProjectSplitPath(t *testing.T) {
	for path, expected := range map[string][]string{
		"owner/repository":  {"owner", "repository"},
		"group/sub/project": {"group", "sub/project"},
		"invalid":           {"invalid", ""},
	} {
		owner, repository := (&Project{Path: path}).SplitPath()
		assert.Equal(t, expected, []string{owner, repository})
	}
}
