package managers

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/adhocore/jsonc"
	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
)

type DevcontainerManager struct {
	*managerBase
}

func NewDevcontainerManager(id string, settings *common.ManagerSettings) common.IManager {
	manager := &DevcontainerManager{
		managerBase: newManagerBase(id, config.MANAGER_TYPE_DEVCONTAINER, settings),
	}
	manager.impl = manager
	return manager
}

////////////////////////////////////////////////////////////
// Internal
////////////////////////////////////////////////////////////

func (manager *DevcontainerManager) extractDependenciesFromString(jsonContent string, filePath string) ([]*common.Dependency, error) {
	// devcontainer.json files are jsonc/json5, so convert it to json first
	j := jsonc.New()
	strippedJson := j.StripS(jsonContent)

	// Parse the file
	inlineConfig := &devcontainerData{}
	if err := json.Unmarshal([]byte(strippedJson), inlineConfig); err != nil {
		return nil, fmt.Errorf("failed parsing devcontainer config: %w", err)
	}

	// A slice to collect all found dependencies
	foundDependencies := []*common.Dependency{}

	// Search for an image dependency
	if inlineConfig.Image != "" {
		newDependency := manager.newDockerDependency(inlineConfig.Image, filePath)
		newDependency.Type = "image"
		foundDependencies = append(foundDependencies, newDependency)
	}

	// Search for features and dependencies inside features
	for _, feature := range slices.Sorted(maps.Keys(inlineConfig.Features)) {
		dependenciesInsideFeature := inlineConfig.Features[feature]
		// Create the feature dependency (features currently cannot contain digests, but might in the future)
		featureDependency := manager.newDockerDependency(feature, filePath)
		featureDependency.Type = "feature"
		foundDependencies = append(foundDependencies, featureDependency)

		if len(dependenciesInsideFeature) == 0 {
			// This feature has no dependencies inside, so skip further processing
			continue
		}

		// Search for the feature and property in the settings
		if manager.settings.DevcontainerManagerSettings == nil {
			manager.logger.Debug("Manager has no settings for features, skipping dependencies")
			continue
		}
		featureSettings, ok := manager.settings.DevcontainerManagerSettings.FeatureDependencies[featureDependency.Name]
		if !ok {
			manager.logger.Debug(fmt.Sprintf("Feature '%s' has no settings, skipping dependencies", featureDependency.Name))
			continue
		}

		// Process the dependencies inside the feature
		for _, property := range slices.Sorted(maps.Keys(dependenciesInsideFeature)) {
			propertyValue := dependenciesInsideFeature[property]
			// Filter out properties with values that are not strings
			if propertyString, ok := propertyValue.(string); !ok {
				continue
			} else {
				// Search for a setting with the same property name
				idx := slices.IndexFunc(featureSettings, func(d *config.DevcontainerFeatureDependency) bool { return d.Property == property })
				if idx < 0 {
					manager.logger.Debug(fmt.Sprintf("Dependency in feature for property '%s' has no settings", property))
					continue
				}
				featureDependency := featureSettings[idx]
				newDependencyInsideFeature := manager.newDependency(featureDependency.DependencyName, featureDependency.Datasource, propertyString, filePath)
				newDependencyInsideFeature.Type = "dependency"
				setSkipIfVersionMatchesKeyword(newDependencyInsideFeature, "latest", "none")
				foundDependencies = append(foundDependencies, newDependencyInsideFeature)
			}
		}
	}

	return foundDependencies, nil
}

type devcontainerData struct {
	Image    string                            `json:"image"`
	Features map[string]map[string]interface{} `json:"features"`
}
