package datasources

import (
	"strings"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
)

type GoModDatasource struct {
	*datasourceBase
}

func NewGoModDatasource(settings *common.DatasourceSettings) common.IDatasource {
	newDatasource := &GoModDatasource{
		datasourceBase: newDatasourceBase(config.DATASOURCE_TYPE_GOMOD, settings),
	}
	newDatasource.impl = newDatasource
	return newDatasource
}

func (ds *GoModDatasource) GetReleases(dependency *common.Dependency) ([]*common.ReleaseInfo, error) {
	registryUrl := ds.getRegistryUrl("https://proxy.golang.org", dependency.RegistryUrls)

	// Download the list of versions
	data, err := download(registryUrl, dependency.Name, "@v", "list")
	if err != nil {
		return nil, err
	}

	// The versions are separated by newlines and never contain whitespace
	return toReleases(strings.Fields(string(data))), nil

	// To get pseudo-version: $base/$module/@latest
}
