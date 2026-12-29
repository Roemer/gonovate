package config

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLoadFormats(t *testing.T) {
	files := map[string]string{
		"config.json": `{"ignorePatterns": ["pattern"]}`,
		"config.yaml": "ignorePatterns:\n  - pattern\n",
		"config.yml":  "ignorePatterns:\n  - pattern\n",
		"broken.json": `{"ignorePatterns": `,
		"broken.yaml": "ignorePatterns: [",
	}
	dir := t.TempDir()
	for name, content := range files {
		assert.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}
	server := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer server.Close()

	loader := NewConfigLoader(slog.New(slog.DiscardHandler))
	for name := range files {
		for source, location := range map[string]string{
			"file": "local:" + filepath.Join(dir, name),
			"web":  server.URL + "/" + name + "?query=value",
		} {
			t.Run(source+"/"+name, func(t *testing.T) {
				cfg, err := loader.Load(location)
				if name == "broken.json" || name == "broken.yaml" {
					assert.ErrorContains(t, err, "failed parsing")
					return
				}
				if assert.NoError(t, err) {
					assert.Equal(t, []string{"pattern"}, cfg.IgnorePatterns)
				}
			})
		}
	}
}

func TestLoadEmbeddedPreset(t *testing.T) {
	loader := NewConfigLoader(slog.New(slog.DiscardHandler))
	cfg, err := loader.Load("preset:defaults")
	if assert.NoError(t, err) {
		assert.NotEmpty(t, cfg.Extends)
	}
}
