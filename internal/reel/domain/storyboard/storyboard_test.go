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
	t.Run("a problem with a position is listed by line and column", func(t *testing.T) {
		err := &storyboard.Invalid{Problems: []storyboard.Problem{
			{Path: "scenes[1].steps[2].focus[0]", Message: `no node is called "embedd"`, Line: 14, Column: 9},
		}}

		assert.Equal(t, `14:9: no node is called "embedd"`, err.Error())
	})

	t.Run("a problem without a position is listed by its path, one per line", func(t *testing.T) {
		err := &storyboard.Invalid{Problems: []storyboard.Problem{
			{Path: "video", Message: "the video needs a title"},
			{Path: "scenes[0].note", Message: "the note is too long"},
		}}

		assert.Equal(t, "video: the video needs a title\nscenes[0].note: the note is too long", err.Error())
	})
}
