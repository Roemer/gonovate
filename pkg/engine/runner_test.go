package engine

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/roemer/gonovate/pkg/config"
	"github.com/roemer/gonovate/pkg/platforms"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newUpdate(dependency *common.Dependency, version string) *common.DependencyWithUpdate {
	return &common.DependencyWithUpdate{Dependency: dependency, NewRelease: &common.ReleaseInfo{VersionString: version}}
}

func TestGroupUpdates(t *testing.T) {
	platformConfig := &config.PlatformConfig{BaseBranch: "main", BranchPrefix: "gonovate/", CommitMessagePrefix: "chore: "}
	single := newUpdate(&common.Dependency{Name: "single", Labels: []string{"a"}, Reviewers: []string{"x"}}, "2.0")
	first := newUpdate(&common.Dependency{Name: "first", GroupName: "grp", Labels: []string{"a", "b"}, Reviewers: []string{"x"}}, "2.0")
	second := newUpdate(&common.Dependency{Name: "second", GroupName: "grp", Labels: []string{"b", "c"}, Reviewers: []string{"y", "x"}}, "3.0")

	groups, err := groupUpdates(platformConfig, []*common.DependencyWithUpdate{first, single, second})
	require.NoError(t, err)
	assert.Equal(t, []*common.UpdateGroup{
		{
			Title: "chore: Update group 'grp'", BranchName: "gonovate/grp", Dependencies: []*common.DependencyWithUpdate{first, second},
			Labels: []string{"a", "b", "c"}, Reviewers: []string{"x", "y"},
		},
		{
			Title: "chore: Update 'single' to '2.0'", BranchName: "gonovate/main-single-2.0", Dependencies: []*common.DependencyWithUpdate{single},
			Labels: []string{"a"}, Reviewers: []string{"x"},
		},
	}, groups)
}

// The same dependency can have multiple updates (eg. minor and major), but not in the same group.
func TestGroupUpdatesConflict(t *testing.T) {
	platformConfig := &config.PlatformConfig{BaseBranch: "main", BranchPrefix: "gonovate/"}
	dependency := &common.Dependency{Name: "foo"}
	groups, err := groupUpdates(platformConfig, []*common.DependencyWithUpdate{newUpdate(dependency, "1.1"), newUpdate(dependency, "2.0")})
	require.NoError(t, err)
	assert.Len(t, groups, 2)

	dependency.GroupName = "grp"
	_, err = groupUpdates(platformConfig, []*common.DependencyWithUpdate{newUpdate(dependency, "1.1"), newUpdate(dependency, "2.0")})
	assert.EqualError(t, err, "conflicting updates found for dependency 'foo' in group 'gonovate/grp'")
}

func TestApplyPostUpgradeReplacements(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "file.txt")
	require.NoError(t, os.WriteFile(filePath, []byte("version=1.0\nhash=old\nother=old\n"), 0o600))
	release := &common.ReleaseInfo{VersionString: "2.0", AdditionalData: map[string]string{"sha1": "new"}}

	require.NoError(t, applyPostUpgradeReplacements(&common.Dependency{
		FilePath: filePath, PostUpgradeReplacements: []string{`version=(?P<version>.+)`, `hash=(?P<sha1>.+)`},
	}, release))
	content, err := os.ReadFile(filePath)
	require.NoError(t, err)
	assert.Equal(t, "version=2.0\nhash=new\nother=old\n", string(content))

	err = applyPostUpgradeReplacements(&common.Dependency{Name: "foo", FilePath: filePath, PostUpgradeReplacements: []string{`(`}}, release)
	assert.ErrorContains(t, err, "invalid post upgrade replacement for dependency 'foo'")
}

// A platform which only records the calls.
type recordingPlatform struct {
	platforms.IPlatform
	calls []string
}

func (p *recordingPlatform) record(call string) error {
	p.calls = append(p.calls, call)
	return nil
}
func (p *recordingPlatform) PrepareForChanges(*common.UpdateGroup) error { return p.record("prepare") }
func (p *recordingPlatform) SubmitChanges(*common.UpdateGroup) error     { return p.record("submit") }
func (p *recordingPlatform) IsNewOrChanged(*common.UpdateGroup) (bool, error) {
	return true, p.record("compare")
}
func (p *recordingPlatform) PublishChanges(*common.UpdateGroup) error { return p.record("publish") }
func (p *recordingPlatform) NotifyChanges(project *common.Project, _ *common.UpdateGroup) error {
	return p.record("notify " + project.Path)
}
func (p *recordingPlatform) ResetToBase(baseBranch string) error {
	return p.record("reset " + baseBranch)
}

// The project can only be notified if one is defined.
func TestProcessGroupNotifiesOnlyProjects(t *testing.T) {
	for name, tt := range map[string]struct {
		projects []string
		expected []string
	}{
		"with project":    {[]string{"owner/project"}, []string{"prepare", "submit", "compare", "publish", "notify owner/project", "reset main"}},
		"without project": {nil, []string{"prepare", "submit", "compare", "publish", "reset main"}},
	} {
		t.Run(name, func(t *testing.T) {
			platform := &recordingPlatform{}
			cfg := &config.GonovateConfig{Platform: &config.PlatformConfig{BaseBranch: "main", Projects: tt.projects}}
			runner := &Runner{Logger: slog.New(slog.DiscardHandler), Config: cfg, Platform: platform}
			require.NoError(t, runner.processGroup(cfg, &common.Project{Path: "owner/project"}, &common.UpdateGroup{}))
			assert.Equal(t, tt.expected, platform.calls)
		})
	}
}
