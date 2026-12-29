package gonovate

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A complete run which updates dependencies and pushes them to a local remote.
func TestRunPublishesUpdates(t *testing.T) {
	// A fake npm registry where every package has a new version
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"versions": {"1.0.0": {"version": "1.0.0"}, "2.0.0": {"version": "2.0.0", "dist": {"shasum": "newhash"}}}}`)
	}))
	defer server.Close()

	const versions = "foo=1.0.0 hash:oldhash\nbar=1.0.0\nbaz=1.0.0\nskipped=1.0.0\nlatest=2.0.0\n"
	writeFiles(t, map[string]string{
		"gonovate.json": `{
			"platform": {"type": "git", "inplace": true, "baseBranch": "main", "branchPrefix": "gonovate/", "commitMessagePrefix": "chore: "},
			"managers": [
				{
					"id": "regex",
					"type": "regex",
					"managerConfig": {"filePatterns": ["versions.txt"], "matchStrings": ["(?P<dependencyName>\\w+)=(?P<version>[\\d.]+)"]},
					"dependencyConfig": {"datasource": "npm", "registryUrls": ["` + server.URL + `"], "versioning": "^(\\d+)\\.(\\d+)\\.(\\d+)$", "updateTypes": ["major"]}
				},
				{"id": "disabled", "type": "regex", "managerConfig": {"disabled": true}}
			],
			"rules": [
				{"matches": {"dependencyNames": ["foo"]}, "dependencyConfig": {"postUpgradeReplacements": ["foo=\\S+ hash:(?P<sha1>\\w+)"]}},
				{"matches": {"dependencyNames": ["bar", "baz"]}, "dependencyConfig": {"groupName": "grp"}},
				{"matches": {"dependencyNames": ["skipped"]}, "dependencyConfig": {"skip": true, "skipReason": "Test"}}
			]
		}`,
		"versions.txt": versions,
	})
	runGit(t, "init", "-b", "main")
	runGit(t, "config", "core.autocrlf", "false")
	runGit(t, "config", "commit.gpgsign", "false")
	runGit(t, "add", "--all")
	runGit(t, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-m", "test")
	remote := t.TempDir()
	runGit(t, "init", "--bare", remote)
	runGit(t, "remote", "add", "origin", remote)
	runGit(t, "push", "origin", "main")

	cacheDir := t.TempDir()
	output := captureStdout(t, func() {
		require.NoError(t, RunCmd([]string{"-verbose", "-cacheDir", cacheDir}))
	})
	assert.Contains(t, output, "Manager 'disabled': Skip as it is disabled")
	assert.Contains(t, output, "Skipping dependency. Reason: Test")
	assert.Contains(t, output, "Created 2 group(s) with dependency updates")

	assert.Equal(t, "chore: Update 'foo' to '2.0.0'\n", runGit(t, "log", "-1", "--format=%s", "origin/gonovate/main-foo-2.0.0"))
	assert.Equal(t, "foo=2.0.0 hash:newhash\nbar=1.0.0\nbaz=1.0.0\nskipped=1.0.0\nlatest=2.0.0\n", runGit(t, "show", "origin/gonovate/main-foo-2.0.0:versions.txt"))
	assert.Equal(t, "chore: Update group 'grp'\n", runGit(t, "log", "-1", "--format=%s", "origin/gonovate/grp"))
	assert.Equal(t, "foo=1.0.0 hash:oldhash\nbar=2.0.0\nbaz=2.0.0\nskipped=1.0.0\nlatest=2.0.0\n", runGit(t, "show", "origin/gonovate/grp:versions.txt"))

	// The working directory is back on the unchanged base branch
	assert.Equal(t, "main\n", runGit(t, "branch", "--show-current"))
	content, err := os.ReadFile("versions.txt")
	require.NoError(t, err)
	assert.Equal(t, versions, string(content))

	// A second run does not publish the same changes again
	secondOutput := captureStdout(t, func() {
		require.NoError(t, RunCmd([]string{"-verbose", "-cacheDir", cacheDir}))
	})
	assert.Contains(t, secondOutput, "already has the same changes, skipping publish")
	assert.NotContains(t, secondOutput, "Publishing the changes")
}
