package datasources

import (
	"fmt"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/samber/lo"
)

type BrowserVersionDatasource struct {
	*datasourceBase
}

func NewBrowserVersionDatasource(settings *common.DatasourceSettings) common.IDatasource {
	newDatasource := &BrowserVersionDatasource{
		datasourceBase: newDatasourceBase(config.DATASOURCE_TYPE_BROWSERVERSION, settings),
	}
	newDatasource.impl = newDatasource
	return newDatasource
}

func (ds *BrowserVersionDatasource) GetReleases(dependency *common.Dependency) ([]*common.ReleaseInfo, error) {
	switch dependency.Name {
	case "chrome":
		return ds.chrome(dependency)
	case "chrome-for-testing":
		return ds.chromeForTesting(dependency)
	case "firefox":
		return ds.firefox(dependency)
	default:
		return nil, fmt.Errorf("unknown browser '%s'", dependency.Name)
	}
}

////////////////////////////////////////////////////////////
// Internal
////////////////////////////////////////////////////////////

func (ds *BrowserVersionDatasource) chrome(dependency *common.Dependency) ([]*common.ReleaseInfo, error) {
	registryUrl := ds.getRegistryUrl("https://versionhistory.googleapis.com", dependency.RegistryUrls)
	data, err := downloadJson[browserVersions](registryUrl, "v1/chrome/platforms/linux/channels/stable/versions")
	if err != nil {
		return nil, err
	}
	return entriesToReleases(data.Versions), nil
}

func (ds *BrowserVersionDatasource) chromeForTesting(dependency *common.Dependency) ([]*common.ReleaseInfo, error) {
	registryUrl := ds.getRegistryUrl("https://googlechromelabs.github.io", dependency.RegistryUrls)
	data, err := downloadJson[browserVersions](registryUrl, "chrome-for-testing/known-good-versions.json")
	if err != nil {
		return nil, err
	}
	return entriesToReleases(data.Versions), nil
}

func (ds *BrowserVersionDatasource) firefox(dependency *common.Dependency) ([]*common.ReleaseInfo, error) {
	registryUrl := ds.getRegistryUrl("https://product-details.mozilla.org", dependency.RegistryUrls)
	data, err := downloadJson[firefoxVersions](registryUrl, "1.0/firefox.json")
	if err != nil {
		return nil, err
	}
	return entriesToReleases(lo.Values(data.Releases)), nil
}

type browserVersions struct {
	Versions []versionEntry `json:"versions"`
}

type firefoxVersions struct {
	Releases map[string]versionEntry `json:"releases"`
}
