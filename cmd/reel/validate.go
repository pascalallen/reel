package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/pascalallen/reel/internal/reel/application/query"
	"github.com/pascalallen/reel/internal/reel/application/query_handler"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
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
	var invalid *storyboard.Invalid
	switch {
	case errors.As(err, &invalid):
		printProblems(stderr, file, invalid.Problems)
		return 1
	case err != nil:
		fmt.Fprintf(stderr, "reel: %v\n", err)
		return 1
	}
	noun := "scenes"
	if len(sb.Scenes) == 1 {
		noun = "scene"
	}
	fmt.Fprintf(stdout, "%s: valid, %d %s\n", file, len(sb.Scenes), noun)
	return 0
}

func printProblems(w io.Writer, file string, problems []storyboard.Problem) {
	for _, p := range problems {
		if p.Line > 0 {
			fmt.Fprintf(w, "%s:%d:%d: %s\n", file, p.Line, p.Column, p.Message)
		} else {
			fmt.Fprintf(w, "%s: %s\n", file, p.Message)
		}
	}
}
