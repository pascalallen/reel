package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/pascalallen/reel/internal/reel/application/query"
	"github.com/pascalallen/reel/internal/reel/application/query_handler"
	"github.com/pascalallen/reel/internal/reel/infrastructure/yamlspec"
)

func runValidate(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer) int {
	flags := flag.NewFlagSet("validate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: reel validate <storyboard.yaml>")
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 1 {
		flags.Usage()
		return 2
	}
	file := flags.Arg(0)

	handler := query_handler.ValidateStoryboardHandler{Source: yamlspec.Source{}}
	sb, err := handler.Handle(ctx, query.ValidateStoryboard{Path: file})
	if err != nil {
		return reportFailure(stderr, file, err)
	}
	noun := "scenes"
	if len(sb.Scenes) == 1 {
		noun = "scene"
	}
	fmt.Fprintf(stdout, "%s: valid, %d %s\n", file, len(sb.Scenes), noun)
	return 0
}
