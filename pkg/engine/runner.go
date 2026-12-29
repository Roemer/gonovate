package engine

import (
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/roemer/gonovate/pkg/platforms"
	"github.com/samber/lo"
)

// Runs the whole process: Fetches the projects, searches for updates and publishes them.
type Runner struct {
	Logger       *slog.Logger
	Config       *config.GonovateConfig
	ConfigLoader *ConfigLoader
	Cache        *common.GonovateCache
	Platform     platforms.IPlatform
	// Optional rules which limit the run to certain managers or dependencies. They have priority over all other rules.
	ExclusiveRules []*config.Rule
}

// Processes all projects from the config.
func (r *Runner) Run() error {
	projects := lo.Map(r.Config.Platform.Projects, func(path string, _ int) *common.Project { return &common.Project{Path: path} })
	if r.isInplace() {
		if r.hasProjects() {
			// Only the first project can be in the current folder
			projects = projects[:1]
		} else {
			// If no project is passed, use a fake project
			projects = append(projects, &common.Project{Path: "local/local"})
		}
	}
	if len(projects) == 0 {
		r.Logger.Warn("No projects found to process")
		return nil
	}
	r.Logger.Info(fmt.Sprintf("Processing %d project(s)", len(projects)))

	for _, project := range projects {
		if err := r.processProject(project); err != nil {
			return err
		}
	}

	r.Logger.Info("Gonovate finished successfully")
	return nil
}

////////////////////////////////////////////////////////////
// Internal
////////////////////////////////////////////////////////////

func (r *Runner) isInplace() bool {
	return lo.FromPtr(r.Config.Platform.Inplace)
}

func (r *Runner) hasProjects() bool {
	return len(r.Config.Platform.Projects) > 0
}

// Processes a single project: Fetches it, searches for updates, publishes them and cleans up afterwards.
func (r *Runner) processProject(project *common.Project) (returnErr error) {
	r.Logger.Info(fmt.Sprintf("Processing project '%s'", project.Path))
	// Prepare the config for the project
	projectConfig := &config.GonovateConfig{}
	projectConfig.MergeWith(r.Config)
	// Fetch the project if needed
	if r.isInplace() {
		r.Logger.Debug("Using inplace project")
	} else {
		r.Logger.Info("Fetching project from platform")
		oldWorkdir, err := os.Getwd()
		if err != nil {
			return err
		}
		if err := r.Platform.FetchProject(project); err != nil {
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
		// Reset the fetched project to the base branch
		if err := r.Platform.ResetToBase(projectConfig.Platform.BaseBranch); err != nil {
			return err
		}
		if err := r.mergeConfigFromProject(projectConfig); err != nil {
			return err
		}
	}

	// Add the exclusive rules after the project config was merged, so nothing can override them
	projectConfig.Rules = append(projectConfig.Rules, r.ExclusiveRules...)

	// Saveguard: Branch prefix cannot be empty to prevent gonovate from deleting all branches
	if projectConfig.Platform.BranchPrefix == "" {
		return fmt.Errorf("empty branch prefix not allowed")
	}

	dependencies, err := r.collectDependencies(projectConfig)
	if err != nil {
		return err
	}
	updates, err := r.findUpdates(projectConfig, dependencies)
	if err != nil {
		return err
	}
	updateGroups, err := groupUpdates(projectConfig.Platform, updates)
	if err != nil {
		return err
	}
	r.Logger.Info(fmt.Sprintf("Created %d group(s) with dependency updates", len(updateGroups)))
	for _, updateGroup := range updateGroups {
		if err := r.processGroup(projectConfig, project, updateGroup); err != nil {
			return err
		}
	}

	// Cleanup the platform (eg. unused PRs/MRs)
	if len(r.ExclusiveRules) > 0 {
		// An exclusive run only knows the selected updates, so the branches of all others would be removed
		r.Logger.Info("Skipping the cleanup of unused branches because of the exclusive flag")
		return nil
	}
	return r.Platform.Cleanup(&platforms.PlatformCleanupSettings{
		Project:      project,
		UpdateGroups: updateGroups,
		BaseBranch:   projectConfig.Platform.BaseBranch,
		BranchPrefix: projectConfig.Platform.BranchPrefix,
	})
}

// If the project in the current folder has its own config file, merge it into the given config.
func (r *Runner) mergeConfigFromProject(projectConfig *config.GonovateConfig) error {
	foundPath, err := HasProjectConfig()
	if err != nil || foundPath == "" {
		return err
	}
	projectConfigFromFile, err := r.ConfigLoader.Load(foundPath)
	if err != nil {
		return err
	}
	baseBranch := projectConfig.Platform.BaseBranch
	projectConfig.MergeWith(projectConfigFromFile)
	// Sanitize some settings
	if baseBranch != projectConfig.Platform.BaseBranch {
		r.Logger.Warn("Base branch cannot change after fetching a project")
		// Reset the base branch
		projectConfig.Platform.BaseBranch = baseBranch
	}
	return nil
}

// Collects the dependencies from all enabled managers.
func (r *Runner) collectDependencies(projectConfig *config.GonovateConfig) ([]*common.Dependency, error) {
	// Warn when no managers are defined but continue (to perform the cleanup)
	if len(projectConfig.Managers) == 0 {
		r.Logger.Warn("No managers found to process")
	}

	allDependencies := []*common.Dependency{}
	r.Logger.Info(fmt.Sprintf("Searching for dependencies in %d manager(s)", len(projectConfig.Managers)))
	for _, managerConfig := range projectConfig.Managers {
		// Get the appropriate manager from the config
		manager, err := GetManager(projectConfig, managerConfig.Id, managerConfig.Type, r.Logger)
		if err != nil {
			return nil, err
		}

		// Skip the manager if it is disabled
		if lo.FromPtr(manager.Settings().Disabled) {
			r.Logger.Info(fmt.Sprintf("Manager '%s': Skip as it is disabled", manager.Id()))
			continue
		}
		r.Logger.Info(fmt.Sprintf("Processing Manager '%s' (%s)", manager.Id(), manager.Type()))

		// Search for the files relevant for the manager
		managerFilePatterns := manager.Settings().FilePatterns
		r.Logger.Debug(fmt.Sprintf("Searching files with %d pattern(s)", len(managerFilePatterns)))
		matchingFiles, err := common.SearchFiles(".", managerFilePatterns, projectConfig.IgnorePatterns)
		if err != nil {
			return nil, err
		}
		r.Logger.Debug(fmt.Sprintf("Found %d matching file(s)", len(matchingFiles)))

		// Loop thru the files and collect the dependencies
		dependenciesInManager := []*common.Dependency{}
		for _, matchingFile := range matchingFiles {
			r.Logger.Debug(fmt.Sprintf("Processing file '%s'", matchingFile))
			currDependencies, err := manager.ExtractDependencies(matchingFile)
			if err != nil {
				return nil, err
			}
			r.Logger.Debug(fmt.Sprintf("Found %d dependencies in file", len(currDependencies)))
			dependenciesInManager = append(dependenciesInManager, currDependencies...)
		}
		r.Logger.Info(fmt.Sprintf("Found %d dependencies in manager", len(dependenciesInManager)))
		allDependencies = append(allDependencies, dependenciesInManager...)
	}
	r.Logger.Info(fmt.Sprintf("Found %d dependencies in total", len(allDependencies)))
	return allDependencies, nil
}

// Applies the config to the dependencies and searches for their updates.
func (r *Runner) findUpdates(projectConfig *config.GonovateConfig, dependencies []*common.Dependency) ([]*common.DependencyWithUpdate, error) {
	r.Logger.Info("Searching for dependency updates")
	updates := []*common.DependencyWithUpdate{}
	for _, dependency := range dependencies {
		r.Logger.Info(fmt.Sprintf("Processing dependency '%s' (%s) from %s with version %s", dependency.Name, dependency.Datasource, dependency.ManagerInfo.ManagerId, dependency.Version))
		// Apply the config to the dependency
		if err := ApplyToDependency(projectConfig, dependency); err != nil {
			return nil, err
		}

		// Skip the dependency if it was disabled
		if lo.FromPtr(dependency.Skip) {
			reason := ""
			if dependency.SkipReason != "" {
				reason = " Reason: " + dependency.SkipReason
			}
			r.Logger.Info(fmt.Sprintf("Skipping dependency.%s", reason))
			continue
		}

		// Lookup the correct datasource
		ds, err := GetDatasource(projectConfig, dependency.Datasource, r.Logger, r.Cache.ReleaseCache)
		if err != nil {
			return nil, err
		}

		// Search for new releases
		newReleases, err := ds.SearchDependencyUpdates(dependency)
		if err != nil {
			return nil, err
		}
		if len(newReleases) > 0 {
			r.Logger.Debug(fmt.Sprintf("Found %d new release(s) for dependency", len(newReleases)))
		}
		for _, newRelease := range newReleases {
			updates = append(updates, &common.DependencyWithUpdate{Dependency: dependency, NewRelease: newRelease})
		}
	}
	r.Logger.Info(fmt.Sprintf("Found %d dependencies with updates", len(updates)))
	return updates, nil
}

// Groups the updates by their branch name.
func groupUpdates(platformConfig *config.PlatformConfig, updates []*common.DependencyWithUpdate) ([]*common.UpdateGroup, error) {
	updateGroups := []*common.UpdateGroup{}
	for _, update := range updates {
		dependency := update.Dependency
		// Build the title
		title, err := common.BuildTitle(&common.TitleBuilderSettings{
			TitleTemplate:  dependency.TitleTemplate,
			DependencyName: dependency.Name,
			GroupName:      dependency.GroupName,
			NewRelease:     update.NewRelease,
		})
		if err != nil {
			return nil, err
		}
		title = platformConfig.CommitMessagePrefix + title
		// Build the branch name
		branchName, err := common.BuildBranchName(&common.BranchNameBuilderSettings{
			BranchNameTemplate: dependency.BranchNameTemplate,
			BaseBranch:         platformConfig.BaseBranch,
			DependencyName:     dependency.Name,
			GroupName:          dependency.GroupName,
			NewRelease:         update.NewRelease,
		})
		if err != nil {
			return nil, err
		}
		branchName = platformConfig.BranchPrefix + branchName

		// Create the group if it does not exist yet
		group, exists := lo.Find(updateGroups, func(g *common.UpdateGroup) bool { return g.BranchName == branchName })
		if !exists {
			updateGroups = append(updateGroups, &common.UpdateGroup{
				Title:        title,
				BranchName:   branchName,
				Dependencies: []*common.DependencyWithUpdate{update},
				Labels:       dependency.Labels,
				Reviewers:    dependency.Reviewers,
			})
			continue
		}

		// Abort if the same dependency with another update type already exists in the group
		if slices.ContainsFunc(group.Dependencies, func(d *common.DependencyWithUpdate) bool { return d.Dependency == dependency }) {
			return nil, fmt.Errorf("conflicting updates found for dependency '%s' in group '%s'", dependency.Name, branchName)
		}
		// Else add it to the existing group
		group.Dependencies = append(group.Dependencies, update)
		group.Labels = lo.Union(group.Labels, dependency.Labels)
		group.Reviewers = lo.Union(group.Reviewers, dependency.Reviewers)
	}
	return updateGroups, nil
}

// Applies all updates of a group and publishes them.
func (r *Runner) processGroup(projectConfig *config.GonovateConfig, project *common.Project, updateGroup *common.UpdateGroup) error {
	r.Logger.Info(fmt.Sprintf("Processing group '%s' with %d dependencies", updateGroup.Title, len(updateGroup.Dependencies)))

	// Prepare the platform for a new changeset
	r.Logger.Debug("Preparing for changes")
	if err := r.Platform.PrepareForChanges(updateGroup); err != nil {
		return err
	}

	// Apply the changes
	for _, update := range updateGroup.Dependencies {
		if err := r.applyUpdate(projectConfig, update.Dependency, update.NewRelease); err != nil {
			return err
		}
	}

	// Submit
	r.Logger.Debug("Submitting the changes")
	if err := r.Platform.SubmitChanges(updateGroup); err != nil {
		return err
	}

	// Check if there is a difference to a remote branch
	if isNewOrChanged, err := r.Platform.IsNewOrChanged(updateGroup); err != nil {
		return err
	} else if !isNewOrChanged {
		r.Logger.Info("Branch on remote exists and already has the same changes, skipping publish")
	} else {
		// Publish
		r.Logger.Debug("Publishing the changes")
		if err := r.Platform.PublishChanges(updateGroup); err != nil {
			return err
		}
	}

	// Only notify if a project was defined, otherwise we do not know where to notify
	if r.hasProjects() {
		r.Logger.Debug("Notifying the project about the changes")
		if err := r.Platform.NotifyChanges(project, updateGroup); err != nil {
			return err
		}
	}

	// Reset
	r.Logger.Debug("Resetting to the base branch")
	return r.Platform.ResetToBase(projectConfig.Platform.BaseBranch)
}

// Applies a single update with the manager that found the dependency.
func (r *Runner) applyUpdate(projectConfig *config.GonovateConfig, dependency *common.Dependency, newRelease *common.ReleaseInfo) error {
	r.Logger.Info(fmt.Sprintf("Updating '%s' from '%s' to '%s'", dependency.Name, dependency.Version, newRelease.VersionString))
	managerConfig := projectConfig.GetManagerConfigById(dependency.ManagerInfo.ManagerId)
	manager, err := GetManager(projectConfig, managerConfig.Id, managerConfig.Type, r.Logger)
	if err != nil {
		return err
	}
	if err := manager.ApplyDependencyUpdate(dependency, newRelease); err != nil {
		return err
	}
	return applyPostUpgradeReplacements(dependency, newRelease)
}

// Replaces further information of the dependency (like hashes) in its file.
func applyPostUpgradeReplacements(dependency *common.Dependency, newRelease *common.ReleaseInfo) error {
	if len(dependency.PostUpgradeReplacements) == 0 {
		return nil
	}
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
	for _, pattern := range dependency.PostUpgradeReplacements {
		regex, err := regexp.Compile(pattern)
		if err != nil {
			return fmt.Errorf("invalid post upgrade replacement for dependency '%s': %w", dependency.Name, err)
		}
		fileContent, _ = common.ReplaceMatchesInRegex(regex, fileContent, replacementValues)
	}
	// Write the file with the changes
	return os.WriteFile(dependency.FilePath, []byte(fileContent), os.ModePerm)
}
