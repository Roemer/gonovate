package common

import (
	"fmt"
	"slices"

	"github.com/roemer/goext"
)

type git struct{}

var Git git = git{}

// Runs git with the given arguments and returns the output (stdout and stderr separate).
func (g git) Run(arguments ...string) (string, string, error) {
	// The runner drops empty arguments, which can change the meaning of a command (eg. a checkout without a branch succeeds)
	if slices.Contains(arguments, "") {
		return "", "", fmt.Errorf("git command contains an empty argument: %q", arguments)
	}
	outStr, errStr, err := goext.CmdRunners.Default.RunGetOutput("git", arguments...)
	if err != nil {
		err = fmt.Errorf("git command failed: error: %w, stderr: %s", err, errStr)
	}
	return outStr, errStr, err
}
