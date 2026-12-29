package common

import (
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGitRun(t *testing.T) {
	t.Chdir(t.TempDir())
	_, _, err := Git.Run("init")
	require.NoError(t, err)

	// The output has no trailing newline
	stdout, _, err := Git.Run("rev-parse", "--is-inside-work-tree")
	require.NoError(t, err)
	assert.Equal(t, "true", stdout)

	// The exit code is available
	_, stderr, err := Git.Run("checkout", "missing")
	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, 1, exitErr.ExitCode())
	assert.Contains(t, stderr, "missing")

	// An empty argument is an error and not just ignored
	_, _, err = Git.Run("checkout", "")
	assert.ErrorContains(t, err, "empty argument")
}
