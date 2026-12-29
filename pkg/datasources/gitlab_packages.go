package datasources

import (
	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	gitlab "gitlab.com/gitlab-org/api/client-go"
)

type GitLabPackagesDatasource struct {
	*datasourceBase
}

func NewGitLabPackagesDatasource(settings *common.DatasourceSettings) common.IDatasource {
	newDatasource := &GitLabPackagesDatasource{
		datasourceBase: newDatasourceBase(config.DATASOURCE_TYPE_GITLAB_PACKAGES, settings),
	}
	newDatasource.impl = newDatasource
	return newDatasource
}

func (ds *GitLabPackagesDatasource) GetReleases(dependency *common.Dependency) ([]*common.ReleaseInfo, error) {
	projectPath, packageName, err := splitDependencyName(dependency.Name, ":", "project:package")
	if err != nil {
		return nil, err
	}

	client, err := ds.createClient(dependency.RegistryUrls)
	if err != nil {
		return nil, err
	}

	allPackages := []*gitlab.Package{}
	listOptions := &gitlab.ListProjectPackagesOptions{
		ListOptions: gitlab.ListOptions{PerPage: 100},
		PackageName: gitlab.Ptr(packageName),
	}
	for {
		gitLabPackages, resp, err := client.Packages.ListProjectPackages(projectPath, listOptions)
		if err != nil {
			return nil, err
		}
		allPackages = append(allPackages, gitLabPackages...)
		if resp.NextPage == 0 {
			break
		}
		listOptions.Page = resp.NextPage
	}

	releases := []*common.ReleaseInfo{}
	for _, gitLabPackage := range allPackages {
		// The search by name is fuzzy, so ignore packages which only have a similar name
		if gitLabPackage.Name != packageName {
			continue
		}
		releases = append(releases, &common.ReleaseInfo{
			ReleaseDate:   *gitLabPackage.CreatedAt,
			VersionString: gitLabPackage.Version,
		})
	}

	return releases, nil
}

////////////////////////////////////////////////////////////
// Internal
////////////////////////////////////////////////////////////

func (ds *GitLabPackagesDatasource) createClient(registryUrls []string) (*gitlab.Client, error) {
	registryUrl := ds.getRegistryUrl("https://gitlab.com/api/v4", registryUrls)

	// Get a host rule if any was defined
	relevantHostRule := ds.getHostRuleForHost(registryUrl)
	token := ""
	if relevantHostRule != nil {
		token = relevantHostRule.TokenExpanded()
	}

	// Create the client
	return gitlab.NewClient(token, gitlab.WithBaseURL(registryUrl))
}
