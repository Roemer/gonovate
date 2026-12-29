package datasources

import (
	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
)

type GradleVersionDatasource struct {
	*datasourceBase
}

func NewGradleVersionDatasource(settings *common.DatasourceSettings) common.IDatasource {
	newDatasource := &GradleVersionDatasource{
		datasourceBase: newDatasourceBase(config.DATASOURCE_TYPE_GRADLEVERSION, settings),
	}
	newDatasource.impl = newDatasource
	return newDatasource
}

func (ds *GradleVersionDatasource) GetReleases(dependency *common.Dependency) ([]*common.ReleaseInfo, error) {
	registryUrl := ds.getRegistryUrl("https://raw.githubusercontent.com", dependency.RegistryUrls)
	data, err := downloadJson[gradleVersions](registryUrl, "gradle/gradle/master/released-versions.json")
	if err != nil {
		return nil, err
	}
	return entriesToReleases(data.FinalReleases), nil
}

type gradleVersions struct {
	FinalReleases []versionEntry `json:"finalReleases"`
}
