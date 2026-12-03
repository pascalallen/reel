package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
)

const wideWord = "WWWWWWWWWWWWWWWWWWWWWWWW"

const unfitStoryboard = `video: A search pipeline
scenes:
  - title: How a search pipeline answers
  - flow: Indexing
    lanes:
      - [parse: ` + wideWord + `, chunk: Chunker]
    edges: [parse>chunk]
    steps:
      - focus: [parse>chunk]
        say: A file is parsed and chunked.
  - flow: Answering
    lanes:
      - [query: Query, search: ` + wideWord + `]
    edges: [query>search]
    steps:
      - focus: [query>search]
        say: A question is searched.
`

func TestLayoutProblemsAreLocated(t *testing.T) {
	t.Run("validate refuses a storyboard that loads but cannot be laid out and says which scene", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		path := storyboardFile(t, unfitStoryboard)

		code := run(context.Background(), []string{"validate", path}, &stdout, &stderr)

		assert.Equal(t, 1, code)
		assert.Empty(t, stdout.String())
		assert.Contains(t, stderr.String(), path+": scene 2 (flow): the word ")
		assert.Contains(t, stderr.String(), path+": scene 3 (flow): the word ")
	})

	t.Run("render prints the same lines before drawing anything", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		path := storyboardFile(t, unfitStoryboard)
		out := filepath.Join(t.TempDir(), "out.mp4")

		code := run(context.Background(), []string{"render", path, "-o", out}, &stdout, &stderr)

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), path+": scene 2 (flow): the word ")
		assert.Contains(t, stderr.String(), path+": scene 3 (flow): the word ")
	})

	t.Run("still prints the same lines", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		path := storyboardFile(t, unfitStoryboard)
		out := filepath.Join(t.TempDir(), "out.png")

		code := run(context.Background(), []string{"still", path, "-o", out}, &stdout, &stderr)

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), path+": scene 2 (flow): the word ")
	})

	t.Run("a note that is too long names the kind of its scene, which the path alone does not", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		doc := "video: v\nscenes:\n  - outro: Bye\n    note: " + strings.Repeat("W", storyboard.MaxNote) + "\n"
		path := storyboardFile(t, doc)

		code := run(context.Background(), []string{"validate", path}, &stdout, &stderr)

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), path+": scene 1 (outro): the word ")
	})

	t.Run("the same line is printed once", func(t *testing.T) {
		var stderr bytes.Buffer

		printProblems(&stderr, "order.yaml", []storyboard.Problem{
			{Path: "scenes[2].lanes[0].a", Message: "the word \"x\" is wider than a node"},
			{Path: "scenes[2].lanes[0].b", Message: "the word \"x\" is wider than a node"},
			{Path: "scenes[2].lanes[0].c", Message: "another"},
		})

		assert.Equal(t, "order.yaml: scene 3 (flow): the word \"x\" is wider than a node\norder.yaml: scene 3 (flow): another\n", stderr.String())
	})

	t.Run("a path that names no scene is printed with the file alone", func(t *testing.T) {
		var stderr bytes.Buffer

		printProblems(&stderr, "order.yaml", []storyboard.Problem{{Path: "scenes", Message: "the storyboard needs at least one scene"}})

		assert.Equal(t, "order.yaml: the storyboard needs at least one scene\n", stderr.String())
	})

	t.Run("a loader problem keeps its line and column", func(t *testing.T) {
		var stderr bytes.Buffer

		printProblems(&stderr, "order.yaml", []storyboard.Problem{{Path: "scenes[0].title", Message: "m", Line: 4, Column: 7}})

		assert.Equal(t, "order.yaml:4:7: m\n", stderr.String())
	})

	t.Run("the kind comes from the path when the file cannot be read again", func(t *testing.T) {
		var stderr bytes.Buffer

		printProblems(&stderr, "gone.yaml", []storyboard.Problem{{Path: "scenes[0].items[1]", Message: "m"}, {Path: "scenes[1].note", Message: "n"}})

		assert.Equal(t, "gone.yaml: scene 1 (points): m\ngone.yaml: scene 2: n\n", stderr.String())
	})
}
