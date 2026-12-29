package common

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReplaceMatchesInRegex(t *testing.T) {
	replacements := map[string]string{"version": "10.0", "sha1": "new"}
	for name, tt := range map[string]struct{ pattern, input, expected string }{
		"no match":                                  {`v=(?P<version>\S+)`, "foo", "foo"},
		"multiple groups":                           {`v=(?P<version>\S+) h=(?P<sha1>\S+)`, "v=1.0 h=old x", "v=10.0 h=new x"},
		"multiple matches":                          {`v=(?P<version>\S+)`, "v=1.0 v=2.0 x", "v=10.0 v=10.0 x"},
		"optional group matched":                    {`v=(?P<version>\S+)(?: h=(?P<sha1>\S+))?`, "v=1.0 h=old", "v=10.0 h=new"},
		"optional group unmatched":                  {`v=(?P<version>\S+)(?: h=(?P<sha1>\S+))?`, "v=1.0 x", "v=10.0 x"},
		"optional group in one of multiple matches": {`v=(?P<version>\S+)(?: h=(?P<sha1>\S+))?`, "v=1.0 x v=2.0 h=old", "v=10.0 x v=10.0 h=new"},
	} {
		t.Run(name, func(t *testing.T) {
			assert.NotPanics(t, func() {
				result, diff := ReplaceMatchesInRegex(regexp.MustCompile(tt.pattern), tt.input, replacements)
				assert.Equal(t, tt.expected, result)
				assert.Equal(t, len(tt.expected)-len(tt.input), diff)
			})
		})
	}
}
