package common

import (
	"log/slog"
	"os"

	"github.com/roemer/gonovate/pkg/cache"
	"github.com/roemer/gonovate/pkg/config"
)

type PlatformSettings struct {
	// The logger to use for the platform.
	Logger *slog.Logger
	// The type of the platform.
	Platform config.PlatformType
	// The token which is used to interact with the platform. Is expanded from environment variables.
	Token string
	// The endpoint to use when interacting with the platform.
	Endpoint string
	// The author to use when interacting with git.
	GitAuthor string
	// The name of the base branch.
	BaseBranch string
	// Cache for gitlab user id lookups.
	GitLabUserIdCache *cache.MemoryCache[int64]
}

func (ps *PlatformSettings) TokenExpanded() string {
	return os.ExpandEnv(ps.Token)
}

func (ps *PlatformSettings) EndpointExpanded() string {
	return os.ExpandEnv(ps.Endpoint)
}
