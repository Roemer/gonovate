package datasources

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/go-github/v84/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvertGitHubReleases(t *testing.T) {
	var gitHubReleases []*github.RepositoryRelease
	require.NoError(t, json.Unmarshal([]byte(`[
		{"name": "5.0.0", "tag_name": "v5.0.0", "draft": true, "published_at": null},
		{"name": "4.0.0", "tag_name": "v4.0.0", "published_at": "2026-04-01T00:00:00Z"},
		{"name": null, "tag_name": "v3.0.0", "published_at": "2026-03-01T00:00:00Z"},
		{"name": "", "tag_name": "v2.0.0", "published_at": "2026-02-01T00:00:00Z"},
		{"name": "1.0.0", "tag_name": "v1.0.0", "published_at": null}
	]`), &gitHubReleases))

	releases := convertGitHubReleases(gitHubReleases)

	// The draft is ignored and releases without a name use the tag
	versions := []string{}
	for _, release := range releases {
		versions = append(versions, release.VersionString)
	}
	require.Equal(t, []string{"4.0.0", "v3.0.0", "v2.0.0", "1.0.0"}, versions)
	assert.Equal(t, time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC), releases[0].ReleaseDate)
	assert.True(t, releases[3].ReleaseDate.IsZero())
}
