package raster_test

import (
	"flag"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var update = flag.Bool("update", false, "rewrite the golden Frames")

const (
	goldenWidth      = 480
	goldenHeight     = 270
	channelTolerance = 3
	pixelBudget      = 0.005
)

func TestGoldenFrames(t *testing.T) {
	r := newRasteriser(t)
	pictures := goldenPictures()
	names := make([]string, 0, len(pictures))
	for name := range pictures {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		t.Run(name+" matches its golden Frame", func(t *testing.T) {
			got := render(t, r, pictures[name], goldenWidth, goldenHeight)
			path := filepath.Join("testdata", name+".png")
			if *update {
				writePNG(t, path, got)
				return
			}
			want, ok := readPNG(t, path)
			require.True(t, ok, "missing golden %s: run with -update", path)
			require.Equal(t, want.Bounds(), got.Bounds())
			n := countDiff(want, got, channelTolerance)
			limit := int(pixelBudget * float64(goldenWidth*goldenHeight))
			assert.LessOrEqual(t, n, limit, "%d pixels differ by more than %d in a channel", n, channelTolerance)
		})
	}
}
