package platforms

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	"code.gitea.io/sdk/gitea"
	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/samber/lo"
)

type GiteaPlatform struct {
	*GitPlatform
}

func NewGiteaPlatform(settings *common.PlatformSettings) *GiteaPlatform {
	platform := &GiteaPlatform{
		GitPlatform: NewGitPlatform(settings),
	}
	platform.impl = platform
	return platform
}

func (p *GiteaPlatform) Type() config.PlatformType {
	return config.PLATFORM_TYPE_GITEA
}

func (p *GiteaPlatform) FetchProject(project *common.Project) error {
	// Prepare the data for the API
	owner, repository := project.SplitPath()

	// Create the client
	client, err := p.createClient()
	if err != nil {
		return err
	}

	// Get the repository
	platformProject, _, err := client.GetRepo(owner, repository)
	if err != nil {
		return err
	}
	if platformProject == nil {
		return fmt.Errorf("could not find project: %s", project.Path)
	}
	cloneUrl := platformProject.CloneURL
	cloneUrlWithCredentials, err := url.Parse(cloneUrl)
	if err != nil {
		return err
	}
	cloneUrlWithCredentials.User = url.UserPassword("oauth2", p.settings.TokenExpanded())
	_, _, err = common.Git.Run("clone", cloneUrlWithCredentials.String(), ClonePath)
	return err
}

func (p *GiteaPlatform) LookupAuthor() (string, string, error) {
	client, err := p.createClient()
	if err != nil {
		return "", "", err
	}
	user, _, err := client.GetMyUserInfo()
	if err != nil {
		return "", "", err
	}
	return user.FullName, user.Email, nil
}

func (p *GiteaPlatform) NotifyChanges(project *common.Project, updateGroup *common.UpdateGroup) error {
	// Prepare the data for the API
	owner, repository := project.SplitPath()

	// Create the client
	client, err := p.createClient()
	if err != nil {
		return err
	}

	// Build the content of the PR
	content := ""
	for _, dep := range updateGroup.Dependencies {
		content += fmt.Sprintf("- %s from %s to %s\n", dep.Dependency.Name, dep.Dependency.Version, dep.NewRelease.VersionString)
	}
	// Trim spaces / newlines
	content = strings.TrimSpace(content)

	// Search for an existing PR
	existingPr, prExists, err := p.findOpenPullRequest(client, owner, repository, updateGroup.BranchName, p.settings.BaseBranch)
	if err != nil {
		return err
	}
	// Convert the labels
	newLabels, err := p.convertLabels(client, owner, repository, updateGroup.Labels)
	if err != nil {
		return err
	}
	if prExists {
		p.logger.Info(fmt.Sprintf("PR already exists: %s", existingPr.HTMLURL))

		// Update the PR if something changed
		existingLabelIDs := lo.Map(existingPr.Labels, func(label *gitea.Label, _ int) int64 { return label.ID })
		if existingPr.Title != updateGroup.Title || existingPr.Body != content || !lo.ElementsMatch(existingLabelIDs, newLabels) {
			p.logger.Debug("Updating PR")
			if _, _, err := client.EditPullRequest(owner, repository, existingPr.Index, gitea.EditPullRequestOption{
				Title:  updateGroup.Title,
				Body:   gitea.OptionalString(content),
				Labels: newLabels,
			}); err != nil {
				return err
			}
		}
		existingReviewers := lo.Map(existingPr.RequestedReviewers, func(reviewer *gitea.User, _ int) string { return reviewer.UserName })
		newReviewers := lo.Without(updateGroup.Reviewers, existingReviewers...)
		if len(newReviewers) > 0 {
			p.logger.Debug("Updating PR reviewers")
			if _, err := client.CreateReviewRequests(owner, repository, existingPr.Index, gitea.PullReviewRequestOptions{
				Reviewers: newReviewers,
			}); err != nil {
				return err
			}
		}
	} else {
		// Create the PR
		pr, _, err := client.CreatePullRequest(owner, repository, gitea.CreatePullRequestOption{
			Title:     updateGroup.Title,
			Body:      content,
			Head:      updateGroup.BranchName,
			Base:      p.settings.BaseBranch,
			Labels:    newLabels,
			Reviewers: updateGroup.Reviewers,
		})
		if err != nil {
			return err
		}
		p.logger.Info(fmt.Sprintf("Created PR: %s", pr.HTMLURL))
	}
	return nil
}

func (p *GiteaPlatform) Cleanup(cleanupSettings *PlatformCleanupSettings) error {
	remoteName := p.getRemoteName()

	// Get the remote branches for gonovate
	gonovateBranches, err := p.getRemoteGonovateBranches(remoteName, cleanupSettings.BranchPrefix)
	if err != nil {
		return err
	}

	// Get the branches that were used in this gonovate run
	usedBranches := lo.FlatMap(cleanupSettings.UpdateGroups, func(x *common.UpdateGroup, _ int) []string {
		return []string{x.BranchName}
	})

	// Prepare the data for the API
	owner, repository := cleanupSettings.Project.SplitPath()

	// Create the client
	client, err := p.createClient()
	if err != nil {
		return err
	}

	// Loop thru the branches and check if they are active or not
	activeBranchCount := 0
	obsoleteBranchCount := 0
	for _, potentialStaleBranch := range gonovateBranches {
		if slices.Contains(usedBranches, potentialStaleBranch) {
			// This branch is used
			activeBranchCount++
			continue
		}
		// This branch is unused, delete the branch and a possible associated PR
		p.logger.Info(fmt.Sprintf("Removing unused branch '%s'", potentialStaleBranch))

		// Search for an existing PR
		existingPr, prExists, err := p.findOpenPullRequest(client, owner, repository, potentialStaleBranch, cleanupSettings.BaseBranch)
		if err != nil {
			return err
		}
		if prExists {
			// Close the PR
			p.logger.Info(fmt.Sprintf("Closing associated PR: %s", existingPr.HTMLURL))
			if _, _, err := client.EditPullRequest(owner, repository, existingPr.Index, gitea.EditPullRequestOption{
				State: &[]gitea.StateType{gitea.StateClosed}[0],
			}); err != nil {
				return err
			}
		}

		// Delete the unused branch
		p.logger.Debug("Deleting the branch")
		if _, _, err := common.Git.Run("push", remoteName, "--delete", potentialStaleBranch); err != nil {
			return fmt.Errorf("failed to delete the remote branch '%s'", potentialStaleBranch)
		}
		obsoleteBranchCount++
	}

	p.logger.Info(fmt.Sprintf("Finished cleaning branches. Active: %d, Deleted: %d", activeBranchCount, obsoleteBranchCount))

	return nil
}

////////////////////////////////////////////////////////////
// Internal
////////////////////////////////////////////////////////////

func (p *GiteaPlatform) createClient() (*gitea.Client, error) {
	if p.settings == nil || p.settings.Token == "" {
		return nil, fmt.Errorf("no platform token defined")
	}
	endpoint := p.getEndpoint()
	token := p.settings.TokenExpanded()
	return gitea.NewClient(endpoint, gitea.SetToken(token))
}

func (p *GiteaPlatform) getEndpoint() string {
	endpoint := "https://gitea.com"
	if p.settings.Endpoint != "" {
		endpoint = p.settings.EndpointExpanded()
	}
	return endpoint
}

// Searches for an open PR from the given branch to the given base branch.
func (p *GiteaPlatform) findOpenPullRequest(client *gitea.Client, owner, repository, branch, baseBranch string) (*gitea.PullRequest, bool, error) {
	pullRequests, _, err := listAllGiteaPages(func(options gitea.ListOptions) ([]*gitea.PullRequest, *gitea.Response, error) {
		return client.ListRepoPullRequests(owner, repository, gitea.ListPullRequestsOptions{ListOptions: options, State: gitea.StateOpen})
	})
	if err != nil {
		return nil, false, err
	}
	pullRequest, found := lo.Find(pullRequests, func(pr *gitea.PullRequest) bool {
		return pr.Head.Ref == branch && pr.Base.Ref == baseBranch
	})
	return pullRequest, found, nil
}

func (p *GiteaPlatform) convertLabels(client *gitea.Client, owner, repository string, labels []string) ([]int64, error) {
	if labels == nil {
		return nil, nil
	} else if len(labels) == 0 {
		return []int64{}, nil
	}
	allLabels, err := p.getAllLabels(client, owner, repository)
	if err != nil {
		return []int64{}, err
	}
	labelIDs := []int64{}
	for _, label := range labels {
		if labelID, exists := allLabels[label]; exists {
			labelIDs = append(labelIDs, labelID)
		} else {
			p.logger.Debug(fmt.Sprintf("No mapping found for label '%s'", label))
		}
	}
	return labelIDs, nil
}

func (p *GiteaPlatform) getAllLabels(client *gitea.Client, owner, repository string) (map[string]int64, error) {
	labelsMap := make(map[string]int64)

	// Lookup the repo labels
	repoLabels, _, err := listAllGiteaPages(func(options gitea.ListOptions) ([]*gitea.Label, *gitea.Response, error) {
		return client.ListRepoLabels(owner, repository, gitea.ListLabelsOptions{ListOptions: options})
	})
	if err != nil {
		return nil, err
	}
	for _, label := range repoLabels {
		labelsMap[label.Name] = label.ID
	}

	// Lookup the organization labels
	orgLabels, resp, err := listAllGiteaPages(func(options gitea.ListOptions) ([]*gitea.Label, *gitea.Response, error) {
		return client.ListOrgLabels(owner, gitea.ListOrgLabelsOptions{ListOptions: options})
	})
	if err != nil {
		if resp != nil && resp.StatusCode == 404 {
			// Organization not found (it is probably an user account), ignore
			return labelsMap, nil
		}
		return nil, err
	}
	for _, label := range orgLabels {
		labelsMap[label.Name] = label.ID
	}

	return labelsMap, nil
}

// Calls the given list function for all pages and returns the combined entries and the last response.
func listAllGiteaPages[T any](list func(options gitea.ListOptions) ([]T, *gitea.Response, error)) ([]T, *gitea.Response, error) {
	allEntries := []T{}
	options := gitea.ListOptions{Page: 1, PageSize: 50}
	for {
		entries, resp, err := list(options)
		if err != nil {
			return nil, resp, err
		}
		allEntries = append(allEntries, entries...)
		if resp.NextPage == 0 {
			return allEntries, resp, nil
		}
		options.Page = resp.NextPage
	}
}
