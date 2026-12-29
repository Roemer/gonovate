package platforms

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/roemer/gonovate/pkg/common"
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
