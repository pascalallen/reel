package query_handler

import (
	"context"

	"github.com/pascalallen/reel/internal/reel/application/query"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
	"github.com/pascalallen/reel/internal/reel/domain/video"
)

type ValidateStoryboardHandler struct {
	Source video.StoryboardSource
}

func (h ValidateStoryboardHandler) Handle(ctx context.Context, q query.ValidateStoryboard) (storyboard.Storyboard, error) {
	return h.Source.Load(ctx, q.Path)
}
