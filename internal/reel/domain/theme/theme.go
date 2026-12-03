package theme

import (
	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
)

type Theme struct {
	Background  picture.Colour
	Surface     picture.Colour
	Stroke      picture.Colour
	Text        picture.Colour
	Muted       picture.Colour
	Accent      picture.Colour
	GroupFill   picture.Colour
	GroupStroke picture.Colour
	Dim         float64
	ArrowDim    float64
}

func rgb(r, g, b uint8) picture.Colour {
	return picture.Colour{R: r, G: g, B: b, A: 255}
}

var ink = Theme{
	Background:  rgb(13, 17, 28),
	Surface:     rgb(26, 33, 50),
	Stroke:      rgb(112, 126, 158),
	Text:        rgb(238, 241, 247),
	Muted:       rgb(154, 165, 189),
	Accent:      rgb(255, 184, 76),
	GroupFill:   rgb(19, 25, 40),
	GroupStroke: rgb(98, 112, 142),
	Dim:         0.42,
	ArrowDim:    0.7,
}

var paper = Theme{
	Background:  rgb(247, 244, 237),
	Surface:     rgb(255, 255, 255),
	Stroke:      rgb(118, 111, 101),
	Text:        rgb(27, 32, 45),
	Muted:       rgb(88, 94, 108),
	Accent:      rgb(30, 76, 196),
	GroupFill:   rgb(239, 235, 226),
	GroupStroke: rgb(128, 120, 108),
	Dim:         0.52,
	ArrowDim:    0.7,
}

func For(name storyboard.Theme) Theme {
	if name == storyboard.Paper {
		return paper
	}
	return ink
}
