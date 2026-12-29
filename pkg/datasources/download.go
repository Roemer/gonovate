package datasources

import (
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/roemer/gonovate/pkg/common"
)

// A common json object for a release where only the version is relevant.
type versionEntry struct {
	Version string `json:"version"`
}

// Downloads the file from the given url, joined with the optional path elements.
func download(baseUrl string, pathElements ...string) ([]byte, error) {
	downloadUrl, err := url.JoinPath(baseUrl, pathElements...)
	if err != nil {
		return nil, err
	}
	return common.HttpUtil.DownloadToMemory(downloadUrl)
}

// Downloads and parses the json file from the given url, joined with the optional path elements.
func downloadJson[T any](baseUrl string, pathElements ...string) (T, error) {
	var jsonData T
	data, err := download(baseUrl, pathElements...)
	if err != nil {
		return jsonData, err
	}
	if err := json.Unmarshal(data, &jsonData); err != nil {
		return jsonData, fmt.Errorf("failed parsing the json from '%s': %w", baseUrl, err)
	}
	return jsonData, nil
}

// Converts plain versions to releases.
func toReleases(versions []string) []*common.ReleaseInfo {
	releases := make([]*common.ReleaseInfo, 0, len(versions))
	for _, version := range versions {
		releases = append(releases, &common.ReleaseInfo{VersionString: version})
	}
	return releases
}

// Converts version entries to releases.
func entriesToReleases(entries []versionEntry) []*common.ReleaseInfo {
	releases := make([]*common.ReleaseInfo, 0, len(entries))
	for _, entry := range entries {
		releases = append(releases, &common.ReleaseInfo{VersionString: entry.Version})
	}
	return releases
}
