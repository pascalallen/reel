package timeline_test

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
)

var update = flag.Bool("update", false, "rewrite the Picture goldens")

type sample struct {
	Cue     int
	Moment  string
	At      time.Duration
	Picture picture.Picture
}

func equalWithin(t *testing.T, want, got any, where string) {
	t.Helper()
	switch w := want.(type) {
	case float64:
		g, ok := got.(float64)
		if assert.True(t, ok, "%s: want a number", where) {
			assert.LessOrEqual(t, math.Abs(w-g), 1e-6, "%s: want %v, got %v", where, w, g)
		}
	case map[string]any:
		g, ok := got.(map[string]any)
		if !assert.True(t, ok, "%s: want an object", where) {
			return
		}
		assert.Len(t, g, len(w), where)
		for k, v := range w {
			equalWithin(t, v, g[k], where+"."+k)
		}
	case []any:
		g, ok := got.([]any)
		if !assert.True(t, ok, "%s: want a list", where) || !assert.Len(t, g, len(w), where) {
			return
		}
		for i := range w {
			equalWithin(t, w[i], g[i], fmt.Sprintf("%s[%d]", where, i))
		}
	default:
		assert.Equal(t, want, got, where)
	}
}

func TestGoldens(t *testing.T) {
	for _, g := range []struct {
		file string
		sb   storyboard.Storyboard
	}{
		{"search-pipeline.json", searchPipeline(storyboard.Ink)},
		{"order-service.json", orderService(storyboard.Paper)},
	} {
		t.Run("the pictures of "+g.file+" at the start, middle and end of every cue match the golden", func(t *testing.T) {
			tl := compile(t, g.sb)
			var got []sample
			for i, c := range tl.Cues() {
				got = append(got,
					sample{Cue: i, Moment: "start", At: c.Start, Picture: tl.PictureAt(c.Start)},
					sample{Cue: i, Moment: "middle", At: (c.Start + c.End) / 2, Picture: tl.PictureAt((c.Start + c.End) / 2)},
					sample{Cue: i, Moment: "end", At: c.End, Picture: tl.PictureAt(c.End)},
				)
			}
			encoded, err := json.MarshalIndent(got, "", " ")
			require.NoError(t, err)
			file := filepath.Join("testdata", g.file)
			if *update {
				require.NoError(t, os.WriteFile(file, append(encoded, '\n'), 0o644))
			}
			raw, err := os.ReadFile(file)
			require.NoError(t, err)
			var want, have any
			require.NoError(t, json.Unmarshal(raw, &want))
			require.NoError(t, json.Unmarshal(encoded, &have))
			equalWithin(t, want, have, "samples")
		})
	}
}
