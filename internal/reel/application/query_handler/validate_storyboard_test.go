package query_handler_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/application/query"
	"github.com/pascalallen/reel/internal/reel/application/query_handler"
	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
)

type flatMeasurer struct{ per float64 }

func (m flatMeasurer) Advance(_ picture.Font, size float64, s string) float64 {
	return float64(len([]rune(s))) * size * m.per
}

func (m flatMeasurer) Extents(_ picture.Font, size float64) (float64, float64) {
	return 0.8 * size, 0.2 * size
}

func titleOnly() storyboard.Storyboard {
	return storyboard.Storyboard{Video: "v", Theme: storyboard.Ink, Scenes: []storyboard.Scene{{Kind: storyboard.Title, Heading: "Order service"}}}
}

type fakeSource struct {
	path string
	sb   storyboard.Storyboard
	err  error
}

func (f *fakeSource) Load(_ context.Context, path string) (storyboard.Storyboard, error) {
	f.path = path
	return f.sb, f.err
}

func TestValidateStoryboardHandler(t *testing.T) {
	t.Run("it loads the storyboard at the path and returns it", func(t *testing.T) {
		source := &fakeSource{sb: titleOnly()}
		h := query_handler.ValidateStoryboardHandler{Source: source, Measurer: flatMeasurer{per: 0.5}}

		sb, err := h.Handle(context.Background(), query.ValidateStoryboard{Path: "a.yaml"})

		require.NoError(t, err)
		assert.Equal(t, "a.yaml", source.path)
		assert.Equal(t, "v", sb.Video)
	})

	t.Run("it returns the problems of an invalid storyboard unchanged", func(t *testing.T) {
		invalid := &storyboard.Invalid{Problems: []storyboard.Problem{{Message: "m", Line: 1, Column: 1}}}
		h := query_handler.ValidateStoryboardHandler{Source: &fakeSource{err: invalid}, Measurer: flatMeasurer{per: 0.5}}

		_, err := h.Handle(context.Background(), query.ValidateStoryboard{Path: "a.yaml"})

		assert.True(t, errors.Is(err, invalid))
	})

	t.Run("it returns a layout problem of a storyboard that loads but cannot be laid out", func(t *testing.T) {
		sb := titleOnly()
		sb.Scenes[0].Heading = "Averyveryveryveryveryveryveryveryveryveryveryveryveryveryveryverylongword"
		h := query_handler.ValidateStoryboardHandler{Source: &fakeSource{sb: sb}, Measurer: flatMeasurer{per: 1}}

		_, err := h.Handle(context.Background(), query.ValidateStoryboard{Path: "a.yaml"})

		var invalid *storyboard.Invalid
		require.ErrorAs(t, err, &invalid)
		require.Len(t, invalid.Problems, 1)
		assert.Equal(t, "scenes[0].title", invalid.Problems[0].Path)
		assert.Contains(t, invalid.Problems[0].Message, "wider than")
	})
}
