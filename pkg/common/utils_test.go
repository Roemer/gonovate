package common

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTitle_Default(t *testing.T) {
	assert := assert.New(t)
	require := require.New(t)
	settings := &TitleBuilderSettings{
		DependencyName: "roemer/foo",
		NewRelease:     &ReleaseInfo{VersionString: "1.2.3"},
	}
	title, err := BuildTitle(settings)
	require.NoError(err)
	assert.Equal("Update 'roemer/foo' to '1.2.3'", title)
}

func TestTitle_WithGroupName(t *testing.T) {
	assert := assert.New(t)
	require := require.New(t)
	settings := &TitleBuilderSettings{
		GroupName: "core-deps",
	}
	title, err := BuildTitle(settings)
	require.NoError(err)
	assert.Equal("Update group 'core-deps'", title)
}

func TestBranchName_Default(t *testing.T) {
	assert := assert.New(t)
	require := require.New(t)
	settings := &BranchNameBuilderSettings{
		BaseBranch:     "main",
		DependencyName: "roemer/foo",
		NewRelease:     &ReleaseInfo{VersionString: "1.2.3"},
	}
	branchName, err := BuildBranchName(settings)
	require.NoError(err)
	assert.Equal("main-roemer-foo-1.2.3", branchName)
}

func TestBranchName_WithGroupName(t *testing.T) {
	assert := assert.New(t)
	require := require.New(t)
	settings := &BranchNameBuilderSettings{
		GroupName: "core-deps",
	}
	branchName, err := BuildBranchName(settings)
	require.NoError(err)
	assert.Equal("core-deps", branchName)
}

func TestTitle_CustomTemplate_Valid(t *testing.T) {
	assert := assert.New(t)
	require := require.New(t)
	settings := &TitleBuilderSettings{
		TitleTemplate:  "Upgrade {{.DependencyName}} -> {{.NewVersion}}",
		DependencyName: "acme/pkg",
		NewRelease:     &ReleaseInfo{VersionString: "2.0.0"},
	}
	title, err := BuildTitle(settings)
	require.NoError(err)
	assert.Equal("Upgrade acme/pkg -> 2.0.0", title)
}

func TestBranchName_CustomTemplate_Valid(t *testing.T) {
	assert := assert.New(t)
	require := require.New(t)
	settings := &BranchNameBuilderSettings{
		BranchNameTemplate: "{{.BaseBranch}}/{{.DependencyName}}/{{.NewVersion}}",
		BaseBranch:         "Main",
		DependencyName:     "roemer/foo",
		NewRelease:         &ReleaseInfo{VersionString: "1.2.3"},
	}
	branchName, err := BuildBranchName(settings)
	require.NoError(err)
	assert.Equal("main-roemer-foo-1.2.3", branchName)
}

func TestTitle_InvalidTemplateSyntax(t *testing.T) {
	require := require.New(t)
	settings := &TitleBuilderSettings{
		TitleTemplate:  "Update {{.DependencyName",
		DependencyName: "x",
		NewRelease:     &ReleaseInfo{VersionString: "1.0.0"},
	}
	_, err := BuildTitle(settings)
	require.Error(err)
	require.Contains(err.Error(), "title template")
}

func TestBranchName_InvalidTemplateSyntax(t *testing.T) {
	require := require.New(t)
	settings := &BranchNameBuilderSettings{
		BranchNameTemplate: "{{.BaseBranch",
		BaseBranch:         "main",
	}
	_, err := BuildBranchName(settings)
	require.Error(err)
	require.Contains(err.Error(), "branch-name template")
}

func TestTitle_TemplateExecutionError_MissingField(t *testing.T) {
	require := require.New(t)
	settings := &TitleBuilderSettings{
		TitleTemplate:  "Broken {{.UnknownField}}",
		DependencyName: "x",
		NewRelease:     &ReleaseInfo{VersionString: "1.0.0"},
	}
	_, err := BuildTitle(settings)
	require.Error(err)
	require.Contains(err.Error(), "title template")
}

func TestBranchName_TemplateExecutionError_MissingField(t *testing.T) {
	require := require.New(t)
	settings := &BranchNameBuilderSettings{
		BranchNameTemplate: "{{.NonExistent}}",
		BaseBranch:         "main",
	}
	_, err := BuildBranchName(settings)
	require.Error(err)
	require.Contains(err.Error(), "branch-name template")
}

func TestBranchName_UsesNormalizedFields(t *testing.T) {
	assert := assert.New(t)
	require := require.New(t)
	settings := &BranchNameBuilderSettings{
		BranchNameTemplate: "{{.BaseBranch}}-{{.DependencyName}}-{{.NewVersion}}",
		BaseBranch:         "Main",
		DependencyName:     "Gonovate/Repo",
		NewRelease:         &ReleaseInfo{VersionString: "V1.2.3"},
	}
	branchName, err := BuildBranchName(settings)
	require.NoError(err)
	assert.Equal("main-gonovate-repo-v1.2.3", branchName)
}

func TestBranchName_UsesRawFields(t *testing.T) {
	assert := assert.New(t)
	require := require.New(t)
	longBase := "ThisIsAVeryLongBranchNameThatExceedsTwentyChars"
	// Using normalized field (pre-truncated to 20 chars)
	normSettings := &BranchNameBuilderSettings{
		BranchNameTemplate: "{{.BaseBranch}}-x",
		BaseBranch:         longBase,
	}
	normBranch, err := BuildBranchName(normSettings)
	require.NoError(err)
	// Using raw field (preserves full value before final normalization)
	rawSettings := &BranchNameBuilderSettings{
		BranchNameTemplate: "{{.BaseBranchRaw}}-x",
		BaseBranch:         longBase,
	}
	rawBranch, err := BuildBranchName(rawSettings)
	require.NoError(err)

	// Normalized version should be shorter (pre-truncated) and not contain the full long base
	assert.Equal("thisisaver-ntychars-x", normBranch)
	assert.Equal(NormalizeString(longBase, 0)+"-x", rawBranch)
}

func TestTemplateErrors(t *testing.T) {
	const details = "dependency=\"dep\", group=\"grp\")"
	for template, expected := range map[string]struct{ title, branchName string }{
		"{{": {
			"title template parse error (template=\"{{\", " + details + ": template: tmpl:1: unclosed action",
			"branch-name template parse error (template=\"{{\", " + details + ": template: tmpl:1: unclosed action",
		},
		"{{.Foo}}": {
			"title template execution error (" + details + ": template: tmpl:1:2: executing \"tmpl\" at <.Foo>: can't evaluate field Foo in type",
			"branch-name template execution error (" + details + ": template: tmpl:1:2: executing \"tmpl\" at <.Foo>: can't evaluate field Foo in type",
		},
		" ": {
			"generated title is empty (template=\" \", " + details,
			"",
		},
		"-{{.NewVersion}}{{.UpdateType}}": {
			"",
			"normalized branch name is empty (template=\"-{{.NewVersion}}{{.UpdateType}}\", " + details,
		},
	} {
		if expected.title != "" {
			_, err := BuildTitle(&TitleBuilderSettings{TitleTemplate: template, DependencyName: "dep", GroupName: "grp"})
			assert.ErrorContains(t, err, expected.title)
		}
		if expected.branchName != "" {
			_, err := BuildBranchName(&BranchNameBuilderSettings{BranchNameTemplate: template, DependencyName: "dep", GroupName: "grp"})
			assert.ErrorContains(t, err, expected.branchName)
		}
	}
}

func TestTemplateFields(t *testing.T) {
	release := &ReleaseInfo{VersionString: "V1", UpdateType: "Major"}
	title, err := BuildTitle(&TitleBuilderSettings{
		TitleTemplate:  " {{.GroupName}}|{{.DependencyName}}|{{.NewVersion}}|{{.UpdateType}} ",
		DependencyName: "Dep", GroupName: "Grp", NewRelease: release,
	})
	assert.NoError(t, err)
	assert.Equal(t, "Grp|Dep|V1|Major", title)

	branchName, err := BuildBranchName(&BranchNameBuilderSettings{
		BranchNameTemplate: "{{.GroupName}}_{{.BaseBranch}}_{{.DependencyName}}_{{.NewVersion}}_{{.UpdateType}}.{{len .GroupNameRaw}}{{len .BaseBranchRaw}}{{len .DependencyNameRaw}}{{len .NewVersionRaw}}",
		BaseBranch:         "Main", DependencyName: "Dep", GroupName: "Grp", NewRelease: release,
	})
	assert.NoError(t, err)
	assert.Equal(t, "grp-main-dep-v1-major.3432", branchName)
}
