package gonovate

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/roemer/gonovate/pkg/engine"
	"github.com/roemer/gonovate/pkg/logging"
	"github.com/roemer/gonovate/pkg/platforms"
	"github.com/samber/lo"
)

func RunCmd(args []string) error {
	// Flags and help for the command
	var verbose bool
	var configFiles stringSliceFlag
	var workingDirectory string
	var cacheDir string
	var platformOverride string
	var projectsOverride string
	var exclusive string
	flagSet := flag.NewFlagSet("run", flag.ExitOnError)
	flagSet.BoolVar(&verbose, "verbose", false, "The flag to set in order to get verbose output.")
	flagSet.BoolVar(&verbose, "v", verbose, "Alias for -verbose.")
	flagSet.Var(&configFiles, "config", "The path to the config file to read. Can be passed multiple times.")
	flagSet.StringVar(&workingDirectory, "workDir", "", "The path to the working directory.")
	flagSet.StringVar(&cacheDir, "cacheDir", "", "The path to the cache directory.")
	flagSet.StringVar(&platformOverride, "platform", "", "Allows overriding the platform. Usefull for testing when setting to 'noop'.")
	flagSet.StringVar(&projectsOverride, "projects", "", "Allows specifying one or multiple projects to process. Comma-separated values.")
	flagSet.StringVar(&exclusive, "exclusive", "", "Allows defining criterias for exclusive updating. The format is: key1=value1|key2=value2\nValid Keys are: dependency, datasource, file, manager, managerType")
	flagSet.StringVar(&exclusive, "e", exclusive, "Alias for -exclusive.")
	flagSet.Usage = func() { printCmdUsage(flagSet, "run", "") }
	flagSet.Parse(args)

	// Create a logger
	desiredLogLevel := lo.Ternary(verbose, slog.LevelDebug, slog.LevelInfo)
	logger := slog.New(logging.NewReadableTextHandler(os.Stdout, &logging.ReadableTextHandlerOptions{Level: desiredLogLevel}))
	logger.Debug(fmt.Sprintf("Initialized logger with level: %s", desiredLogLevel))
	logger.Info("Starting gonovate run")

	// Parse the exclusive flag
	exclusiveRules, err := parseExclusiveFlag(exclusive)
	if err != nil {
		return err
	}
	if exclusive != "" && len(exclusiveRules) == 0 {
		logger.Warn(fmt.Sprintf("Exclusive flag passed but with incompatible values: %s", exclusive))
	}

	// Change the working directory
	if workingDirectory != "" && workingDirectory != "." {
		logger.Debug(fmt.Sprintf("Changing working directory to: %s", workingDirectory))
		if err := os.Chdir(workingDirectory); err != nil {
			return err
		}
	}

	// Prepare the config loader
	configLoader := engine.NewConfigLoader(logger)
	// Read the main configuration
	mainConfig := ""
	if len(configFiles) > 0 {
		mainConfig = configFiles[0]
	}
	gonovateConfig, err := configLoader.Load(mainConfig)
	if err != nil {
		return err
	}

	// Merge additional config files
	if len(configFiles) > 1 {
		for _, configFile := range configFiles[1:] {
			additionalConfig, err := configLoader.Load(configFile)
			if err != nil {
				return err
			}
			gonovateConfig.MergeWith(additionalConfig)
		}
	}

	// Process overrides
	if platformOverride != "" {
		if gonovateConfig.Platform == nil {
			gonovateConfig.Platform = &config.PlatformConfig{}
		}
		gonovateConfig.Platform.Type = config.PlatformType(platformOverride)
	}
	if projectsOverride != "" {
		if gonovateConfig.Platform == nil {
			gonovateConfig.Platform = &config.PlatformConfig{}
		}
		projects := strings.Split(projectsOverride, ",")
		for i, p := range projects {
			projects[i] = strings.TrimSpace(p)
		}
		gonovateConfig.Platform.Projects = projects
	}

	// Prepare the cache
	if cacheDir == "" {
		cacheDir = ".gonovate-cache"
	}
	// Make sure it is absolute to the working directory
	cacheDir, err = filepath.Abs(cacheDir)
	if err != nil {
		return fmt.Errorf("failed making cacheDir '%s' absolute: %w", cacheDir, err)
	}
	logger.Debug(fmt.Sprintf("Using cache directory: %s", cacheDir))
	gonovateCache := common.NewGonovateCache(cacheDir, logger)

	// Prepare the platform
	platformSettings := engine.GetPlatformSettings(gonovateConfig, logger)
	platformSettings.GitLabUserIdCache = gonovateCache.GitLabUserIdCache
	platform, err := platforms.GetPlatform(platformSettings)
	if err != nil {
		return err
	}
	logger.Info(fmt.Sprintf("Prepared platform: %s", platform.Type()))

	// Process the projects
	runner := &engine.Runner{
		Logger:         logger,
		Config:         gonovateConfig,
		ConfigLoader:   configLoader,
		Cache:          gonovateCache,
		Platform:       platform,
		ExclusiveRules: exclusiveRules,
	}
	return runner.Run()
}
