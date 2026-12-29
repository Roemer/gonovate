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
	"github.com/roemer/gonovate/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Only unused branches of gonovate must be deleted, after closing their PRs/MRs.
func TestCleanup(t *testing.T) {
	for platformType, closeRequest := range map[config.PlatformType]string{
		config.PLATFORM_TYPE_GITEA:  `PATCH /api/v1/repos/owner/project/pulls/7 "state":"closed"`,
		config.PLATFORM_TYPE_GITHUB: `PATCH /repos/owner/project/pulls/7 "state":"closed"`,
		config.PLATFORM_TYPE_GITLAB: `PUT /api/v4/projects/owner/project/merge_requests/7 "state_event":"close"`,
	} {
		for name, closeFails := range map[string]bool{"success": false, "closing fails": true} {
			t.Run(string(platformType)+" "+name, func(t *testing.T) {
				// A server where only the branch "gonovate/a-with-request" has an open PR/MR
				changes := []string{}
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					sourceBranch := r.URL.Query().Get("source_branch")
					switch {
					case r.Method != http.MethodGet:
						body, _ := io.ReadAll(r.Body)
						changes = append(changes, r.Method+" "+r.URL.Path+" "+string(body))
						if closeFails {
							w.WriteHeader(http.StatusForbidden)
						}
						fmt.Fprint(w, `{}`)
					case strings.HasSuffix(r.URL.Path, "/version"):
						fmt.Fprint(w, `{"version": "1.24.0"}`)
					case strings.HasSuffix(r.URL.Path, "/pulls"), strings.HasSuffix(r.URL.Path, "/merge_requests") && sourceBranch == "gonovate/a-with-request":
						fmt.Fprint(w, `[{"number": 7, "iid": 7, "html_url": "url", "web_url": "url", "head": {"ref": "gonovate/a-with-request"}, "base": {"ref": "main"}}]`)
					default:
						fmt.Fprint(w, `[]`)
					}
				}))
				defer server.Close()
				redirectDefaultTransport(t, server.URL)

				// A local remote with all kinds of branches
				t.Chdir(t.TempDir())
				git := func(args ...string) string {
					output, _, err := common.Git.Run(args...)
					require.NoError(t, err)
					return output
				}
				git("init", "--bare", "remote.git")
				git("init")
				git("remote", "add", "origin", "./remote.git")
				git("-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "test")
				git("push", "origin", "HEAD:refs/heads/main", "HEAD:refs/heads/feature/gonovate/x",
					"HEAD:refs/heads/gonovate/a-with-request", "HEAD:refs/heads/gonovate/b-without-request", "HEAD:refs/heads/gonovate/used")

				platform, err := GetPlatform(&common.PlatformSettings{
					Logger: slog.New(slog.DiscardHandler), Platform: platformType, Token: "token", Endpoint: server.URL,
				})
				require.NoError(t, err)
				err = platform.Cleanup(&PlatformCleanupSettings{
					Project:      &common.Project{Path: "owner/project"},
					UpdateGroups: []*common.UpdateGroup{{BranchName: "gonovate/used"}, {BranchName: "gonovate/not-pushed"}},
					BaseBranch:   "main",
					BranchPrefix: "gonovate/",
				})

				// The PR/MR is closed exactly once
				require.Len(t, changes, 1)
				for _, part := range strings.SplitN(closeRequest, " \"", 2) {
					assert.Contains(t, changes[0], part)
				}

				branches := []string{}
				for line := range strings.Lines(git("ls-remote", "--heads", "origin")) {
					_, branch, _ := strings.Cut(strings.TrimSpace(line), "refs/heads/")
					branches = append(branches, branch)
				}
				if closeFails {
					// No branch is deleted if its PR/MR is still open
					assert.Error(t, err)
					assert.Len(t, branches, 5)
				} else {
					assert.NoError(t, err)
					assert.ElementsMatch(t, []string{"main", "feature/gonovate/x", "gonovate/used"}, branches)
				}
			})
		}
	}
}
