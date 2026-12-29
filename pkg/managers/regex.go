package managers

import (
	"fmt"
	"regexp"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/roemer/gonovate/pkg/presets"
)

type RegexManager struct {
	*managerBase
}

func NewRegexManager(id string, settings *common.ManagerSettings) common.IManager {
	manager := &RegexManager{
		managerBase: newManagerBase(id, config.MANAGER_TYPE_REGEX, settings),
	}
	manager.impl = manager
	return manager
}

////////////////////////////////////////////////////////////
// Internal
////////////////////////////////////////////////////////////

// Extract dependencies from a given string by searching for the regexes.
func (manager *RegexManager) extractDependenciesFromString(fileContent string, filePath string) ([]*common.Dependency, error) {
	// Precompile the regexes from the manager settings
	precompiledRegexList := []*regexp.Regexp{}
	for _, regStr := range manager.settings.RegexManagerSettings.MatchStrings {
		resolvedMatchString, err := presets.ResolveMatchString(regStr, manager.settings.RegexManagerSettings.MatchStringPresets)
		if err != nil {
			return nil, err
		}
		regex, err := regexp.Compile(resolvedMatchString)
		if err != nil {
			return nil, err
		}
		precompiledRegexList = append(precompiledRegexList, regex)
	}
	manager.logger.Debug(fmt.Sprintf("Found %d match pattern(s) to process", len(precompiledRegexList)))

	// Prepare a slice to collect all found dependencies
	foundDependencies := []*common.Dependency{}

	// Loop thru all regex patterns
	for _, regex := range precompiledRegexList {
		for _, match := range common.FindAllNamedMatchesWithIndex(regex, fileContent, false, -1) {
			newDependency := manager.newDependency("", "", "", filePath)
			if err := applyMatchToDependency(newDependency, match); err != nil {
				return nil, err
			}
			foundDependencies = append(foundDependencies, newDependency)
		}
	}

	// Return the found dependencies
	return foundDependencies, nil
}
