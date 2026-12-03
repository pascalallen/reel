package command_handler_test

import (
	"context"
	"errors"
	"os"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/application/command"
	"github.com/pascalallen/reel/internal/reel/application/command_handler"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
	"github.com/pascalallen/reel/internal/reel/domain/timeline"
	"github.com/pascalallen/reel/internal/reel/domain/video"
)

type rig struct {
	source  *fakeSource
	raster  *fakeRasteriser
	encoder *fakeEncoder
	sound   *fakeSoundtrack
	handler command_handler.RenderVideoHandler
	tmp     string
}

func newRig(t *testing.T, workers int) *rig {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	r := &rig{
		source:  &fakeSource{sb: scenes()},
		raster:  &fakeRasteriser{},
		encoder: &fakeEncoder{},
		sound:   &fakeSoundtrack{},
		tmp:     tmp,
	}
	r.handler = command_handler.RenderVideoHandler{
		Source:     r.source,
		Rasteriser: r.raster,
		Encoder:    r.encoder,
		Soundtrack: r.sound,
		Workers:    workers,
	}
	return r
}

func (r *rig) leftovers(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(r.tmp)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func render() command.RenderVideo {
	return command.RenderVideo{
		Storyboard: "order.yaml",
		Output:     "order.mp4",
		Format:     video.MP4,
		Width:      frameWidth,
		Height:     frameHeight,
		FPS:        10,
		Music:      command.MusicGenerated,
		Seed:       7,
	}
}

func timelineOf(t *testing.T) timeline.Timeline {
	t.Helper()
	tl, err := timeline.Compile(scenes(), &fakeRasteriser{})
	require.NoError(t, err)
	return tl
}

func TestRenderVideoHandler(t *testing.T) {
	t.Run("frames reach the sink in order whatever the worker count", func(t *testing.T) {
		total := int(timelineOf(t).Duration().Seconds()*10 + 0.5)
		want := expected(t, scenes(), 0, 10, total)
		require.Less(t, distinct(want), total)
		require.Greater(t, distinct(want), 8)
		for _, workers := range []int{1, 2, 16, 500} {
			r := newRig(t, workers)
			r.raster.delay = true

			got, err := r.handler.Handle(context.Background(), render())

			require.NoError(t, err)
			assert.Equal(t, total, got.Frames)
			assert.Equal(t, want, r.encoder.sink.frames, "workers=%d", workers)
			assert.Equal(t, 1, r.encoder.sink.closed)
			assert.NoError(t, r.encoder.sink.ctxAtClose)
		}
	})

	t.Run("the frames in memory are bounded by twice the workers", func(t *testing.T) {
		for _, workers := range []int{1, 3} {
			r := newRig(t, workers)
			r.raster.delay = true

			_, err := r.handler.Handle(context.Background(), render())

			require.NoError(t, err)
			assert.LessOrEqual(t, len(r.raster.dsts), 2*workers)
			assert.Greater(t, r.raster.calls.Load(), int64(2*workers))
		}
	})

	t.Run("a held picture is rasterised once and written for every frame it covers", func(t *testing.T) {
		r := newRig(t, 4)
		total := int(timelineOf(t).Duration().Seconds()*10 + 0.5)
		want := expected(t, scenes(), 0, 10, total)

		got, err := r.handler.Handle(context.Background(), render())

		require.NoError(t, err)
		assert.EqualValues(t, distinct(want), r.raster.calls.Load())
		assert.Equal(t, distinct(want), got.Rasterised)
		assert.Len(t, r.encoder.sink.frames, total)
		assert.Less(t, int(r.raster.calls.Load()), total)
	})

	t.Run("the frame count follows the range and the rate", func(t *testing.T) {
		tl := timelineOf(t)
		tests := []struct {
			name     string
			from, to time.Duration
			fps      int
			frames   int
		}{
			{"the whole timeline", 0, 0, 10, int(tl.Duration().Seconds()*10 + 0.5)},
			{"a range at ten frames per second", 2 * time.Second, 5 * time.Second, 10, 30},
			{"a range at fifteen frames per second", 1 * time.Second, 3 * time.Second, 15, 30},
			{"an end past the timeline is clamped", 0, tl.Duration() + time.Hour, 10, int(tl.Duration().Seconds()*10 + 0.5)},
			{"a negative start is clamped to zero", -time.Hour, 2 * time.Second, 10, 20},
			{"a duration that is not a whole number of frames rounds", 0, 1049 * time.Millisecond, 10, 10},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				r := newRig(t, 3)
				cmd := render()
				cmd.From, cmd.To, cmd.FPS = tc.from, tc.to, tc.fps

				got, err := r.handler.Handle(context.Background(), cmd)

				require.NoError(t, err)
				assert.Equal(t, tc.frames, got.Frames)
				assert.Len(t, r.encoder.sink.frames, tc.frames)
				assert.Equal(t, time.Duration(tc.frames)*time.Second/time.Duration(tc.fps), got.Duration)
				assert.Equal(t, got.Duration, r.encoder.spec.Duration)
				assert.Equal(t, tc.fps, r.encoder.spec.FPS)
			})
		}
	})

	t.Run("a range starts at From and its frames show the pictures from there", func(t *testing.T) {
		r := newRig(t, 3)
		cmd := render()
		cmd.From, cmd.To = 3*time.Second, 6*time.Second

		_, err := r.handler.Handle(context.Background(), cmd)

		require.NoError(t, err)
		assert.Equal(t, expected(t, scenes(), 3*time.Second, 10, 30), r.encoder.sink.frames)
	})

	t.Run("an empty, inverted or off-timeline range is an error before anything is opened", func(t *testing.T) {
		tl := timelineOf(t)
		tests := []struct {
			name     string
			from, to time.Duration
		}{
			{"empty", 2 * time.Second, 2 * time.Second},
			{"inverted", 5 * time.Second, 2 * time.Second},
			{"a start at the end", tl.Duration(), 0},
			{"a start past the end", tl.Duration() + time.Second, 0},
			{"shorter than half a frame", 0, 40 * time.Millisecond},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				r := newRig(t, 2)
				cmd := render()
				cmd.From, cmd.To = tc.from, tc.to

				_, err := r.handler.Handle(context.Background(), cmd)

				require.Error(t, err)
				assert.Zero(t, r.encoder.opens)
				assert.Empty(t, r.leftovers(t))
			})
		}
	})

	t.Run("generated music is asked for exactly the rendered duration with the seed", func(t *testing.T) {
		r := newRig(t, 2)
		cmd := render()
		cmd.From, cmd.To, cmd.Seed = time.Second, 4*time.Second, 99

		got, err := r.handler.Handle(context.Background(), cmd)

		require.NoError(t, err)
		assert.Equal(t, 1, r.sound.calls)
		assert.Equal(t, got.Duration, r.sound.duration)
		assert.Equal(t, 3*time.Second, r.sound.duration)
		assert.EqualValues(t, 99, r.sound.seed)
		assert.NotEmpty(t, r.encoder.spec.Audio)
		assert.False(t, r.encoder.spec.FitAudio)
		assert.True(t, r.encoder.audioSeen)
		assert.NotZero(t, r.encoder.audioSize)
	})

	t.Run("an author's music file is passed through and fitted", func(t *testing.T) {
		r := newRig(t, 2)
		cmd := render()
		cmd.Music, cmd.MusicFile = command.MusicFile, "theme.mp3"

		_, err := r.handler.Handle(context.Background(), cmd)

		require.NoError(t, err)
		assert.Equal(t, "theme.mp3", r.encoder.spec.Audio)
		assert.True(t, r.encoder.spec.FitAudio)
		assert.Zero(t, r.sound.calls)
	})

	t.Run("a music file without a path is an error", func(t *testing.T) {
		r := newRig(t, 2)
		cmd := render()
		cmd.Music = command.MusicFile

		_, err := r.handler.Handle(context.Background(), cmd)

		require.Error(t, err)
		assert.Zero(t, r.encoder.opens)
	})

	t.Run("no music means no audio", func(t *testing.T) {
		r := newRig(t, 2)
		cmd := render()
		cmd.Music = command.MusicNone

		_, err := r.handler.Handle(context.Background(), cmd)

		require.NoError(t, err)
		assert.Empty(t, r.encoder.spec.Audio)
		assert.False(t, r.encoder.spec.FitAudio)
		assert.Zero(t, r.sound.calls)
	})

	t.Run("a GIF never gets audio", func(t *testing.T) {
		for _, music := range []command.Music{command.MusicGenerated, command.MusicFile, command.MusicNone} {
			r := newRig(t, 2)
			cmd := render()
			cmd.Format, cmd.Music, cmd.MusicFile = video.GIF, music, "theme.mp3"

			_, err := r.handler.Handle(context.Background(), cmd)

			require.NoError(t, err)
			assert.Empty(t, r.encoder.spec.Audio)
			assert.False(t, r.encoder.spec.FitAudio)
			assert.Equal(t, video.GIF, r.encoder.spec.Format)
			assert.Zero(t, r.sound.calls)
		}
	})

	t.Run("an unknown music mode is an error", func(t *testing.T) {
		r := newRig(t, 2)
		cmd := render()
		cmd.Music = 0

		_, err := r.handler.Handle(context.Background(), cmd)

		require.Error(t, err)
	})

	t.Run("the encoder gets the path, format and size of the command", func(t *testing.T) {
		r := newRig(t, 2)

		_, err := r.handler.Handle(context.Background(), render())

		require.NoError(t, err)
		assert.Equal(t, "order.mp4", r.encoder.spec.Path)
		assert.Equal(t, video.MP4, r.encoder.spec.Format)
		assert.Equal(t, frameWidth, r.encoder.spec.Width)
		assert.Equal(t, frameHeight, r.encoder.spec.Height)
		assert.Equal(t, "order.yaml", r.source.path)
	})

	t.Run("the temporary audio file is gone after success", func(t *testing.T) {
		r := newRig(t, 2)

		_, err := r.handler.Handle(context.Background(), render())

		require.NoError(t, err)
		assert.Empty(t, r.leftovers(t))
	})

	t.Run("the temporary audio file is gone after an encoder error", func(t *testing.T) {
		for name, mutate := range map[string]func(*fakeEncoder){
			"open":  func(e *fakeEncoder) { e.openErr = errBoom },
			"write": func(e *fakeEncoder) { e.writeErr = errBoom; e.failAfter = 5 },
			"close": func(e *fakeEncoder) { e.closeErr = errBoom },
		} {
			t.Run(name, func(t *testing.T) {
				r := newRig(t, 3)
				mutate(r.encoder)

				_, err := r.handler.Handle(context.Background(), render())

				require.ErrorIs(t, err, errBoom)
				assert.Empty(t, r.leftovers(t))
			})
		}
	})

	t.Run("the temporary audio file is gone after a soundtrack error", func(t *testing.T) {
		r := newRig(t, 3)
		r.sound.err = errBoom

		_, err := r.handler.Handle(context.Background(), render())

		require.ErrorIs(t, err, errBoom)
		assert.Zero(t, r.encoder.opens)
		assert.Empty(t, r.leftovers(t))
	})

	t.Run("the temporary audio file is gone after cancellation", func(t *testing.T) {
		r := newRig(t, 3)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		r.encoder.onWrite = func(n int) {
			if n == 5 {
				cancel()
			}
		}

		_, err := r.handler.Handle(ctx, render())

		require.ErrorIs(t, err, context.Canceled)
		assert.Empty(t, r.leftovers(t))
	})

	t.Run("an error from each port stops the run and comes back wrapped", func(t *testing.T) {
		tests := []struct {
			name  string
			setup func(*rig)
			opens int
		}{
			{"the source", func(r *rig) { r.source.err = errBoom }, 0},
			{"the rasteriser", func(r *rig) { r.raster.err = errBoom; r.raster.failAt = 3 }, 1},
			{"the encoder opening", func(r *rig) { r.encoder.openErr = errBoom }, 1},
			{"the encoder writing", func(r *rig) { r.encoder.writeErr = errBoom; r.encoder.failAfter = 4 }, 1},
			{"the encoder closing", func(r *rig) { r.encoder.closeErr = errBoom }, 1},
			{"the soundtrack", func(r *rig) { r.sound.err = errBoom }, 0},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				r := newRig(t, 4)
				tc.setup(r)

				_, err := r.handler.Handle(context.Background(), render())

				require.ErrorIs(t, err, errBoom)
				assert.NotEqual(t, errBoom, err)
				assert.Equal(t, tc.opens, r.encoder.opens)
				if r.encoder.sink != nil {
					assert.Equal(t, 1, r.encoder.sink.closed)
					if tc.name != "the encoder closing" {
						assert.Error(t, r.encoder.sink.ctxAtClose, "the encoder is told to abort before it is closed")
					}
				}
			})
		}
	})

	t.Run("a rasteriser error stops the writes and the remaining rasterising", func(t *testing.T) {
		r := newRig(t, 2)
		r.raster.err = errBoom
		r.raster.failAt = 4
		total := int(timelineOf(t).Duration().Seconds()*10 + 0.5)

		_, err := r.handler.Handle(context.Background(), render())

		require.ErrorIs(t, err, errBoom)
		assert.Less(t, len(r.encoder.sink.frames), total)
		assert.Less(t, int(r.raster.calls.Load()), distinct(expected(t, scenes(), 0, 10, total)))
	})

	t.Run("an invalid storyboard keeps its problems reachable", func(t *testing.T) {
		r := newRig(t, 2)
		invalid := &storyboard.Invalid{Problems: []storyboard.Problem{{Message: "m", Line: 1, Column: 2}}}
		r.source.err = invalid

		_, err := r.handler.Handle(context.Background(), render())

		var got *storyboard.Invalid
		require.True(t, errors.As(err, &got))
		assert.Equal(t, invalid, got)
	})

	t.Run("a storyboard that cannot compile is reported as invalid", func(t *testing.T) {
		r := newRig(t, 2)
		r.source.sb = storyboard.Storyboard{}

		_, err := r.handler.Handle(context.Background(), render())

		var got *storyboard.Invalid
		require.True(t, errors.As(err, &got))
		assert.Zero(t, r.encoder.opens)
	})

	t.Run("cancellation mid-run returns promptly and leaves no goroutine behind", func(t *testing.T) {
		before := runtime.NumGoroutine()
		r := newRig(t, 6)
		r.raster.delay = true
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		r.encoder.onWrite = func(n int) {
			if n == 10 {
				cancel()
			}
		}
		total := int(timelineOf(t).Duration().Seconds()*10 + 0.5)

		started := time.Now()
		_, err := r.handler.Handle(ctx, render())

		require.ErrorIs(t, err, context.Canceled)
		assert.Less(t, time.Since(started), 2*time.Second)
		assert.Less(t, len(r.encoder.sink.frames), total)
		assert.Equal(t, 1, r.encoder.sink.closed)
		assert.True(t, settles(before))
	})

	t.Run("a context cancelled before the call does no work", func(t *testing.T) {
		r := newRig(t, 2)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := r.handler.Handle(ctx, render())

		require.ErrorIs(t, err, context.Canceled)
		assert.Zero(t, r.encoder.opens)
		assert.Empty(t, r.leftovers(t))
	})

	t.Run("no goroutine is left after a successful run", func(t *testing.T) {
		before := runtime.NumGoroutine()
		r := newRig(t, 8)

		_, err := r.handler.Handle(context.Background(), render())

		require.NoError(t, err)
		assert.True(t, settles(before))
	})

	t.Run("progress never goes backwards, stays within the total and ends at it", func(t *testing.T) {
		for _, workers := range []int{1, 5} {
			r := newRig(t, workers)
			var mu sync.Mutex
			var seen []int
			var totals []int
			r.handler.Progress = func(done, total int) {
				mu.Lock()
				defer mu.Unlock()
				seen = append(seen, done)
				totals = append(totals, total)
			}

			got, err := r.handler.Handle(context.Background(), render())

			require.NoError(t, err)
			require.NotEmpty(t, seen)
			for i, d := range seen {
				assert.LessOrEqual(t, d, got.Frames)
				assert.Equal(t, got.Frames, totals[i])
				if i > 0 {
					assert.GreaterOrEqual(t, d, seen[i-1])
				}
			}
			assert.Equal(t, got.Frames, seen[len(seen)-1])
		}
	})

	t.Run("zero workers means one per processor", func(t *testing.T) {
		r := newRig(t, 0)
		total := int(timelineOf(t).Duration().Seconds()*10 + 0.5)

		got, err := r.handler.Handle(context.Background(), render())

		require.NoError(t, err)
		assert.Equal(t, total, got.Frames)
		assert.Equal(t, expected(t, scenes(), 0, 10, total), r.encoder.sink.frames)
	})

	t.Run("a size that is not positive is an error", func(t *testing.T) {
		r := newRig(t, 2)
		cmd := render()
		cmd.Width = 0

		_, err := r.handler.Handle(context.Background(), cmd)

		require.Error(t, err)
		assert.Zero(t, r.encoder.opens)
	})

	t.Run("a frame rate that is not positive is an error", func(t *testing.T) {
		r := newRig(t, 2)
		cmd := render()
		cmd.FPS = 0

		_, err := r.handler.Handle(context.Background(), cmd)

		require.Error(t, err)
		assert.Zero(t, r.encoder.opens)
	})
}

func settles(want int) bool {
	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > want {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(5 * time.Millisecond)
	}
	return true
}
