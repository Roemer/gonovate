package managers

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/roemer/gonovate/pkg/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const multiStageDockerfile = `# syntax=docker/dockerfile:1
ARG BASE=alpine:3.18
FROM --platform=$BUILDPLATFORM golang:1.21 AS Build
RUN go build
FROM node:18@sha256:aa as assets
FROM build AS test
FROM ${BASE} AS custom
FROM python3:3
FROM --platform=linux/arm64 golang:1.21
FROM ubuntu
FROM scratch
COPY --from=build /app /app
`

func TestDockerfileManagerMultiStage(t *testing.T) {
	for name, lineEnding := range map[string]string{"lf": "\n", "crlf": "\r\n"} {
		t.Run(name, func(t *testing.T) {
			content := strings.ReplaceAll(multiStageDockerfile, "\n", lineEnding)
			filePath := filepath.Join(t.TempDir(), "Dockerfile")
			require.NoError(t, os.WriteFile(filePath, []byte(content), 0o600))
			manager := NewDockerfileManager("manager", &common.ManagerSettings{Logger: slog.New(slog.DiscardHandler)})

			// Stage references, images with variables and scratch are not dependencies
			dependencies, err := manager.ExtractDependencies(filePath)
			require.NoError(t, err)
			found := []string{}
			for _, d := range dependencies {
				found = append(found, strings.Join([]string{d.Name, d.Version, d.Digest, d.AdditionalData["platform"]}, "|"))
			}
			require.Equal(t, []string{
				"golang|1.21||$BUILDPLATFORM",
				"node|18|sha256:aa|",
				"python3|3||",
				"golang|1.21||linux/arm64",
				"ubuntu|latest||",
			}, found)
			assert.True(t, *dependencies[4].Skip)

			// Update everything that is not skipped
			for _, dependency := range dependencies[:4] {
				require.NoError(t, manager.ApplyDependencyUpdate(dependency, &common.ReleaseInfo{VersionString: "99", Digest: "sha256:bb"}))
			}
			expected := strings.NewReplacer("golang:1.21", "golang:99", "node:18@sha256:aa", "node:99@sha256:bb", "python3:3", "python3:99").Replace(content)
			updated, err := os.ReadFile(filePath)
			require.NoError(t, err)
			assert.Equal(t, expected, string(updated))
		})
	}
}
