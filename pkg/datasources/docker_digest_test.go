package datasources

import (
	"crypto/sha256"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The digest must be the one of the tag itself, so for images with multiple platforms it is the one of the list.
func TestDockerDigest(t *testing.T) {
	const list = `{"schemaVersion": 2, "manifests": [{"digest": "sha256:amd64"}, {"digest": "sha256:arm64"}]}`
	const image = `{"schemaVersion": 2, "config": {"digest": "sha256:config"}}`
	for name, tt := range map[string]struct {
		contentType string
		manifest    string
		hasHeader   bool
	}{
		"docker image":                {"application/vnd.docker.distribution.manifest.v2+json", image, true},
		"docker list":                 {"application/vnd.docker.distribution.manifest.list.v2+json", list, true},
		"oci image":                   {"application/vnd.oci.image.manifest.v1+json", image, true},
		"oci index":                   {"application/vnd.oci.image.index.v1+json", list, true},
		"registry without the header": {"application/vnd.oci.image.index.v1+json", list, false},
	} {
		t.Run(name, func(t *testing.T) {
			expected := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(tt.manifest)))
			methods := []string{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				methods = append(methods, r.Method)
				assert.Equal(t, "/v2/foo/bar/manifests/1.0", r.URL.Path)
				assert.Contains(t, r.Header.Get("Accept"), tt.contentType)
				w.Header().Set("Content-Type", tt.contentType)
				if tt.hasHeader {
					w.Header().Set("Docker-Content-Digest", expected)
				}
				fmt.Fprint(w, tt.manifest)
			}))
			defer server.Close()

			ds := NewDockerDatasource(&common.DatasourceSettings{Logger: slog.New(slog.DiscardHandler)})
			digest, err := ds.GetDigest(&common.Dependency{Name: "foo/bar", RegistryUrls: []string{server.URL}}, "1.0")
			require.NoError(t, err)
			assert.Equal(t, expected, digest)
			// Downloading the manifest counts as a pull for the rate limit of Docker Hub, so only do it if needed
			if tt.hasHeader {
				assert.Equal(t, []string{http.MethodHead}, methods)
			}
		})
	}
}

func TestDockerDigestNotFound(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	ds := NewDockerDatasource(&common.DatasourceSettings{Logger: slog.New(slog.DiscardHandler)})
	_, err := ds.GetDigest(&common.Dependency{Name: "foo/bar", RegistryUrls: []string{server.URL}}, "1.0")
	assert.ErrorContains(t, err, "statuscode 404")
}
