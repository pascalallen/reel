package command

import (
	"time"

	"github.com/pascalallen/reel/internal/reel/domain/video"
)

type Music int

const (
	MusicGenerated Music = iota + 1
	MusicFile
	MusicNone
)

type RenderVideo struct {
	Storyboard string
	Output     string
	Format     video.Format
	Width      int
	Height     int
	FPS        int
	From       time.Duration
	To         time.Duration
	Music      Music
	MusicFile  string
	Seed       int64
}
