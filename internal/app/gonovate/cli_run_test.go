package gonovate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/roemer/gonovate/pkg/platforms"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The ignore patterns from the config of the project must be used in addition to the ones from the main config.
func TestRunUsesIgnorePatternsFromProject(t *testing.T) {
	// The noop platform does not fetch anything, so the cloned project can be prepared upfront
	writeFiles(t, map[string]string{
		"gonovate.json": `{
			"platform": {"type": "noop", "projects": ["owner/project"], "baseBranch": "main", "branchPrefix": "gonovate/"},
			"ignorePatterns": ["ignored-by-main/**"],
			"managers": [{
				"id": "regex",
				"type": "regex",
				"managerConfig": {"filePatterns": ["**/version.txt"], "matchStrings": ["(?P<dependencyName>\\w+)=(?P<version>.*)"]},
				"dependencyConfig": {"skip": true}
			}]
		}`,
		platforms.ClonePath + "/gonovate.json":                  `{"ignorePatterns": ["ignored-by-project/**"]}`,
		platforms.ClonePath + "/version.txt":                    "used=1.0.0",
		platforms.ClonePath + "/ignored-by-main/version.txt":    "main=1.0.0",
		platforms.ClonePath + "/ignored-by-project/version.txt": "project=1.0.0",
	})

	output := captureStdout(t, func() {
		assert.NoError(t, RunCmd(nil))
	})
	assert.Contains(t, output, "Processing dependency 'used'")
	assert.NotContains(t, output, "Processing dependency 'main'")
	assert.NotContains(t, output, "Processing dependency 'project'")
}

func TestRunInvalidRegexInExclusive(t *testing.T) {
	writeFiles(t, map[string]string{
		"gonovate.json": `{
			"platform": {"type": "noop", "inplace": true},
			"managers": [{"id": "regex", "type": "regex"}]
		}`,
	})
	captureStdout(t, func() {
		assert.ErrorContains(t, RunCmd([]string{"-exclusive", "manager=re:("}), "'re:('")
	})
}

// The exclusive flag must have priority over the rules from the config of the project.
func TestRunExclusiveOverridesProjectRules(t *testing.T) {
	writeFiles(t, map[string]string{
		"gonovate.json": `{
			"platform": {"type": "noop", "projects": ["owner/project"], "baseBranch": "main", "branchPrefix": "gonovate/"},
			"managers": [{"id": "wanted", "type": "regex"}, {"id": "other", "type": "regex"}]
		}`,
		platforms.ClonePath + "/gonovate.json": `{
			"rules": [
				{"matches": {"managers": ["wanted"]}, "managerConfig": {"disabled": true}},
				{"matches": {"managers": ["other"]}, "managerConfig": {"disabled": false}}
			]
		}`,
	})

	output := captureStdout(t, func() {
		assert.NoError(t, RunCmd([]string{"-exclusive", "manager=wanted"}))
	})
	assert.Contains(t, output, "Processing Manager 'wanted'")
	assert.NotContains(t, output, "Processing Manager 'other'")
}

// The cleanup deletes all unused branches with the prefix, so an empty prefix would delete all branches.
func TestRunEmptyBranchPrefix(t *testing.T) {
	for name, inplace := range map[string]string{"inplace": "true", "fetched": "false"} {
		t.Run(name, func(t *testing.T) {
			writeFiles(t, map[string]string{
				"gonovate.json":                      `{"platform": {"type": "noop", "projects": ["owner/project"], "inplace": ` + inplace + `}}`,
				platforms.ClonePath + "/version.txt": "",
			})
			captureStdout(t, func() {
				assert.ErrorContains(t, RunCmd(nil), "empty branch prefix not allowed")
			})
		})
	}
}

// Changes into a temporary directory and creates the given files in there.
func writeFiles(t *testing.T, files map[string]string) {
	t.Chdir(t.TempDir())
	for name, content := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(name), 0o700))
		require.NoError(t, os.WriteFile(name, []byte(content), 0o600))
	}
}

// Returns everything that was written to stdout while running the given function.
func captureStdout(t *testing.T, fn func()) string {
	file, err := os.Create(filepath.Join(t.TempDir(), "stdout.txt"))
	require.NoError(t, err)
	defer file.Close()

	oldStdout := os.Stdout
	os.Stdout = file
	defer func() { os.Stdout = oldStdout }()
	fn()

	content, err := os.ReadFile(file.Name())
	require.NoError(t, err)
	return string(content)
}
