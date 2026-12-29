package datasources

import (
	"bufio"
	"bytes"
	"fmt"
	"regexp"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
)

type AntVersionDatasource struct {
	*datasourceBase
}

func NewAntVersionDatasource(settings *common.DatasourceSettings) common.IDatasource {
	newDatasource := &AntVersionDatasource{
		datasourceBase: newDatasourceBase(config.DATASOURCE_TYPE_ANTVERSION, settings),
	}
	newDatasource.impl = newDatasource
	return newDatasource
}

func (ds *AntVersionDatasource) GetReleases(dependency *common.Dependency) ([]*common.ReleaseInfo, error) {
	registryUrl := ds.getRegistryUrl("https://archive.apache.org", dependency.RegistryUrls)

	// Download the index file
	indexFileBytes, err := download(registryUrl, "dist/ant/binaries")
	if err != nil {
		return nil, err
	}

	// Search the versions in the lines
	versions := []string{}
	lineRegex := regexp.MustCompile(`^.*<a href="apache-ant-([0-9\.]+)-bin.tar.gz">.*$`)
	scanner := bufio.NewScanner(bytes.NewReader(indexFileBytes))
	for scanner.Scan() {
		if match := lineRegex.FindStringSubmatch(scanner.Text()); match != nil {
			versions = append(versions, match[1])
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("failed processing the line scanner")
	}

	return toReleases(versions), nil
}
