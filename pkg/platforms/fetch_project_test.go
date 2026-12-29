package platforms

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The project must be cloned with the token, also if a killed run left its clone behind.
func TestFetchProject(t *testing.T) {
	// Prepare a repository which can be cloned over http
	repositories := t.TempDir()
	workTree := filepath.Join(repositories, "work")
	bareRepository := filepath.Join(repositories, "project.git")
	for _, args := range [][]string{
		{"init", workTree},
		{"-C", workTree, "-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "test commit"},
		{"clone", "--bare", workTree, bareRepository},
		{"-C", bareRepository, "update-server-info"},
	} {
		_, _, err := common.Git.Run(args...)
		require.NoError(t, err)
	}

	for _, platformType := range []config.PlatformType{config.PLATFORM_TYPE_GITEA, config.PLATFORM_TYPE_GITHUB, config.PLATFORM_TYPE_GITLAB} {
		for name, hasLeftover := range map[string]bool{"clean": false, "leftover": true} {
			t.Run(string(platformType)+" "+name, func(t *testing.T) {
				files := http.FileServer(http.Dir(repositories))
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					switch {
					case strings.HasPrefix(r.URL.Path, "/project.git/"):
						if user, password, _ := r.BasicAuth(); user != "oauth2" || password != "token" {
							w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
							w.WriteHeader(http.StatusUnauthorized)
							return
						}
						files.ServeHTTP(w, r)
					case strings.HasSuffix(r.URL.Path, "/version"):
						fmt.Fprint(w, `{"version": "1.24.0"}`)
					default:
						fmt.Fprintf(w, `{"clone_url": "http://%[1]s/project.git", "http_url_to_repo": "http://%[1]s/project.git"}`, r.Host)
					}
				}))
				defer server.Close()
				redirectDefaultTransport(t, server.URL)

				t.Chdir(t.TempDir())
				leftoverFile := filepath.Join(ClonePath, "leftover.txt")
				if hasLeftover {
					require.NoError(t, os.Mkdir(ClonePath, 0o700))
					require.NoError(t, os.WriteFile(leftoverFile, nil, 0o600))
				}

				platform, err := GetPlatform(&common.PlatformSettings{
					Logger: slog.New(slog.DiscardHandler), Platform: platformType, Token: "token", Endpoint: server.URL,
				})
				require.NoError(t, err)
				require.NoError(t, platform.FetchProject(&common.Project{Path: "owner/project"}))

				assert.NoFileExists(t, leftoverFile)
				log, _, err := common.Git.Run("-C", ClonePath, "log", "--format=%s")
				require.NoError(t, err)
				assert.Equal(t, "test commit", strings.TrimSpace(log))
			})
		}
	}
}

// Redirects all requests of the default transport to the given server, as the endpoint of GitHub is fixed.
func redirectDefaultTransport(t *testing.T, serverUrl string) {
	oldTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = oldTransport })
	http.DefaultTransport = roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		r.URL.Scheme, r.URL.Host = "http", strings.TrimPrefix(serverUrl, "http://")
		r.Host = r.URL.Host
		return oldTransport.RoundTrip(r)
	})
}
