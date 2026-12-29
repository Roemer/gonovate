package managers

import (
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

	// Build the expected result: Only this dependency is changed, others with the same name stay as they are
	expectedDependencies, err := extractDependenciesFunc(fileContent, dependency.FilePath)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(expectedDependencies, func(d *common.Dependency) bool {
		// The registry urls of the dependency can contain additional urls from rules
		return d.Name == dependency.Name && d.Type == dependency.Type && d.Version == dependency.Version && d.Digest == dependency.Digest &&
			lo.Every(dependency.RegistryUrls, d.RegistryUrls)
	})
	if index < 0 {
		return fmt.Errorf("failed to find dependency '%s'", dependency.Name)
	}
	expectedDependencies[index].Version = newRelease.VersionString
	expectedDependencies[index].Digest = newDigest
	expectedKeys := getSortedDependencyKeys(expectedDependencies, dependency.Name)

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
		newDependencies, err := extractDependenciesFunc(tempContent, dependency.FilePath)
		if err != nil {
			return err
		}
		if slices.Equal(getSortedDependencyKeys(newDependencies, dependency.Name), expectedKeys) {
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

// Returns comparable keys of all dependencies with the given name, independent of their order.
func getSortedDependencyKeys(dependencies []*common.Dependency, name string) []string {
	keys := []string{}
	for _, d := range dependencies {
		if d.Name == name {
			keys = append(keys, fmt.Sprintf("%q %q %q %q", d.Type, d.Version, d.Digest, d.RegistryUrls))
		}
	}
	slices.Sort(keys)
	return keys
}
