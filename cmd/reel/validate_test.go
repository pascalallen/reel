package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
)

const validStoryboard = `video: How an order is placed
scenes:
  - title: Place an order in three steps
  - flow: From cart to warehouse
    lanes:
      - [cart: Cart, checkout: Checkout]
    edges: [cart>checkout]
    steps:
      - focus: [cart>checkout]
        say: The shopper checks out the cart.
  - points: What to remember
    items:
      - Payment comes before the order exists.
  - outro: That is the whole path.
`

func storyboardFile(t *testing.T, doc string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "order.yaml")
	require.NoError(t, os.WriteFile(path, []byte(doc), 0o600))
	return path
}

func TestValidate(t *testing.T) {
	t.Run("a valid storyboard prints the file and its scene count and exits zero", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		path := storyboardFile(t, validStoryboard)

		code := run(context.Background(), []string{"validate", path}, &stdout, &stderr)

		assert.Equal(t, 0, code)
		assert.Equal(t, path+": valid, 4 scenes\n", stdout.String())
		assert.Empty(t, stderr.String())
	})

	t.Run("a storyboard of one scene says scene", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		path := storyboardFile(t, "video: v\nscenes:\n  - outro: bye\n")

		code := run(context.Background(), []string{"validate", path}, &stdout, &stderr)

		assert.Equal(t, 0, code)
		assert.Equal(t, path+": valid, 1 scene\n", stdout.String())
	})

	t.Run("each problem is a line of file, line, column and message on standard error and the exit is one", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		doc := "theme: dark\nvideo: v\nscenes:\n  - outro: bye\n  - flow: f\n    lnaes: []\n"
		path := storyboardFile(t, doc)

		code := run(context.Background(), []string{"validate", path}, &stdout, &stderr)

		assert.Equal(t, 1, code)
		assert.Empty(t, stdout.String())
		assert.Equal(t, path+":6:5: unknown key \"lnaes\" (did you mean \"lanes\"?)\n", stderr.String())
	})

	t.Run("problems that come from the domain rules carry their position too", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		doc := "theme: dark\nvideo: v\nscenes:\n  - outro: bye\n"
		path := storyboardFile(t, doc)

		code := run(context.Background(), []string{"validate", path}, &stdout, &stderr)

		assert.Equal(t, 1, code)
		assert.Equal(t, path+":1:8: the theme is \"dark\"; use \"ink\" or \"paper\"\n", stderr.String())
	})

	t.Run("several problems are listed one per line in document order", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		doc := "theme: dark\nvideo: ''\nscenes:\n  - outro: bye\n"
		path := storyboardFile(t, doc)

		code := run(context.Background(), []string{"validate", path}, &stdout, &stderr)

		assert.Equal(t, 1, code)
		assert.Equal(t, path+":1:8: the theme is \"dark\"; use \"ink\" or \"paper\"\n"+path+":2:8: the video needs a title\n", stderr.String())
	})

	t.Run("a problem without a position is printed with the file alone, never at a made-up line", func(t *testing.T) {
		var stderr bytes.Buffer

		printProblems(&stderr, "order.yaml", []storyboard.Problem{
			{Message: "the YAML cannot be read", Line: 0, Column: 0},
			{Message: "the video needs a title", Line: 2, Column: 8},
		})

		assert.Equal(t, "order.yaml: the YAML cannot be read\norder.yaml:2:8: the video needs a title\n", stderr.String())
	})

	t.Run("a missing file exits one with a plain message", func(t *testing.T) {
		var stdout, stderr bytes.Buffer

		code := run(context.Background(), []string{"validate", filepath.Join(t.TempDir(), "absent.yaml")}, &stdout, &stderr)

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), "reel: open storyboard:")
		assert.Empty(t, stdout.String())
	})

	t.Run("no file is a usage error and exits two", func(t *testing.T) {
		var stdout, stderr bytes.Buffer

		code := run(context.Background(), []string{"validate"}, &stdout, &stderr)

		assert.Equal(t, 2, code)
		assert.Contains(t, stderr.String(), "Usage: reel validate <storyboard.yaml>")
		assert.Empty(t, stdout.String())
	})

	t.Run("two files are a usage error and exit two", func(t *testing.T) {
		var stdout, stderr bytes.Buffer

		code := run(context.Background(), []string{"validate", "a.yaml", "b.yaml"}, &stdout, &stderr)

		assert.Equal(t, 2, code)
	})

	t.Run("an unknown flag is a usage error and exits two", func(t *testing.T) {
		var stdout, stderr bytes.Buffer

		code := run(context.Background(), []string{"validate", "--nope", "a.yaml"}, &stdout, &stderr)

		assert.Equal(t, 2, code)
	})

	t.Run("a file name that starts with a dash after the separator is still a file", func(t *testing.T) {
		var stdout, stderr bytes.Buffer

		code := run(context.Background(), []string{"validate", "--", "-a.yaml"}, &stdout, &stderr)

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), "-a.yaml")
	})

	t.Run("help for the subcommand exits zero", func(t *testing.T) {
		var stdout, stderr bytes.Buffer

		code := run(context.Background(), []string{"validate", "-h"}, &stdout, &stderr)

		assert.Equal(t, 0, code)
	})
}
