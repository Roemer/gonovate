package datasources

import (
	"bufio"
	"fmt"
	"regexp"
	"strings"

	"github.com/roemer/goext"
	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
)

type GitTagsDatasource struct {
	*datasourceBase
}

func NewGitTagsDatasource(settings *common.DatasourceSettings) common.IDatasource {
	newDatasource := &GitTagsDatasource{
		datasourceBase: newDatasourceBase(config.DATASOURCE_TYPE_GIT_TAGS, settings),
	}
	newDatasource.impl = newDatasource
	return newDatasource
}

func (ds *GitTagsDatasource) GetReleases(dependency *common.Dependency) ([]*common.ReleaseInfo, error) {
	gitTagsStdout, gitTagsStderr, err := goext.CmdRunners.Default.RunGetOutput("git", "ls-remote", "--tags", dependency.Name)
	if err != nil {
		return nil, fmt.Errorf("failed getting git tags: %v - %s", err, gitTagsStderr)
	}

	lineRegexp := regexp.MustCompile(`^[a-fA-F0-9]+\s+refs/tags/(.*)$`)
	releases := []*common.ReleaseInfo{}
	scanner := bufio.NewScanner(strings.NewReader(gitTagsStdout))
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasSuffix(line, "^{}") {
			continue
		}
		if matches := lineRegexp.FindStringSubmatch(line); matches != nil {
			tagName := matches[1]
			releases = append(releases, &common.ReleaseInfo{
				VersionString: tagName,
			})
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("failed processing the line scanner: %w", err)
	}

	return releases, nil
}
