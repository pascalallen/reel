package main

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/domain/timeline"
	"github.com/pascalallen/reel/internal/reel/infrastructure/raster"
	"github.com/pascalallen/reel/internal/reel/infrastructure/yamlspec"
)

func TestExamples(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "examples", "*.yaml"))
	require.NoError(t, err)
	rasteriser, err := raster.New()
	require.NoError(t, err)

	t.Run("the examples directory holds the storyboards the README names", func(t *testing.T) {
		var names []string
		for _, f := range files {
			names = append(names, filepath.Base(f))
		}
		assert.Contains(t, names, "how-reel-works.yaml")
		assert.Contains(t, names, "order-service.yaml")
	})

	for _, file := range files {
		t.Run(filepath.Base(file)+" loads and compiles without a problem", func(t *testing.T) {
			sb, err := yamlspec.Source{}.Load(context.Background(), file)
			require.NoError(t, err)

			tl, err := timeline.Compile(sb, rasteriser)
			require.NoError(t, err)
			assert.Positive(t, tl.Duration())
		})
	}
}
