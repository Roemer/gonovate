package platforms

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testUpdateGroup = &common.UpdateGroup{Title: "new title", BranchName: "gonovate/a", Labels: []string{"label2"}}

// Existing PRs and labels must also be found if they are not on the first page.
func TestGiteaNotifyChangesReadsAllPages(t *testing.T) {
	changes := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		path := strings.TrimPrefix(r.URL.Path, "/api/v1")
		if r.Method != http.MethodGet {
			body, _ := io.ReadAll(r.Body)
			changes = append(changes, r.Method+" "+path+" "+string(body))
			fmt.Fprint(w, `{}`)
			return
		}
		// Every list has two entries on two pages
		entry := map[string]string{
			"/repos/owner/project/pulls":  `[{"number": %[1]s, "head": {"ref": "gonovate/%[2]s"}, "base": {"ref": "main"}}]`,
			"/repos/owner/project/labels": `[{"id": %[1]s, "name": "label%[1]s"}]`,
		}[path]
		switch {
		case path == "/version":
			fmt.Fprint(w, `{"version": "1.24.0"}`)
		case entry == "":
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Query().Get("page") == "2":
			fmt.Fprintf(w, entry, "2", "a")
		default:
			w.Header().Set("Link", fmt.Sprintf(`<http://%s%s?page=2>; rel="next"`, r.Host, r.URL.Path))
			fmt.Fprintf(w, entry, "1", "b")
		}
	}))
	defer server.Close()

	platform := NewGiteaPlatform(&common.PlatformSettings{Logger: slog.New(slog.DiscardHandler), Token: "token", Endpoint: server.URL, BaseBranch: "main"})
	require.NoError(t, platform.NotifyChanges(&common.Project{Path: "owner/project"}, testUpdateGroup))

	// The existing PR is updated instead of creating a new one
	require.Len(t, changes, 1)
	assert.Contains(t, changes[0], "PATCH /repos/owner/project/pulls/2 ")
	assert.Contains(t, changes[0], `"labels":[2]`)
}

type roundTripperFunc func(r *http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// GitHub ignores the head filter if it does not contain the owner and then only returns the first page of all PRs.
func TestGitHubNotifyChangesFindsExistingPr(t *testing.T) {
	changes := []string{}
	oldTransport := http.DefaultTransport
	defer func() { http.DefaultTransport = oldTransport }()
	http.DefaultTransport = roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		recorder := httptest.NewRecorder()
		switch {
		case r.Method != http.MethodGet:
			changes = append(changes, r.Method+" "+r.URL.Path)
			fmt.Fprint(recorder, lo.Ternary(strings.HasSuffix(r.URL.Path, "/labels"), `[]`, `{"number": 1, "html_url": "url"}`))
		case r.URL.Query().Get("head") == "owner:gonovate/a":
			fmt.Fprint(recorder, `[{"number": 2, "html_url": "url", "head": {"ref": "gonovate/a"}}]`)
		default:
			fmt.Fprint(recorder, `[{"number": 1, "html_url": "url", "head": {"ref": "gonovate/b"}}]`)
		}
		response := recorder.Result()
		response.Request = r
		return response, nil
	})

	platform := NewGitHubPlatform(&common.PlatformSettings{Logger: slog.New(slog.DiscardHandler), Token: "token", BaseBranch: "main"})
	require.NoError(t, platform.NotifyChanges(&common.Project{Path: "owner/project"}, testUpdateGroup))

	assert.Contains(t, changes, "PATCH /repos/owner/project/pulls/2")
	assert.NotContains(t, changes, "POST /repos/owner/project/pulls")
}

// All platforms must create the PR/MR with the same text.
func TestNotifyChangesText(t *testing.T) {
	for platformType, bodyField := range map[config.PlatformType]string{
		config.PLATFORM_TYPE_GITEA:  "body",
		config.PLATFORM_TYPE_GITHUB: "body",
		config.PLATFORM_TYPE_GITLAB: "description",
	} {
		t.Run(string(platformType), func(t *testing.T) {
			// A server without any existing PRs/MRs
			created := []map[string]any{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.Method == http.MethodPost:
					data := map[string]any{}
					assert.NoError(t, json.NewDecoder(r.Body).Decode(&data))
					created = append(created, data)
					fmt.Fprint(w, "{}")
				case strings.HasSuffix(r.URL.Path, "/version"):
					fmt.Fprint(w, "{\"version\": \"1.24.0\"}")
				default:
					fmt.Fprint(w, "[]")
				}
			}))
			defer server.Close()

			// The endpoint of GitHub is fixed, so redirect the requests
			oldTransport := http.DefaultTransport
			defer func() { http.DefaultTransport = oldTransport }()
			http.DefaultTransport = roundTripperFunc(func(r *http.Request) (*http.Response, error) {
				r.URL.Scheme, r.URL.Host = "http", strings.TrimPrefix(server.URL, "http://")
				return oldTransport.RoundTrip(r)
			})

			platform, err := GetPlatform(&common.PlatformSettings{
				Logger: slog.New(slog.DiscardHandler), Platform: platformType, Token: "token", Endpoint: server.URL, BaseBranch: "main",
			})
			require.NoError(t, err)
			require.NoError(t, platform.NotifyChanges(&common.Project{Path: "owner/project"}, &common.UpdateGroup{
				Title:      "title",
				BranchName: "gonovate/a",
				Dependencies: []*common.DependencyWithUpdate{
					{Dependency: &common.Dependency{Name: "foo", Version: "1.0"}, NewRelease: &common.ReleaseInfo{VersionString: "2.0"}},
					{Dependency: &common.Dependency{Name: "bar", Version: "3.0"}, NewRelease: &common.ReleaseInfo{VersionString: "3.1"}},
				},
			}))

			require.Len(t, created, 1)
			assert.Equal(t, "title", created[0]["title"])
			assert.Equal(t, "- foo from 1.0 to 2.0\n- bar from 3.0 to 3.1", created[0][bodyField])
		})
	}
}
