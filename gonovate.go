package gonovate

import (
	"log/slog"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/roemer/gonovate/pkg/datasources"
	"github.com/roemer/gonovate/pkg/engine"
	"github.com/roemer/gonovate/pkg/managers"
)

// Get a manager with the given settings.
func GetManager(id string, managerType config.ManagerType, settings *common.ManagerSettings) (common.IManager, error) {
	return managers.GetManager(id, managerType, settings)
}

// Get a datasource with the given settings.
func GetDatasource(datasourceType config.DatasourceType, settings *common.DatasourceSettings) (common.IDatasource, error) {
	return datasources.GetDatasource(datasourceType, settings)
}

// Load the default configuration.
func LoadDefaultConfig(logger *slog.Logger) (*config.GonovateConfig, error) {
	return LoadConfig(logger, "preset:defaults")
}

// Load a given configuration.
func LoadConfig(logger *slog.Logger, configPath string) (*config.GonovateConfig, error) {
	configLoader := engine.NewConfigLoader(logger)
	return configLoader.Load(configPath)
}
