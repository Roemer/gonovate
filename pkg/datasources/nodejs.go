package datasources

import (
	"fmt"
	"strings"
	"time"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
)

type NodeJsDatasource struct {
	*datasourceBase
}

func NewNodeJsDatasource(settings *common.DatasourceSettings) common.IDatasource {
	newDatasource := &NodeJsDatasource{
		datasourceBase: newDatasourceBase(config.DATASOURCE_TYPE_NODEJS, settings),
	}
	newDatasource.impl = newDatasource
	return newDatasource
}

func (ds *NodeJsDatasource) GetReleases(dependency *common.Dependency) ([]*common.ReleaseInfo, error) {
	registryUrl := ds.getRegistryUrl("https://nodejs.org/dist", dependency.RegistryUrls)
	ltsOnly := strings.HasSuffix(dependency.Name, "lts")

	entries, err := downloadJson[[]nodeJsVersion](registryUrl, "index.json")
	if err != nil {
		return nil, err
	}

	// Convert all entries to objects
	releases := []*common.ReleaseInfo{}
	for _, entry := range entries {
		if ltsOnly && entry.Lts == false {
			continue
		}
		releaseDate, err := time.Parse(time.DateOnly, entry.Date)
		if err != nil {
			return nil, fmt.Errorf("failed parsing date '%s': %w", entry.Date, err)
		}
		releases = append(releases, &common.ReleaseInfo{
			ReleaseDate:   releaseDate,
			VersionString: entry.Version,
		})
	}
	return releases, nil
}

type nodeJsVersion struct {
	Version string `json:"version"`
	Date    string `json:"date"`
	// Either false or the name of the LTS release
	Lts any `json:"lts"`
}
