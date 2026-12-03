package main

import (
	"fmt"

	"github.com/pascalallen/reel/internal/reel/infrastructure/ffmpeg"
	"github.com/pascalallen/reel/internal/reel/infrastructure/lofi"
	"github.com/pascalallen/reel/internal/reel/infrastructure/raster"
	"github.com/pascalallen/reel/internal/reel/infrastructure/yamlspec"
)

var ffmpegBinary string

type services struct {
	source     yamlspec.Source
	rasteriser *raster.Rasteriser
	encoder    ffmpeg.Encoder
	soundtrack lofi.Soundtrack
}

func newServices() (services, error) {
	rasteriser, err := raster.New()
	if err != nil {
		return services{}, fmt.Errorf("load fonts: %w", err)
	}
	return services{
		source:     yamlspec.Source{},
		rasteriser: rasteriser,
		encoder:    ffmpeg.Encoder{Binary: ffmpegBinary},
		soundtrack: lofi.Soundtrack{},
	}, nil
}
