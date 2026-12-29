package managers

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
)

// Matches FROM instructions with the optional platform, the image and the optional stage name.
var dockerFromRegex = regexp.MustCompile(`(?m)^FROM[ \t]+(?:--platform=(\S+)[ \t]+)?(\S+)(?:[ \t]+(?i:AS)[ \t]+(\S+))?`)

type DockerfileManager struct {
	*managerBase
}

func NewDockerfileManager(id string, settings *common.ManagerSettings) common.IManager {
	manager := &DockerfileManager{
		managerBase: newManagerBase(id, config.MANAGER_TYPE_DOCKERFILE, settings),
	}
	manager.impl = manager
	return manager
}

func (manager *DockerfileManager) ExtractDependencies(filePath string) ([]*common.Dependency, error) {
	// Read the entire file
	fileContentBytes, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	// Extract the dependencies from the string
	return manager.extractDependenciesFromString(string(fileContentBytes), filePath)
}

func (manager *DockerfileManager) ApplyDependencyUpdate(dependency *common.Dependency, newRelease *common.ReleaseInfo) error {
	return replaceDependencyVersionInFileWithCheck(dependency, newRelease, manager.extractDependenciesFromString)
}

////////////////////////////////////////////////////////////
// Internal
////////////////////////////////////////////////////////////

func (manager *DockerfileManager) extractDependenciesFromString(fileContent string, filePath string) ([]*common.Dependency, error) {
	// A slice to collect all found dependencies
	foundDependencies := []*common.Dependency{}
	// Names that do not reference an image: the reserved "scratch" and all previous stages (case-insensitive)
	nonImages := []string{"scratch"}

	for _, match := range dockerFromRegex.FindAllStringSubmatch(fileContent, -1) {
		platform, image, stage := match[1], match[2], match[3]
		isImage := !slices.Contains(nonImages, strings.ToLower(image))
		if stage != "" {
			nonImages = append(nonImages, strings.ToLower(stage))
		}
		if !isImage {
			continue
		}
		if strings.Contains(image, "$") {
			manager.logger.Debug(fmt.Sprintf("Skipping image '%s' as it contains variables", image))
			continue
		}

		name, tag, digest := splitDockerDependency(image)
		newDependency := manager.newDependency(name, config.DATASOURCE_TYPE_DOCKER, tag, filePath)
		if platform != "" {
			newDependency.AdditionalData["platform"] = platform
		}
		if digest != "" {
			newDependency.Digest = digest
			setSkipVersionCheckIfVersionMatchesKeyword(newDependency, "latest")
		} else {
			// Without digest and with latest only, we cannot update
			setSkipIfVersionMatchesKeyword(newDependency, "latest")
		}
		foundDependencies = append(foundDependencies, newDependency)
	}

	// Return the found dependencies
	return foundDependencies, nil
}
