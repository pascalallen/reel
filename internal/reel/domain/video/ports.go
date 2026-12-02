package video

import (
	"context"
	"image"
	"io"
	"time"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
)

type Format int

const (
	MP4 Format = iota + 1
	GIF
)

type StoryboardSource interface {
	Load(ctx context.Context, path string) (storyboard.Storyboard, error)
}

type Rasteriser interface {
	picture.Measurer
	Rasterise(p picture.Picture, dst *image.RGBA) error
}

type EncodeSpec struct {
	Path     string
	Format   Format
	Width    int
	Height   int
	FPS      int
	Duration time.Duration
	Audio    string
	FitAudio bool
}

type Encoder interface {
	Open(ctx context.Context, spec EncodeSpec) (FrameSink, error)
}

type FrameSink interface {
	Write(frame *image.RGBA) error
	Close() error
}

type Soundtrack interface {
	Write(ctx context.Context, w io.Writer, d time.Duration, seed int64) error
}
