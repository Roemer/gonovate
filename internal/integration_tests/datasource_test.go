package integration_tests

import (
	"fmt"
	"log/slog"
	"testing"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/roemer/gonovate/pkg/datasources"
	"github.com/roemer/gonovate/pkg/engine"
	"github.com/roemer/gover"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBrowserVersionChrome(t *testing.T) {
	t.Skip("This test is for local debugging only")

	assert := assert.New(t)

	// Load the defaults
	configLoader := engine.NewConfigLoader(slog.Default())
	cfg, err := configLoader.Load("preset:defaults")
	assert.NoError(err)
	assert.NotNil(cfg)

	// Create the datasource
	settings := &common.DatasourceSettings{
		Logger:    slog.Default(),
		HostRules: cfg.HostRules,
	}
	ds := datasources.NewBrowserVersionDatasource(settings)

	// Create the dependency and enrich it with rules from the config
	dep := &common.Dependency{Name: "chrome", Datasource: config.DATASOURCE_TYPE_BROWSERVERSION, Version: "126.0.0.0"}
	err = engine.ApplyToDependency(cfg, dep)
	assert.NoError(err)

	// Get the releases from the datasource
	releases, err := ds.GetReleases(dep)
	assert.NoError(err)
	assert.NotNil(releases)
	fmt.Println("Found releases:")
	for _, release := range releases {
		fmt.Println(release.VersionString)
	}

	// Search for an update
	ri, err := ds.SearchDependencyUpdates(dep)
	assert.NoError(err)
	assert.NotNil(ri)
	fmt.Println("Updates found to version:")
	for _, update := range ri {
		fmt.Println(update.VersionString)
	}
}

func TestDockerDigest(t *testing.T) {
	t.Skip("This test is for local debugging only")

	assert := assert.New(t)

	// Load the defaults
	configLoader := engine.NewConfigLoader(slog.Default())
	cfg, err := configLoader.Load("preset:defaults")
	assert.NoError(err)
	assert.NotNil(cfg)

	// Create the datasource
	settings := &common.DatasourceSettings{
		Logger:    slog.Default(),
		HostRules: cfg.HostRules,
	}
	ds := datasources.NewDockerDatasource(settings)

	fmt.Println("Vaultwarden")
	{
		dep := &common.Dependency{Name: "vaultwarden/server", Datasource: config.DATASOURCE_TYPE_DOCKER, Version: "1.30.3", IgnoreNonMatching: common.TruePtr}
		err = engine.ApplyToDependency(cfg, dep)
		assert.NoError(err)

		digest, err := ds.(*datasources.DockerDatasource).GetDigest(dep, "1.30.3")
		assert.NoError(err)
		fmt.Println(digest)
	}

	fmt.Println("ut99")
	{
		dep := &common.Dependency{Name: "roemer/ut99-server", Datasource: config.DATASOURCE_TYPE_DOCKER, Version: "latest", IgnoreNonMatching: common.TruePtr}
		err = engine.ApplyToDependency(cfg, dep)
		assert.NoError(err)

		digest, err := ds.(*datasources.DockerDatasource).GetDigest(dep, "latest")
		assert.NoError(err)
		fmt.Println(digest)
	}
}

func TestGitLabPackages(t *testing.T) {
	t.Skip("This test is for local debugging only")

	assert := assert.New(t)

	// Load the defaults
	configLoader := engine.NewConfigLoader(slog.Default())
	cfg, err := configLoader.Load("preset:defaults")
	assert.NoError(err)
	assert.NotNil(cfg)

	// Create the datasource
	settings := &common.DatasourceSettings{
		Logger:    slog.Default(),
		HostRules: cfg.HostRules,
	}
	ds := datasources.NewGitLabPackagesDatasource(settings)

	// Create the dependency and enrich it with rules from the config
	dep := &common.Dependency{Name: "gitlab-org/release-cli:release-cli", Datasource: config.DATASOURCE_TYPE_GITLAB_PACKAGES, Version: "0.18.0"}
	//dep.ExtractVersion
	dep.IgnoreNonMatching = common.TruePtr
	err = engine.ApplyToDependency(cfg, dep)
	assert.NoError(err)

	// Get the releases from the datasource
	releases, err := ds.GetReleases(dep)
	assert.NoError(err)
	assert.NotNil(releases)
	fmt.Println("Found releases:")
	for _, release := range releases {
		fmt.Println(release.VersionString)
	}

	// Search for an update
	ri, err := ds.SearchDependencyUpdates(dep)
	assert.NoError(err)
	assert.NotNil(ri)
	fmt.Println("Updates found to version:")
	for _, update := range ri {
		fmt.Println(update.VersionString)
	}
}

func TestGoVersion(t *testing.T) {
	t.Skip("This test is for local debugging only")

	assert := assert.New(t)

	// Load the defaults
	configLoader := engine.NewConfigLoader(slog.Default())
	cfg, err := configLoader.Load("preset:defaults")
	assert.NoError(err)
	assert.NotNil(cfg)

	// Create the datasource
	settings := &common.DatasourceSettings{
		Logger:    slog.Default(),
		HostRules: cfg.HostRules,
	}
	ds := datasources.NewGoVersionDatasource(settings)

	// Create the dependency and enrich it with rules from the config
	dep := &common.Dependency{Name: "go-stable", Datasource: config.DATASOURCE_TYPE_GOVERSION, Version: "1.23.0"}
	dep.UpdateTypes = []config.UpdateType{config.UPDATE_TYPE_PATCH}
	//dep.ExtractVersion
	dep.IgnoreNonMatching = common.TruePtr
	err = engine.ApplyToDependency(cfg, dep)
	assert.NoError(err)

	// Get the releases from the datasource
	releases, err := ds.GetReleases(dep)
	assert.NoError(err)
	assert.NotNil(releases)
	fmt.Println("Found releases:")
	for _, release := range releases {
		fmt.Println(release.VersionString)
	}

	// Search for an update
	ri, err := ds.SearchDependencyUpdates(dep)
	assert.NoError(err)
	assert.NotNil(ri)
	fmt.Println("Updates found to version:")
	for _, update := range ri {
		fmt.Println(update.VersionString)
	}
}

func TestMultipleUpdateTypes(t *testing.T) {
	t.Skip("This test is for local debugging only")

	assert := assert.New(t)
	require := require.New(t)

	// Load the defaults
	configLoader := engine.NewConfigLoader(slog.Default())
	cfg, err := configLoader.Load("preset:defaults")
	require.NoError(err)
	require.NotNil(cfg)

	// Prepare the datasource
	settings := &common.DatasourceSettings{
		Logger:    slog.Default(),
		HostRules: cfg.HostRules,
	}
	ds := datasources.NewGoVersionDatasource(settings)

	// Create the dependency and enrich it with rules from the config
	dep := &common.Dependency{Name: "go-stable", Datasource: config.DATASOURCE_TYPE_GOVERSION, Version: "1.23.2"}
	dep.UpdateTypes = []config.UpdateType{config.UPDATE_TYPE_MINOR, config.UPDATE_TYPE_PATCH}
	dep.IgnoreNonMatching = common.TruePtr
	err = engine.ApplyToDependency(cfg, dep)
	require.NoError(err)

	updates, err := ds.SearchDependencyUpdates(dep)
	require.NoError(err)
	require.NotNil(updates)
	fmt.Println("Updates found to version:")
	for _, update := range updates {
		switch update.UpdateType {
		case config.UPDATE_TYPE_MINOR:
			assert.True(update.Version.GreaterThanOrEqual(gover.MustParseVersionFromRegex("1.24.0", gover.RegexpSimple)))
		case config.UPDATE_TYPE_PATCH:
			assert.True(update.Version.GreaterThanOrEqual(gover.MustParseVersionFromRegex("1.23.2", gover.RegexpSimple)))
			assert.True(update.Version.LessThan(gover.MustParseVersionFromRegex("1.24.0", gover.RegexpSimple)))
		}
		fmt.Printf("- %s (update type: %s)\n", update.VersionString, update.UpdateType)
	}
}
