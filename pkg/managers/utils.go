package managers

import (
	"cmp"
	"fmt"
	"os"
	"regexp"
	"slices"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/samber/lo"
)

// Splits a Docker image into separate name, tag and digest. Uses "latest" if no tag is present.
func splitDockerDependency(dependencyString string) (string, string, string) {
	// A tag cannot contain a slash, so a colon followed by a slash belongs to the port of the registry
	dockerImageRegex := regexp.MustCompile("^(?P<image>[^@]+?)(?::(?P<tag>[^@/]+))?(?:@(?P<digest>sha256:.+))?$")
	match := dockerImageRegex.FindStringSubmatch(dependencyString)
	if match == nil {
		return dependencyString, "", ""
	}

	image := match[1]
	tag := match[2]
	digest := match[3]

	if tag == "" && digest == "" {
		tag = "latest"
	}
	return image, tag, digest
}

// This method returns the full Docker version, including a digest if any is given
func getDockerCurrentAndNewFullVersion(dependency *common.Dependency, newRelease *common.ReleaseInfo) (string, string) {
	oldVersion := dependency.Version
	newVersion := newRelease.VersionString
	// Enrich with digest (if any)
	if dependency.HasDigest() {
		oldVersion += "@" + dependency.Digest
		newVersion += "@" + newRelease.Digest
	}
	return oldVersion, newVersion
}

// Skips the dependency if the version matches one of the given keywords.
func setSkipIfVersionMatchesKeyword(dependency *common.Dependency, skipValues ...string) {
	if dependency.Skip == nil || !*dependency.Skip {
		if slices.Contains(skipValues, dependency.Version) {
			dependency.Skip = common.TruePtr
			dependency.SkipReason = fmt.Sprintf("Version is set to '%s'", dependency.Version)
		}
	}
}

// Skips the version check for the given dependency version machtes one of the keywords.
func setSkipVersionCheckIfVersionMatchesKeyword(dependency *common.Dependency, skipValues ...string) {
	if dependency.SkipVersionCheck == nil || !*dependency.SkipVersionCheck {
		if slices.Contains(skipValues, dependency.Version) {
			dependency.SkipVersionCheck = common.TruePtr
		}
	}
}

// Sets the fields of the dependency to the values from the named groups of a match. Only the version is mandatory.
func applyMatchToDependency(dependency *common.Dependency, match map[string][]*common.CapturedGroup) error {
	version, ok := match["version"]
	if !ok {
		return fmt.Errorf("the field 'version' did not match")
	}
	dependency.Version = version[0].Value
	if datasource, ok := match["datasource"]; ok {
		dependency.Datasource = config.DatasourceType(datasource[0].Value)
	}
	if dependencyName, ok := match["dependencyName"]; ok {
		dependency.Name = dependencyName[0].Value
	}
	if versioning, ok := match["versioning"]; ok {
		dependency.Versioning = versioning[0].Value
	}
	if updateTypes, ok := match["updateTypes"]; ok {
		dependency.UpdateTypes = lo.Map(updateTypes, func(updateType *common.CapturedGroup, _ int) config.UpdateType {
			return config.UpdateType(updateType.Value)
		})
	}
	if extractVersion, ok := match["extractVersion"]; ok {
		dependency.ExtractVersion = extractVersion[0].Value
	}
	return nil
}

// Replaces a dependency version in a file and checks, if the right version was updated and if not, continues replacing the next occurence.
func replaceDependencyVersionInFileWithCheck(dependency *common.Dependency, newRelease *common.ReleaseInfo, extractDependenciesFunc func(fileContent string, filePath string) ([]*common.Dependency, error)) error {
	// Read the file
	fileContentBytes, err := os.ReadFile(dependency.FilePath)
	if err != nil {
		return err
	}
	fileContent := string(fileContentBytes)

	// Set the strings to search and replace
	oldString := dependency.Version
	newString := newRelease.VersionString
	newDigest := dependency.Digest

	// Handle docker dependency which can have a digest
	if dependency.Datasource == config.DATASOURCE_TYPE_DOCKER {
		oldFullVersion, newFullVersion := getDockerCurrentAndNewFullVersion(dependency, newRelease)
		oldString = oldFullVersion
		newString = newFullVersion
		if dependency.HasDigest() {
			newDigest = newRelease.Digest
		}
	}

	// Get the current dependencies and search for the one to update
	extractDependencies := func(fileContent string) ([]*common.Dependency, error) {
		dependencies, err := extractDependenciesFunc(fileContent, dependency.FilePath)
		for _, d := range dependencies {
			// The name is empty in the file if it is set by a rule
			d.Name = cmp.Or(d.Name, dependency.Name)
		}
		return dependencies, err
	}
	currentDependencies, err := extractDependencies(fileContent)
	if err != nil {
		return err
	}
	findDependency := func(version string, digest string) (*common.Dependency, bool) {
		return lo.Find(currentDependencies, func(d *common.Dependency) bool {
			// The registry urls of the dependency can contain additional urls from rules
			return d.Name == dependency.Name && d.Type == dependency.Type && d.Version == version && d.Digest == digest &&
				lo.Every(dependency.RegistryUrls, d.RegistryUrls)
		})
	}
	currentDependency, found := findDependency(dependency.Version, dependency.Digest)
	if !found {
		if _, alreadyUpdated := findDependency(newRelease.VersionString, newDigest); alreadyUpdated {
			// Multiple dependencies can share the same text (eg. with yaml anchors), so it was updated together with another one
			return nil
		}
		return fmt.Errorf("failed to find dependency '%s'", dependency.Name)
	}
	currentKeys := getDependencyKeys(currentDependencies, dependency.Name)
	oldKey := getDependencyKey(currentDependency)
	currentDependency.Version, currentDependency.Digest = newRelease.VersionString, newDigest
	newKey := getDependencyKey(currentDependency)

	// Search for all places where the exact version string is present
	regVersion := regexp.MustCompile(regexp.QuoteMeta(oldString))
	matches := regVersion.FindAllStringIndex(fileContent, -1)
	dependencyUpdated := false
	// Loop thru all the matches, replace one after another and re-check if the correct dependency is updated
	for _, match := range matches {
		matchStart := match[0]
		matchEnd := match[1]
		// Create a new content with the replaced version
		tempContent := fileContent[:matchStart] + newString + fileContent[matchEnd:]

		// Check if the dependency is now updated
		newDependencies, err := extractDependencies(tempContent)
		if err != nil {
			return err
		}
		// This is the case if at least one changed from the old to the new version and all others with the same name stay as they are
		newKeys := getDependencyKeys(newDependencies, dependency.Name)
		changedCount := lo.Count(currentKeys, oldKey) - lo.Count(newKeys, oldKey)
		if changedCount > 0 && lo.ElementsMatch(newKeys, lo.Replace(currentKeys, oldKey, newKey, changedCount)) {
			// If so, set the new content and break out of the loop
			fileContent = tempContent
			dependencyUpdated = true
			break
		}
		// Otherwise continue with the loop and try the next match
	}

	// Throw an error if the dependency could not be updated
	if !dependencyUpdated {
		return fmt.Errorf("failed to update dependency: %s", dependency.Name)
	}

	// Write the file with the changes
	if err := os.WriteFile(dependency.FilePath, []byte(fileContent), os.ModePerm); err != nil {
		return err
	}
	return nil
}

// Returns comparable keys of all dependencies with the given name.
func getDependencyKeys(dependencies []*common.Dependency, name string) []string {
	return lo.FilterMap(dependencies, func(d *common.Dependency, _ int) (string, bool) {
		return getDependencyKey(d), d.Name == name
	})
}

func getDependencyKey(d *common.Dependency) string {
	return fmt.Sprintf("%q %q %q %q", d.Type, d.Version, d.Digest, d.RegistryUrls)
}
