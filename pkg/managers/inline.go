package managers

import (
	"encoding/json"
	"fmt"
	"regexp"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/roemer/gonovate/pkg/presets"
)

type InlineManager struct {
	*managerBase
}

func NewInlineManager(id string, settings *common.ManagerSettings) common.IManager {
	manager := &InlineManager{
		managerBase: newManagerBase(id, config.MANAGER_TYPE_INLINE, settings),
	}
	manager.impl = manager
	return manager
}

////////////////////////////////////////////////////////////
// Internal
////////////////////////////////////////////////////////////

// Extract dependencies from a given string by searching for markers
func (manager *InlineManager) extractDependenciesFromString(fileContent string, filePath string) ([]*common.Dependency, error) {
	// Prepare the marker regex which searches the file for the inline markers
	markerRegex := regexp.MustCompile("(?m)^[[:blank:]]*[/#*`'<!-{]+ gonovate: (.+)\\s*$")

	// Prepare a slice to collect all found dependencies
	foundDependencies := []*common.Dependency{}

	// Search for the markers
	markerMatches := markerRegex.FindAllStringSubmatchIndex(fileContent, -1)
	indexOffset := 0
	for _, markerMatch := range markerMatches {
		markerStart := markerMatch[2] + indexOffset
		markerEnd := markerMatch[3] + indexOffset
		configStr := fileContent[markerStart:markerEnd]

		// Get the config for the marker
		inlineConfig := &inlineManagerConfig{}
		if err := json.Unmarshal([]byte(configStr), inlineConfig); err != nil {
			return nil, fmt.Errorf("failed parsing marker config at position %d: %w", markerStart, err)
		}

		// Build the regex that was defined in the marker
		resolvedMatchString, err := presets.ResolveMatchString(inlineConfig.MatchString, manager.settings.RegexManagerSettings.MatchStringPresets)
		if err != nil {
			return nil, err
		}
		newReg, err := regexp.Compile(resolvedMatchString)
		if err != nil {
			return nil, fmt.Errorf("invalid regex in marker at position %d: %w", markerStart, err)
		}
		// Search the file content after the line of the marker with this new regex and process the first match only
		contentSearchStart := min(markerEnd+1, len(fileContent))
		match := common.FindNamedMatchesWithIndex(newReg, fileContent[contentSearchStart:], false)
		if match == nil {
			return nil, fmt.Errorf("regex defined in marker at position %d did not match anything", markerStart)
		}

		// Build the dependency with the values from the marker, values from the match have priority
		newDependency := manager.newDependency(inlineConfig.DependencyName, inlineConfig.Datasource, "", filePath)
		newDependency.Versioning = inlineConfig.Versioning
		newDependency.UpdateTypes = inlineConfig.UpdateTypes
		newDependency.ExtractVersion = inlineConfig.ExtractVersion
		if err := applyMatchToDependency(newDependency, match); err != nil {
			return nil, err
		}

		// Add the dependency
		foundDependencies = append(foundDependencies, newDependency)
	}

	// Return the found dependencies
	return foundDependencies, nil
}

type inlineManagerConfig struct {
	DependencyName string                `json:"dependencyName"`
	Datasource     config.DatasourceType `json:"datasource"`
	MatchString    string                `json:"matchString"`
	Versioning     string                `json:"versioning"`
	UpdateTypes    []config.UpdateType   `json:"updateTypes"`
	ExtractVersion string                `json:"extractVersion"`
}
