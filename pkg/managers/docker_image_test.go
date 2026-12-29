package managers

import (
	"fmt"
	"log/slog"
	"testing"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// All managers must handle tags and digests of Docker images in the same way.
func TestDockerImages(t *testing.T) {
	for _, file := range []struct {
		managerType    config.ManagerType
		content        string
		dependencyType string
	}{
		{config.MANAGER_TYPE_DEVCONTAINER, `{"image": "%s"}`, "image"},
		{config.MANAGER_TYPE_DEVCONTAINER, `{"features": {"%s": {}}}`, "feature"},
		{config.MANAGER_TYPE_DOCKER_COMPOSE, "services:\n  a:\n    image: %s\n", ""},
		{config.MANAGER_TYPE_DOCKERFILE, "FROM %s\n", ""},
		{config.MANAGER_TYPE_KUBERNETES, "spec:\n  template:\n    spec:\n      containers:\n        - image: %s\n", ""},
	} {
		for _, tt := range []struct {
			image            string
			version          string
			digest           string
			skip             *bool
			skipVersionCheck *bool
		}{
			{"foo/bar:1.0", "1.0", "", nil, nil},
			{"foo/bar:1.0@sha256:aa", "1.0", "sha256:aa", nil, nil},
			{"foo/bar", "latest", "", common.TruePtr, nil},
			{"foo/bar:latest", "latest", "", common.TruePtr, nil},
			{"foo/bar:latest@sha256:aa", "latest", "sha256:aa", nil, common.TruePtr},
			{"foo/bar@sha256:aa", "", "sha256:aa", common.TruePtr, nil},
		} {
			t.Run(fmt.Sprintf("%s %s %s", file.managerType, file.dependencyType, tt.image), func(t *testing.T) {
				manager, err := GetManager("id", file.managerType, &common.ManagerSettings{Logger: slog.New(slog.DiscardHandler)})
				require.NoError(t, err)
				dependencies, err := manager.(dependencyExtractor).extractDependenciesFromString(fmt.Sprintf(file.content, tt.image), "file")
				require.NoError(t, err)
				require.Len(t, dependencies, 1)
				dependency := dependencies[0]
				assert.Equal(t, "foo/bar", dependency.Name)
				assert.Equal(t, config.DATASOURCE_TYPE_DOCKER, dependency.Datasource)
				assert.Equal(t, file.dependencyType, dependency.Type)
				assert.Equal(t, tt.version, dependency.Version)
				assert.Equal(t, tt.digest, dependency.Digest)
				assert.Equal(t, tt.skip, dependency.Skip)
				assert.Equal(t, tt.skip != nil, dependency.SkipReason != "")
				assert.Equal(t, tt.skipVersionCheck, dependency.SkipVersionCheck)
			})
		}
	}
}
