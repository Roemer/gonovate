package gonovate

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

// A failed run must not leave the clone behind, as the next run could not clone into the same directory.
func TestRunRemovesCloneOnFailure(t *testing.T) {
	writeFiles(t, map[string]string{
		"gonovate.json":                        `{"platform": {"type": "noop", "projects": ["owner/project"], "baseBranch": "main", "branchPrefix": "gonovate/"}}`,
		platforms.ClonePath + "/gonovate.json": `invalid`,
	})
	workDir, err := os.Getwd()
	require.NoError(t, err)

	captureStdout(t, func() {
		assert.Error(t, RunCmd(nil))
	})
	currentDir, err := os.Getwd()
	require.NoError(t, err)
	assert.Equal(t, workDir, currentDir)
	assert.NoDirExists(t, filepath.Join(workDir, platforms.ClonePath))
}

// An exclusive run only knows the selected updates, so it must not remove the branches of the other ones.
func TestRunCleanupOfUnusedBranches(t *testing.T) {
	for name, tt := range map[string]struct {
		args        []string
		keepsBranch bool
	}{
		"full":      {args: nil, keepsBranch: false},
		"exclusive": {args: []string{"-exclusive", "manager=regex"}, keepsBranch: true},
	} {
		t.Run(name, func(t *testing.T) {
			// A fake Gitea server without any pull requests
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if strings.HasSuffix(r.URL.Path, "/version") {
					fmt.Fprint(w, `{"version": "1.24.0"}`)
				} else {
					fmt.Fprint(w, `[]`)
				}
			}))
			defer server.Close()

			writeFiles(t, map[string]string{
				"gonovate.json": `{
					"platform": {"type": "gitea", "endpoint": "` + server.URL + `", "token": "token", "inplace": true, "projects": ["owner/project"], "baseBranch": "main", "branchPrefix": "gonovate/"},
					"managers": [{"id": "regex", "type": "regex"}]
				}`,
			})
			// Prepare a local remote which has a branch from a previous run
			runGit(t, "init", "--bare", "remote.git")
			runGit(t, "init")
			runGit(t, "remote", "add", "origin", "./remote.git")
			runGit(t, "-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "test")
			runGit(t, "push", "origin", "HEAD:refs/heads/main", "HEAD:refs/heads/gonovate/other")

			captureStdout(t, func() {
				assert.NoError(t, RunCmd(tt.args))
			})
			branches := runGit(t, "ls-remote", "--heads", "origin")
			assert.Contains(t, branches, "refs/heads/main")
			assert.Equal(t, tt.keepsBranch, strings.Contains(branches, "refs/heads/gonovate/other"))
		})
	}
}

// An image which is pinned only by a digest cannot be updated, but must not stop the updates of the other dependencies.
func TestRunImageWithOnlyDigest(t *testing.T) {
	// A fake Docker registry
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"tags": ["1.0"]}`)
	}))
	defer server.Close()

	writeFiles(t, map[string]string{
		"gonovate.json": `{
			"platform": {"type": "noop", "inplace": true, "projects": ["owner/project"], "baseBranch": "main", "branchPrefix": "gonovate/"},
			"managers": [{
				"id": "dockerfile",
				"type": "dockerfile",
				"managerConfig": {"filePatterns": ["Dockerfile"]},
				"dependencyConfig": {"registryUrls": ["` + server.URL + `"], "versioning": "^(\\d+)\\.(\\d+)$", "updateTypes": ["major"]}
			}]
		}`,
		"Dockerfile": "FROM foo/pinned@sha256:aa\nFROM foo/tagged:1.0\n",
	})
	output := captureStdout(t, func() {
		assert.NoError(t, RunCmd(nil))
	})
	assert.Contains(t, output, "Skipping dependency. Reason: Only a digest but no tag is set")
	assert.Contains(t, output, "Processing dependency 'foo/tagged'")
}

// Runs git in the current directory and returns the output.
func runGit(t *testing.T, args ...string) string {
	output, err := exec.Command("git", args...).CombinedOutput()
	require.NoError(t, err, string(output))
	return string(output)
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
