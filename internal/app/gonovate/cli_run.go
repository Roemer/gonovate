package gonovate

import (
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
	topPriorityRules := []*config.Rule{}
	if exclusive != "" {
		// Rule that disables all managers and skips all dependencies
		exclusiveRule := &config.Rule{
			ManagerConfig:    &config.ManagerConfig{},
			DependencyConfig: &config.DependencyConfig{},
		}
		// Rule that enables the desired manager or dependency
		inclusiveRule := &config.Rule{
			Matches:          &config.RuleMatch{},
			ManagerConfig:    &config.ManagerConfig{Disabled: common.FalsePtr},
			DependencyConfig: &config.DependencyConfig{Skip: common.FalsePtr},
		}
		// Check the given values and assign them appropriate match
		hasManagerExclusive := false
		hasDependencyExclusive := false
		pairs := strings.Split(exclusive, "|")
		for _, pair := range pairs {
			values := strings.SplitN(pair, "=", 2)
			if len(values) < 2 {
				continue
			}
			key := values[0]
			value := strings.TrimSpace(values[1])
			if value == "" {
				// Skip empty values
				continue
			}
			switch strings.ToLower(key) {
			case "dependency":
				hasDependencyExclusive = true
				inclusiveRule.Matches.DependencyNames = []string{value}
			case "datasource":
				hasDependencyExclusive = true
				inclusiveRule.Matches.Datasources = []config.DatasourceType{config.DatasourceType(value)}
			case "file":
				hasDependencyExclusive = true
				inclusiveRule.Matches.Files = []string{value}
			case "manager":
				hasManagerExclusive = true
				inclusiveRule.Matches.Managers = []string{value}
			case "managertype":
				hasManagerExclusive = true
				inclusiveRule.Matches.ManagerTypes = []config.ManagerType{config.ManagerType(value)}
			}

		}
		if err := inclusiveRule.Matches.Validate(); err != nil {
			return fmt.Errorf("invalid exclusive flag: %w", err)
		}
		// Make sure at least one value matched
		if hasManagerExclusive || hasDependencyExclusive {
			if hasManagerExclusive {
				// There is a rule that enables a specific manager, so disable all others
				exclusiveRule.ManagerConfig.Disabled = common.TruePtr
			}
			if hasDependencyExclusive {
				// There is a rule that enables a specific dependency, so skip all others
				exclusiveRule.DependencyConfig.Skip = common.TruePtr
				exclusiveRule.DependencyConfig.SkipReason = "Exclusive"
			}
			topPriorityRules = append(topPriorityRules, exclusiveRule)
			topPriorityRules = append(topPriorityRules, inclusiveRule)
		} else {
			logger.Warn(fmt.Sprintf("Exclusive flag passed but with incompatible values: %s", exclusive))
		}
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

	// Get the projects
	projects := []*common.Project{}
	isInplace := false
	hasProject := true
	if gonovateConfig.Platform.Inplace != nil {
		isInplace = *gonovateConfig.Platform.Inplace
	}
	if isInplace {
		// If no project is passed, use a fake project
		if len(gonovateConfig.Platform.Projects) == 0 {
			hasProject = false
			projects = append(projects, &common.Project{Path: "local/local"})
		} else {
			// Use the first passed project
			projects = append(projects, &common.Project{Path: gonovateConfig.Platform.Projects[0]})
		}
	} else {
		// Add all projects
		for _, p := range gonovateConfig.Platform.Projects {
			projects = append(projects, &common.Project{Path: p})
		}
	}
	if len(projects) == 0 {
		logger.Warn("No projects found to process")
		return nil
	}
	logger.Info(fmt.Sprintf("Processing %d project(s)", len(projects)))

	// Process the projects
	for _, project := range projects {
		if err := processProject(project, gonovateConfig, topPriorityRules, isInplace, hasProject, configLoader, platform, gonovateCache, logger); err != nil {
			return err
		}
	}

	logger.Info("Gonovate finished successfully")

	return nil
}

// Processes a single project: Fetches it, searches for updates, publishes them and cleans up afterwards.
func processProject(
	project *common.Project,
	gonovateConfig *config.GonovateConfig,
	topPriorityRules []*config.Rule,
	isInplace bool,
	hasProject bool,
	configLoader *engine.ConfigLoader,
	platform platforms.IPlatform,
	gonovateCache *common.GonovateCache,
	logger *slog.Logger,
) (returnErr error) {
	logger.Info(fmt.Sprintf("Processing project '%s'", project.Path))
	// Prepare the config for the project
	projectConfig := &config.GonovateConfig{}
	projectConfig.MergeWith(gonovateConfig)
	// Fetch the project if needed
	if !isInplace {
		logger.Info("Fetching project from platform")
		oldWorkdir, err := os.Getwd()
		if err != nil {
			return err
		}
		if err := platform.FetchProject(project); err != nil {
			return err
		}
		// Always restore the working directory and remove the clone, also when the processing fails
		defer func() {
			returnErr = errors.Join(returnErr, os.Chdir(oldWorkdir), os.RemoveAll(filepath.Join(oldWorkdir, platforms.ClonePath)))
		}()
		// Change working directory to the fetched project
		if err := os.Chdir(platforms.ClonePath); err != nil {
			return err
		}
		baseBranch := projectConfig.Platform.BaseBranch
		// Reset the fetched project to the base branch
		if err := platform.ResetToBase(baseBranch); err != nil {
			return err
		}
		// If the project has its own config file, merge it
		if foundPath, err := engine.HasProjectConfig(); err != nil {
			return err
		} else if foundPath != "" {
			projectConfigFromFile, err := configLoader.Load(foundPath)
			if err != nil {
				return err
			}
			projectConfig.MergeWith(projectConfigFromFile)
			// Sanitize some settings
			if baseBranch != projectConfig.Platform.BaseBranch {
				logger.Warn("Base branch cannot change after fetching a project")
				// Reset the base branch
				projectConfig.Platform.BaseBranch = baseBranch
			}
		}
	} else {
		logger.Debug("Using inplace project")
	}

	// Add the top priority rules (from exclusive) after the project config was merged, so nothing can override them
	projectConfig.Rules = append(projectConfig.Rules, topPriorityRules...)

	// Saveguard: Branch prefix cannot be empty to prevent gonovate from deleting all branches
	if projectConfig.Platform.BranchPrefix == "" {
		return fmt.Errorf("empty branch prefix not allowed")
	}

	// Warn when no managers are defined but continue (to perform the cleanup)
	if len(projectConfig.Managers) == 0 {
		logger.Warn("No managers found to process")
	}

	// Loop thru the managers and collect the dependencies
	allDependencies := []*common.Dependency{}
	logger.Info(fmt.Sprintf("Searching for dependencies in %d manager(s)", len(projectConfig.Managers)))
	for _, managerConfig := range projectConfig.Managers {
		// Get the appropriate manager from the config
		manager, err := engine.GetManager(projectConfig, managerConfig.Id, managerConfig.Type, logger)
		if err != nil {
			return err
		}

		// Skip the manager if it is disabled
		if manager.Settings().Disabled != nil && *manager.Settings().Disabled {
			logger.Info(fmt.Sprintf("Manager '%s': Skip as it is disabled", manager.Id()))
			continue
		}
		logger.Info(fmt.Sprintf("Processing Manager '%s' (%s)", manager.Id(), manager.Type()))

		// Search for the files relevant for the manager
		managerFilePatterns := manager.Settings().FilePatterns
		logger.Debug(fmt.Sprintf("Searching files with %d pattern(s)", len(managerFilePatterns)))
		matchingFiles, err := common.SearchFiles(".", managerFilePatterns, projectConfig.IgnorePatterns)
		logger.Debug(fmt.Sprintf("Found %d matching file(s)", len(matchingFiles)))
		if err != nil {
			return err
		}

		// Loop thru the files and collect the dependencies
		dependenciesInManager := []*common.Dependency{}
		for _, matchingFile := range matchingFiles {
			logger.Debug(fmt.Sprintf("Processing file '%s'", matchingFile))
			// Extract the dependencies for this file
			currDependencies, err := manager.ExtractDependencies(matchingFile)
			if err != nil {
				return err
			}
			logger.Debug(fmt.Sprintf("Found %d dependencies in file", len(currDependencies)))
			dependenciesInManager = append(dependenciesInManager, currDependencies...)
		}
		// Add all dependencies
		logger.Info(fmt.Sprintf("Found %d dependencies in manager", len(dependenciesInManager)))
		allDependencies = append(allDependencies, dependenciesInManager...)
	}
	logger.Info(fmt.Sprintf("Found %d dependencies in total", len(allDependencies)))

	// Search for updates for the dependencies
	logger.Info("Searching for dependency updates")
	updateDependencies := []*common.DependencyWithUpdate{}
	for _, dependency := range allDependencies {
		logger.Info(fmt.Sprintf("Processing dependency '%s' (%s) from %s with version %s", dependency.Name, dependency.Datasource, dependency.ManagerInfo.ManagerId, dependency.Version))
		// Apply the config to the dependency
		if err := engine.ApplyToDependency(projectConfig, dependency); err != nil {
			return err
		}

		// Skip the dependency if it was disabled
		if dependency.Skip != nil && *dependency.Skip {
			reason := ""
			if dependency.SkipReason != "" {
				reason = " Reason: " + dependency.SkipReason
			}
			logger.Info(fmt.Sprintf("Skipping dependency.%s", reason))
			continue
		}

		// Lookup the correct datasource
		ds, err := engine.GetDatasource(projectConfig, dependency.Datasource, logger, gonovateCache.ReleaseCache)
		if err != nil {
			return err
		}

		// Search for new releases
		newReleases, err := ds.SearchDependencyUpdates(dependency)
		if err != nil {
			return err
		}
		if len(newReleases) > 0 {
			logger.Debug(fmt.Sprintf("Found %d new release(s) for dependency", len(newReleases)))
			for _, newRelease := range newReleases {
				updateDependencies = append(updateDependencies, &common.DependencyWithUpdate{
					Dependency: dependency,
					NewRelease: newRelease,
				})
			}
		}
	}
	logger.Info(fmt.Sprintf("Found %d dependencies with updates", len(updateDependencies)))

	// Group the dependencies which have updates according to group names
	updateGroups := []*common.UpdateGroup{}
	for _, dependencyWithUpdate := range updateDependencies {
		dependency := dependencyWithUpdate.Dependency
		newRelease := dependencyWithUpdate.NewRelease
		// Build the title
		title, err := common.BuildTitle(&common.TitleBuilderSettings{
			TitleTemplate:  dependency.TitleTemplate,
			DependencyName: dependency.Name,
			GroupName:      dependency.GroupName,
			NewRelease:     newRelease,
		})
		if err != nil {
			return err
		}
		// Build the branch name
		branchName, err := common.BuildBranchName(&common.BranchNameBuilderSettings{
			BranchNameTemplate: dependency.BranchNameTemplate,
			BaseBranch:         projectConfig.Platform.BaseBranch,
			DependencyName:     dependency.Name,
			GroupName:          dependency.GroupName,
			NewRelease:         newRelease,
		})
		if err != nil {
			return err
		}
		// Add the prefixes
		if projectConfig.Platform.CommitMessagePrefix != "" {
			title = projectConfig.Platform.CommitMessagePrefix + title
		}
		if projectConfig.Platform.BranchPrefix != "" {
			branchName = projectConfig.Platform.BranchPrefix + branchName
		}

		// Check if such a group already exists
		idx := slices.IndexFunc(updateGroups, func(g *common.UpdateGroup) bool { return g.BranchName == branchName })
		if idx >= 0 {
			// Check if the same dependency with another update type already exists in the group
			existingDependencyIndex := slices.IndexFunc(updateGroups[idx].Dependencies, func(d *common.DependencyWithUpdate) bool {
				return d.Dependency == dependency
			})
			// If it does, abort
			if existingDependencyIndex >= 0 {
				return fmt.Errorf("conflicting updates found for dependency '%s' in group '%s'", dependency.Name, branchName)
			}

			// Else just add the dependency to the existing group
			updateGroups[idx].Dependencies = append(updateGroups[idx].Dependencies, dependencyWithUpdate)
			// Merge the labels
			updateGroups[idx].Labels = lo.Uniq(append(updateGroups[idx].Labels, dependency.Labels...))
			// Merge the reviewers
			updateGroups[idx].Reviewers = lo.Uniq(append(updateGroups[idx].Reviewers, dependency.Reviewers...))
		} else {
			// Create the group
			newGroup := &common.UpdateGroup{
				Title:        title,
				BranchName:   branchName,
				Dependencies: []*common.DependencyWithUpdate{dependencyWithUpdate},
				Labels:       dependency.Labels,
				Reviewers:    dependency.Reviewers,
			}
			updateGroups = append(updateGroups, newGroup)
		}
	}
	logger.Info(fmt.Sprintf("Created %d group(s) with dependency updates", len(updateGroups)))

	// Loop thru the groups
	for _, updateGroup := range updateGroups {
		logger.Info(fmt.Sprintf("Processing group '%s' with %d dependencies", updateGroup.Title, len(updateGroup.Dependencies)))

		// Prepare the platform for a new changeset
		logger.Debug("Prepaparing for changes")
		if err := platform.PrepareForChanges(updateGroup); err != nil {
			return err
		}

		// Apply the changes
		for _, dependencyWithUpdate := range updateGroup.Dependencies {
			dependency := dependencyWithUpdate.Dependency
			newRelease := dependencyWithUpdate.NewRelease
			logger.Info(fmt.Sprintf("Updating '%s' from '%s' to '%s'", dependency.Name, dependency.Version, newRelease.VersionString))
			// Get the manager config the for the manager that created the dependency
			managerConfig := projectConfig.GetManagerConfigById(dependency.ManagerInfo.ManagerId)

			// Get the appropriate manager from the config
			manager, err := engine.GetManager(projectConfig, managerConfig.Id, managerConfig.Type, logger)
			if err != nil {
				return err
			}

			// Apply the update to the dependency
			if err := manager.ApplyDependencyUpdate(dependency, newRelease); err != nil {
				return err
			}

			// Run Post-Upgrade replacements
			hasPostUpgradeReplacements := len(dependency.PostUpgradeReplacements) > 0
			if hasPostUpgradeReplacements {
				// Prepare the values for replacements
				replacementValues := map[string]string{
					"version": newRelease.VersionString,
				}
				maps.Copy(replacementValues, newRelease.AdditionalData)
				// Read the file
				fileContentBytes, err := os.ReadFile(dependency.FilePath)
				if err != nil {
					return err
				}
				fileContent := string(fileContentBytes)
				// Apply the replacements
				for _, reStr := range dependency.PostUpgradeReplacements {
					re := regexp.MustCompile(reStr)
					fileContent, _ = common.ReplaceMatchesInRegex(re, fileContent, replacementValues)
				}
				// Write the file with the changes
				if err := os.WriteFile(dependency.FilePath, []byte(fileContent), os.ModePerm); err != nil {
					return err
				}
			}
		}

		// Submit
		logger.Debug("Submitting the changes")
		if err := platform.SubmitChanges(updateGroup); err != nil {
			return err
		}

		// Check if there is a differente to a remote branch
		if isNewOrChanged, err := platform.IsNewOrChanged(updateGroup); err != nil {
			return err
		} else if !isNewOrChanged {
			logger.Info("Branch on remote exists and already has the same changes, skipping publish")
		} else {
			// Publish
			logger.Debug("Publishing the changes")
			if err := platform.PublishChanges(updateGroup); err != nil {
				return err
			}
		}

		// Notify
		if hasProject {
			// Only notify if a project was defined, otherwise we do not know where to notify
			logger.Debug("Notifying the project about the changes")
			if err := platform.NotifyChanges(project, updateGroup); err != nil {
				return err
			}
		}

		// Reset
		logger.Debug("Resetting to the base branch")
		if err := platform.ResetToBase(projectConfig.Platform.BaseBranch); err != nil {
			return err
		}
	}

	// Cleanup the platform (eg. unused PRs/MRs)
	if len(topPriorityRules) > 0 {
		// An exclusive run only knows the selected updates, so the branches of all others would be removed
		logger.Info("Skipping the cleanup of unused branches because of the exclusive flag")
	} else if err := platform.Cleanup(&platforms.PlatformCleanupSettings{
		Project:      project,
		UpdateGroups: updateGroups,
		BaseBranch:   projectConfig.Platform.BaseBranch,
		BranchPrefix: projectConfig.Platform.BranchPrefix,
	}); err != nil {
		return err
	}

	return nil
}
