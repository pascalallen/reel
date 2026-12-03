package query_handler_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"image"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/application/query"
	"github.com/pascalallen/reel/internal/reel/application/query_handler"
	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
	"github.com/pascalallen/reel/internal/reel/domain/timeline"
)

type fakeRasteriser struct {
	err    error
	failAt int
	calls  int
	sizes  []image.Point
}

func (f *fakeRasteriser) Advance(_ picture.Font, _ float64, s string) float64 {
	return float64(len([]rune(s))) * 12
}

func (f *fakeRasteriser) Extents(_ picture.Font, _ float64) (float64, float64) {
	return 24, 6
}

func (f *fakeRasteriser) Rasterise(p picture.Picture, dst *image.RGBA) error {
	f.calls++
	f.sizes = append(f.sizes, dst.Bounds().Size())
	if f.err != nil && (f.failAt == 0 || f.calls == f.failAt) {
		return f.err
	}
	copy(dst.Pix, signature(p))
	return nil
}

func signature(p picture.Picture) []byte {
	data, err := json.Marshal(p)
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(data)
	return sum[:8]
}

func sample() storyboard.Storyboard {
	return storyboard.Storyboard{
		Theme: storyboard.Ink,
		Scenes: []storyboard.Scene{
			{Kind: storyboard.Title, Heading: "Order service"},
			{Kind: storyboard.Points, Heading: "Why", Items: []string{"It is small", "It is tested"}},
			{Kind: storyboard.Outro, Heading: "Thanks"},
		},
	}
}

func compiled(t *testing.T) timeline.Timeline {
	t.Helper()
	tl, err := timeline.Compile(sample(), &fakeRasteriser{})
	require.NoError(t, err)
	return tl
}

func TestRenderStillHandler(t *testing.T) {
	t.Run("it draws the picture at the time at the requested size", func(t *testing.T) {
		raster := &fakeRasteriser{}
		h := query_handler.RenderStillHandler{Source: &fakeSource{sb: sample()}, Rasteriser: raster}

		frame, err := h.Handle(context.Background(), query.RenderStill{Storyboard: "a.yaml", At: 1500 * time.Millisecond, Width: 64, Height: 36})

		require.NoError(t, err)
		assert.Equal(t, image.Pt(64, 36), frame.Bounds().Size())
		assert.Equal(t, signature(compiled(t).PictureAt(1500*time.Millisecond)), frame.Pix[:8])
	})

	t.Run("a time past the end draws the last picture", func(t *testing.T) {
		tl := compiled(t)
		h := query_handler.RenderStillHandler{Source: &fakeSource{sb: sample()}, Rasteriser: &fakeRasteriser{}}

		frame, err := h.Handle(context.Background(), query.RenderStill{Storyboard: "a.yaml", At: tl.Duration() + time.Hour, Width: 64, Height: 36})

		require.NoError(t, err)
		assert.Equal(t, signature(tl.PictureAt(tl.Duration())), frame.Pix[:8])
	})

	t.Run("a negative time is an error", func(t *testing.T) {
		raster := &fakeRasteriser{}
		h := query_handler.RenderStillHandler{Source: &fakeSource{sb: sample()}, Rasteriser: raster}

		_, err := h.Handle(context.Background(), query.RenderStill{Storyboard: "a.yaml", At: -time.Nanosecond, Width: 64, Height: 36})

		require.Error(t, err)
		assert.Zero(t, raster.calls)
	})

	t.Run("a size that is not positive is an error", func(t *testing.T) {
		h := query_handler.RenderStillHandler{Source: &fakeSource{sb: sample()}, Rasteriser: &fakeRasteriser{}}

		_, err := h.Handle(context.Background(), query.RenderStill{Storyboard: "a.yaml", Width: 0, Height: 36})

		require.Error(t, err)
	})

	t.Run("a loading error comes back wrapped with its problems reachable", func(t *testing.T) {
		invalid := &storyboard.Invalid{Problems: []storyboard.Problem{{Message: "m", Line: 1, Column: 1}}}
		h := query_handler.RenderStillHandler{Source: &fakeSource{err: invalid}, Rasteriser: &fakeRasteriser{}}

		_, err := h.Handle(context.Background(), query.RenderStill{Storyboard: "a.yaml", Width: 64, Height: 36})

		var got *storyboard.Invalid
		require.True(t, errors.As(err, &got))
		assert.NotEqual(t, error(invalid), err)
	})

	t.Run("a storyboard that cannot compile reports its problems", func(t *testing.T) {
		h := query_handler.RenderStillHandler{Source: &fakeSource{}, Rasteriser: &fakeRasteriser{}}

		_, err := h.Handle(context.Background(), query.RenderStill{Storyboard: "a.yaml", Width: 64, Height: 36})

		var got *storyboard.Invalid
		require.True(t, errors.As(err, &got))
	})

	t.Run("a rasteriser error comes back wrapped", func(t *testing.T) {
		boom := errors.New("boom")
		h := query_handler.RenderStillHandler{Source: &fakeSource{sb: sample()}, Rasteriser: &fakeRasteriser{err: boom}}

		_, err := h.Handle(context.Background(), query.RenderStill{Storyboard: "a.yaml", Width: 64, Height: 36})

		require.ErrorIs(t, err, boom)
		assert.NotEqual(t, boom, err)
	})
}

func TestRenderStillsHandler(t *testing.T) {
	t.Run("it returns one settled frame per cue with the cue and the scene kind beside it", func(t *testing.T) {
		tl := compiled(t)
		h := query_handler.RenderStillsHandler{Source: &fakeSource{sb: sample()}, Rasteriser: &fakeRasteriser{}}

		stills, err := h.Handle(context.Background(), query.RenderStills{Storyboard: "a.yaml", Width: 64, Height: 36})

		require.NoError(t, err)
		cues := tl.Cues()
		require.Len(t, stills, len(cues))
		require.Len(t, stills, 4)
		kinds := []storyboard.Kind{storyboard.Title, storyboard.Points, storyboard.Points, storyboard.Outro}
		for i, s := range stills {
			assert.Equal(t, cues[i], s.Cue)
			assert.Equal(t, kinds[i], s.Kind)
			assert.Equal(t, image.Pt(64, 36), s.Frame.Bounds().Size())
			assert.Equal(t, signature(tl.PictureAt(cues[i].End-time.Nanosecond)), s.Frame.Pix[:8])
		}
	})

	t.Run("each frame is the settled picture at the end of its cue, not its first instant", func(t *testing.T) {
		tl := compiled(t)
		cues := tl.Cues()
		h := query_handler.RenderStillsHandler{Source: &fakeSource{sb: sample()}, Rasteriser: &fakeRasteriser{}}

		stills, err := h.Handle(context.Background(), query.RenderStills{Storyboard: "a.yaml", Width: 64, Height: 36})

		require.NoError(t, err)
		assert.NotEqual(t, signature(tl.PictureAt(cues[1].Start)), stills[1].Frame.Pix[:8])
	})

	t.Run("frames do not share pixels", func(t *testing.T) {
		h := query_handler.RenderStillsHandler{Source: &fakeSource{sb: sample()}, Rasteriser: &fakeRasteriser{}}

		stills, err := h.Handle(context.Background(), query.RenderStills{Storyboard: "a.yaml", Width: 64, Height: 36})

		require.NoError(t, err)
		assert.NotEqual(t, stills[0].Frame.Pix[:8], stills[1].Frame.Pix[:8])
	})

	t.Run("errors from the source, the compiler and the rasteriser come back wrapped", func(t *testing.T) {
		boom := errors.New("boom")
		_, err := query_handler.RenderStillsHandler{Source: &fakeSource{err: boom}, Rasteriser: &fakeRasteriser{}}.
			Handle(context.Background(), query.RenderStills{Storyboard: "a.yaml", Width: 64, Height: 36})
		require.ErrorIs(t, err, boom)

		_, err = query_handler.RenderStillsHandler{Source: &fakeSource{}, Rasteriser: &fakeRasteriser{}}.
			Handle(context.Background(), query.RenderStills{Storyboard: "a.yaml", Width: 64, Height: 36})
		var invalid *storyboard.Invalid
		require.True(t, errors.As(err, &invalid))

		_, err = query_handler.RenderStillsHandler{Source: &fakeSource{sb: sample()}, Rasteriser: &fakeRasteriser{err: boom, failAt: 2}}.
			Handle(context.Background(), query.RenderStills{Storyboard: "a.yaml", Width: 64, Height: 36})
		require.ErrorIs(t, err, boom)
	})

	t.Run("a cancelled context stops before drawing", func(t *testing.T) {
		raster := &fakeRasteriser{}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		h := query_handler.RenderStillsHandler{Source: &fakeSource{sb: sample()}, Rasteriser: raster}

		_, err := h.Handle(ctx, query.RenderStills{Storyboard: "a.yaml", Width: 64, Height: 36})

		require.ErrorIs(t, err, context.Canceled)
		assert.Zero(t, raster.calls)
	})
}
