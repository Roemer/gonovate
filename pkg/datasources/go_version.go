package datasources

import (
	"strings"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
)

type GoVersionDatasource struct {
	*datasourceBase
}

func NewGoVersionDatasource(settings *common.DatasourceSettings) common.IDatasource {
	newDatasource := &GoVersionDatasource{
		datasourceBase: newDatasourceBase(config.DATASOURCE_TYPE_GOVERSION, settings),
	}
	newDatasource.impl = newDatasource
	return newDatasource
}

func (ds *GoVersionDatasource) GetReleases(dependency *common.Dependency) ([]*common.ReleaseInfo, error) {
	registryUrl := ds.getRegistryUrl("https://go.dev", dependency.RegistryUrls)
	stableOnly := strings.HasSuffix(dependency.Name, "stable")

	entries, err := downloadJson[[]goVersion](registryUrl + "/dl/?mode=json&include=all")
	if err != nil {
		return nil, err
	}

	versions := []string{}
	for _, entry := range entries {
		if entry.Stable || !stableOnly {
			versions = append(versions, entry.Version)
		}
	}
	return toReleases(versions), nil
}

type goVersion struct {
	Version string `json:"version"`
	Stable  bool   `json:"stable"`
}
