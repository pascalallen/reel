package picture_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
)

func TestColour(t *testing.T) {
	white := picture.Colour{R: 255, G: 255, B: 255, A: 255}

	t.Run("full opacity leaves the colour unchanged", func(t *testing.T) {
		assert.Equal(t, white, white.WithOpacity(1))
	})

	t.Run("opacity scales the alpha and keeps the channels", func(t *testing.T) {
		assert.Equal(t, picture.Colour{R: 255, G: 255, B: 255, A: 77}, white.WithOpacity(0.3))
	})

	t.Run("opacity outside zero to one is clamped", func(t *testing.T) {
		assert.Equal(t, uint8(0), white.WithOpacity(-2).A)
		assert.Equal(t, uint8(255), white.WithOpacity(7).A)
	})
}
