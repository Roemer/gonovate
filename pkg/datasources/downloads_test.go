package datasources

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDownloadingDatasources(t *testing.T) {
	for _, tt := range []struct {
		datasource config.DatasourceType
		name       string
		// The expected request to the registry
		path     string
		response string
		expected []string
	}{
		{
			config.DATASOURCE_TYPE_ANTVERSION, "ant", "/dist/ant/binaries",
			"<a href=\"/\">up</a>\n<a href=\"apache-ant-1.10.1-bin.tar.gz\">a</a> x\n<a href=\"apache-ant-1.10.1-bin.zip\">a</a>\n<a href=\"apache-ant-1.10.2-bin.tar.gz\">a</a>\n",
			[]string{"1.10.1", "1.10.2"},
		},
		{
			config.DATASOURCE_TYPE_BROWSERVERSION, "chrome", "/v1/chrome/platforms/linux/channels/stable/versions",
			`{"versions": [{"name": "n", "version": "2.0"}, {"name": "n", "version": "1.0"}], "nextPageToken": ""}`,
			[]string{"2.0", "1.0"},
		},
		{
			config.DATASOURCE_TYPE_BROWSERVERSION, "chrome-for-testing", "/chrome-for-testing/known-good-versions.json",
			`{"timestamp": "2026-01-01T00:00:00Z", "versions": [{"version": "1.0", "revision": "1"}]}`,
			[]string{"1.0"},
		},
		{
			config.DATASOURCE_TYPE_BROWSERVERSION, "firefox", "/1.0/firefox.json",
			`{"releases": {"firefox-1.0": {"version": "1.0"}, "firefox-2.0": {"version": "2.0"}}}`,
			[]string{"1.0", "2.0"},
		},
		{
			config.DATASOURCE_TYPE_GOMOD, "example.com/mod", "/example.com/mod/@v/list",
			"v1.0.0\nv1.1.0\n",
			[]string{"v1.0.0", "v1.1.0"},
		},
		{
			config.DATASOURCE_TYPE_GOVERSION, "go", "/dl/?mode=json&include=all",
			`[{"version": "go1.2rc1", "stable": false}, {"version": "go1.1", "stable": true}]`,
			[]string{"go1.2rc1", "go1.1"},
		},
		{
			config.DATASOURCE_TYPE_GOVERSION, "go-stable", "/dl/?mode=json&include=all",
			`[{"version": "go1.2rc1", "stable": false}, {"version": "go1.1", "stable": true}]`,
			[]string{"go1.1"},
		},
		{
			config.DATASOURCE_TYPE_GRADLEVERSION, "gradle", "/gradle/gradle/master/released-versions.json",
			`{"latestReleaseSnapshot": {"version": "9"}, "finalReleases": [{"version": "8.0", "buildTime": "1"}]}`,
			[]string{"8.0"},
		},
		{
			config.DATASOURCE_TYPE_JAVAVERSION, "java-jre", "/v3/info/release_versions?page_size=50&image_type=jre&project=jdk&release_type=ga&sort_method=DATE&sort_order=DESC",
			`{"versions": [{"major": 21, "semver": "21.0.1+1"}]}`,
			[]string{"21.0.1+1", "second-page"},
		},
		{
			config.DATASOURCE_TYPE_MAVEN, "com.example:app", "/com/example/app/maven-metadata.xml",
			`<metadata><versioning><versions><version>1.0</version><version>1.1</version></versions></versioning></metadata>`,
			[]string{"1.0", "1.1"},
		},
		{
			config.DATASOURCE_TYPE_NODEJS, "nodejs", "/index.json",
			`[{"version": "v2", "date": "2026-02-01", "lts": false}, {"version": "v1", "date": "2026-01-01", "lts": "Name"}]`,
			[]string{"v2", "v1"},
		},
		{
			config.DATASOURCE_TYPE_NODEJS, "nodejs-lts", "/index.json",
			`[{"version": "v2", "date": "2026-02-01", "lts": false}, {"version": "v1", "date": "2026-01-01", "lts": "Name"}]`,
			[]string{"v1"},
		},
		{
			config.DATASOURCE_TYPE_NPM, "@scope/pkg", "/@scope/pkg",
			`{"versions": {"1.0.0": {"version": "1.0.0", "dist": {"shasum": "aa", "integrity": "sha512-AAE="}}}, "time": {"1.0.0": "2026-01-01T00:00:00Z"}}`,
			[]string{"1.0.0"},
		},
		{
			config.DATASOURCE_TYPE_HELM, "chart", "/index.yaml",
			"entries:\n  chart:\n    - name: chart\n      version: 1.0.0\n  other:\n    - name: other\n      version: 2.0.0\n",
			[]string{"1.0.0"},
		},
	} {
		t.Run(string(tt.datasource)+" "+tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/page2" {
					fmt.Fprint(w, `{"versions": [{"semver": "second-page"}]}`)
					return
				}
				assert.Equal(t, tt.path, r.URL.String())
				w.Header().Set("Link", fmt.Sprintf(`<http://%s/page2>; rel="next"`, r.Host))
				fmt.Fprint(w, tt.response)
			}))
			defer server.Close()

			ds, err := GetDatasource(tt.datasource, &common.DatasourceSettings{Logger: slog.New(slog.DiscardHandler)})
			require.NoError(t, err)
			releases, err := ds.GetReleases(&common.Dependency{Name: tt.name, RegistryUrls: []string{server.URL}})
			require.NoError(t, err)
			versions := []string{}
			for _, release := range releases {
				versions = append(versions, release.VersionString)
			}
			assert.ElementsMatch(t, tt.expected, versions)
		})
	}
}

// Unexpected but valid json must not lead to a panic.
func TestDownloadingDatasourcesUnexpectedJson(t *testing.T) {
	for datasource, name := range map[config.DatasourceType]string{
		config.DATASOURCE_TYPE_BROWSERVERSION: "firefox",
		config.DATASOURCE_TYPE_GOVERSION:      "go",
		config.DATASOURCE_TYPE_GRADLEVERSION:  "gradle",
		config.DATASOURCE_TYPE_JAVAVERSION:    "java",
		config.DATASOURCE_TYPE_NODEJS:         "nodejs",
		config.DATASOURCE_TYPE_NPM:            "pkg",
	} {
		for _, response := range []string{`{}`, `[{}]`, `{"versions": {"1.0": null}}`, `{"versions": {"1.0": {"dist": {"integrity": "invalid"}}}}`} {
			t.Run(string(datasource)+" "+response, func(t *testing.T) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, response) }))
				defer server.Close()
				ds, err := GetDatasource(datasource, &common.DatasourceSettings{Logger: slog.New(slog.DiscardHandler)})
				require.NoError(t, err)
				assert.NotPanics(t, func() {
					_, _ = ds.GetReleases(&common.Dependency{Name: name, RegistryUrls: []string{server.URL}})
				})
			})
		}
	}
}
