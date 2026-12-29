package managers

import (
	"cmp"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApplyDependencyUpdateWithSameName(t *testing.T) {
	tests := []struct {
		name        string
		managerType config.ManagerType
		content     string
		// Selects the dependencies to update
		selector func(dependency *common.Dependency) bool
		release  common.ReleaseInfo
		expected string
	}{
		{
			name:        "same version",
			managerType: config.MANAGER_TYPE_DOCKER_COMPOSE,
			content:     "services:\n  a:\n    image: foo:1.0\n  b:\n    image: foo:1.0\n",
			selector:    func(d *common.Dependency) bool { return true },
			release:     common.ReleaseInfo{VersionString: "2.0"},
			expected:    "services:\n  a:\n    image: foo:2.0\n  b:\n    image: foo:2.0\n",
		},
		{
			name:        "different versions",
			managerType: config.MANAGER_TYPE_DOCKER_COMPOSE,
			content:     "services:\n  a:\n    image: foo:1.0\n  b:\n    image: foo:1.5\n",
			selector:    func(d *common.Dependency) bool { return true },
			release:     common.ReleaseInfo{VersionString: "2.0"},
			expected:    "services:\n  a:\n    image: foo:2.0\n  b:\n    image: foo:2.0\n",
		},
		{
			name:        "one already up to date",
			managerType: config.MANAGER_TYPE_DOCKER_COMPOSE,
			content:     "# foo 1.0\nservices:\n  a:\n    image: foo:2.0\n  b:\n    image: foo:1.0\n",
			selector:    func(d *common.Dependency) bool { return d.Version == "1.0" },
			release:     common.ReleaseInfo{VersionString: "2.0"},
			expected:    "# foo 1.0\nservices:\n  a:\n    image: foo:2.0\n  b:\n    image: foo:2.0\n",
		},
		{
			name:        "digest only",
			managerType: config.MANAGER_TYPE_DOCKER_COMPOSE,
			content:     "# latest@sha256:aa\nservices:\n  a:\n    image: foo:latest@sha256:aa\n",
			selector:    func(d *common.Dependency) bool { return true },
			release:     common.ReleaseInfo{VersionString: "latest", Digest: "sha256:bb"},
			expected:    "# latest@sha256:aa\nservices:\n  a:\n    image: foo:latest@sha256:bb\n",
		},
		{
			name:        "version is part of the name",
			managerType: config.MANAGER_TYPE_DOCKER_COMPOSE,
			content:     "services:\n  a:\n    image: python3:3\n",
			selector:    func(d *common.Dependency) bool { return true },
			release:     common.ReleaseInfo{VersionString: "4"},
			expected:    "services:\n  a:\n    image: python3:4\n",
		},
		{
			name:        "same chart in different registries",
			managerType: config.MANAGER_TYPE_HELM,
			content:     "dependencies:\n  - name: foo\n    version: 1.0.0\n    repository: https://a.example\n  - name: foo\n    version: 1.0.0\n    repository: https://b.example\n",
			selector:    func(d *common.Dependency) bool { return d.RegistryUrls[0] == "https://b.example" },
			release:     common.ReleaseInfo{VersionString: "2.0.0"},
			expected:    "dependencies:\n  - name: foo\n    version: 1.0.0\n    repository: https://a.example\n  - name: foo\n    version: 2.0.0\n    repository: https://b.example\n",
		},
		{
			name:        "shared with a yaml anchor",
			managerType: config.MANAGER_TYPE_DOCKER_COMPOSE,
			content:     "services:\n  a:\n    image: &img foo:1.0\n  b:\n    image: *img\n  c:\n    image: foo:1.0\n",
			selector:    func(d *common.Dependency) bool { return true },
			release:     common.ReleaseInfo{VersionString: "2.0"},
			expected:    "services:\n  a:\n    image: &img foo:2.0\n  b:\n    image: *img\n  c:\n    image: foo:2.0\n",
		},
		{
			name:        "shared with a yaml merge key",
			managerType: config.MANAGER_TYPE_DOCKER_COMPOSE,
			content:     "x-base: &base\n  image: foo:1.0@sha256:aa\nservices:\n  a:\n    <<: *base\n  b:\n    <<: *base\n",
			selector:    func(d *common.Dependency) bool { return true },
			release:     common.ReleaseInfo{VersionString: "2.0", Digest: "sha256:bb"},
			expected:    "x-base: &base\n  image: foo:2.0@sha256:bb\nservices:\n  a:\n    <<: *base\n  b:\n    <<: *base\n",
		},
		{
			name:        "name from a rule",
			managerType: config.MANAGER_TYPE_REGEX,
			content:     "# 1.0\nversion=1.0\nversion=1.5\n",
			selector:    func(d *common.Dependency) bool { return true },
			release:     common.ReleaseInfo{VersionString: "2.0"},
			expected:    "# 1.0\nversion=2.0\nversion=2.0\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			manager, err := GetManager("id", tt.managerType, &common.ManagerSettings{
				Logger:               slog.New(slog.DiscardHandler),
				RegexManagerSettings: &common.RegexManagerSettings{MatchStrings: []string{`version=(?P<version>\S+)`}},
			})
			require.NoError(t, err)
			filePath := filepath.Join(t.TempDir(), "file")
			// Repeat it, as the result must not depend on the random order of maps
			for range 50 {
				require.NoError(t, os.WriteFile(filePath, []byte(tt.content), 0o600))
				dependencies, err := manager.ExtractDependencies(filePath)
				require.NoError(t, err)
				for _, dependency := range dependencies {
					// Simulate a rule which sets the name
					dependency.Name = cmp.Or(dependency.Name, "foo")
					if tt.selector(dependency) {
						require.NoError(t, manager.ApplyDependencyUpdate(dependency, &tt.release))
					}
				}
				content, err := os.ReadFile(filePath)
				require.NoError(t, err)
				require.Equal(t, tt.expected, string(content))
			}
		})
	}
}

func TestExtractDependenciesInStableOrder(t *testing.T) {
	for managerType, content := range map[config.ManagerType]string{
		config.MANAGER_TYPE_DOCKER_COMPOSE: `{"services": {"c": {"image": "c:1"}, "a": {"image": "a:1"}, "b": {"image": "b:1"}}}`,
		config.MANAGER_TYPE_DEVCONTAINER:   `{"features": {"c:1": {}, "a:1": {}, "b:1": {}}}`,
		config.MANAGER_TYPE_NPM:            `{"dependencies": {"c": "1", "a": "1", "b": "1"}}`,
	} {
		t.Run(string(managerType), func(t *testing.T) {
			manager, err := GetManager("id", managerType, &common.ManagerSettings{Logger: slog.New(slog.DiscardHandler)})
			require.NoError(t, err)
			filePath := filepath.Join(t.TempDir(), "file")
			require.NoError(t, os.WriteFile(filePath, []byte(content), 0o600))
			for range 50 {
				dependencies, err := manager.ExtractDependencies(filePath)
				require.NoError(t, err)
				names := []string{}
				for _, dependency := range dependencies {
					names = append(names, dependency.Name)
				}
				assert.Equal(t, []string{"a", "b", "c"}, names)
			}
		})
	}
}

func TestSplitDockerDependency(t *testing.T) {
	for _, tt := range []struct{ input, image, tag, digest string }{
		{"foo", "foo", "latest", ""},
		{"foo:1.0", "foo", "1.0", ""},
		{"foo@sha256:aa", "foo", "", "sha256:aa"},
		{"foo:1.0@sha256:aa", "foo", "1.0", "sha256:aa"},
		{"registry.local/org/foo:1.0", "registry.local/org/foo", "1.0", ""},
		// Registry with a port
		{"localhost:5000/foo", "localhost:5000/foo", "latest", ""},
		{"localhost:5000/foo:1.0", "localhost:5000/foo", "1.0", ""},
		{"localhost:5000/org/foo@sha256:aa", "localhost:5000/org/foo", "", "sha256:aa"},
		{"localhost:5000/org/foo:1.0@sha256:aa", "localhost:5000/org/foo", "1.0", "sha256:aa"},
		// Variables with a default value
		{"foo:${TAG:-1.0}", "foo", "${TAG:-1.0}", ""},
	} {
		t.Run(tt.input, func(t *testing.T) {
			image, tag, digest := splitDockerDependency(tt.input)
			assert.Equal(t, []string{tt.image, tt.tag, tt.digest}, []string{image, tag, digest})
		})
	}
}
