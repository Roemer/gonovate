package datasources

import (
	"strings"
	"time"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
)

type NpmDatasource struct {
	*datasourceBase
}

func NewNpmDatasource(settings *common.DatasourceSettings) common.IDatasource {
	newDatasource := &NpmDatasource{
		datasourceBase: newDatasourceBase(config.DATASOURCE_TYPE_NPM, settings),
	}
	newDatasource.impl = newDatasource
	return newDatasource
}

func (ds *NpmDatasource) GetReleases(dependency *common.Dependency) ([]*common.ReleaseInfo, error) {
	registryUrl := ds.getRegistryUrl("https://registry.npmjs.org", dependency.RegistryUrls)

	data, err := downloadJson[npmResponse](registryUrl, dependency.Name)
	if err != nil {
		return nil, err
	}

	// Convert all entries to objects
	releases := []*common.ReleaseInfo{}
	for _, entry := range data.Versions {
		releaseInfo := &common.ReleaseInfo{
			VersionString:  entry.Version,
			AdditionalData: map[string]string{},
		}
		// If possible, get a date
		if date, ok := data.Time[entry.Version]; ok {
			releaseInfo.ReleaseDate = date
		}
		// If possible, get checksums
		if entry.Dist != nil {
			if entry.Dist.Shasum != "" {
				releaseInfo.AdditionalData["sha1"] = entry.Dist.Shasum
			}
			if algo, checksumBase64, ok := strings.Cut(entry.Dist.Integrity, "-"); ok {
				if checksumHex, err := common.Base64ToHex(checksumBase64); err == nil {
					releaseInfo.AdditionalData[algo] = checksumHex
				}
			}
		}
		releases = append(releases, releaseInfo)
	}

	return releases, nil
}

type npmResponse struct {
	Versions map[string]npmVersion `json:"versions"`
	Time     map[string]time.Time  `json:"time"`
}

type npmVersion struct {
	Version string `json:"version"`
	Dist    *struct {
		Shasum    string `json:"shasum"`
		Integrity string `json:"integrity"`
	} `json:"dist"`
}
