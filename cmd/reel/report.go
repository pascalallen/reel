package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
	"github.com/pascalallen/reel/internal/reel/infrastructure/yamlspec"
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

var scenePath = regexp.MustCompile(`^scenes\[(\d+)\](?:\.([a-z]+))?`)

var kindOfField = map[string]string{
	"title": "title", "flow": "flow", "points": "points", "outro": "outro",
	"steps": "flow", "lanes": "flow", "groups": "flow", "edges": "flow",
	"items": "points",
}

func printProblems(w io.Writer, file string, problems []storyboard.Problem) {
	printProblemsOf(w, file, problems, nil)
}

func printProblemsOf(w io.Writer, file string, problems []storyboard.Problem, sb *storyboard.Storyboard) {
	printed := map[string]bool{}
	for _, p := range problems {
		line := fmt.Sprintf("%s: %s", file, p.Message)
		switch {
		case p.Line > 0:
			line = fmt.Sprintf("%s:%d:%d: %s", file, p.Line, p.Column, p.Message)
		default:
			if where := sceneOf(p.Path, sb); where != "" {
				line = fmt.Sprintf("%s: %s: %s", file, where, p.Message)
			}
		}
		if printed[line] {
			continue
		}
		printed[line] = true
		fmt.Fprintln(w, line)
	}
}

func sceneOf(path string, sb *storyboard.Storyboard) string {
	m := scenePath.FindStringSubmatch(path)
	if m == nil {
		return ""
	}
	index, err := strconv.Atoi(m[1])
	if err != nil {
		return ""
	}
	kind := kindOfField[m[2]]
	if sb != nil && index < len(sb.Scenes) {
		if k := sb.Scenes[index].Kind.String(); k != "unknown" {
			kind = k
		}
	}
	if kind == "" {
		return fmt.Sprintf("scene %d", index+1)
	}
	return fmt.Sprintf("scene %d (%s)", index+1, kind)
}

func reportFailure(stderr io.Writer, file string, err error) int {
	var invalid *storyboard.Invalid
	if errors.As(err, &invalid) {
		var sb *storyboard.Storyboard
		if loaded, loadErr := (yamlspec.Source{}).Load(context.Background(), file); loadErr == nil {
			sb = &loaded
		}
		printProblemsOf(stderr, file, invalid.Problems, sb)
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
