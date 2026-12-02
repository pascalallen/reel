package query_handler_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/application/query"
	"github.com/pascalallen/reel/internal/reel/application/query_handler"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
)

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
		source := &fakeSource{sb: storyboard.Storyboard{Video: "v"}}
		h := query_handler.ValidateStoryboardHandler{Source: source}

		sb, err := h.Handle(context.Background(), query.ValidateStoryboard{Path: "a.yaml"})

		require.NoError(t, err)
		assert.Equal(t, "a.yaml", source.path)
		assert.Equal(t, "v", sb.Video)
	})

	t.Run("it returns the problems of an invalid storyboard unchanged", func(t *testing.T) {
		invalid := &storyboard.Invalid{Problems: []storyboard.Problem{{Message: "m", Line: 1, Column: 1}}}
		h := query_handler.ValidateStoryboardHandler{Source: &fakeSource{err: invalid}}

		_, err := h.Handle(context.Background(), query.ValidateStoryboard{Path: "a.yaml"})

		assert.True(t, errors.Is(err, invalid))
	})
}
