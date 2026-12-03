package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
)

const keepGoing = -1

type resolution struct {
	width  int
	height int
}

var sizes = map[string]resolution{
	"1080p": {1920, 1080},
	"720p":  {1280, 720},
	"540p":  {960, 540},
}

const sizeNames = "1080p, 720p or 540p"

func parseFlags(flags *flag.FlagSet, args []string) ([]string, int) {
	var positional []string
	for {
		if err := flags.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, 0
			}
			return nil, 2
		}
		if flags.NArg() == 0 {
			return positional, keepGoing
		}
		positional = append(positional, flags.Arg(0))
		args = flags.Args()[1:]
	}
}

func usageError(stderr io.Writer, flags *flag.FlagSet, format string, a ...any) int {
	fmt.Fprintf(stderr, "reel %s: %s\n", flags.Name(), fmt.Sprintf(format, a...))
	flags.Usage()
	return 2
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

func reportFailure(stderr io.Writer, file string, err error) int {
	var invalid *storyboard.Invalid
	if errors.As(err, &invalid) {
		printProblems(stderr, file, invalid.Problems)
		return 1
	}
	fmt.Fprintf(stderr, "reel: %v\n", err)
	return 1
}

func baseName(file string) string {
	return strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
