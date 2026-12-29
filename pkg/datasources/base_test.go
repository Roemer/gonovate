package datasources

import (
	"log/slog"
	"reflect"
	"testing"

	"github.com/roemer/gonovate/pkg/cache"
	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A datasource which returns a fixed release per registry url and counts the lookups.
type fakeDatasource struct {
	*datasourceBase
	versions map[string]string
	lookups  int
}

func (ds *fakeDatasource) GetReleases(dependency *common.Dependency) ([]*common.ReleaseInfo, error) {
	ds.lookups++
	url := ds.getRegistryUrl("default", dependency.RegistryUrls)
	return []*common.ReleaseInfo{{VersionString: ds.versions[url]}}, nil
}

func TestReleaseCacheSeparatesRegistries(t *testing.T) {
	settings := &common.DatasourceSettings{
		Logger: slog.New(slog.DiscardHandler),
		Cache:  cache.NewFileCache[[]*common.ReleaseInfo](t.TempDir(), slog.New(slog.DiscardHandler)),
	}
	ds := &fakeDatasource{
		datasourceBase: newDatasourceBase(config.DATASOURCE_TYPE_HELM, settings),
		versions:       map[string]string{"default": "2.0.0", "https://a.example": "3.0.0", "https://b.example": "4.0.0"},
	}
	ds.impl = ds

	search := func(registryUrls ...string) string {
		updates, err := ds.SearchDependencyUpdates(&common.Dependency{
			Name:         "chart",
			Version:      "1.0.0",
			Versioning:   `^(\d+)\.(\d+)\.(\d+)$`,
			UpdateTypes:  []config.UpdateType{config.UPDATE_TYPE_MAJOR},
			RegistryUrls: registryUrls,
		})
		require.NoError(t, err)
		require.Len(t, updates, 1)
		return updates[0].VersionString
	}

	// The second round must be served from the cache
	for range 2 {
		assert.Equal(t, "2.0.0", search())
		assert.Equal(t, "3.0.0", search("https://a.example"))
		assert.Equal(t, "4.0.0", search("https://b.example"))
	}
	assert.Equal(t, 3, ds.lookups)
}

func TestGetDatasourceType(t *testing.T) {
	for datasourceType := range datasourceConstructors {
		t.Run(string(datasourceType), func(t *testing.T) {
			ds, err := GetDatasource(datasourceType, &common.DatasourceSettings{Logger: slog.New(slog.DiscardHandler)})
			require.NoError(t, err)
			base := reflect.ValueOf(ds).Elem().FieldByName("datasourceBase").Elem()
			assert.Equal(t, string(datasourceType), base.FieldByName("datasourceType").String())
			assert.False(t, base.FieldByName("impl").IsNil())
		})
	}

	_, err := GetDatasource("unknown", &common.DatasourceSettings{})
	assert.EqualError(t, err, "no datasource defined for 'unknown'")
}

func TestInvalidDependencyNames(t *testing.T) {
	settings := &common.DatasourceSettings{Logger: slog.New(slog.DiscardHandler)}
	for datasourceType, names := range map[config.DatasourceType][]string{
		config.DATASOURCE_TYPE_GITEA_RELEASES:  {"repository", "owner/", "/repository"},
		config.DATASOURCE_TYPE_GITHUB_RELEASES: {"repository", "owner/", "/repository"},
		config.DATASOURCE_TYPE_GITHUB_TAGS:     {"repository", "owner/", "/repository"},
		config.DATASOURCE_TYPE_GITLAB_PACKAGES: {"owner/project", "owner/project:", ":package"},
		config.DATASOURCE_TYPE_MAVEN:           {"group", "group:", ":artifact"},
	} {
		for _, name := range names {
			t.Run(string(datasourceType)+" "+name, func(t *testing.T) {
				ds, err := GetDatasource(datasourceType, settings)
				require.NoError(t, err)
				_, err = ds.GetReleases(&common.Dependency{Name: name})
				assert.ErrorContains(t, err, "dependency name '"+name+"' must be in the format")
			})
		}
	}
}
