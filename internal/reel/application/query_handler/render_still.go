package query_handler

import (
	"context"
	"fmt"
	"image"
	"time"

	"github.com/pascalallen/reel/internal/reel/application/query"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
	"github.com/pascalallen/reel/internal/reel/domain/timeline"
	"github.com/pascalallen/reel/internal/reel/domain/video"
)

type RenderStillHandler struct {
	Source     video.StoryboardSource
	Rasteriser video.Rasteriser
}

func (h RenderStillHandler) Handle(ctx context.Context, q query.RenderStill) (*image.RGBA, error) {
	if q.At < 0 {
		return nil, fmt.Errorf("render still: time %s is before the start", q.At)
	}
	tl, _, err := compile(ctx, h.Source, h.Rasteriser, q.Storyboard)
	if err != nil {
		return nil, err
	}
	return draw(h.Rasteriser, tl, min(q.At, tl.Duration()), q.Width, q.Height)
}

type Still struct {
	Cue   timeline.Cue
	Kind  storyboard.Kind
	Frame *image.RGBA
}

type RenderStillsHandler struct {
	Source     video.StoryboardSource
	Rasteriser video.Rasteriser
}

func (h RenderStillsHandler) Handle(ctx context.Context, q query.RenderStills) ([]Still, error) {
	tl, sb, err := compile(ctx, h.Source, h.Rasteriser, q.Storyboard)
	if err != nil {
		return nil, err
	}
	cues := tl.Cues()
	stills := make([]Still, 0, len(cues))
	for _, cue := range cues {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("render stills: %w", err)
		}
		frame, err := draw(h.Rasteriser, tl, cue.End-time.Nanosecond, q.Width, q.Height)
		if err != nil {
			return nil, err
		}
		stills = append(stills, Still{Cue: cue, Kind: sb.Scenes[cue.Scene].Kind, Frame: frame})
	}
	return stills, nil
}

func compile(ctx context.Context, source video.StoryboardSource, r video.Rasteriser, path string) (timeline.Timeline, storyboard.Storyboard, error) {
	sb, err := source.Load(ctx, path)
	if err != nil {
		return timeline.Timeline{}, storyboard.Storyboard{}, fmt.Errorf("load storyboard: %w", err)
	}
	tl, err := timeline.Compile(sb, r)
	if err != nil {
		return timeline.Timeline{}, storyboard.Storyboard{}, fmt.Errorf("compile timeline: %w", err)
	}
	return tl, sb, nil
}

func draw(r video.Rasteriser, tl timeline.Timeline, at time.Duration, width int, height int) (*image.RGBA, error) {
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("render still: size %dx%d must be positive", width, height)
	}
	frame := image.NewRGBA(image.Rect(0, 0, width, height))
	if err := r.Rasterise(tl.PictureAt(at), frame); err != nil {
		return nil, fmt.Errorf("rasterise still: %w", err)
	}
	return frame, nil
}
