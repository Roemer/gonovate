package managers

import (
	"archive/zip"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The go commands must run in the folder of the go.mod file which contains the dependency.
func TestGoModManagerUpdatesNestedModule(t *testing.T) {
	createGoProxy(t, "example.com/dep", "v1.0.0", "v1.1.0")

	// Create two modules with the same dependency
	t.Chdir(t.TempDir())
	for _, dir := range []string{".", "nested"} {
		require.NoError(t, os.MkdirAll(dir, 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/app\n\ngo 1.21\n\nrequire example.com/dep v1.0.0\n"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "app.go"), []byte("package app\n\nimport _ \"example.com/dep\"\n"), 0o600))
	}

	manager := NewGoModManager("manager", &common.ManagerSettings{Logger: slog.New(slog.DiscardHandler)})
	nestedFile := filepath.Join("nested", "go.mod")
	dependencies, err := manager.ExtractDependencies(nestedFile)
	require.NoError(t, err)
	require.Len(t, dependencies, 2)
	require.Equal(t, "example.com/dep", dependencies[1].Name)
	require.NoError(t, manager.ApplyDependencyUpdate(dependencies[1], &common.ReleaseInfo{VersionString: "v1.1.0"}))

	rootContent, err := os.ReadFile("go.mod")
	require.NoError(t, err)
	assert.Contains(t, string(rootContent), "example.com/dep v1.0.0")
	nestedContent, err := os.ReadFile(nestedFile)
	require.NoError(t, err)
	assert.Contains(t, string(nestedContent), "example.com/dep v1.1.0")
}

// Creates a local go proxy with the given versions of a module and configures go to only use this one.
func createGoProxy(t *testing.T, module string, versions ...string) {
	proxyDir := t.TempDir()
	versionDir := filepath.Join(proxyDir, filepath.FromSlash(module), "@v")
	require.NoError(t, os.MkdirAll(versionDir, 0o700))
	goMod := "module " + module + "\n\ngo 1.21\n"
	for _, version := range versions {
		require.NoError(t, os.WriteFile(filepath.Join(versionDir, version+".info"), []byte(`{"Version": "`+version+`"}`), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(versionDir, version+".mod"), []byte(goMod), 0o600))
		zipFile, err := os.Create(filepath.Join(versionDir, version+".zip"))
		require.NoError(t, err)
		zipWriter := zip.NewWriter(zipFile)
		for name, content := range map[string]string{"go.mod": goMod, "dep.go": "package dep\n"} {
			writer, err := zipWriter.Create(module + "@" + version + "/" + name)
			require.NoError(t, err)
			_, err = writer.Write([]byte(content))
			require.NoError(t, err)
		}
		require.NoError(t, zipWriter.Close())
		require.NoError(t, zipFile.Close())
	}

	t.Setenv("GOPROXY", "file:///"+strings.TrimPrefix(filepath.ToSlash(proxyDir), "/"))
	t.Setenv("GOMODCACHE", t.TempDir())
	t.Setenv("GOFLAGS", "-modcacherw") // Otherwise, the temporary directory cannot be deleted
	t.Setenv("GONOPROXY", "none")
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GOTOOLCHAIN", "local")
	t.Setenv("GOWORK", "off")
}
