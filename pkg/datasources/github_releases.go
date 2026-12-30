package datasources

import (
	"cmp"
	"context"

	"github.com/google/go-github/v94/github"
	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
)

type GitHubReleasesDatasource struct {
	*datasourceBase
}

func NewGitHubReleasesDatasource(settings *common.DatasourceSettings) common.IDatasource {
	newDatasource := &GitHubReleasesDatasource{
		datasourceBase: newDatasourceBase(config.DATASOURCE_TYPE_GITHUB_RELEASES, settings),
	}
	newDatasource.impl = newDatasource
	return newDatasource
}

func (ds *GitHubReleasesDatasource) GetReleases(dependency *common.Dependency) ([]*common.ReleaseInfo, error) {
	owner, repository, err := splitDependencyName(dependency.Name, "/", "owner/repository")
	if err != nil {
		return nil, err
	}

	client, err := getGitHubClient(ds.datasourceBase)
	if err != nil {
		return nil, err
	}

	allReleases := []*github.RepositoryRelease{}
	listOptions := &github.ListOptions{PerPage: 100}
	for {
		gitHubReleases, resp, err := client.Repositories.ListReleases(context.Background(), owner, repository, listOptions)
		if err != nil {
			return nil, err
		}
		allReleases = append(allReleases, gitHubReleases...)
		if resp.NextPage == 0 {
			break
		}
		listOptions.Page = resp.NextPage
	}

	return convertGitHubReleases(allReleases), nil
}

////////////////////////////////////////////////////////////
// Internal
////////////////////////////////////////////////////////////

// Converts the releases to objects. Drafts are ignored as they are not released yet.
func convertGitHubReleases(gitHubReleases []*github.RepositoryRelease) []*common.ReleaseInfo {
	releases := []*common.ReleaseInfo{}
	for _, entry := range gitHubReleases {
		if entry.GetDraft() {
			continue
		}
		releases = append(releases, &common.ReleaseInfo{
			// The name is optional, the tag is always set
			VersionString: cmp.Or(entry.GetName(), entry.GetTagName()),
			ReleaseDate:   entry.GetPublishedAt().Time,
		})
	}
	return releases
}
