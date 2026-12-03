package theme_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
	"github.com/pascalallen/reel/internal/reel/domain/theme"
)

func channel(c uint8) float64 {
	v := float64(c) / 255
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func luminance(c picture.Colour) float64 {
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

func contrast(a, b picture.Colour) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func over(top picture.Colour, opacity float64, bottom picture.Colour) picture.Colour {
	mix := func(t, b uint8) uint8 {
		return uint8(math.Round(float64(t)*opacity + float64(b)*(1-opacity)))
	}
	return picture.Colour{R: mix(top.R, bottom.R), G: mix(top.G, bottom.G), B: mix(top.B, bottom.B), A: 255}
}

func TestFor(t *testing.T) {
	for _, name := range []storyboard.Theme{storyboard.Ink, storyboard.Paper} {
		th := theme.For(name)

		t.Run(string(name)+" text reads on the background and on a node surface", func(t *testing.T) {
			assert.GreaterOrEqual(t, contrast(th.Text, th.Background), 4.5)
			assert.GreaterOrEqual(t, contrast(th.Text, th.Surface), 4.5)
			assert.GreaterOrEqual(t, contrast(th.Muted, th.Background), 4.5)
			assert.GreaterOrEqual(t, contrast(th.Muted, th.GroupFill), 4.5)
		})

		t.Run(string(name)+" strokes and the accent stand out from what they sit on", func(t *testing.T) {
			assert.GreaterOrEqual(t, contrast(th.Stroke, th.Background), 3.0)
			assert.GreaterOrEqual(t, contrast(th.Stroke, th.Surface), 3.0)
			assert.GreaterOrEqual(t, contrast(th.Accent, th.Background), 3.0)
			assert.GreaterOrEqual(t, contrast(th.Accent, th.Surface), 3.0)
			assert.GreaterOrEqual(t, contrast(th.Accent, th.GroupFill), 3.0)
			assert.GreaterOrEqual(t, contrast(th.GroupStroke, th.Background), 3.0)
			assert.GreaterOrEqual(t, contrast(th.GroupStroke, th.GroupFill), 3.0)
		})

		t.Run(string(name)+" dimmed text stays legible on the background and in a dimmed node", func(t *testing.T) {
			assert.Greater(t, th.Dim, 0.0)
			assert.Less(t, th.Dim, 1.0)
			assert.GreaterOrEqual(t, contrast(over(th.Text, th.Dim, th.Background), th.Background), 3.0)
			surface := over(th.Surface, th.Dim, th.Background)
			assert.GreaterOrEqual(t, contrast(over(th.Text, th.Dim, surface), surface), 3.0)
		})

		t.Run(string(name)+" a dimmed arrow still reads as a line against the background and a group", func(t *testing.T) {
			assert.Greater(t, th.ArrowDim, 0.0)
			assert.Less(t, th.ArrowDim, 1.0)
			assert.GreaterOrEqual(t, contrast(over(th.Stroke, th.ArrowDim, th.Background), th.Background), 2.0)
			assert.GreaterOrEqual(t, contrast(over(th.Stroke, th.ArrowDim, th.GroupFill), th.GroupFill), 2.0)
		})

		t.Run(string(name)+" uses opaque colours", func(t *testing.T) {
			for _, c := range []picture.Colour{th.Background, th.Surface, th.Stroke, th.Text, th.Muted, th.Accent, th.GroupFill, th.GroupStroke} {
				assert.Equal(t, uint8(255), c.A)
			}
		})
	}

	t.Run("ink is dark and paper is light", func(t *testing.T) {
		assert.Less(t, luminance(theme.For(storyboard.Ink).Background), 0.02)
		assert.Greater(t, luminance(theme.For(storyboard.Paper).Background), 0.8)
	})

	t.Run("an unknown theme falls back to ink", func(t *testing.T) {
		assert.Equal(t, theme.For(storyboard.Ink), theme.For("neon"))
	})
}
