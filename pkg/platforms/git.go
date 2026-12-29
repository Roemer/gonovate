package platforms

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/samber/lo"
)

var authorRegex = regexp.MustCompile(`^(?P<name>[^<>]+)(?:\s+<(?P<email>.*?)>)?$`)

type GitPlatform struct {
	*platformBase
}

func NewGitPlatform(settings *common.PlatformSettings) *GitPlatform {
	platform := &GitPlatform{
		platformBase: newPlatformBase(settings),
	}
	platform.impl = platform
	return platform
}

func (p *GitPlatform) Type() config.PlatformType {
	return config.PLATFORM_TYPE_GIT
}

func (p *GitPlatform) FetchProject(project *common.Project) error {
	// Not available
	return nil
}

func (p *GitPlatform) LookupAuthor() (string, string, error) {
	return "gonovate-bot", "bot@gonovate.org", nil
}

func (p *GitPlatform) PrepareForChanges(updateGroup *common.UpdateGroup) error {
	p.logger.Debug(fmt.Sprintf("Creating branch '%s'", updateGroup.BranchName))
	_, _, err := common.Git.Run("checkout", "-B", updateGroup.BranchName)
	return err
}

func (p *GitPlatform) SubmitChanges(updateGroup *common.UpdateGroup) error {
	if _, _, err := common.Git.Run("add", "--all"); err != nil {
		return err
	}

	// Prepare the slice for the arguments
	args := []string{}

	// Optionally set the committer if it is set
	if p.settings != nil && p.settings.GitAuthor != "" {
		name, email := splitAuthor(p.settings.GitAuthor)
		args = append(args, "-c", "user.name="+name)
		args = append(args, "-c", "user.email="+email)
	} else {
		// Or look it up from the platforms default
		name, email, err := p.impl.LookupAuthor()
		if err != nil {
			return err
		}
		args = append(args, "-c", "user.name="+name)
		args = append(args, "-c", "user.email="+email)
	}

	// Build the commit arguments
	args = append(args, "commit", "--message="+updateGroup.Title)

	// Execute the command
	_, _, err := common.Git.Run(args...)
	return err
}

func (p *GitPlatform) IsNewOrChanged(updateGroup *common.UpdateGroup) (bool, error) {
	_, _, err := common.Git.Run("ls-remote", "--exit-code", "origin", updateGroup.BranchName)
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 2 {
			// The branch does not exist
			return true, nil
		}
		// There was an error
		return false, err
	}
	// The branch exists, get the diff
	stdOut, _, err := common.Git.Run("diff", fmt.Sprintf("origin/%s", updateGroup.BranchName), updateGroup.BranchName, "--name-status")
	if err != nil {
		return false, err
	}
	if len(stdOut) > 0 {
		return true, nil
	}
	return false, err
}

func (p *GitPlatform) PublishChanges(updateGroup *common.UpdateGroup) error {
	_, _, err := common.Git.Run("push", "-u", "origin", "HEAD", "--force")
	return err
}

func (p *GitPlatform) NotifyChanges(project *common.Project, updateGroup *common.UpdateGroup) error {
	// Not available
	return nil
}

func (p *GitPlatform) ResetToBase(baseBranch string) error {
	_, _, err := common.Git.Run("checkout", baseBranch)
	return err
}

func (p *GitPlatform) Cleanup(cleanupSettings *PlatformCleanupSettings) error {
	// Not available
	return nil
}

////////////////////////////////////////////////////////////
// Internal
////////////////////////////////////////////////////////////

// Clones the project into the clone path, using the token from the settings.
func (p *GitPlatform) cloneProject(cloneUrl string) error {
	cloneUrlWithCredentials, err := url.Parse(cloneUrl)
	if err != nil {
		return err
	}
	cloneUrlWithCredentials.User = url.UserPassword("oauth2", p.settings.TokenExpanded())
	// A killed run cannot remove its clone and git does not clone into an existing directory
	if err := os.RemoveAll(ClonePath); err != nil {
		return fmt.Errorf("failed to remove the clone of a previous run: %w", err)
	}
	_, _, err = common.Git.Run("clone", cloneUrlWithCredentials.String(), ClonePath)
	return err
}

// Deletes all remote branches with the prefix that were not used in this run, after closing their PRs/MRs with the given function.
func (p *GitPlatform) cleanupBranches(cleanupSettings *PlatformCleanupSettings, closeRequests func(branch string) error) error {
	remoteName := p.getRemoteName()

	// Get the remote branches for gonovate
	gonovateBranches, err := p.getRemoteGonovateBranches(remoteName, cleanupSettings.BranchPrefix)
	if err != nil {
		return err
	}

	// Find the branches that were not used in this gonovate run
	usedBranches := lo.Map(cleanupSettings.UpdateGroups, func(x *common.UpdateGroup, _ int) string { return x.BranchName })
	unusedBranches := lo.Without(gonovateBranches, usedBranches...)

	for _, branch := range unusedBranches {
		p.logger.Info(fmt.Sprintf("Removing unused branch '%s'", branch))
		if err := closeRequests(branch); err != nil {
			return err
		}
		p.logger.Debug("Deleting the branch")
		if _, _, err := common.Git.Run("push", remoteName, "--delete", branch); err != nil {
			return fmt.Errorf("failed to delete the remote branch '%s': %w", branch, err)
		}
	}

	p.logger.Info(fmt.Sprintf("Finished cleaning branches. Active: %d, Deleted: %d", len(gonovateBranches)-len(unusedBranches), len(unusedBranches)))
	return nil
}

func (p *GitPlatform) getRemoteName() string {
	// TODO: Should maybe be dynamic, eg. by "git remote -v"
	return "origin"
}

func (p *GitPlatform) getRemoteGonovateBranches(remoteName string, branchPrefix string) ([]string, error) {
	// Get the remote branches
	stdout, _, err := common.Git.Run("ls-remote", "--heads", remoteName)
	if err != nil {
		return nil, err
	}
	allBranches := strings.Split(stdout, "\n")

	// Map to only the branch name
	lsRemoteRegex := regexp.MustCompile(`^[a-z0-9]+\s+refs/heads/(.*)$`)
	allBranches = lo.Map(allBranches, func(x string, _ int) string {
		matches := lsRemoteRegex.FindStringSubmatch(x)
		if len(matches) != 2 {
			return ""
		}
		return strings.TrimSpace(matches[1])
	})

	// Filter to those that are relevant for gonovate
	gonovateBranches := lo.Filter(allBranches, func(x string, _ int) bool {
		return strings.HasPrefix(x, branchPrefix)
	})

	return gonovateBranches, nil
}

func splitAuthor(author string) (string, string) {
	matchMap := common.FindNamedMatchesWithIndex(authorRegex, author, true)
	return matchMap["name"][0].Value, matchMap["email"][0].Value
}
