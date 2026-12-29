package datasources

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
)

type JavaVersionDatasource struct {
	*datasourceBase
}

func NewJavaVersionDatasource(settings *common.DatasourceSettings) common.IDatasource {
	newDatasource := &JavaVersionDatasource{
		datasourceBase: newDatasourceBase(config.DATASOURCE_TYPE_JAVAVERSION, settings),
	}
	newDatasource.impl = newDatasource
	return newDatasource
}

func (ds *JavaVersionDatasource) GetReleases(dependency *common.Dependency) ([]*common.ReleaseInfo, error) {
	registryUrl := ds.getRegistryUrl("https://api.adoptium.net", dependency.RegistryUrls)

	// Get the type of java that is requested
	javaType := "jdk"
	if strings.HasSuffix(dependency.Name, "jre") {
		javaType = "jre"
	}

	// Build the url and get the data
	downloadUrl := fmt.Sprintf("%s/v3/info/release_versions", registryUrl)
	downloadUrl += fmt.Sprintf("?page_size=50&image_type=%s&project=jdk&release_type=ga&sort_method=DATE&sort_order=DESC", javaType)

	versions := []string{}
	for downloadUrl != "" {
		page, nextPageUrl, err := getJavaVersionsPage(downloadUrl)
		if err != nil {
			return nil, err
		}
		for _, entry := range page.Versions {
			versions = append(versions, entry.Semver)
		}
		downloadUrl = nextPageUrl
	}
	return toReleases(versions), nil
}

// Gets a single page and the url of the next page, which is empty for the last page.
func getJavaVersionsPage(pageUrl string) (*javaVersions, string, error) {
	resp, err := http.Get(pageUrl)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("failed with statuscode %d", resp.StatusCode)
	}

	page := &javaVersions{}
	if err := json.NewDecoder(resp.Body).Decode(page); err != nil {
		return nil, "", err
	}

	nextPageUrl, err := common.HttpUtil.GetNextPageURL(resp)
	if err != nil || nextPageUrl == nil {
		return page, "", err
	}
	return page, nextPageUrl.String(), nil
}

type javaVersions struct {
	Versions []struct {
		Semver string `json:"semver"`
	} `json:"versions"`
}
