package datasources

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The credentials of host rules can contain environment variables.
func TestHostRuleCredentialsFromEnvironment(t *testing.T) {
	// A fake server which stores the received credentials
	var user, password string
	var hasAuth bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, hasAuth = r.BasicAuth()
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/version") {
			fmt.Fprint(w, `{"version": "7.90.0"}`)
		} else {
			fmt.Fprint(w, `{"token": "jwt", "results": []}`)
		}
	}))
	defer server.Close()

	hostRule := &config.HostRule{MatchHost: "127.0.0.1", Username: "$GONOVATE_TEST_USER", Password: "${GONOVATE_TEST_PASSWORD}"}
	settings := &common.DatasourceSettings{Logger: slog.New(slog.DiscardHandler), HostRules: []*config.HostRule{hostRule}}
	artifactoryRequest := func() error {
		_, err := NewArtifactoryDatasource(settings).GetReleases(&common.Dependency{Name: "repo/*", RegistryUrls: []string{server.URL + "/artifactory/"}})
		return err
	}
	dockerRequest := func() error {
		_, err := NewDockerDatasource(settings).(*DockerDatasource).getJwtToken(server.URL, "image", hostRule)
		return err
	}

	for name, request := range map[string]func() error{"artifactory": artifactoryRequest, "docker": dockerRequest} {
		t.Run(name+"/set", func(t *testing.T) {
			t.Setenv("GONOVATE_TEST_USER", "me")
			t.Setenv("GONOVATE_TEST_PASSWORD", "secret")
			require.NoError(t, request())
			assert.Equal(t, "me", user)
			assert.Equal(t, "secret", password)
		})
		t.Run(name+"/unset", func(t *testing.T) {
			t.Setenv("GONOVATE_TEST_USER", "")
			t.Setenv("GONOVATE_TEST_PASSWORD", "")
			require.NoError(t, request())
			assert.False(t, hasAuth, "no credentials must be sent")
		})
	}
}
