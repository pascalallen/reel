package query_handler

import (
	"context"

	"github.com/pascalallen/reel/internal/reel/application/query"
	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
	"github.com/pascalallen/reel/internal/reel/domain/timeline"
	"github.com/pascalallen/reel/internal/reel/domain/video"
)

type ValidateStoryboardHandler struct {
	Source   video.StoryboardSource
	Measurer picture.Measurer
}

func (h ValidateStoryboardHandler) Handle(ctx context.Context, q query.ValidateStoryboard) (storyboard.Storyboard, error) {
	sb, err := h.Source.Load(ctx, q.Path)
	if err != nil {
		return storyboard.Storyboard{}, err
	}
	if _, err := timeline.Compile(sb, h.Measurer); err != nil {
		return storyboard.Storyboard{}, err
	}
	return sb, nil
}
