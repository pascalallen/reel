package reel_test

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	module  = "github.com/pascalallen/reel/"
	root    = module + "internal/reel/"
	testify = "github.com/stretchr/testify/"
)

var applicationPackages = []string{"command", "command_handler", "query", "query_handler"}

func layer(rel string) (string, error) {
	parts := strings.Split(rel, "/")
	switch parts[0] {
	case "domain":
		if len(parts) == 2 {
			return "domain", nil
		}
	case "application":
		if len(parts) == 2 && slices.Contains(applicationPackages, parts[1]) {
			return "application", nil
		}
	case "infrastructure":
		if len(parts) >= 2 {
			return "infrastructure", nil
		}
	}
	return "", fmt.Errorf("%s has no place in the import rules", rel)
}

func adapter(rel string) string {
	parts := strings.Split(rel, "/")
	if len(parts) < 2 {
		return rel
	}
	return parts[0] + "/" + parts[1]
}

func standardLibrary(path string) bool {
	return !strings.Contains(strings.Split(path, "/")[0], ".")
}

func check(importer string, path string, inTest bool) error {
	from, err := layer(importer)
	if err != nil {
		return err
	}
	if standardLibrary(path) {
		return nil
	}
	if inTest && strings.HasPrefix(path, testify) {
		return nil
	}
	if !strings.HasPrefix(path, module) {
		if from == "infrastructure" {
			return nil
		}
		return fmt.Errorf("%s may not import %s: only infrastructure uses a library", importer, path)
	}
	if !strings.HasPrefix(path, root) {
		return fmt.Errorf("%s may not import %s", importer, path)
	}
	target := strings.TrimPrefix(path, root)
	to, err := layer(target)
	if err != nil {
		return err
	}
	switch from {
	case "domain":
		if to == "domain" {
			return nil
		}
	case "application":
		if to == "domain" || to == "application" {
			return nil
		}
	case "infrastructure":
		if to != "infrastructure" || adapter(importer) == adapter(target) {
			return nil
		}
		return fmt.Errorf("%s may not import %s: an adapter never imports another adapter", importer, target)
	}
	return fmt.Errorf("%s may not import %s", importer, target)
}

func TestArchitecture(t *testing.T) {
	t.Run("every package sits in a layer and imports only what its layer allows", func(t *testing.T) {
		files := 0
		err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || filepath.Dir(path) == "." {
				return nil
			}
			if strings.Contains(filepath.ToSlash(path), "/testdata/") {
				return nil
			}
			files++
			importer := filepath.ToSlash(filepath.Dir(path))
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, spec := range file.Imports {
				imported, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return err
				}
				assert.NoError(t, check(importer, imported, strings.HasSuffix(path, "_test.go")), path)
			}
			return nil
		})

		require.NoError(t, err)
		assert.NotZero(t, files)
	})

	t.Run("the rules reject what they are meant to reject", func(t *testing.T) {
		assert.Error(t, check("domain/timeline", root+"infrastructure/raster", false))
		assert.Error(t, check("domain/timeline", root+"application/command", false))
		assert.Error(t, check("domain/timeline", "github.com/tdewolff/canvas", false))
		assert.Error(t, check("domain/timeline", testify+"assert", false))
		assert.Error(t, check("application/command_handler", root+"infrastructure/ffmpeg", false))
		assert.Error(t, check("application/command_handler", "go.yaml.in/yaml/v3", false))
		assert.Error(t, check("infrastructure/raster", root+"infrastructure/ffmpeg", false))
		assert.Error(t, check("domain/timeline/deep", "fmt", false))
		assert.Error(t, check("application/service", "fmt", false))
		assert.Error(t, check("helpers", "fmt", false))
	})

	t.Run("the rules allow the intended edges", func(t *testing.T) {
		assert.NoError(t, check("domain/timeline", root+"domain/picture", false))
		assert.NoError(t, check("domain/timeline", testify+"assert", true))
		assert.NoError(t, check("application/command_handler", root+"domain/video", false))
		assert.NoError(t, check("application/command_handler", root+"application/command", false))
		assert.NoError(t, check("infrastructure/raster", "github.com/tdewolff/canvas", false))
		assert.NoError(t, check("infrastructure/raster", root+"domain/picture", false))
		assert.NoError(t, check("infrastructure/raster/fonts", root+"infrastructure/raster", false))
	})
}
