package managers

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
)

// Needs to be implemented by all managers which are based on the managerBase.
type dependencyExtractor interface {
	// Extracts all dependencies from the content of a file.
	extractDependenciesFromString(fileContent string, filePath string) ([]*common.Dependency, error)
}

// The internal base class for a manager.
type managerBase struct {
	id          string
	managerType config.ManagerType
	logger      *slog.Logger
	impl        dependencyExtractor
	settings    *common.ManagerSettings
}

func newManagerBase(id string, managerType config.ManagerType, settings *common.ManagerSettings) *managerBase {
	return &managerBase{
		id:          id,
		managerType: managerType,
		logger:      settings.Logger.With(slog.String("manager", id)),
		settings:    settings,
	}
}

// The constructors for all manager types.
var managerConstructors = map[config.ManagerType]func(id string, settings *common.ManagerSettings) common.IManager{
	config.MANAGER_TYPE_DEVCONTAINER:   NewDevcontainerManager,
	config.MANAGER_TYPE_DOCKER_COMPOSE: NewDockerComposeManager,
	config.MANAGER_TYPE_DOCKERFILE:     NewDockerfileManager,
	config.MANAGER_TYPE_GOMOD:          NewGoModManager,
	config.MANAGER_TYPE_HELM:           NewHelmManager,
	config.MANAGER_TYPE_INLINE:         NewInlineManager,
	config.MANAGER_TYPE_KUBERNETES:     NewKubernetesManager,
	config.MANAGER_TYPE_REGEX:          NewRegexManager,
	config.MANAGER_TYPE_NPM:            NewNpmManager,
}

func GetManager(id string, managerType config.ManagerType, settings *common.ManagerSettings) (common.IManager, error) {
	if constructor, ok := managerConstructors[managerType]; ok {
		return constructor(id, settings), nil
	}
	return nil, fmt.Errorf("no manager defined for type '%s'", managerType)
}

func (manager *managerBase) Id() string {
	return manager.id
}

func (manager *managerBase) Type() config.ManagerType {
	return manager.managerType
}

func (manager *managerBase) Settings() *common.ManagerSettings {
	return manager.settings
}

// Extracts all dependencies from the given file.
func (manager *managerBase) ExtractDependencies(filePath string) ([]*common.Dependency, error) {
	fileContentBytes, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	return manager.impl.extractDependenciesFromString(string(fileContentBytes), filePath)
}

// Applies the update by replacing the version in the file. Managers which need a different handling can overwrite this.
func (manager *managerBase) ApplyDependencyUpdate(dependency *common.Dependency, newRelease *common.ReleaseInfo) error {
	return replaceDependencyVersionInFileWithCheck(dependency, newRelease, manager.impl.extractDependenciesFromString)
}

// Creates a new dependency some fields prefilled.
func (manager *managerBase) newDependency(name string, datasource config.DatasourceType, version string, filePath string) *common.Dependency {
	return &common.Dependency{
		Name:       name,
		Datasource: datasource,
		Version:    version,
		FilePath:   filePath,
		ManagerInfo: &common.ManagerInfo{
			ManagerId: manager.id,
		},
		AdditionalData: map[string]string{},
	}
}

// Creates a new dependency for the given Docker image and handles the digest and "latest" or missing tags.
func (manager *managerBase) newDockerDependency(image string, filePath string) *common.Dependency {
	name, tag, digest := splitDockerDependency(image)
	dependency := manager.newDependency(name, config.DATASOURCE_TYPE_DOCKER, tag, filePath)
	dependency.Digest = digest
	if digest != "" && tag == "" {
		// Without a tag, it is not known which version or digest would be the correct update
		dependency.Skip = common.TruePtr
		dependency.SkipReason = "Only a digest but no tag is set"
	} else if digest != "" {
		setSkipVersionCheckIfVersionMatchesKeyword(dependency, "latest")
	} else {
		// Without digest and with latest only, we cannot update
		setSkipIfVersionMatchesKeyword(dependency, "latest")
	}
	return dependency
}
