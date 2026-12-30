package datasources

import (
	"context"

	"github.com/google/go-github/v94/github"
	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
)

type GitHubTagsDatasource struct {
	*datasourceBase
}

func NewGitHubTagsDatasource(settings *common.DatasourceSettings) common.IDatasource {
	newDatasource := &GitHubTagsDatasource{
		datasourceBase: newDatasourceBase(config.DATASOURCE_TYPE_GITHUB_TAGS, settings),
	}
	newDatasource.impl = newDatasource
	return newDatasource
}

func (ds *GitHubTagsDatasource) GetReleases(dependency *common.Dependency) ([]*common.ReleaseInfo, error) {
	owner, repository, err := splitDependencyName(dependency.Name, "/", "owner/repository")
	if err != nil {
		return nil, err
	}

	client, err := getGitHubClient(ds.datasourceBase)
	if err != nil {
		return nil, err
	}

	allTags := []*github.RepositoryTag{}
	listOptions := &github.ListOptions{PerPage: 100}
	for {
		gitHubTags, resp, err := client.Repositories.ListTags(context.Background(), owner, repository, listOptions)
		if err != nil {
			return nil, err
		}
		allTags = append(allTags, gitHubTags...)
		if resp.NextPage == 0 {
			break
		}
		listOptions.Page = resp.NextPage
	}

	// Convert all entries to objects
	releases := []*common.ReleaseInfo{}
	for _, entry := range allTags {
		versionString := *entry.Name
		releases = append(releases, &common.ReleaseInfo{
			VersionString: versionString,
			// ReleaseDate:   entry.Commit.Committer.Date.Time, // The API does not provide tag date here
			AdditionalData: map[string]string{
				"sha1": *entry.Commit.SHA,
			},
		})
	}
	return releases, nil
}
