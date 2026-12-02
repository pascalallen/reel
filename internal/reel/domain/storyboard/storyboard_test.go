package storyboard_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
)

func TestChain(t *testing.T) {
	t.Run("a chain of three nodes has two edges in order", func(t *testing.T) {
		edges := storyboard.Chain{"a", "b", "c"}.Edges()

		assert.Equal(t, []storyboard.Edge{{From: "a", To: "b"}, {From: "b", To: "c"}}, edges)
	})

	t.Run("a single node has no edges", func(t *testing.T) {
		assert.Empty(t, storyboard.Chain{"a"}.Edges())
	})
}

func TestInvalid(t *testing.T) {
	t.Run("the error lists every problem with its path", func(t *testing.T) {
		err := &storyboard.Invalid{Problems: []storyboard.Problem{
			{Path: "scenes[0]", Message: "has no heading"},
			{Path: "scenes[1].steps[2].focus[0]", Message: `names "embedd": no such node`},
		}}

		assert.Equal(t, "scenes[0]: has no heading\nscenes[1].steps[2].focus[0]: names \"embedd\": no such node", err.Error())
	})
}
