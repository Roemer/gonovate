package managers

import (
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Matches all supported fields, where everything except the version is optional.
const allFieldsRegex = `v=(?P<version>\S+)(?: n=(?P<dependencyName>\S+))?(?: d=(?P<datasource>\S*))?(?: g=(?P<versioning>\S+))?(?: u=(?P<updateTypes>\w+),(?P<updateTypes>\w+))?(?: e=(?P<extractVersion>\S+))?`

func newMatchManager(t *testing.T, managerType config.ManagerType, matchStrings ...string) common.IManager {
	manager, err := GetManager("id", managerType, &common.ManagerSettings{
		Logger: slog.New(slog.DiscardHandler),
		RegexManagerSettings: &common.RegexManagerSettings{
			MatchStrings:       matchStrings,
			MatchStringPresets: map[string]*config.MatchStringPreset{"version": {MatchString: `version=(?P<version>\S+)`}},
		},
	})
	require.NoError(t, err)
	return manager
}

func extractFromContent(t *testing.T, manager common.IManager, content string) ([]*common.Dependency, error) {
	filePath := filepath.Join(t.TempDir(), "file.txt")
	require.NoError(t, os.WriteFile(filePath, []byte(content), 0o600))
	dependencies, err := manager.ExtractDependencies(filePath)
	for _, dependency := range dependencies {
		assert.Equal(t, filePath, dependency.FilePath)
		assert.Equal(t, "id", dependency.ManagerInfo.ManagerId)
		// Only keep the fields that are read from the content
		dependency.FilePath, dependency.ManagerInfo, dependency.AdditionalData = "", nil, nil
	}
	return dependencies, err
}

func TestRegexManager(t *testing.T) {
	manager := newMatchManager(t, config.MANAGER_TYPE_REGEX, allFieldsRegex, "preset:version")
	dependencies, err := extractFromContent(t, manager, "v=1 n=foo d=docker g=g1 u=major,minor e=e1\nv=2\nversion=3\n")
	require.NoError(t, err)
	assert.Equal(t, []*common.Dependency{
		{
			Version: "1", Name: "foo", Datasource: config.DATASOURCE_TYPE_DOCKER, Versioning: "g1", ExtractVersion: "e1",
			UpdateTypes: []config.UpdateType{config.UPDATE_TYPE_MAJOR, config.UPDATE_TYPE_MINOR},
		},
		{Version: "2"},
		{Version: "3"},
	}, dependencies)
}

func TestRegexManagerErrors(t *testing.T) {
	for matchString, expected := range map[string]string{
		"(":            "error parsing regexp",
		"foo":          "the field 'version' did not match",
		"preset:wrong": "wrong",
	} {
		t.Run(matchString, func(t *testing.T) {
			_, err := extractFromContent(t, newMatchManager(t, config.MANAGER_TYPE_REGEX, matchString), "foo\n")
			assert.ErrorContains(t, err, expected)
		})
	}
}

func TestInlineManager(t *testing.T) {
	manager := newMatchManager(t, config.MANAGER_TYPE_INLINE)
	const markerFields = `"dependencyName": "foo", "datasource": "npm", "versioning": "g0", "updateTypes": ["patch"], "extractVersion": "e0"`
	matchString := `"matchString": ` + strconv.Quote(allFieldsRegex)
	fromMarker := common.Dependency{
		Version: "1", Name: "foo", Datasource: config.DATASOURCE_TYPE_NPM, Versioning: "g0", ExtractVersion: "e0",
		UpdateTypes: []config.UpdateType{config.UPDATE_TYPE_PATCH},
	}
	fromMatch := common.Dependency{
		Version: "2", Name: "bar", Datasource: config.DATASOURCE_TYPE_DOCKER, Versioning: "g1", ExtractVersion: "e1",
		UpdateTypes: []config.UpdateType{config.UPDATE_TYPE_MAJOR, config.UPDATE_TYPE_MINOR},
	}
	emptyMatch := fromMarker
	emptyMatch.Datasource = ""

	for name, tt := range map[string]struct {
		content  string
		expected []*common.Dependency
	}{
		"no marker":               {"v=1\n", []*common.Dependency{}},
		"only from the match":     {"# gonovate: {" + matchString + "}\nv=1\n", []*common.Dependency{{Version: "1"}}},
		"from the marker":         {"# gonovate: {" + markerFields + ", " + matchString + "}\nv=1\nv=9\n", []*common.Dependency{&fromMarker}},
		"match before the marker": {"# gonovate: {" + markerFields + ", " + matchString + "}\nv=2 n=bar d=docker g=g1 u=major,minor e=e1\n", []*common.Dependency{&fromMatch}},
		"empty match":             {"# gonovate: {" + markerFields + ", " + matchString + "}\nv=1 d=\n", []*common.Dependency{&emptyMatch}},
		"multiple markers": {
			"v=0\n// gonovate: {" + matchString + "}\r\nv=1\r\n\r\n  # gonovate: {\"matchString\": \"preset:version\"}\r\nversion=2\r\n",
			[]*common.Dependency{{Version: "1"}, {Version: "2"}},
		},
		"anchored to the next line": {"# gonovate: {\"matchString\": \"^v=(?P<version>.+)\"}\nv=1\n", []*common.Dependency{{Version: "1"}}},
	} {
		t.Run(name, func(t *testing.T) {
			dependencies, err := extractFromContent(t, manager, tt.content)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, dependencies)
		})
	}
}

func TestInlineManagerErrors(t *testing.T) {
	for name, tt := range map[string]struct{ content, expected string }{
		"invalid json":       {"# gonovate: {\nfoo\n", "failed parsing marker config at position 12"},
		"unknown preset":     {"# gonovate: {\"matchString\": \"preset:wrong\"}\nfoo\n", "wrong"},
		"no match":           {"# gonovate: {\"matchString\": \"bar\"}\nfoo\n", "marker at position 12 did not match anything"},
		"no version":         {"# gonovate: {\"matchString\": \"foo\"}\nfoo\n", "the field 'version' did not match"},
		"invalid regex":      {"# gonovate: {\"matchString\": \"(\"}\nfoo\n", "invalid regex in marker at position 12"},
		"marker at file end": {"# gonovate: {\"matchString\": \"foo\"}", "marker at position 12 did not match anything"},
	} {
		t.Run(name, func(t *testing.T) {
			manager := newMatchManager(t, config.MANAGER_TYPE_INLINE)
			assert.NotPanics(t, func() {
				_, err := extractFromContent(t, manager, tt.content)
				assert.ErrorContains(t, err, tt.expected)
			})
		})
	}
}
