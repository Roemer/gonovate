package managers

import (
	"log/slog"
	"testing"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/stretchr/testify/assert"
)

func TestGetManagerType(t *testing.T) {
	for _, managerType := range []config.ManagerType{
		config.MANAGER_TYPE_DEVCONTAINER,
		config.MANAGER_TYPE_DOCKER_COMPOSE,
		config.MANAGER_TYPE_DOCKERFILE,
		config.MANAGER_TYPE_GOMOD,
		config.MANAGER_TYPE_HELM,
		config.MANAGER_TYPE_INLINE,
		config.MANAGER_TYPE_KUBERNETES,
		config.MANAGER_TYPE_REGEX,
		config.MANAGER_TYPE_NPM,
	} {
		t.Run(string(managerType), func(t *testing.T) {
			manager, err := GetManager("id", managerType, &common.ManagerSettings{Logger: slog.Default()})
			if assert.NoError(t, err) {
				assert.Equal(t, managerType, manager.Type())
			}
		})
	}
}
