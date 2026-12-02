package main

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRun(t *testing.T) {
	t.Run("no arguments prints the usage and exits with two", func(t *testing.T) {
		var stdout, stderr bytes.Buffer

		code := run(context.Background(), nil, &stdout, &stderr)

		assert.Equal(t, 2, code)
		assert.Contains(t, stderr.String(), "Usage: reel <command>")
		assert.Empty(t, stdout.String())
	})

	t.Run("an unknown command is named in the error", func(t *testing.T) {
		var stdout, stderr bytes.Buffer

		code := run(context.Background(), []string{"rendr"}, &stdout, &stderr)

		assert.Equal(t, 2, code)
		assert.Contains(t, stderr.String(), `unknown command "rendr"`)
	})

	t.Run("help lists every command on standard output", func(t *testing.T) {
		var stdout, stderr bytes.Buffer

		code := run(context.Background(), []string{"help"}, &stdout, &stderr)

		assert.Equal(t, 0, code)
		for _, c := range subcommands {
			assert.Contains(t, stdout.String(), c.name)
		}
	})

	t.Run("version prints the name and a version", func(t *testing.T) {
		var stdout, stderr bytes.Buffer

		code := run(context.Background(), []string{"version"}, &stdout, &stderr)

		assert.Equal(t, 0, code)
		assert.Regexp(t, `^reel \S+\n$`, stdout.String())
	})
}
