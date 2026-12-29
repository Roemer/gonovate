package engine

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
)

func TestLoadFormats(t *testing.T) {
	files := map[string]string{
		"config.json": `{"ignorePatterns": ["pattern"]}`,
		"config.yaml": "ignorePatterns:\n  - pattern\n",
		"config.yml":  "ignorePatterns:\n  - pattern\n",
		"broken.json": `{"ignorePatterns": `,
		"broken.yaml": "ignorePatterns: [",
	}
	dir := t.TempDir()
	for name, content := range files {
		assert.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}
	server := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer server.Close()

	loader := NewConfigLoader(slog.New(slog.DiscardHandler))
	for name := range files {
		for source, location := range map[string]string{
			"file": "local:" + filepath.Join(dir, name),
			"web":  server.URL + "/" + name + "?query=value",
		} {
			t.Run(source+"/"+name, func(t *testing.T) {
				cfg, err := loader.Load(location)
				if name == "broken.json" || name == "broken.yaml" {
					assert.ErrorContains(t, err, "failed parsing")
					return
				}
				if assert.NoError(t, err) {
					assert.Equal(t, []string{"pattern"}, cfg.IgnorePatterns)
				}
			})
		}
	}
}

func TestLoadEmbeddedPreset(t *testing.T) {
	loader := NewConfigLoader(slog.New(slog.DiscardHandler))
	cfg, err := loader.Load("preset:defaults")
	if assert.NoError(t, err) {
		assert.NotEmpty(t, cfg.Extends)
	}
}

func TestLoadSharedTypes(t *testing.T) {
	files := map[string]string{
		"config.json": `{
			"matchStringPresets": {"key": {"matchString": "value", "parameterDefaults": ["default"]}},
			"rules": [{"managerConfig": {"devcontainerConfig": {"feature": [{"property": "version", "datasource": "docker", "dependencyName": "dep"}]}}}]
		}`,
		"config.yaml": `
matchStringPresets:
  key:
    matchString: value
    parameterDefaults: [default]
rules:
  - managerConfig:
      devcontainerConfig:
        feature:
          - property: version
            datasource: docker
            dependencyName: dep
`,
	}
	for name, content := range files {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), name)
			assert.NoError(t, os.WriteFile(file, []byte(content), 0o600))
			cfg, err := NewConfigLoader(slog.New(slog.DiscardHandler)).Load("local:" + file)
			if !assert.NoError(t, err) {
				return
			}
			assert.Equal(t, &config.MatchStringPreset{MatchString: "value", ParameterDefaults: []string{"default"}}, cfg.MatchStringPresets["key"])
			assert.Equal(t, []*config.DevcontainerFeatureDependency{
				{Property: "version", Datasource: config.DATASOURCE_TYPE_DOCKER, DependencyName: "dep"},
			}, cfg.Rules[0].ManagerConfig.DevcontainerConfig["feature"])
		})
	}
}

func TestLoadInvalidRegex(t *testing.T) {
	for name, content := range map[string]string{
		"managers.json":        `{"rules": [{}, {"matches": {"managers": ["valid", "re:("]}}]}`,
		"dependencyNames.json": `{"rules": [{}, {"matches": {"dependencyNames": ["re:^valid$", "re:("]}}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), name)
			assert.NoError(t, os.WriteFile(file, []byte(content), 0o600))
			_, err := NewConfigLoader(slog.New(slog.DiscardHandler)).Load("local:" + file)
			assert.ErrorContains(t, err, name)
			assert.ErrorContains(t, err, "rule 2")
			assert.ErrorContains(t, err, "'re:('")
		})
	}
}

// The deprecated maxUpdateType must reach the dependency from managers and from rules.
func TestLoadMaxUpdateType(t *testing.T) {
	for name, content := range map[string]string{
		"manager.json": `{"managers": [{"id": "manager", "type": "regex", "dependencyConfig": {"maxUpdateType": "minor"}}]}`,
		"rule.json":    `{"managers": [{"id": "manager", "type": "regex"}], "rules": [{"dependencyConfig": {"maxUpdateType": "minor"}}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), name)
			assert.NoError(t, os.WriteFile(file, []byte(content), 0o600))
			cfg, err := NewConfigLoader(slog.New(slog.DiscardHandler)).Load("local:" + file)
			if !assert.NoError(t, err) {
				return
			}
			dependency := &common.Dependency{Name: "dependency", ManagerInfo: &common.ManagerInfo{ManagerId: "manager"}}
			assert.NoError(t, ApplyToDependency(cfg, dependency))
			assert.Equal(t, []config.UpdateType{config.UPDATE_TYPE_MINOR}, dependency.UpdateTypes)
		})
	}
}
