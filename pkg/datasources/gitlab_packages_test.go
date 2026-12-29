package datasources

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGitLabPackagesReadsAllPages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("page") == "2" {
			fmt.Fprint(w, `[{"name": "app", "version": "2.0.0", "created_at": "2026-02-01T00:00:00Z"}]`)
		} else {
			w.Header().Set("X-Next-Page", "2")
			fmt.Fprint(w, `[{"name": "app", "version": "1.0.0", "created_at": "2026-01-01T00:00:00Z"}]`)
		}
	}))
	defer server.Close()

	ds := NewGitLabPackagesDatasource(&common.DatasourceSettings{Logger: slog.New(slog.DiscardHandler)})
	releases, err := ds.GetReleases(&common.Dependency{Name: "owner/project:app", RegistryUrls: []string{server.URL + "/api/v4"}})
	require.NoError(t, err)
	require.Len(t, releases, 2)
	assert.Equal(t, "1.0.0", releases[0].VersionString)
	assert.Equal(t, "2.0.0", releases[1].VersionString)
}

// GitLab does a fuzzy search for the name, so packages with a similar name must be ignored.
func TestGitLabPackagesIgnoresSimilarNames(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[
			{"name": "app", "version": "1.0.0", "created_at": "2026-01-01T00:00:00Z"},
			{"name": "app-extra", "version": "9.0.0", "created_at": "2026-01-01T00:00:00Z"}
		]`)
	}))
	defer server.Close()

	ds := NewGitLabPackagesDatasource(&common.DatasourceSettings{Logger: slog.New(slog.DiscardHandler)})
	releases, err := ds.GetReleases(&common.Dependency{Name: "owner/project:app", RegistryUrls: []string{server.URL + "/api/v4"}})
	require.NoError(t, err)
	require.Len(t, releases, 1)
	assert.Equal(t, "1.0.0", releases[0].VersionString)
}
